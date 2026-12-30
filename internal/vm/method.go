package vm

import (
	"fmt"
	"goMud/internal/gmsl/compiler"
)

type Method interface {
	GetArgumentCount() int
	GetReturnValueCount() int
}

type vmMethod struct {
	argumentCount    int
	returnValueCount int
	registerCount    int
	operations       []Operation
	strings          []string
}

type MethodHandler func([]Value) []Value

type internalMethod struct {
	argumentCount    int
	returnValueCount int
	handle           MethodHandler
}

func (m *internalMethod) GetArgumentCount() int    { return m.argumentCount }
func (m *internalMethod) GetReturnValueCount() int { return m.returnValueCount }

func (m *vmMethod) GetArgumentCount() int    { return m.argumentCount }
func (m *vmMethod) GetReturnValueCount() int { return m.returnValueCount }

func NewMethodsFromAssembly(aOut *compiler.Assembly) map[string]Method {
	result, err := NewMethodsFromAssemblySafe(aOut)
	if err != nil {
		return make(map[string]Method)
	}
	return result
}

func NewMethodsFromAssemblySafe(aOut *compiler.Assembly) (map[string]Method, error) {
	result := make(map[string]Method)
	for _, f := range aOut.GetFunctions() {
		method, err := NewMethodFromAssemblySafe(f)
		if err != nil {
			return nil, fmt.Errorf("function %q: %w", f.GetName(), err)
		}
		result[f.GetName()] = method
	}
	return result, nil
}

func NewMethodFromAssembly(f compiler.FunctionInfo) Method {
	m, err := NewMethodFromAssemblySafe(f)
	if err != nil {
		return &vmMethod{}
	}
	return m
}

func NewMethodFromAssemblySafe(f compiler.FunctionInfo) (Method, error) {
	regCount := f.GetRegisterCount()
	if regCount < 20 {
		regCount = 20
	}
	result := &vmMethod{
		argumentCount:    f.GetArgumentCount(),
		returnValueCount: f.GetReturnValueCount(),
		registerCount:    regCount,
		strings:          f.GetStrings(),
		operations:       make([]Operation, 0),
	}
	labelPos := make(map[string]int)
	posRequestingLabel := make(map[int]string)

	for _, e := range f.GetEntries() {
		if e.GetLabel() != nil {
			labelPos[*e.GetLabel()] = len(result.operations)
		}
		switch e.GetOpCode() {
		case compiler.OpReturn:
			result.addOperation(&ReturnOperation{})
		case compiler.OpAdd:
			result.addOperation(&AddOperation{})
		case compiler.OpSub:
			result.addOperation(&SubOperation{})
		case compiler.OpMul:
			result.addOperation(&MulOperation{})
		case compiler.OpDiv:
			result.addOperation(&DivOperation{})
		case compiler.OpMod:
			result.addOperation(&ModOperation{})
		case compiler.OpCmp:
			result.addOperation(&EqualOperation{})
		case compiler.OpNeq:
			result.addOperation(&NotEqualOperation{})
		case compiler.OpLt:
			result.addOperation(&CompareOperation{op: "<"})
		case compiler.OpLte:
			result.addOperation(&CompareOperation{op: "<="})
		case compiler.OpGt:
			result.addOperation(&CompareOperation{op: ">"})
		case compiler.OpGte:
			result.addOperation(&CompareOperation{op: ">="})
		case compiler.OpBitOr:
			result.addOperation(&BitOrOperation{})
		case compiler.OpBitAnd:
			result.addOperation(&BitAndOperation{})
		case compiler.OpNot:
			result.addOperation(&NotOperation{})
		case compiler.OpNeg:
			result.addOperation(&NegOperation{})
		case compiler.OpCall:
			argCount := -1
			if e.HasArgument() {
				argCount = e.GetArgument()
			}
			result.addOperation(&MethodCallOperation{argCount: argCount, discardResult: false})
		case compiler.OpCallVoid:
			argCount := -1
			if e.HasArgument() {
				argCount = e.GetArgument()
			}
			result.addOperation(&MethodCallOperation{argCount: argCount, discardResult: true})
		case compiler.OpCallBuiltin:
			result.addOperation(&CallBuiltinOperation{argCount: e.GetArgument(), discardResult: false})
		case compiler.OpCallBuiltinVoid:
			result.addOperation(&CallBuiltinOperation{argCount: e.GetArgument(), discardResult: true})
		case compiler.OpPushContext:
			result.addOperation(&PushContextOperation{contextNameIndex: e.GetArgument()})
		case compiler.OpPopToRegister:
			result.addOperation(&PopToRegisterOperation{registerType: StringRegisterType, index: e.GetArgument()})
		case compiler.OpJumpIfFalse:
			posRequestingLabel[len(result.operations)] = *e.GetTargetLabel()
			result.addOperation(&JumpIfFalseOperation{})
		case compiler.OpJumpIfTrue:
			posRequestingLabel[len(result.operations)] = *e.GetTargetLabel()
			result.addOperation(&JumpIfTrueOperation{})
		case compiler.OpJump:
			posRequestingLabel[len(result.operations)] = *e.GetTargetLabel()
			result.addOperation(&JumpOperation{})
		case compiler.OpPushFromRegister:
			result.addOperation(&PushFromRegisterOperation{registerType: StringRegisterType, index: e.GetArgument()})
		case compiler.OpPushString:
			result.addOperation(&PushStringOperation{index: e.GetArgument()})
		case compiler.OpPushNumber:
			result.addOperation(&PushNumberOperation{value: e.GetArgument()})
		case compiler.OpPushBool:
			result.addOperation(&PushBoolOperation{value: e.GetArgument() != 0})
		case compiler.OpPushNil:
			result.addOperation(&PushNilOperation{})
		case compiler.OpPop:
			result.addOperation(&PopOperation{})
		case compiler.OpDup:
			result.addOperation(&DupOperation{})
		case compiler.OpMakeArray:
			result.addOperation(&MakeArrayOperation{count: e.GetArgument()})
		case compiler.OpMakeMap:
			result.addOperation(&MakeMapOperation{count: e.GetArgument()})
		case compiler.OpIndexGet:
			result.addOperation(&IndexGetOperation{})
		case compiler.OpIndexSet:
			result.addOperation(&IndexSetOperation{})
		case compiler.OpLoadField:
			result.addOperation(&LoadFieldOperation{nameIndex: e.GetArgument()})
		case compiler.OpStoreField:
			result.addOperation(&StoreFieldOperation{nameIndex: e.GetArgument()})
		case compiler.OpNoOp:
			// Label already recorded at current length
		}
	}

	for pos, label := range posRequestingLabel {
		target, ok := labelPos[label]
		if !ok {
			return nil, fmt.Errorf("unresolved jump label %q", label)
		}
		switch op := result.operations[pos].(type) {
		case *JumpIfFalseOperation:
			op.target = target
		case *JumpIfTrueOperation:
			op.target = target
		case *JumpOperation:
			op.target = target
		}
	}

	return result, nil
}

func (m *vmMethod) GetStrings() []string {
	return m.strings
}

func (m *vmMethod) addOperation(p Operation) {
	m.operations = append(m.operations, p)
}
