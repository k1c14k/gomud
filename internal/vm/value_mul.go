package vm

import (
	"strings"

	"github.com/sirupsen/logrus"
)

func multiply(a Value, b Value) Value {
	if na, ok := UnwrapNumber(a); ok {
		if nb, ok := UnwrapNumber(b); ok {
			return NewNumberValue(na * nb)
		}
		if sb, ok := UnwrapString(b); ok && na >= 0 {
			return NewStringValue(strings.Repeat(sb, na))
		}
	}
	if sa, ok := UnwrapString(a); ok {
		if nb, ok := UnwrapNumber(b); ok && nb >= 0 {
			return NewStringValue(strings.Repeat(sa, nb))
		}
	}
	logrus.Panic("Multiplication not supported between ", a, " and ", b)
	return nil
}
