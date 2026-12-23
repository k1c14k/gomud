package vm

import "github.com/sirupsen/logrus"

func subtract(a Value, b Value) Value {
	if na, ok := UnwrapNumber(a); ok {
		if nb, ok := UnwrapNumber(b); ok {
			return NewNumberValue(na - nb)
		}
	}
	logrus.Panic("Subtraction not supported between ", a, " and ", b)
	return nil
}
