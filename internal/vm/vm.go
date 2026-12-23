package vm

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/sirupsen/logrus"
)

type Command interface {
	Handle(vm *VirtualMachine)
}

type StopCommand struct{}

type FuncCommand struct {
	Fn func(vm *VirtualMachine)
}

func (c *FuncCommand) Handle(vm *VirtualMachine) {
	defer func() {
		if r := recover(); r != nil {
			if entry, ok := r.(*logrus.Entry); ok {
				r = entry.Message
			}
			logrus.Errorf("VM func command panic: %v", r)
		}
	}()
	if c.Fn != nil {
		c.Fn(vm)
	}
}

type MethodCallCommand struct {
	object          Object
	method          string
	arguments       []Value
	contextProvider ContextProvider
}

func NewMethodCallCommand(object Object, method string, arguments []Value, contextProvider ContextProvider) *MethodCallCommand {
	return &MethodCallCommand{
		object:          object,
		method:          method,
		arguments:       arguments,
		contextProvider: contextProvider,
	}
}

func (c *MethodCallCommand) Handle(vm *VirtualMachine) {
	vm.execute(&c.object, c.method, c.arguments, c.contextProvider)
}

func (c *StopCommand) Handle(vm *VirtualMachine) {
	vm.stopOnce.Do(func() {
		close(vm.stopCh)
	})
}

type VirtualMachine struct {
	commandChannel chan Command
	classesMu      sync.RWMutex
	classes        map[string]Class
	startOnce      sync.Once
	stopOnce       sync.Once
	started        atomic.Bool
	stopCh         chan struct{}
	done           chan struct{}
}

var (
	instance   *VirtualMachine
	instanceMu sync.Mutex
)

func NewVirtualMachine() *VirtualMachine {
	return &VirtualMachine{
		commandChannel: make(chan Command, 256),
		classes:        make(map[string]Class),
		stopCh:         make(chan struct{}),
		done:           make(chan struct{}),
	}
}

func GetVirtualMachine() *VirtualMachine {
	instanceMu.Lock()
	defer instanceMu.Unlock()
	if instance == nil {
		instance = NewVirtualMachine()
	}
	return instance
}

func (vm *VirtualMachine) Run() {
	vm.started.Store(true)
	logrus.Info("VM started")
	defer func() {
		logrus.Info("VM stopped")
		close(vm.done)
	}()
	for {
		select {
		case <-vm.stopCh:
			return
		case command := <-vm.commandChannel:
			if command != nil {
				command.Handle(vm)
			}
		}
	}
}

func (vm *VirtualMachine) StartOnce() {
	vm.startOnce.Do(func() {
		vm.started.Store(true)
		go vm.Run()
	})
}

func (vm *VirtualMachine) Stop() {
	vm.stopOnce.Do(func() {
		close(vm.stopCh)
	})
	if vm.started.Load() {
		<-vm.done
	}
}

// Submit enqueues a callback on the single-threaded VM event loop.
// Returns false if the VM has been stopped.
func (vm *VirtualMachine) Submit(fn func(*VirtualMachine)) bool {
	select {
	case <-vm.stopCh:
		return false
	case <-vm.done:
		return false
	default:
	}
	select {
	case <-vm.stopCh:
		return false
	case <-vm.done:
		return false
	case vm.commandChannel <- &FuncCommand{Fn: fn}:
		return true
	}
}

// SubmitSync runs fn on the VM goroutine and waits for its completion.
func (vm *VirtualMachine) SubmitSync(fn func(*VirtualMachine) error) error {
	ch := make(chan error, 1)
	ok := vm.Submit(func(m *VirtualMachine) {
		defer func() {
			if r := recover(); r != nil {
				if entry, ok := r.(*logrus.Entry); ok {
					r = entry.Message
				}
				ch <- fmt.Errorf("VM func command panic: %v", r)
			}
		}()
		ch <- fn(m)
	})
	if !ok {
		return fmt.Errorf("VM is stopped")
	}
	select {
	case err := <-ch:
		return err
	case <-vm.done:
		select {
		case err := <-ch:
			return err
		default:
			return fmt.Errorf("VM stopped before task completed")
		}
	}
}

func (vm *VirtualMachine) getClass(name string) (Class, error) {
	return vm.getClassFromPath("", name)
}

func (vm *VirtualMachine) getClassFromPath(mudlibPath string, name string) (Class, error) {
	cacheKey := name
	if mudlibPath != "" {
		cacheKey = mudlibPath + "::" + name
	}

	vm.classesMu.RLock()
	if cls, ok := vm.classes[cacheKey]; ok {
		vm.classesMu.RUnlock()
		return cls, nil
	}
	vm.classesMu.RUnlock()

	var (
		cls *Class
		err error
	)
	if mudlibPath != "" {
		cls, err = newClassFromPath(mudlibPath, name)
	} else {
		cls, err = newClass(name)
	}
	if err != nil {
		return Class{}, err
	}

	vm.classesMu.Lock()
	if existing, ok := vm.classes[cacheKey]; ok {
		vm.classesMu.Unlock()
		return existing, nil
	}
	vm.classes[cacheKey] = *cls
	vm.classesMu.Unlock()
	return *cls, nil
}

func (vm *VirtualMachine) NewObject(name string) (*Object, error) {
	return vm.NewObjectFromPath("", name)
}

func (vm *VirtualMachine) NewObjectFromPath(mudlibPath string, name string) (*Object, error) {
	class, err := vm.getClassFromPath(mudlibPath, name)
	if err != nil {
		return nil, err
	}
	obj := &Object{
		class:  class,
		fields: make(map[string]Value),
	}
	if class.hasInitFields {
		if _, err := vm.Call(obj, "__init_fields__", nil, nil); err != nil {
			return nil, fmt.Errorf("failed initializing fields for %q: %w", name, err)
		}
	}
	return obj, nil
}

func (vm *VirtualMachine) ClearClasses() {
	vm.classesMu.Lock()
	vm.classes = make(map[string]Class)
	vm.classesMu.Unlock()
}

// Call executes a method on object synchronously and returns any return values or an error.
func (vm *VirtualMachine) Call(object *Object, method string, arguments []Value, contextProvider ContextProvider) (results []Value, retErr error) {
	if object == nil {
		return nil, fmt.Errorf("cannot call method %q on nil object", method)
	}
	defer func() {
		if r := recover(); r != nil {
			if entry, ok := r.(*logrus.Entry); ok {
				r = entry.Message
			}
			retErr = fmt.Errorf("VM panic in %s.%s: %v", object.GetClass().name, method, r)
		}
	}()

	ef := NewExecutionFrame(contextProvider)
	calleeObjectValue := *NewObjectValue(object)
	methodValue := NewStringValue(method)

	for _, arg := range arguments {
		if arg == nil {
			arg = NewNilValue()
		}
		if err := ef.valueStack.pushSafe(arg); err != nil {
			return nil, err
		}
	}

	if err := ef.callWithArgs(calleeObjectValue, methodValue, len(arguments), false, false); err != nil {
		return nil, err
	}

	count := ef.valueStack.pos
	if count > 0 {
		results = make([]Value, count)
		for i := count - 1; i >= 0; i-- {
			v, err := ef.valueStack.popSafe()
			if err != nil {
				return nil, err
			}
			results[i] = v
		}
	}
	return results, nil
}

func (vm *VirtualMachine) execute(object *Object, method string, arguments []Value, contextProvider ContextProvider) {
	if _, err := vm.Call(object, method, arguments, contextProvider); err != nil {
		logrus.Errorf("VM execution error in %s.%s: %v", object.GetClass().name, method, err)
	}
}

func GetCommandChannel() chan Command {
	return GetVirtualMachine().commandChannel
}
