package vm

import (
	"fmt"

	"github.com/sirupsen/logrus"
)

func addSafe(a Value, b Value) (Value, error) {
	if sa, ok := UnwrapString(a); ok {
		if sb, ok := UnwrapString(b); ok {
			if len(sa)+len(sb) > maxStringBytes {
				return nil, fmt.Errorf("string concatenation exceeds maximum length (%d bytes)", maxStringBytes)
			}
			return NewStringValue(sa + sb), nil
		}
		if nb, ok := UnwrapNumber(b); ok {
			return NewStringValue(sa + NewNumberValue(nb).String()), nil
		}
		if bb, ok := UnwrapBool(b); ok {
			return NewStringValue(sa + NewBooleanValue(bb).String()), nil
		}
		return nil, fmt.Errorf("addition not supported between %T and %T", a, b)
	}

	if sb, ok := UnwrapString(b); ok {
		if na, ok := UnwrapNumber(a); ok {
			return NewStringValue(NewNumberValue(na).String() + sb), nil
		}
		if ba, ok := UnwrapBool(a); ok {
			return NewStringValue(NewBooleanValue(ba).String() + sb), nil
		}
		return nil, fmt.Errorf("addition not supported between %T and %T", a, b)
	}

	if na, ok := UnwrapNumber(a); ok {
		if nb, ok := UnwrapNumber(b); ok {
			return NewNumberValue(na + nb), nil
		}
		if bb, ok := UnwrapBool(b); ok {
			return BooleanValue{Value: na != 0 || bb}, nil
		}
		return nil, fmt.Errorf("addition not supported between %T and %T", a, b)
	}

	if ba, ok := UnwrapBool(a); ok {
		if bb, ok := UnwrapBool(b); ok {
			return BooleanValue{Value: ba || bb}, nil
		}
		if nb, ok := UnwrapNumber(b); ok {
			return BooleanValue{Value: ba || nb != 0}, nil
		}
		return nil, fmt.Errorf("addition not supported between %T and %T", a, b)
	}

	if aa, ok := a.(*ArrayValue); ok {
		if ab, ok := b.(*ArrayValue); ok {
			combined := make([]Value, 0, len(aa.Elements)+len(ab.Elements))
			combined = append(combined, aa.Elements...)
			combined = append(combined, ab.Elements...)
			return NewArrayValue(combined), nil
		}
	}

	return nil, fmt.Errorf("addition not supported between %T and %T", a, b)
}

func add(a Value, b Value) Value {
	v, err := addSafe(a, b)
	if err != nil {
		logrus.Panic(err.Error())
		return nil
	}
	return v
}
