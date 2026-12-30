package vm

import "github.com/sirupsen/logrus"

func modulo(a Value, b Value) Value {
	if na, ok := UnwrapNumber(a); ok {
		if nb, ok := UnwrapNumber(b); ok {
			if nb == 0 {
				logrus.Panic("Modulo by zero")
			}
			return NewNumberValue(na % nb)
		}
	}
	logrus.Panic("Modulo not supported between ", a, " and ", b)
	return nil
}
