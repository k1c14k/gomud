package vm

import (
	"fmt"

	"github.com/sirupsen/logrus"
)

const maxCallDepth = 128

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
	self            *Object
	depth           int
}

func NewExecutionFrame(contextProvider ContextProvider) *ExecutionFrame {
	return &ExecutionFrame{
		registers:       make([]Value, 32),
		valueStack:      *NewValueStack(),
		programCounter:  0,
		contextProvider: contextProvider,
	}
}

func (ef *ExecutionFrame) ensureRegister(idx int) {
	if idx >= len(ef.registers) {
		newCap := len(ef.registers) * 2
		for newCap <= idx {
			newCap *= 2
		}
		grown := make([]Value, newCap)
		copy(grown, ef.registers)
		ef.registers = grown
	}
}

func (ef *ExecutionFrame) GetFromStringPool(index int) string {
	if index < 0 || index >= len(ef.stringPool) {
		logrus.Panic("String pool index out of range")
	}
	return ef.stringPool[index]
}

func (ef *ExecutionFrame) getObjectFromContext(name string) (ObjectValue, error) {
	if name == "self" && ef.self != nil {
		return ObjectValue{value: ef.self}, nil
	}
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
	return ef.callWithArgs(object, method, -1, false)
}

func (ef *ExecutionFrame) callWithArgs(object ObjectValue, method Value, argCount int, discardResult bool) error {
	if ef.depth >= maxCallDepth {
		return fmt.Errorf("maximum call depth (%d) exceeded", maxCallDepth)
	}
	if method == nil {
		return fmt.Errorf("cannot call nil method")
	}
	methodName, ok := UnwrapString(method)
	if !ok {
		return fmt.Errorf("method name %q is not a string", method.String())
	}
	if object.value == nil {
		return fmt.Errorf("cannot call method %q on nil object", methodName)
	}
	cls := object.value.GetClass()
	m := cls.GetMethod(methodName)
	if m == nil {
		return fmt.Errorf("method %q not found on class %q", methodName, cls.name)
	}

	switch m := m.(type) {
	case *vmMethod:
		expected := m.GetArgumentCount()
		if argCount >= 0 && argCount != expected {
			return fmt.Errorf("method %q on class %q expects %d arguments, got %d", methodName, cls.name, expected, argCount)
		}
		if ef.valueStack.pos < expected {
			return fmt.Errorf("not enough arguments for method %q on class %q: need %d, have %d", methodName, cls.name, expected, ef.valueStack.pos)
		}
		child := &ExecutionFrame{
			registers:       make([]Value, m.registerCount),
			valueStack:      *NewValueStack(),
			programCounter:  0,
			program:         m.operations,
			stringPool:      m.GetStrings(),
			contextProvider: ef.contextProvider,
			self:            object.value,
			depth:           ef.depth + 1,
		}
		ef.nextFrame = child
		for i := expected - 1; i >= 0; i-- {
			v, err := ef.valueStack.popSafe()
			if err != nil {
				ef.nextFrame = nil
				return err
			}
			child.valueStack.push(v)
		}
		if err := child.run(); err != nil {
			ef.nextFrame = nil
			return err
		}
		if child.valueStack.pos < m.GetReturnValueCount() {
			have := child.valueStack.pos
			ef.nextFrame = nil
			return fmt.Errorf("method %q on class %q returned %d values, expected %d", methodName, cls.name, have, m.GetReturnValueCount())
		}
		for i := 0; i < m.GetReturnValueCount(); i++ {
			retVal, err := child.valueStack.popSafe()
			if err != nil {
				ef.nextFrame = nil
				return err
			}
			if !discardResult {
				if err := ef.valueStack.pushSafe(retVal); err != nil {
					ef.nextFrame = nil
					return err
				}
			}
		}
		ef.nextFrame = nil

	case *internalMethod:
		expected := m.GetArgumentCount()
		actual := expected
		if expected < 0 {
			// Variadic internal method
			if argCount < 0 {
				actual = 0
			} else {
				actual = argCount
			}
		} else if argCount >= 0 && argCount != expected {
			return fmt.Errorf("method %q on class %q expects %d arguments, got %d", methodName, cls.name, expected, argCount)
		}
		if ef.valueStack.pos < actual {
			return fmt.Errorf("not enough arguments for method %q on class %q: need %d, have %d", methodName, cls.name, actual, ef.valueStack.pos)
		}
		arguments := make([]Value, actual)
		for i := actual - 1; i >= 0; i-- {
			v, err := ef.valueStack.popSafe()
			if err != nil {
				return err
			}
			arguments[i] = v
		}
		result := m.handle(arguments)
		if !discardResult {
			for _, r := range result {
				if r == nil {
					r = NewNilValue()
				}
				if err := ef.valueStack.pushSafe(r); err != nil {
					return err
				}
			}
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
