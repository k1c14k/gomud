package compiler

import (
	"bytes"
	"strconv"
)

type Type int

const (
	StringType Type = iota
	IntType
	BoolType
	AnyType
	ArrayType
	MapType
	ObjectType
)

type IdentifierReference struct {
	register int
	typ      Type
}

type FunctionInfo struct {
	name              string
	arguments         []Type
	returns           []Type
	strings           []string
	entries           []AssemblyEntry
	identifierNameMap map[string]IdentifierReference
	scopes            []map[string]IdentifierReference
	nextReg           int
	nextLabel         *string
	labelCounter      int
}

type Assembly struct {
	functions []FunctionInfo
	fields    []string
}

func newAssembly() *Assembly {
	return &Assembly{
		functions: make([]FunctionInfo, 0),
		fields:    make([]string, 0),
	}
}

func (a *Assembly) String() string {
	var b bytes.Buffer
	for _, f := range a.functions {
		b.WriteString("Function ")
		b.WriteString(f.name)
		b.WriteString(":\n")
		b.WriteString(f.String())
	}
	return b.String()
}

func (a *Assembly) addFunction(info *FunctionInfo) {
	a.functions = append(a.functions, *info)
}

func (a *Assembly) GetFunctions() []FunctionInfo {
	return a.functions
}

func (a *Assembly) GetFields() []string {
	return a.fields
}

func (t Type) String() string {
	switch t {
	case StringType:
		return "string"
	case IntType:
		return "int"
	case BoolType:
		return "bool"
	case AnyType:
		return "any"
	case ArrayType:
		return "array"
	case MapType:
		return "map"
	case ObjectType:
		return "object"
	default:
		return "unknown"
	}
}

func newFunctionInfo(name string) *FunctionInfo {
	return &FunctionInfo{
		name:              name,
		arguments:         make([]Type, 0),
		returns:           make([]Type, 0),
		strings:           make([]string, 0),
		entries:           make([]AssemblyEntry, 0),
		identifierNameMap: make(map[string]IdentifierReference),
		scopes:            []map[string]IdentifierReference{make(map[string]IdentifierReference)},
		nextReg:           0,
		nextLabel:         nil,
	}
}

func (f *FunctionInfo) pushScope() {
	f.scopes = append(f.scopes, make(map[string]IdentifierReference))
}

func (f *FunctionInfo) popScope() {
	if len(f.scopes) > 1 {
		f.scopes = f.scopes[:len(f.scopes)-1]
	}
}

func (f *FunctionInfo) currentScope() map[string]IdentifierReference {
	if len(f.scopes) == 0 {
		s := make(map[string]IdentifierReference)
		f.scopes = []map[string]IdentifierReference{s}
	}
	return f.scopes[len(f.scopes)-1]
}

func (f *FunctionInfo) hasIdentifierInCurrentScope(value string) bool {
	_, ok := f.currentScope()[value]
	return ok
}

func (f *FunctionInfo) newLabel(prefix string) string {
	f.labelCounter++
	return "." + prefix + "_" + strconv.Itoa(f.labelCounter)
}

func (f *FunctionInfo) String() string {
	var b bytes.Buffer
	b.WriteString("Arguments: ")
	for n, a := range f.arguments {
		b.WriteString(a.String())
		if n != len(f.arguments)-1 {
			b.WriteString(", ")
		}
	}
	b.WriteString("\n")
	b.WriteString("Returns: ")
	for n, r := range f.returns {
		b.WriteString(r.String())
		if n != len(f.returns)-1 {
			b.WriteString(", ")
		}
	}
	b.WriteString("Strings:\n")
	for _, s := range f.strings {
		b.WriteString("string[")
		b.WriteString(strconv.Itoa(len(s)))
		b.WriteString("]: \"")
		b.WriteString(s)
		b.WriteString("\"\n")
	}
	b.WriteString("Entries:\n")
	for _, e := range f.entries {
		b.WriteString(e.String())
		b.WriteString("\n")
	}
	return b.String()
}

func (f *FunctionInfo) addEntry(entry AssemblyEntry) {
	f.entries = append(f.entries, entry)
	if f.nextLabel != nil {
		f.entries[len(f.entries)-1].label = f.nextLabel
		f.nextLabel = nil
	}
}

func (f *FunctionInfo) addEntries(entries []AssemblyEntry) {
	if len(entries) == 0 {
		return
	}
	nextIdx := len(f.entries)
	f.entries = append(f.entries, entries...)
	if f.nextLabel != nil {
		f.entries[nextIdx].label = f.nextLabel
		f.nextLabel = nil
	}
}

func (f *FunctionInfo) addString(value string) int {
	for n, v := range f.strings {
		if v == value {
			return n
		}
	}
	f.strings = append(f.strings, value)
	return len(f.strings) - 1
}

func (f *FunctionInfo) nextEntryPost() int {
	return len(f.entries)
}

func (f *FunctionInfo) addIdentifier(value string, t Type) {
	scope := f.currentScope()
	if _, exists := scope[value]; !exists {
		ref := IdentifierReference{f.nextReg, t}
		f.nextReg++
		scope[value] = ref
		f.identifierNameMap[value] = ref
	}
}

func (f *FunctionInfo) lookupIdentifier(value string) (IdentifierReference, bool) {
	for i := len(f.scopes) - 1; i >= 0; i-- {
		if ref, ok := f.scopes[i][value]; ok {
			return ref, true
		}
	}
	return IdentifierReference{}, false
}

func (f *FunctionInfo) hasIdentifier(value string) bool {
	_, ok := f.lookupIdentifier(value)
	return ok
}

func (f *FunctionInfo) getRegisterOf(value string) int {
	if ref, ok := f.lookupIdentifier(value); ok {
		return ref.register
	}
	return -1
}

func (f *FunctionInfo) GetRegisterCount() int {
	return f.nextReg
}

func (f *FunctionInfo) GetName() string {
	return f.name
}

func (f *FunctionInfo) GetEntries() []AssemblyEntry {
	return f.entries
}

func (f *FunctionInfo) GetStrings() []string {
	return f.strings
}

func (f *FunctionInfo) GetReturnValueCount() int {
	return len(f.returns)
}

func (f *FunctionInfo) GetArgumentCount() int {
	return len(f.arguments)
}

func (f *FunctionInfo) addArgument(value string, t Type) {
	f.arguments = append(f.arguments, t)
	f.addIdentifier(value, t)
}

func (f *FunctionInfo) setNextLabel(name *string) {
	if f.nextLabel != nil {
		// Emit a NOOP to anchor the pending label so two consecutive labels don't overwrite each other.
		f.addEntry(AssemblyEntry{opCode: OpNoOp})
	}
	f.nextLabel = name
}

func (f *FunctionInfo) addReturnType(typ Type) {
	f.returns = append(f.returns, typ)
}
