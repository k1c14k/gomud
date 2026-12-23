package vm

import (
	"fmt"

	"github.com/sirupsen/logrus"
)

const maxValueStackSize = 4096

type ValueStack struct {
	values  []Value
	pos     int
	maxSize int
}

func NewValueStack() *ValueStack {
	return &ValueStack{
		values:  make([]Value, 32),
		maxSize: maxValueStackSize,
	}
}

func (vs *ValueStack) popSafe() (Value, error) {
	if vs.pos == 0 {
		return nil, fmt.Errorf("value stack underflow")
	}
	vs.pos--
	v := vs.values[vs.pos]
	vs.values[vs.pos] = nil
	return v, nil
}

func (vs *ValueStack) peekSafe() (Value, error) {
	if vs.pos == 0 {
		return nil, fmt.Errorf("value stack is empty")
	}
	return vs.values[vs.pos-1], nil
}

func (vs *ValueStack) pop() Value {
	v, err := vs.popSafe()
	if err != nil {
		logrus.Panic("ValueStack is empty")
	}
	return v
}

func (vs *ValueStack) pushSafe(v Value) error {
	if vs.pos >= vs.maxSize {
		return fmt.Errorf("value stack overflow (max %d)", vs.maxSize)
	}
	if vs.pos >= len(vs.values) {
		newCap := len(vs.values) * 2
		if newCap > vs.maxSize {
			newCap = vs.maxSize
		}
		grown := make([]Value, newCap)
		copy(grown, vs.values)
		vs.values = grown
	}
	vs.values[vs.pos] = v
	vs.pos++
	return nil
}

func (vs *ValueStack) push(v Value) {
	if err := vs.pushSafe(v); err != nil {
		logrus.Panic(err.Error())
	}
}
