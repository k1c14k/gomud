package vm

import "github.com/sirupsen/logrus"

func add(a Value, b Value) Value {
	if sa, ok := UnwrapString(a); ok {
		if sb, ok := UnwrapString(b); ok {
			return NewStringValue(sa + sb)
		}
		if nb, ok := UnwrapNumber(b); ok {
			return NewStringValue(sa + NewNumberValue(nb).String())
		}
		if bb, ok := UnwrapBool(b); ok {
			return NewStringValue(sa + NewBooleanValue(bb).String())
		}
		return unsupportedAddition(a, b)
	}

	if sb, ok := UnwrapString(b); ok {
		if na, ok := UnwrapNumber(a); ok {
			return NewStringValue(NewNumberValue(na).String() + sb)
		}
		if ba, ok := UnwrapBool(a); ok {
			return NewStringValue(NewBooleanValue(ba).String() + sb)
		}
		return unsupportedAddition(a, b)
	}

	if na, ok := UnwrapNumber(a); ok {
		if nb, ok := UnwrapNumber(b); ok {
			return NewNumberValue(na + nb)
		}
		if bb, ok := UnwrapBool(b); ok {
			return BooleanValue{Value: na != 0 || bb}
		}
		return unsupportedAddition(a, b)
	}

	if ba, ok := UnwrapBool(a); ok {
		if bb, ok := UnwrapBool(b); ok {
			return BooleanValue{Value: ba || bb}
		}
		if nb, ok := UnwrapNumber(b); ok {
			return BooleanValue{Value: ba || nb != 0}
		}
		return unsupportedAddition(a, b)
	}

	if aa, ok := a.(*ArrayValue); ok {
		if ab, ok := b.(*ArrayValue); ok {
			combined := make([]Value, 0, len(aa.Elements)+len(ab.Elements))
			combined = append(combined, aa.Elements...)
			combined = append(combined, ab.Elements...)
			return NewArrayValue(combined)
		}
	}

	return unsupportedAddition(a, b)
}

func unsupportedAddition(a Value, b Value) Value {
	logrus.Panic("Addition not supported between ", a, " and ", b)
	return nil
}
