package vm

import (
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
)

func callBuiltin(name string, args []Value) (Value, error) {
	switch name {
	case "len":
		if len(args) != 1 {
			return nil, fmt.Errorf("builtin len expects 1 argument, got %d", len(args))
		}
		if s, ok := UnwrapString(args[0]); ok {
			return NewNumberValue(len([]rune(s))), nil
		}
		if a, ok := args[0].(*ArrayValue); ok {
			return NewNumberValue(len(a.Elements)), nil
		}
		if m, ok := args[0].(*MapValue); ok {
			return NewNumberValue(len(m.Entries)), nil
		}
		if IsNilValue(args[0]) {
			return NewNumberValue(0), nil
		}
		return nil, fmt.Errorf("len not supported for type %T", args[0])

	case "append":
		if len(args) < 2 {
			return nil, fmt.Errorf("builtin append expects at least 2 arguments, got %d", len(args))
		}
		arr, ok := args[0].(*ArrayValue)
		if !ok {
			return nil, fmt.Errorf("append first argument must be an array, got %T", args[0])
		}
		newElems := make([]Value, len(arr.Elements), len(arr.Elements)+len(args)-1)
		copy(newElems, arr.Elements)
		newElems = append(newElems, args[1:]...)
		return NewArrayValue(newElems), nil

	case "random":
		if len(args) != 1 {
			return nil, fmt.Errorf("builtin random expects 1 argument, got %d", len(args))
		}
		n, ok := UnwrapNumber(args[0])
		if !ok {
			return nil, fmt.Errorf("random argument must be int, got %T", args[0])
		}
		if n <= 0 {
			return NewNumberValue(0), nil
		}
		return NewNumberValue(rand.Intn(n)), nil

	case "str":
		if len(args) != 1 {
			return nil, fmt.Errorf("builtin str expects 1 argument, got %d", len(args))
		}
		if args[0] == nil {
			return NewStringValue("nil"), nil
		}
		return NewStringValue(args[0].String()), nil

	case "int":
		if len(args) != 1 {
			return nil, fmt.Errorf("builtin int expects 1 argument, got %d", len(args))
		}
		if n, ok := UnwrapNumber(args[0]); ok {
			return NewNumberValue(n), nil
		}
		if b, ok := UnwrapBool(args[0]); ok {
			if b {
				return NewNumberValue(1), nil
			}
			return NewNumberValue(0), nil
		}
		if s, ok := UnwrapString(args[0]); ok {
			v, err := strconv.Atoi(strings.TrimSpace(s))
			if err != nil {
				return NewNumberValue(0), nil
			}
			return NewNumberValue(v), nil
		}
		return nil, fmt.Errorf("cannot convert %T to int", args[0])

	case "contains":
		if len(args) != 2 {
			return nil, fmt.Errorf("builtin contains expects 2 arguments, got %d", len(args))
		}
		if s, ok := UnwrapString(args[0]); ok {
			sub, ok2 := UnwrapString(args[1])
			if !ok2 {
				return nil, fmt.Errorf("contains second argument must be string")
			}
			return NewBooleanValue(strings.Contains(s, sub)), nil
		}
		if arr, ok := args[0].(*ArrayValue); ok {
			for _, el := range arr.Elements {
				if ValueEqual(el, args[1]) {
					return NewBooleanValue(true), nil
				}
			}
			return NewBooleanValue(false), nil
		}
		if m, ok := args[0].(*MapValue); ok {
			k, ok2 := UnwrapString(args[1])
			if !ok2 {
				return nil, fmt.Errorf("contains map key must be string")
			}
			_, exists := m.Entries[k]
			return NewBooleanValue(exists), nil
		}
		return NewBooleanValue(false), nil

	case "has":
		if len(args) != 2 {
			return nil, fmt.Errorf("builtin has expects 2 arguments, got %d", len(args))
		}
		m, ok := args[0].(*MapValue)
		if !ok {
			return NewBooleanValue(false), nil
		}
		k, ok := UnwrapString(args[1])
		if !ok {
			return nil, fmt.Errorf("has key must be string")
		}
		_, exists := m.Entries[k]
		return NewBooleanValue(exists), nil

	case "keys":
		if len(args) != 1 {
			return nil, fmt.Errorf("builtin keys expects 1 argument, got %d", len(args))
		}
		m, ok := args[0].(*MapValue)
		if !ok {
			return nil, fmt.Errorf("keys expects a map, got %T", args[0])
		}
		ks := make([]string, 0, len(m.Entries))
		for k := range m.Entries {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		elems := make([]Value, len(ks))
		for i, k := range ks {
			elems[i] = NewStringValue(k)
		}
		return NewArrayValue(elems), nil

	case "lower":
		if len(args) != 1 {
			return nil, fmt.Errorf("builtin lower expects 1 argument, got %d", len(args))
		}
		s, ok := UnwrapString(args[0])
		if !ok {
			return nil, fmt.Errorf("lower expects string")
		}
		return NewStringValue(strings.ToLower(s)), nil

	case "upper":
		if len(args) != 1 {
			return nil, fmt.Errorf("builtin upper expects 1 argument, got %d", len(args))
		}
		s, ok := UnwrapString(args[0])
		if !ok {
			return nil, fmt.Errorf("upper expects string")
		}
		return NewStringValue(strings.ToUpper(s)), nil

	case "trim":
		if len(args) != 1 {
			return nil, fmt.Errorf("builtin trim expects 1 argument, got %d", len(args))
		}
		s, ok := UnwrapString(args[0])
		if !ok {
			return nil, fmt.Errorf("trim expects string")
		}
		return NewStringValue(strings.TrimSpace(s)), nil

	case "split":
		if len(args) != 2 {
			return nil, fmt.Errorf("builtin split expects 2 arguments, got %d", len(args))
		}
		s, ok1 := UnwrapString(args[0])
		sep, ok2 := UnwrapString(args[1])
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("split expects two strings")
		}
		parts := strings.Split(s, sep)
		elems := make([]Value, len(parts))
		for i, p := range parts {
			elems[i] = NewStringValue(p)
		}
		return NewArrayValue(elems), nil

	case "join":
		if len(args) != 2 {
			return nil, fmt.Errorf("builtin join expects 2 arguments, got %d", len(args))
		}
		arr, ok1 := args[0].(*ArrayValue)
		sep, ok2 := UnwrapString(args[1])
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("join expects (array, string)")
		}
		parts := make([]string, len(arr.Elements))
		for i, el := range arr.Elements {
			if el == nil {
				parts[i] = ""
			} else {
				parts[i] = el.String()
			}
		}
		return NewStringValue(strings.Join(parts, sep)), nil

	case "min":
		if len(args) != 2 {
			return nil, fmt.Errorf("builtin min expects 2 arguments, got %d", len(args))
		}
		a, ok1 := UnwrapNumber(args[0])
		b, ok2 := UnwrapNumber(args[1])
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("min expects two ints")
		}
		if a < b {
			return NewNumberValue(a), nil
		}
		return NewNumberValue(b), nil

	case "max":
		if len(args) != 2 {
			return nil, fmt.Errorf("builtin max expects 2 arguments, got %d", len(args))
		}
		a, ok1 := UnwrapNumber(args[0])
		b, ok2 := UnwrapNumber(args[1])
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("max expects two ints")
		}
		if a > b {
			return NewNumberValue(a), nil
		}
		return NewNumberValue(b), nil

	default:
		return nil, fmt.Errorf("unknown builtin function %q", name)
	}
}
