package vm

import (
	"fmt"
	"strconv"

	"github.com/sirupsen/logrus"
)

type Operation interface {
	Execute(ef *ExecutionFrame) error
	String() string
}

type PopToRegisterOperation struct {
	registerType RegisterType
	index        int
}

func (o *PopToRegisterOperation) Execute(ef *ExecutionFrame) error {
	v, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	ef.ensureRegister(o.index)
	ef.registers[o.index] = v
	return nil
}

func (o *PopToRegisterOperation) String() string {
	return "RPOP " + strconv.Itoa(int(o.registerType)) + " " + strconv.Itoa(o.index)
}

type PushContextOperation struct {
	contextNameIndex int
}

func (o *PushContextOperation) Execute(ef *ExecutionFrame) error {
	contextName, err := ef.getFromStringPool(o.contextNameIndex)
	if err != nil {
		return err
	}
	context, err := ef.getObjectFromContext(contextName)
	if err != nil {
		return err
	}
	return ef.valueStack.pushSafe(context)
}

func (o *PushContextOperation) String() string {
	return "CPUSH " + strconv.Itoa(o.contextNameIndex)
}

type MethodCallOperation struct {
	argCount      int
	discardResult bool
}

func (o *MethodCallOperation) Execute(ef *ExecutionFrame) error {
	object, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}

	objPtr, ok := UnwrapObject(object)
	if !ok {
		return fmt.Errorf("value is not an object: %v", object)
	}
	objectValue := ObjectValue{value: objPtr}

	method, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}

	if _, ok := UnwrapString(method); !ok {
		return fmt.Errorf("value is not a method: %v", method)
	}

	return ef.callWithArgs(objectValue, method, o.argCount, o.discardResult, !o.discardResult)
}

func (o *MethodCallOperation) String() string {
	if o.discardResult {
		return "CALLV"
	}
	return "CALL"
}

type CallBuiltinOperation struct {
	argCount      int
	discardResult bool
}

func (o *CallBuiltinOperation) Execute(ef *ExecutionFrame) error {
	nameVal, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	name, ok := UnwrapString(nameVal)
	if !ok {
		return fmt.Errorf("builtin name is not a string: %v", nameVal)
	}
	if ef.valueStack.pos < o.argCount {
		return fmt.Errorf("not enough arguments for builtin %q: need %d, have %d", name, o.argCount, ef.valueStack.pos)
	}
	args := make([]Value, o.argCount)
	for i := o.argCount - 1; i >= 0; i-- {
		v, err := ef.valueStack.popSafe()
		if err != nil {
			return err
		}
		args[i] = v
	}
	res, err := callBuiltin(name, args)
	if err != nil {
		return err
	}
	if !o.discardResult {
		if res == nil {
			res = NewNilValue()
		}
		return ef.valueStack.pushSafe(res)
	}
	return nil
}

func (o *CallBuiltinOperation) String() string {
	if o.discardResult {
		return "BCALLV " + strconv.Itoa(o.argCount)
	}
	return "BCALL " + strconv.Itoa(o.argCount)
}

type AddOperation struct{}

func (o *AddOperation) Execute(ef *ExecutionFrame) error {
	a, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	b, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	if a == nil || b == nil {
		return fmt.Errorf("cannot add nil values")
	}
	c, err := addSafe(b, a)
	if err != nil {
		return err
	}
	return ef.valueStack.pushSafe(c)
}

func (o *AddOperation) String() string { return "ADD" }

type SubOperation struct{}

func (o *SubOperation) String() string { return "SUB" }

func (o *SubOperation) Execute(ef *ExecutionFrame) error {
	a, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	b, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	if a == nil || b == nil {
		return fmt.Errorf("cannot subtract nil values")
	}
	c, err := subtractSafe(b, a)
	if err != nil {
		return err
	}
	return ef.valueStack.pushSafe(c)
}

type MulOperation struct{}

func (o *MulOperation) String() string { return "MUL" }

func (o *MulOperation) Execute(ef *ExecutionFrame) error {
	a, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	b, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	if a == nil || b == nil {
		return fmt.Errorf("cannot multiply nil values")
	}
	c, err := multiplySafe(b, a)
	if err != nil {
		return err
	}
	return ef.valueStack.pushSafe(c)
}

type DivOperation struct{}

func (o *DivOperation) String() string { return "DIV" }

func (o *DivOperation) Execute(ef *ExecutionFrame) error {
	a, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	b, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	na, ok1 := UnwrapNumber(a)
	nb, ok2 := UnwrapNumber(b)
	if !ok1 || !ok2 {
		return fmt.Errorf("division requires numbers, got %T and %T", b, a)
	}
	if na == 0 {
		return fmt.Errorf("division by zero")
	}
	return ef.valueStack.pushSafe(NewNumberValue(nb / na))
}

type ModOperation struct{}

func (m ModOperation) String() string { return "MOD" }

func (m ModOperation) Execute(ef *ExecutionFrame) error {
	a, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	b, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	na, ok1 := UnwrapNumber(a)
	nb, ok2 := UnwrapNumber(b)
	if !ok1 || !ok2 {
		return fmt.Errorf("modulo requires numbers, got %T and %T", b, a)
	}
	if na == 0 {
		return fmt.Errorf("modulo by zero")
	}
	return ef.valueStack.pushSafe(NewNumberValue(nb % na))
}

type BitOrOperation struct{}

func (o *BitOrOperation) String() string { return "BOR" }

func (o *BitOrOperation) Execute(ef *ExecutionFrame) error {
	a, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	b, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	na, ok1 := UnwrapNumber(a)
	nb, ok2 := UnwrapNumber(b)
	if !ok1 || !ok2 {
		return fmt.Errorf("bitwise OR requires numbers, got %T and %T", b, a)
	}
	return ef.valueStack.pushSafe(NewNumberValue(nb | na))
}

type BitAndOperation struct{}

func (o *BitAndOperation) String() string { return "BAND" }

func (o *BitAndOperation) Execute(ef *ExecutionFrame) error {
	a, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	b, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	na, ok1 := UnwrapNumber(a)
	nb, ok2 := UnwrapNumber(b)
	if !ok1 || !ok2 {
		return fmt.Errorf("bitwise AND requires numbers, got %T and %T", b, a)
	}
	return ef.valueStack.pushSafe(NewNumberValue(nb & na))
}

type NotOperation struct{}

func (o *NotOperation) String() string { return "NOT" }

func (o *NotOperation) Execute(ef *ExecutionFrame) error {
	a, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	return ef.valueStack.pushSafe(NewBooleanValue(!IsTruthy(a)))
}

type NegOperation struct{}

func (o *NegOperation) String() string { return "NEG" }

func (o *NegOperation) Execute(ef *ExecutionFrame) error {
	a, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	n, ok := UnwrapNumber(a)
	if !ok {
		return fmt.Errorf("unary negation requires number, got %T", a)
	}
	return ef.valueStack.pushSafe(NewNumberValue(-n))
}

type EqualOperation struct{}

func (o *EqualOperation) String() string { return "EQ" }

func (o *EqualOperation) Execute(ef *ExecutionFrame) error {
	a, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	b, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	return ef.valueStack.pushSafe(NewBooleanValue(ValueEqual(b, a)))
}

type NotEqualOperation struct{}

func (o *NotEqualOperation) String() string { return "NEQ" }

func (o *NotEqualOperation) Execute(ef *ExecutionFrame) error {
	a, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	b, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	return ef.valueStack.pushSafe(NewBooleanValue(!ValueEqual(b, a)))
}

type CompareOperation struct {
	op string
}

func (o *CompareOperation) String() string { return "CMP_" + o.op }

func (o *CompareOperation) Execute(ef *ExecutionFrame) error {
	right, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	left, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	cmp, err := ValueCompare(left, right)
	if err != nil {
		return err
	}
	var res bool
	switch o.op {
	case "<":
		res = cmp < 0
	case "<=":
		res = cmp <= 0
	case ">":
		res = cmp > 0
	case ">=":
		res = cmp >= 0
	}
	return ef.valueStack.pushSafe(NewBooleanValue(res))
}

type PushStringOperation struct {
	index int
}

func (o *PushStringOperation) Execute(ef *ExecutionFrame) error {
	s, err := ef.getFromStringPool(o.index)
	if err != nil {
		return err
	}
	return ef.valueStack.pushSafe(NewStringValue(s))
}

func (o *PushStringOperation) String() string { return "SPUSH " + strconv.Itoa(o.index) }

type JumpIfFalseOperation struct {
	target int
}

func (o *JumpIfFalseOperation) Execute(ef *ExecutionFrame) error {
	a, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	if !IsTruthy(a) {
		ef.programCounter = o.target - 1
	}
	return nil
}

func (o *JumpIfFalseOperation) String() string { return "JMPF " + strconv.Itoa(o.target) }

type JumpIfTrueOperation struct {
	target int
}

func (o *JumpIfTrueOperation) Execute(ef *ExecutionFrame) error {
	a, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	if IsTruthy(a) {
		ef.programCounter = o.target - 1
	}
	return nil
}

func (o *JumpIfTrueOperation) String() string { return "JMPT " + strconv.Itoa(o.target) }

type JumpOperation struct {
	target int
}

func (o *JumpOperation) Execute(ef *ExecutionFrame) error {
	ef.programCounter = o.target - 1
	return nil
}

func (o *JumpOperation) String() string { return "JMP " + strconv.Itoa(o.target) }

type PushFromRegisterOperation struct {
	registerType RegisterType
	index        int
}

func (o *PushFromRegisterOperation) Execute(ef *ExecutionFrame) error {
	ef.ensureRegister(o.index)
	v := ef.registers[o.index]
	if v == nil {
		v = NewNilValue()
	}
	return ef.valueStack.pushSafe(v)
}

func (o *PushFromRegisterOperation) String() string {
	return "RPUSH " + strconv.Itoa(int(o.registerType)) + strconv.Itoa(o.index)
}

type ReturnOperation struct{}

func (o *ReturnOperation) Execute(ef *ExecutionFrame) error {
	ef.programCounter = len(ef.program)
	return nil
}

func (o *ReturnOperation) String() string { return "RET" }

type PushNumberOperation struct {
	value int
}

func (o *PushNumberOperation) String() string { return "PUSN " + strconv.Itoa(o.value) }

func (o *PushNumberOperation) Execute(ef *ExecutionFrame) error {
	return ef.valueStack.pushSafe(NewNumberValue(o.value))
}

type PushBoolOperation struct {
	value bool
}

func (o *PushBoolOperation) String() string { return "PUSB " + strconv.FormatBool(o.value) }

func (o *PushBoolOperation) Execute(ef *ExecutionFrame) error {
	return ef.valueStack.pushSafe(NewBooleanValue(o.value))
}

type PushNilOperation struct{}

func (o *PushNilOperation) String() string { return "PUSNIL" }

func (o *PushNilOperation) Execute(ef *ExecutionFrame) error {
	return ef.valueStack.pushSafe(NewNilValue())
}

type PopOperation struct{}

func (o *PopOperation) String() string { return "POP" }

func (o *PopOperation) Execute(ef *ExecutionFrame) error {
	_, err := ef.valueStack.popSafe()
	return err
}

type DupOperation struct{}

func (o *DupOperation) String() string { return "DUP" }

func (o *DupOperation) Execute(ef *ExecutionFrame) error {
	v, err := ef.valueStack.peekSafe()
	if err != nil {
		return err
	}
	return ef.valueStack.pushSafe(v)
}

type MakeArrayOperation struct {
	count int
}

func (o *MakeArrayOperation) String() string { return "MKARR " + strconv.Itoa(o.count) }

func (o *MakeArrayOperation) Execute(ef *ExecutionFrame) error {
	elems := make([]Value, o.count)
	for i := o.count - 1; i >= 0; i-- {
		v, err := ef.valueStack.popSafe()
		if err != nil {
			return err
		}
		elems[i] = v
	}
	return ef.valueStack.pushSafe(NewArrayValue(elems))
}

type MakeMapOperation struct {
	count int
}

func (o *MakeMapOperation) String() string { return "MKMAP " + strconv.Itoa(o.count) }

func (o *MakeMapOperation) Execute(ef *ExecutionFrame) error {
	entries := make(map[string]Value, o.count)
	type kv struct {
		k string
		v Value
	}
	pairs := make([]kv, o.count)
	for i := o.count - 1; i >= 0; i-- {
		val, err := ef.valueStack.popSafe()
		if err != nil {
			return err
		}
		keyVal, err := ef.valueStack.popSafe()
		if err != nil {
			return err
		}
		keyStr, ok := UnwrapString(keyVal)
		if !ok {
			keyStr = keyVal.String()
		}
		pairs[i] = kv{k: keyStr, v: val}
	}
	for _, p := range pairs {
		entries[p.k] = p.v
	}
	return ef.valueStack.pushSafe(NewMapValue(entries))
}

type IndexGetOperation struct{}

func (o *IndexGetOperation) String() string { return "IDXGET" }

func (o *IndexGetOperation) Execute(ef *ExecutionFrame) error {
	idxVal, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	target, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	switch t := target.(type) {
	case *ArrayValue:
		i, ok := UnwrapNumber(idxVal)
		if !ok {
			return fmt.Errorf("array index must be int, got %T", idxVal)
		}
		if i < 0 || i >= len(t.Elements) {
			return fmt.Errorf("array index %d out of range [0:%d]", i, len(t.Elements))
		}
		return ef.valueStack.pushSafe(t.Elements[i])
	case *MapValue:
		k, ok := UnwrapString(idxVal)
		if !ok {
			k = idxVal.String()
		}
		v, exists := t.Entries[k]
		if !exists || v == nil {
			return ef.valueStack.pushSafe(NewNilValue())
		}
		return ef.valueStack.pushSafe(v)
	default:
		if s, ok := UnwrapString(target); ok {
			i, ok2 := UnwrapNumber(idxVal)
			if !ok2 {
				return fmt.Errorf("string index must be int")
			}
			runes := []rune(s)
			if i < 0 || i >= len(runes) {
				return fmt.Errorf("string index %d out of range [0:%d]", i, len(runes))
			}
			return ef.valueStack.pushSafe(NewStringValue(string(runes[i])))
		}
		return fmt.Errorf("cannot index value of type %T", target)
	}
}

type IndexSetOperation struct{}

func (o *IndexSetOperation) String() string { return "IDXSET" }

func (o *IndexSetOperation) Execute(ef *ExecutionFrame) error {
	val, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	idxVal, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	target, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	switch t := target.(type) {
	case *ArrayValue:
		i, ok := UnwrapNumber(idxVal)
		if !ok {
			return fmt.Errorf("array index must be int, got %T", idxVal)
		}
		if i < 0 || i >= len(t.Elements) {
			return fmt.Errorf("array index %d out of range [0:%d]", i, len(t.Elements))
		}
		t.Elements[i] = val
		return nil
	case *MapValue:
		k, ok := UnwrapString(idxVal)
		if !ok {
			k = idxVal.String()
		}
		t.Entries[k] = val
		return nil
	default:
		return fmt.Errorf("cannot index-assign value of type %T", target)
	}
}

type LoadFieldOperation struct {
	nameIndex int
}

func (o *LoadFieldOperation) String() string { return "LOADF " + strconv.Itoa(o.nameIndex) }

func (o *LoadFieldOperation) Execute(ef *ExecutionFrame) error {
	name, err := ef.getFromStringPool(o.nameIndex)
	if err != nil {
		return err
	}
	if ef.self == nil {
		return fmt.Errorf("cannot load field %q without self object", name)
	}
	return ef.valueStack.pushSafe(ef.self.GetField(name))
}

type StoreFieldOperation struct {
	nameIndex int
}

func (o *StoreFieldOperation) String() string { return "STOREF " + strconv.Itoa(o.nameIndex) }

func (o *StoreFieldOperation) Execute(ef *ExecutionFrame) error {
	val, err := ef.valueStack.popSafe()
	if err != nil {
		return err
	}
	name, err := ef.getFromStringPool(o.nameIndex)
	if err != nil {
		return err
	}
	if ef.self == nil {
		logrus.Debugf("StoreField %q without self object", name)
		return fmt.Errorf("cannot store field %q without self object", name)
	}
	ef.self.SetField(name, val)
	return nil
}
