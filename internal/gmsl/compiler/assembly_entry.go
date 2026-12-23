package compiler

import (
	"bytes"
	"fmt"
	"goMud/internal/gmsl/lexer"
	"strconv"
)

type OpCode int

const (
	OpReturn OpCode = iota
	OpAdd
	OpSub
	OpMul
	OpDiv
	OpMod
	OpCmp
	OpNeq
	OpLt
	OpLte
	OpGt
	OpGte
	OpBitOr
	OpBitAnd
	OpNot
	OpNeg
	OpCall
	OpCallVoid
	OpCallBuiltin
	OpCallBuiltinVoid
	OpPushContext
	OpPopToRegister
	OpJumpIfFalse
	OpJumpIfTrue
	OpJump
	OpPushFromRegister
	OpPushString
	OpPushNumber
	OpPushBool
	OpPushNil
	OpPop
	OpDup
	OpMakeArray
	OpMakeMap
	OpIndexGet
	OpIndexSet
	OpLoadField
	OpStoreField
	OpNoOp
)

var opCodeString = map[OpCode]string{
	OpReturn:           "RET",
	OpAdd:              "ADD",
	OpSub:              "SUB",
	OpMul:              "MUL",
	OpDiv:              "DIV",
	OpMod:              "MOD",
	OpCmp:              "CMP",
	OpNeq:              "NEQ",
	OpLt:               "LT",
	OpLte:              "LTE",
	OpGt:               "GT",
	OpGte:              "GTE",
	OpBitOr:            "BOR",
	OpBitAnd:           "BAND",
	OpNot:              "NOT",
	OpNeg:              "NEG",
	OpCall:             "CALL",
	OpCallVoid:         "CALLV",
	OpCallBuiltin:      "BCALL",
	OpCallBuiltinVoid:  "BCALLV",
	OpPushContext:      "PUCX",
	OpPopToRegister:    "POPR",
	OpJumpIfFalse:      "JMPF",
	OpJumpIfTrue:       "JMPT",
	OpJump:             "JMP",
	OpPushFromRegister: "PURE",
	OpPushString:       "PUSC",
	OpPushNumber:       "PUSN",
	OpPushBool:         "PUSB",
	OpPushNil:          "PUSNIL",
	OpPop:              "POP",
	OpDup:              "DUP",
	OpMakeArray:        "MKARR",
	OpMakeMap:          "MKMAP",
	OpIndexGet:         "IDXGET",
	OpIndexSet:         "IDXSET",
	OpLoadField:        "LOADF",
	OpStoreField:       "STOREF",
	OpNoOp:             "NOOP",
}

func (o OpCode) String() string {
	return opCodeString[o]
}

type AssemblyEntry struct {
	label         *string
	opCode        OpCode
	argument      *int
	labelArgument *string
	source        lexer.Token
}

func (a *AssemblyEntry) String() string {
	var buf bytes.Buffer
	if a.label != nil {
		buf.WriteString(*a.label)
		buf.WriteString(":\n")
	}
	buf.WriteString(a.opCode.String())
	if a.argument != nil {
		buf.WriteString(" ")
		buf.WriteString(strconv.Itoa(*a.argument))
	}
	if a.labelArgument != nil {
		buf.WriteString(" ")
		buf.WriteString(*a.labelArgument)
	}
	return buf.String()
}

func (a *AssemblyEntry) GetSource() lexer.Token {
	return a.source
}

func (a *AssemblyEntry) GetOpCode() OpCode {
	return a.opCode
}

func (a *AssemblyEntry) GetLabel() *string {
	return a.label
}

func (a *AssemblyEntry) HasArgument() bool {
	return a.argument != nil
}

func (a *AssemblyEntry) GetArgument() int {
	if a.argument == nil {
		return 0
	}
	return *a.argument
}

func (a *AssemblyEntry) GetTargetLabel() *string {
	return a.labelArgument
}

func intPtr(v int) *int { return &v }

func NewReturnEntry(label *string, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpReturn, source: source}
}

var tokenToOpCode = map[string]OpCode{
	"+":  OpAdd,
	"-":  OpSub,
	"*":  OpMul,
	"/":  OpDiv,
	"%":  OpMod,
	"==": OpCmp,
	"!=": OpNeq,
	"<":  OpLt,
	"<=": OpLte,
	">":  OpGt,
	">=": OpGte,
	"|":  OpBitOr,
	"&":  OpBitAnd,
}

func NewOperationEntry(label *string, source lexer.Token) *AssemblyEntry {
	entry, err := NewOperationEntrySafe(label, source)
	if err != nil {
		return &AssemblyEntry{label: label, opCode: OpNoOp, source: source}
	}
	return entry
}

func NewOperationEntrySafe(label *string, source lexer.Token) (*AssemblyEntry, error) {
	operation, ok := tokenToOpCode[source.GetRawValue()]
	if !ok {
		return nil, fmt.Errorf("unknown binary operator %q", source.GetRawValue())
	}
	return &AssemblyEntry{
		label:  label,
		opCode: operation,
		source: source,
	}, nil
}

func NewUnaryEntry(label *string, op OpCode, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: op, source: source}
}

func NewCallEntry(label *string, argCount int, voidCall bool, token lexer.Token) *AssemblyEntry {
	op := OpCall
	if voidCall {
		op = OpCallVoid
	}
	return &AssemblyEntry{label: label, opCode: op, argument: intPtr(argCount), source: token}
}

func NewCallBuiltinEntry(label *string, argCount int, voidCall bool, token lexer.Token) *AssemblyEntry {
	op := OpCallBuiltin
	if voidCall {
		op = OpCallBuiltinVoid
	}
	return &AssemblyEntry{label: label, opCode: op, argument: intPtr(argCount), source: token}
}

func NewPushContextEntry(label *string, nameIdx int, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpPushContext, argument: intPtr(nameIdx), source: source}
}

func NewPopToRegisterEntry(label *string, idx int, token lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpPopToRegister, argument: intPtr(idx), source: token}
}

func NewJumpIfFalseEntry(label *string, target string, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpJumpIfFalse, labelArgument: &target, source: source}
}

func NewJumpIfTrueEntry(label *string, target string, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpJumpIfTrue, labelArgument: &target, source: source}
}

func NewJumpEntry(label *string, target string, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpJump, labelArgument: &target, source: source}
}

func NewPushFromRegisterEntry(label *string, register int, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpPushFromRegister, argument: intPtr(register), source: source}
}

func NewPushStringEntry(label *string, stringIdx int, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpPushString, argument: intPtr(stringIdx), source: source}
}

func NewNoOpEntry(label *string, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpNoOp, source: source}
}

func NewPushNumberEntry(label *string, value int, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpPushNumber, argument: intPtr(value), source: source}
}

func NewPushBoolEntry(label *string, value bool, source lexer.Token) *AssemblyEntry {
	v := 0
	if value {
		v = 1
	}
	return &AssemblyEntry{label: label, opCode: OpPushBool, argument: intPtr(v), source: source}
}

func NewPushNilEntry(label *string, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpPushNil, source: source}
}

func NewPopEntry(label *string, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpPop, source: source}
}

func NewDupEntry(label *string, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpDup, source: source}
}

func NewMakeArrayEntry(label *string, count int, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpMakeArray, argument: intPtr(count), source: source}
}

func NewMakeMapEntry(label *string, count int, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpMakeMap, argument: intPtr(count), source: source}
}

func NewIndexGetEntry(label *string, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpIndexGet, source: source}
}

func NewIndexSetEntry(label *string, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpIndexSet, source: source}
}

func NewLoadFieldEntry(label *string, nameIdx int, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpLoadField, argument: intPtr(nameIdx), source: source}
}

func NewStoreFieldEntry(label *string, nameIdx int, source lexer.Token) *AssemblyEntry {
	return &AssemblyEntry{label: label, opCode: OpStoreField, argument: intPtr(nameIdx), source: source}
}
