package vm

import (
	"fmt"

	"github.com/sirupsen/logrus"
)

type RegisterType int

const (
	StringRegisterType RegisterType = iota
)

type ContextProvider interface {
	GetObjectValueFromContext(name string) *ObjectValue
}

type ExecutionFrame struct {
	registers       []Value
	valueStack      ValueStack
	nextFrame       *ExecutionFrame
	programCounter  int
	program         []Operation
	stringPool      []string
	contextProvider ContextProvider
}

func NewExecutionFrame(contextProvider ContextProvider) *ExecutionFrame {
	return &ExecutionFrame{
		registers:       make([]Value, 20),
		valueStack:      *NewValueStack(),
		programCounter:  0,
		contextProvider: contextProvider,
	}
}

func (ef *ExecutionFrame) GetFromStringPool(index int) string {
	if index >= len(ef.stringPool) {
		logrus.Panic("String pool index out of range")
	}
	return ef.stringPool[index]
}

func (ef *ExecutionFrame) getObjectFromContext(name string) (ObjectValue, error) {
	if ef.contextProvider == nil {
		return ObjectValue{}, fmt.Errorf("context provider is nil when looking up %q", name)
	}
	obj := ef.contextProvider.GetObjectValueFromContext(name)
	if obj == nil {
		return ObjectValue{}, fmt.Errorf("object %q not found in context", name)
	}
	return *obj, nil
}

func (ef *ExecutionFrame) GetObjectFromContext(name string) ObjectValue {
	obj, err := ef.getObjectFromContext(name)
	if err != nil {
		logrus.Panic(err.Error())
	}
	return obj
}

func (ef *ExecutionFrame) call(object ObjectValue, method Value) error {
	if method == nil {
		return fmt.Errorf("cannot call nil method")
	}
	methodStr, ok := method.(*StringValue)
	if !ok {
		return fmt.Errorf("method name %q is not a string", method.String())
	}
	methodName := methodStr.Value
	if object.value == nil {
		return fmt.Errorf("cannot call method %q on nil object", methodName)
	}
	objectValue := *object.value
	cls := objectValue.GetClass()
	m := cls.GetMethod(methodName)
	if m == nil {
		return fmt.Errorf("method %q not found on class %q", methodName, cls.name)
	}
	switch m := m.(type) {
	case *vmMethod:
		if ef.valueStack.pos < m.GetArgumentCount() {
			return fmt.Errorf("not enough arguments for method %q on class %q: need %d, have %d", methodName, cls.name, m.GetArgumentCount(), ef.valueStack.pos)
		}
		ef.nextFrame = NewExecutionFrame(ef.contextProvider)
		for i := m.GetArgumentCount() - 1; i >= 0; i-- {
			ef.nextFrame.valueStack.push(ef.valueStack.pop())
		}
		ef.nextFrame.program = m.operations
		ef.nextFrame.stringPool = m.GetStrings()
		if err := ef.nextFrame.run(); err != nil {
			ef.nextFrame = nil
			return err
		}
		if ef.nextFrame.valueStack.pos < m.GetReturnValueCount() {
			have := ef.nextFrame.valueStack.pos
			ef.nextFrame = nil
			return fmt.Errorf("method %q on class %q returned %d values, expected %d", methodName, cls.name, have, m.GetReturnValueCount())
		}
		for i := 0; i < m.GetReturnValueCount(); i++ {
			ef.valueStack.push(ef.nextFrame.valueStack.pop())
		}
		ef.nextFrame = nil
	case *internalMethod:
		if ef.valueStack.pos < m.GetArgumentCount() {
			return fmt.Errorf("not enough arguments for method %q on class %q: need %d, have %d", methodName, cls.name, m.GetArgumentCount(), ef.valueStack.pos)
		}
		arguments := make([]Value, m.GetArgumentCount())
		for i := m.GetArgumentCount() - 1; i >= 0; i-- {
			arguments[i] = ef.valueStack.pop()
		}
		result := m.handle(arguments)
		for _, r := range result {
			ef.valueStack.push(r)
		}
	default:
		return fmt.Errorf("unsupported method type %T for %q on class %q", m, methodName, cls.name)
	}
	return nil
}

func (ef *ExecutionFrame) PopValue() Value {
	return ef.valueStack.pop()
}

func (ef *ExecutionFrame) run() error {
	for ef.programCounter < len(ef.program) {
		if err := ef.program[ef.programCounter].Execute(ef); err != nil {
			return err
		}
		ef.programCounter++
	}
	return nil
}
