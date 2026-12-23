package vm

import "github.com/sirupsen/logrus"

func divide(a Value, b Value) Value {
	if na, ok := UnwrapNumber(a); ok {
		if nb, ok := UnwrapNumber(b); ok {
			if nb == 0 {
				logrus.Panic("Division by zero")
			}
			return NewNumberValue(na / nb)
		}
	}
	logrus.Panic("Division not supported between ", a, " and ", b)
	return nil
}
