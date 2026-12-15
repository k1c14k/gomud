package vm

import "github.com/sirupsen/logrus"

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

func (ef *ExecutionFrame) GetObjectFromContext(name string) ObjectValue {
	obj := ef.contextProvider.GetObjectValueFromContext(name)
	if obj == nil {
		logrus.Panic("Object not found in context")
	}
	return *obj
}

func (ef *ExecutionFrame) call(object ObjectValue, method Value) {
	if object.value == nil {
		logrus.Errorf("Cannot call method %q on nil object", method.String())
		return
	}
	objectValue := *object.value
	cls := objectValue.GetClass()
	methodName := method.(*StringValue).Value
	m := cls.GetMethod(methodName)
	if m == nil {
		logrus.Errorf("Method %q not found on class %q", methodName, cls.name)
		return
	}
	switch m.(type) {
	case *vmMethod:
		ef.nextFrame = NewExecutionFrame(ef.contextProvider)
		for i := m.GetArgumentCount() - 1; i >= 0; i-- {
			ef.nextFrame.valueStack.push(ef.valueStack.pop())
		}
		ef.nextFrame.program = m.(*vmMethod).operations
		ef.nextFrame.stringPool = m.(*vmMethod).GetStrings()
		ef.nextFrame.run()
		for i := 0; i < m.GetReturnValueCount(); i++ {
			ef.valueStack.push(ef.nextFrame.valueStack.pop())
		}
		ef.nextFrame = nil
	case *internalMethod:
		arguments := make([]Value, m.GetArgumentCount())
		for i := m.GetArgumentCount() - 1; i >= 0; i-- {
			arguments[i] = ef.valueStack.pop()
		}
		result := m.(*internalMethod).handle(arguments)
		for _, r := range result {
			ef.valueStack.push(r)
		}
	}
}

func (ef *ExecutionFrame) PopValue() Value {
	return ef.valueStack.pop()
}

func (ef *ExecutionFrame) run() {
	for ef.programCounter < len(ef.program) {
		ef.program[ef.programCounter].Execute(ef)
		ef.programCounter++
	}
}
