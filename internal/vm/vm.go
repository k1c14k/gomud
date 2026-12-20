package vm

import (
	"sync"

	"github.com/sirupsen/logrus"
)

type Command interface {
	Handle(vm *VirtualMachine)
}

type StopCommand struct{}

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
	vm.execute(c.object, c.method, c.arguments, c.contextProvider)
}

func (c *StopCommand) Handle(vm *VirtualMachine) {
	close(vm.commandChannel)
	logrus.Info("VM stopped")
}

type VirtualMachine struct {
	commandChannel chan Command
	classesMu      sync.RWMutex
	classes        map[string]Class
}

var (
	instance   *VirtualMachine
	instanceMu sync.Mutex
)

func NewVirtualMachine() *VirtualMachine {
	return &VirtualMachine{
		commandChannel: make(chan Command),
		classes:        make(map[string]Class),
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
	logrus.Info("VM started")
	for command := range vm.commandChannel {
		command.Handle(vm)
	}
}

func (vm *VirtualMachine) Stop() {
	vm.commandChannel <- &StopCommand{}
}

func (vm *VirtualMachine) getClass(name string) (Class, error) {
	vm.classesMu.RLock()
	if cls, ok := vm.classes[name]; ok {
		vm.classesMu.RUnlock()
		return cls, nil
	}
	vm.classesMu.RUnlock()

	cls, err := newClass(name)
	if err != nil {
		return Class{}, err
	}

	vm.classesMu.Lock()
	if existing, ok := vm.classes[name]; ok {
		vm.classesMu.Unlock()
		return existing, nil
	}
	vm.classes[name] = *cls
	vm.classesMu.Unlock()
	return *cls, nil
}

func (vm *VirtualMachine) NewObject(name string) (*Object, error) {
	class, err := vm.getClass(name)
	if err != nil {
		return nil, err
	}
	return &Object{class}, nil
}

func (vm *VirtualMachine) ClearClasses() {
	vm.classesMu.Lock()
	vm.classes = make(map[string]Class)
	vm.classesMu.Unlock()
}

func (vm *VirtualMachine) execute(object Object, method string, arguments []Value, contextProvider ContextProvider) {
	defer func() {
		if r := recover(); r != nil {
			if entry, ok := r.(*logrus.Entry); ok {
				r = entry.Message
			}
			logrus.Errorf("VM execution error in %s.%s: %v", object.GetClass().name, method, r)
		}
	}()

	ef := NewExecutionFrame(contextProvider)

	calleeObjectValue := *NewObjectValue(&object)
	methodValue := NewStringValue(method)

	for _, arg := range arguments {
		ef.valueStack.push(arg)
	}

	if err := ef.call(calleeObjectValue, methodValue); err != nil {
		logrus.Errorf("VM execution error in %s.%s: %v", object.GetClass().name, method, err)
	}
}

func GetCommandChannel() chan Command {
	return GetVirtualMachine().commandChannel
}
