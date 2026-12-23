package vm

import (
	"fmt"
	"strings"

	"github.com/sirupsen/logrus"
)

const maxStringBytes = 1 << 20 // 1 MiB limit for string repeat/concatenation

func repeatStringSafe(s string, count int) (Value, error) {
	if count < 0 {
		return nil, fmt.Errorf("cannot repeat string negative times (%d)", count)
	}
	if count == 0 || len(s) == 0 {
		return NewStringValue(""), nil
	}
	if count > maxStringBytes/len(s) {
		return nil, fmt.Errorf("string repeat exceeds maximum length (%d bytes)", maxStringBytes)
	}
	return NewStringValue(strings.Repeat(s, count)), nil
}

func multiplySafe(a Value, b Value) (Value, error) {
	if na, ok := UnwrapNumber(a); ok {
		if nb, ok := UnwrapNumber(b); ok {
			return NewNumberValue(na * nb), nil
		}
		if sb, ok := UnwrapString(b); ok {
			return repeatStringSafe(sb, na)
		}
	}
	if sa, ok := UnwrapString(a); ok {
		if nb, ok := UnwrapNumber(b); ok {
			return repeatStringSafe(sa, nb)
		}
	}
	return nil, fmt.Errorf("multiplication not supported between %T and %T", a, b)
}

func multiply(a Value, b Value) Value {
	v, err := multiplySafe(a, b)
	if err != nil {
		logrus.Panic(err.Error())
		return nil
	}
	return v
}
