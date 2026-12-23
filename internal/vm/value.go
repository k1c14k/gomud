package vm

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

type Value interface {
	Add(v Value) Value
	String() string
	isTruthy() bool
	equalValue(b Value) Value
	Subtract(v Value) Value
	Multiply(v Value) Value
	Divide(v Value) Value
	Modulo(v Value) Value
}

// --- Helper unwrappers ---

func UnwrapString(v Value) (string, bool) {
	switch s := v.(type) {
	case StringValue:
		return s.Value, true
	case *StringValue:
		if s == nil {
			return "", false
		}
		return s.Value, true
	default:
		return "", false
	}
}

func UnwrapNumber(v Value) (int, bool) {
	switch n := v.(type) {
	case NumberValue:
		return n.Value, true
	case *NumberValue:
		if n == nil {
			return 0, false
		}
		return n.Value, true
	default:
		return 0, false
	}
}

func UnwrapBool(v Value) (bool, bool) {
	switch b := v.(type) {
	case BooleanValue:
		return b.Value, true
	case *BooleanValue:
		if b == nil {
			return false, false
		}
		return b.Value, true
	default:
		return false, false
	}
}

func UnwrapObject(v Value) (*Object, bool) {
	switch o := v.(type) {
	case ObjectValue:
		return o.value, true
	case *ObjectValue:
		if o == nil {
			return nil, true
		}
		return o.value, true
	default:
		return nil, false
	}
}

func IsNilValue(v Value) bool {
	if v == nil {
		return true
	}
	switch x := v.(type) {
	case NilValue:
		return true
	case *NilValue:
		return true
	case ObjectValue:
		return x.value == nil
	case *ObjectValue:
		return x == nil || x.value == nil
	default:
		return false
	}
}

func IsTruthy(v Value) bool {
	if v == nil {
		return false
	}
	return v.isTruthy()
}

func ValueEqual(a, b Value) bool {
	return valueEqualVisited(a, b, make(map[[2]uintptr]bool))
}

func valueEqualVisited(a, b Value, seen map[[2]uintptr]bool) bool {
	if IsNilValue(a) && IsNilValue(b) {
		return true
	}
	if IsNilValue(a) || IsNilValue(b) {
		return false
	}
	if sa, ok := UnwrapString(a); ok {
		if sb, ok := UnwrapString(b); ok {
			return sa == sb
		}
		return false
	}
	if na, ok := UnwrapNumber(a); ok {
		if nb, ok := UnwrapNumber(b); ok {
			return na == nb
		}
		return false
	}
	if ba, ok := UnwrapBool(a); ok {
		if bb, ok := UnwrapBool(b); ok {
			return ba == bb
		}
		return false
	}
	if oa, ok := UnwrapObject(a); ok {
		if ob, ok := UnwrapObject(b); ok {
			return oa == ob
		}
		return false
	}
	if aa, ok := a.(*ArrayValue); ok {
		ab, ok := b.(*ArrayValue)
		if !ok || len(aa.Elements) != len(ab.Elements) {
			return false
		}
		if aa == ab {
			return true
		}
		pair := [2]uintptr{reflect.ValueOf(aa).Pointer(), reflect.ValueOf(ab).Pointer()}
		if seen[pair] {
			return true
		}
		seen[pair] = true
		for i := range aa.Elements {
			if !valueEqualVisited(aa.Elements[i], ab.Elements[i], seen) {
				return false
			}
		}
		return true
	}
	if ma, ok := a.(*MapValue); ok {
		mb, ok := b.(*MapValue)
		if !ok || len(ma.Entries) != len(mb.Entries) {
			return false
		}
		if ma == mb {
			return true
		}
		pair := [2]uintptr{reflect.ValueOf(ma).Pointer(), reflect.ValueOf(mb).Pointer()}
		if seen[pair] {
			return true
		}
		seen[pair] = true
		for k, va := range ma.Entries {
			vb, exists := mb.Entries[k]
			if !exists || !valueEqualVisited(va, vb, seen) {
				return false
			}
		}
		return true
	}
	return false
}

func ValueCompare(a, b Value) (int, error) {
	if na, ok := UnwrapNumber(a); ok {
		if nb, ok := UnwrapNumber(b); ok {
			switch {
			case na < nb:
				return -1, nil
			case na > nb:
				return 1, nil
			default:
				return 0, nil
			}
		}
	}
	if sa, ok := UnwrapString(a); ok {
		if sb, ok := UnwrapString(b); ok {
			return strings.Compare(sa, sb), nil
		}
	}
	return 0, fmt.Errorf("cannot compare values of type %T and %T", a, b)
}

// --- StringValue ---

type StringValue struct {
	Value string
}

func (s StringValue) Modulo(v Value) Value   { return modulo(s, v) }
func (s StringValue) Divide(v Value) Value   { return divide(s, v) }
func (s StringValue) Multiply(v Value) Value { return multiply(s, v) }
func (s StringValue) Subtract(v Value) Value { return subtract(s, v) }
func (s StringValue) Add(v Value) Value      { return add(s, v) }
func (s StringValue) String() string         { return s.Value }
func (s StringValue) isTruthy() bool         { return s.Value != "" }
func (s StringValue) equalValue(b Value) Value {
	return BooleanValue{Value: ValueEqual(s, b)}
}

func NewStringValue(value string) *StringValue {
	return &StringValue{Value: value}
}

// --- ObjectValue ---

type ObjectValue struct {
	value *Object
}

func (o ObjectValue) Object() *Object { return o.value }
func (o ObjectValue) isTruthy() bool  { return o.value != nil }
func (o ObjectValue) equalValue(b Value) Value {
	return BooleanValue{Value: ValueEqual(o, b)}
}

func NewObjectValue(value *Object) *ObjectValue {
	return &ObjectValue{value: value}
}

func (o ObjectValue) Add(v Value) Value      { return add(o, v) }
func (o ObjectValue) Subtract(v Value) Value { return subtract(o, v) }
func (o ObjectValue) Divide(v Value) Value   { return divide(o, v) }
func (o ObjectValue) Multiply(v Value) Value { return multiply(o, v) }
func (o ObjectValue) Modulo(v Value) Value   { return modulo(o, v) }
func (o ObjectValue) String() string {
	if o.value == nil {
		return "nil"
	}
	return o.value.String()
}

// --- BooleanValue ---

type BooleanValue struct {
	Value bool
}

func NewBooleanValue(v bool) BooleanValue { return BooleanValue{Value: v} }

func (b BooleanValue) Modulo(v Value) Value   { return modulo(b, v) }
func (b BooleanValue) Divide(v Value) Value   { return divide(b, v) }
func (b BooleanValue) Multiply(v Value) Value { return multiply(b, v) }
func (b BooleanValue) Subtract(v Value) Value { return subtract(b, v) }
func (b BooleanValue) Add(v Value) Value      { return add(b, v) }
func (b BooleanValue) isTruthy() bool         { return b.Value }
func (b BooleanValue) equalValue(v Value) Value {
	return BooleanValue{Value: ValueEqual(b, v)}
}
func (b BooleanValue) String() string {
	if b.Value {
		return "true"
	}
	return "false"
}

// --- NumberValue ---

type NumberValue struct {
	Value int
}

func NewNumberValue(value int) NumberValue { return NumberValue{Value: value} }

func (n NumberValue) Modulo(v Value) Value   { return modulo(n, v) }
func (n NumberValue) Divide(v Value) Value   { return divide(n, v) }
func (n NumberValue) Multiply(v Value) Value { return multiply(n, v) }
func (n NumberValue) Subtract(v Value) Value { return subtract(n, v) }
func (n NumberValue) Add(v Value) Value      { return add(n, v) }
func (n NumberValue) String() string         { return strconv.Itoa(n.Value) }
func (n NumberValue) isTruthy() bool         { return n.Value != 0 }
func (n NumberValue) equalValue(v Value) Value {
	return BooleanValue{Value: ValueEqual(n, v)}
}

// --- NilValue ---

type NilValue struct{}

func NewNilValue() NilValue { return NilValue{} }

func (n NilValue) Add(v Value) Value      { return add(n, v) }
func (n NilValue) Subtract(v Value) Value { return subtract(n, v) }
func (n NilValue) Multiply(v Value) Value { return multiply(n, v) }
func (n NilValue) Divide(v Value) Value   { return divide(n, v) }
func (n NilValue) Modulo(v Value) Value   { return modulo(n, v) }
func (n NilValue) String() string         { return "nil" }
func (n NilValue) isTruthy() bool         { return false }
func (n NilValue) equalValue(v Value) Value {
	return BooleanValue{Value: ValueEqual(n, v)}
}

// --- ArrayValue ---

type ArrayValue struct {
	Elements []Value
}

func NewArrayValue(elements []Value) *ArrayValue {
	if elements == nil {
		elements = make([]Value, 0)
	}
	return &ArrayValue{Elements: elements}
}

func (a *ArrayValue) Add(v Value) Value      { return add(a, v) }
func (a *ArrayValue) Subtract(v Value) Value { return subtract(a, v) }
func (a *ArrayValue) Multiply(v Value) Value { return multiply(a, v) }
func (a *ArrayValue) Divide(v Value) Value   { return divide(a, v) }
func (a *ArrayValue) Modulo(v Value) Value   { return modulo(a, v) }
func (a *ArrayValue) isTruthy() bool         { return len(a.Elements) > 0 }
func (a *ArrayValue) equalValue(v Value) Value {
	return BooleanValue{Value: ValueEqual(a, v)}
}
func valueStringVisited(v Value, seen map[uintptr]bool) string {
	if v == nil {
		return "nil"
	}
	switch x := v.(type) {
	case *ArrayValue:
		ptr := reflect.ValueOf(x).Pointer()
		if seen[ptr] {
			return "[...]"
		}
		seen[ptr] = true
		defer delete(seen, ptr)
		parts := make([]string, len(x.Elements))
		for i, el := range x.Elements {
			parts[i] = valueStringVisited(el, seen)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *MapValue:
		ptr := reflect.ValueOf(x).Pointer()
		if seen[ptr] {
			return "{...}"
		}
		seen[ptr] = true
		defer delete(seen, ptr)
		keys := make([]string, 0, len(x.Entries))
		for k := range x.Entries {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%q: %s", k, valueStringVisited(x.Entries[k], seen)))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	default:
		return v.String()
	}
}

func (a *ArrayValue) String() string {
	return valueStringVisited(a, make(map[uintptr]bool))
}

// --- MapValue ---

type MapValue struct {
	Entries map[string]Value
}

func NewMapValue(entries map[string]Value) *MapValue {
	if entries == nil {
		entries = make(map[string]Value)
	}
	return &MapValue{Entries: entries}
}

func (m *MapValue) Add(v Value) Value      { return add(m, v) }
func (m *MapValue) Subtract(v Value) Value { return subtract(m, v) }
func (m *MapValue) Multiply(v Value) Value { return multiply(m, v) }
func (m *MapValue) Divide(v Value) Value   { return divide(m, v) }
func (m *MapValue) Modulo(v Value) Value   { return modulo(m, v) }
func (m *MapValue) isTruthy() bool         { return len(m.Entries) > 0 }
func (m *MapValue) equalValue(v Value) Value {
	return BooleanValue{Value: ValueEqual(m, v)}
}
func (m *MapValue) String() string {
	return valueStringVisited(m, make(map[uintptr]bool))
}
