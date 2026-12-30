package vm

import (
	"fmt"

	"github.com/sirupsen/logrus"
)

func subtractSafe(a Value, b Value) (Value, error) {
	if na, ok := UnwrapNumber(a); ok {
		if nb, ok := UnwrapNumber(b); ok {
			return NewNumberValue(na - nb), nil
		}
	}
	return nil, fmt.Errorf("subtraction not supported between %T and %T", a, b)
}

func subtract(a Value, b Value) Value {
	v, err := subtractSafe(a, b)
	if err != nil {
		logrus.Panic(err.Error())
		return nil
	}
	return v
}
