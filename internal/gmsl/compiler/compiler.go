package compiler

import (
	"fmt"
	"goMud/internal/gmsl/lexer"
	"goMud/internal/gmsl/parser"

	"github.com/sirupsen/logrus"
)

type loopContext struct {
	continueLabel string
	breakLabel    string
}

// Compiler translates an AST built by the parser into instruction Assembly representation.
type Compiler struct {
	ast       *parser.AstNode
	result    Assembly
	fields    map[string]bool
	methods   map[string]bool
	loopStack []loopContext
	err       error
}

// NewCompiler instantiates a Compiler given the root AST node block.
func NewCompiler(ast parser.AstNode) *Compiler {
	return &Compiler{
		ast:     &ast,
		result:  *newAssembly(),
		fields:  make(map[string]bool),
		methods: make(map[string]bool),
	}
}

// Compile traverses the parsed AST and constructs the relevant machine code Assembly instructions.
func (c *Compiler) Compile() *Assembly {
	asm, err := c.CompileWithError()
	if err != nil {
		logrus.Panic(err.Error())
	}
	return asm
}

// CompileWithError compiles the AST and returns any compilation error instead of panicking.
func (c *Compiler) CompileWithError() (*Assembly, error) {
	c.processNode(c.ast)
	if c.err != nil {
		return nil, c.err
	}
	return &c.result, nil
}

func (c *Compiler) fail(format string, args ...any) {
	if c.err == nil {
		c.err = fmt.Errorf("compile error: "+format, args...)
	}
}

func (c *Compiler) processNode(node *parser.AstNode) {
	if c.err != nil {
		return
	}
	switch n := (*node).(type) {
	case *parser.Class:
		c.processClass(n)
	case *parser.FunctionDeclaration:
		c.result.addFunction(c.processFunctionDeclaration(n))
	default:
		c.fail("unknown node type: %T", n)
	}
}

func (c *Compiler) processClass(n *parser.Class) {
	// Register all field names and method names first so forward references work.
	for _, fl := range n.Fields {
		if c.fields[fl.Name.Value] {
			c.fail("duplicate field declaration: %s", fl.Name.Value)
			return
		}
		c.fields[fl.Name.Value] = true
		c.result.fields = append(c.result.fields, fl.Name.Value)
	}
	for _, fn := range n.Functions {
		if fn.Name.Value == "__init_fields__" {
			c.fail("function name %q is reserved", fn.Name.Value)
			return
		}
		if c.methods[fn.Name.Value] {
			c.fail("duplicate function declaration: %s", fn.Name.Value)
			return
		}
		c.methods[fn.Name.Value] = true
	}

	// Emit synthetic __init_fields__ method when class has fields.
	if len(n.Fields) > 0 {
		initFn := newFunctionInfo("__init_fields__")
		for _, fl := range n.Fields {
			tok := lexer.Token{}
			if fl.GetToken() != nil {
				tok = *fl.GetToken()
			}
			if fl.Value != nil {
				val := fl.Value
				initFn.addEntries(c.processExpression(&val, initFn))
			} else {
				switch fl.Typ.Name {
				case "int":
					initFn.addEntry(*NewPushNumberEntry(nil, 0, tok))
				case "string":
					idx := initFn.addString("")
					initFn.addEntry(*NewPushStringEntry(nil, idx, tok))
				case "bool":
					initFn.addEntry(*NewPushBoolEntry(nil, false, tok))
				case "array":
					initFn.addEntry(*NewMakeArrayEntry(nil, 0, tok))
				case "map":
					initFn.addEntry(*NewMakeMapEntry(nil, 0, tok))
				default:
					initFn.addEntry(*NewPushNilEntry(nil, tok))
				}
			}
			fieldIdx := initFn.addString(fl.Name.Value)
			initFn.addEntry(*NewStoreFieldEntry(nil, fieldIdx, tok))
		}
		initFn.addEntry(*NewReturnEntry(nil, lexer.Token{}))
		c.result.addFunction(initFn)
	}

	for _, f := range n.Functions {
		fn := f
		var a parser.AstNode = &fn
		c.processNode(&a)
	}
}

var typToType = map[string]Type{
	"string": StringType,
	"int":    IntType,
	"bool":   BoolType,
	"any":    AnyType,
	"array":  ArrayType,
	"map":    MapType,
	"object": ObjectType,
}

func (c *Compiler) processFunctionDeclaration(n *parser.FunctionDeclaration) *FunctionInfo {
	result := newFunctionInfo(n.Name.Value)
	for _, a := range n.Arguments {
		arg := a
		c.processArgumentDeclaration(&arg, result)
	}

	for _, r := range n.ReturnTypes {
		if typ, ok := typToType[r.Name]; ok {
			result.addReturnType(typ)
		} else {
			c.fail("unknown return type: %s", r.Name)
			return result
		}
	}

	for _, s := range n.Statements {
		stmt := s
		c.processStatement(&stmt, result)
	}
	tok := lexer.Token{}
	if n.GetToken() != nil {
		tok = *n.GetToken()
	}
	result.addEntry(*NewReturnEntry(nil, tok))
	return result
}

func (c *Compiler) processArgumentDeclaration(argumentDeclaration *parser.ArgumentDeclaration, function *FunctionInfo) {
	typ, ok := typToType[argumentDeclaration.Typ.Name]
	if !ok {
		c.fail("unknown argument type: %s", argumentDeclaration.Typ.Name)
		return
	}
	if function.hasIdentifierInCurrentScope(argumentDeclaration.Name.Value) {
		c.fail("duplicate parameter name: %s", argumentDeclaration.Name.Value)
		return
	}
	function.addArgument(argumentDeclaration.Name.Value, typ)
	function.addEntry(*NewPopToRegisterEntry(nil, function.getRegisterOf(argumentDeclaration.Name.Value), *argumentDeclaration.GetToken()))
}

func (c *Compiler) processStatement(s *parser.Statement, f *FunctionInfo) {
	if c.err != nil {
		return
	}
	switch n := (*s).(type) {
	case *parser.ExpressionStatement:
		c.processExpressionStatement(n, f)
	case *parser.IfStatement:
		c.processIfStatement(n, f)
	case *parser.WhileStatement:
		c.processWhileStatement(n, f)
	case *parser.ForStatement:
		c.processForStatement(n, f)
	case *parser.BreakStatement:
		c.processBreakStatement(n, f)
	case *parser.ContinueStatement:
		c.processContinueStatement(n, f)
	case *parser.VariableDeclarationStatement:
		c.processVariableDeclarationStatement(n, f)
	case *parser.VariableAssignmentStatement:
		c.processVariableAssignmentStatement(n, f)
	case *parser.IndexAssignmentStatement:
		c.processIndexAssignmentStatement(n, f)
	case *parser.VariableCreateAndAssignStatement:
		c.processVariableCreateAndAssignStatement(n, f)
	case *parser.ReturnStatement:
		c.processReturnStatement(n, f)
	default:
		c.fail("unknown statement type: %T", *s)
	}
}

func (c *Compiler) processExpressionStatement(statement *parser.ExpressionStatement, f *FunctionInfo) {
	switch expr := statement.ExpressionValue.(type) {
	case *parser.MethodCallExpression:
		f.addEntries(c.compileMethodCall(expr, f, true))
	case *parser.CallExpression:
		f.addEntries(c.compileCall(expr, f, true))
	default:
		e := statement.ExpressionValue
		f.addEntries(c.processExpression(&e, f))
		f.addEntry(*NewPopEntry(nil, *statement.GetToken()))
	}
}

func (c *Compiler) processExpression(expression *parser.Expression, f *FunctionInfo) []AssemblyEntry {
	if c.err != nil {
		return nil
	}
	switch n := (*expression).(type) {
	case *parser.MethodCallExpression:
		return c.compileMethodCall(n, f, false)
	case *parser.CallExpression:
		return c.compileCall(n, f, false)
	case *parser.BinaryExpression:
		return c.processBinaryExpression(n, f)
	case *parser.UnaryExpression:
		return c.processUnaryExpression(n, f)
	case *parser.StringLiteralExpression:
		return c.processStringLiteralExpression(n, f)
	case *parser.NumericLiteralExpression:
		return c.processNumericLiteralExpression(n, f)
	case *parser.BoolLiteralExpression:
		return []AssemblyEntry{*NewPushBoolEntry(nil, n.Value, *n.GetToken())}
	case *parser.NilLiteralExpression:
		return []AssemblyEntry{*NewPushNilEntry(nil, *n.GetToken())}
	case *parser.ArrayLiteralExpression:
		return c.processArrayLiteralExpression(n, f)
	case *parser.MapLiteralExpression:
		return c.processMapLiteralExpression(n, f)
	case *parser.IndexExpression:
		return c.processIndexExpression(n, f)
	case *parser.IdentifierExpression:
		return []AssemblyEntry{c.processIdentifierExpression(n, f)}
	case *parser.ContextExpression:
		return []AssemblyEntry{c.processContextExpression(n, f)}
	default:
		c.fail("unknown expression type: %T", *expression)
		return nil
	}
}

func (c *Compiler) compileMethodCall(expression *parser.MethodCallExpression, f *FunctionInfo, voidCall bool) []AssemblyEntry {
	var result []AssemblyEntry
	for _, a := range expression.Arguments {
		arg := a
		result = append(result, c.processExpression(&arg, f)...)
	}

	methodName := expression.MethodName
	nameIdx := f.addString(methodName.Value)
	result = append(result, *NewPushStringEntry(nil, nameIdx, *methodName.GetToken()))

	if expression.Receiver != nil {
		recv := expression.Receiver
		result = append(result, c.processExpression(&recv, f)...)
	} else {
		objectName := expression.ObjectName
		objectIdx := f.addString(objectName.Value)
		if objectName.GetToken().Typ == lexer.ContextToken {
			result = append(result, *NewPushContextEntry(nil, objectIdx, *objectName.GetToken()))
		} else if f.hasIdentifier(objectName.Value) {
			result = append(result, *NewPushFromRegisterEntry(nil, f.getRegisterOf(objectName.Value), *objectName.GetToken()))
		} else if c.fields[objectName.Value] {
			result = append(result, *NewLoadFieldEntry(nil, objectIdx, *objectName.GetToken()))
		} else {
			result = append(result, *NewPushStringEntry(nil, objectIdx, *objectName.GetToken()))
		}
	}

	result = append(result, *NewCallEntry(nil, len(expression.Arguments), voidCall, *expression.GetToken()))
	return result
}

func (c *Compiler) compileCall(expression *parser.CallExpression, f *FunctionInfo, voidCall bool) []AssemblyEntry {
	var result []AssemblyEntry
	for _, a := range expression.Arguments {
		arg := a
		result = append(result, c.processExpression(&arg, f)...)
	}

	nameIdx := f.addString(expression.Name.Value)
	if c.methods[expression.Name.Value] {
		// Same-class method call via self
		result = append(result, *NewPushStringEntry(nil, nameIdx, *expression.Name.GetToken()))
		selfIdx := f.addString("self")
		result = append(result, *NewPushContextEntry(nil, selfIdx, *expression.Name.GetToken()))
		result = append(result, *NewCallEntry(nil, len(expression.Arguments), voidCall, *expression.GetToken()))
		return result
	}

	// Builtin call
	result = append(result, *NewPushStringEntry(nil, nameIdx, *expression.Name.GetToken()))
	result = append(result, *NewCallBuiltinEntry(nil, len(expression.Arguments), voidCall, *expression.GetToken()))
	return result
}

func (c *Compiler) processBinaryExpression(expression *parser.BinaryExpression, f *FunctionInfo) []AssemblyEntry {
	tok := *expression.GetToken()

	// Short-circuit && and ||
	if tok.Typ == lexer.AndToken {
		endLabel := f.newLabel("and_end")
		var result []AssemblyEntry
		result = append(result, c.processExpression(&expression.Left, f)...)
		result = append(result, *NewDupEntry(nil, tok))
		result = append(result, *NewJumpIfFalseEntry(nil, endLabel, tok))
		result = append(result, *NewPopEntry(nil, tok))
		result = append(result, c.processExpression(&expression.Right, f)...)
		result = append(result, *NewNoOpEntry(&endLabel, tok))
		return result
	}
	if tok.Typ == lexer.OrToken {
		endLabel := f.newLabel("or_end")
		var result []AssemblyEntry
		result = append(result, c.processExpression(&expression.Left, f)...)
		result = append(result, *NewDupEntry(nil, tok))
		result = append(result, *NewJumpIfTrueEntry(nil, endLabel, tok))
		result = append(result, *NewPopEntry(nil, tok))
		result = append(result, c.processExpression(&expression.Right, f)...)
		result = append(result, *NewNoOpEntry(&endLabel, tok))
		return result
	}

	var result []AssemblyEntry
	result = append(result, c.processExpression(&expression.Left, f)...)
	result = append(result, c.processExpression(&expression.Right, f)...)
	opEntry, err := NewOperationEntrySafe(nil, tok)
	if err != nil {
		c.fail("%v", err)
		return result
	}
	result = append(result, *opEntry)
	return result
}

func (c *Compiler) processUnaryExpression(expression *parser.UnaryExpression, f *FunctionInfo) []AssemblyEntry {
	var result []AssemblyEntry
	result = append(result, c.processExpression(&expression.Operand, f)...)
	tok := *expression.GetToken()
	switch tok.Typ {
	case lexer.NotToken:
		result = append(result, *NewUnaryEntry(nil, OpNot, tok))
	case lexer.SubtractToken:
		result = append(result, *NewUnaryEntry(nil, OpNeg, tok))
	default:
		c.fail("unsupported unary operator: %s", tok.GetRawValue())
	}
	return result
}

func (c *Compiler) processArrayLiteralExpression(expression *parser.ArrayLiteralExpression, f *FunctionInfo) []AssemblyEntry {
	var result []AssemblyEntry
	for _, el := range expression.Elements {
		e := el
		result = append(result, c.processExpression(&e, f)...)
	}
	result = append(result, *NewMakeArrayEntry(nil, len(expression.Elements), *expression.GetToken()))
	return result
}

func (c *Compiler) processMapLiteralExpression(expression *parser.MapLiteralExpression, f *FunctionInfo) []AssemblyEntry {
	var result []AssemblyEntry
	for _, entry := range expression.Entries {
		k := entry.Key
		v := entry.Value
		result = append(result, c.processExpression(&k, f)...)
		result = append(result, c.processExpression(&v, f)...)
	}
	result = append(result, *NewMakeMapEntry(nil, len(expression.Entries), *expression.GetToken()))
	return result
}

func (c *Compiler) processIndexExpression(expression *parser.IndexExpression, f *FunctionInfo) []AssemblyEntry {
	var result []AssemblyEntry
	result = append(result, c.processExpression(&expression.Target, f)...)
	result = append(result, c.processExpression(&expression.Index, f)...)
	result = append(result, *NewIndexGetEntry(nil, *expression.GetToken()))
	return result
}

func (c *Compiler) processStringLiteralExpression(expression *parser.StringLiteralExpression, f *FunctionInfo) []AssemblyEntry {
	stringIdx := f.addString(expression.Value)
	return []AssemblyEntry{*NewPushStringEntry(nil, stringIdx, *expression.GetToken())}
}

func (c *Compiler) processNumericLiteralExpression(expression *parser.NumericLiteralExpression, f *FunctionInfo) []AssemblyEntry {
	return []AssemblyEntry{*NewPushNumberEntry(nil, expression.GetValue(), *expression.GetToken())}
}

func (c *Compiler) processIfStatement(statement *parser.IfStatement, f *FunctionInfo) {
	f.addEntries(c.processExpression(&statement.Condition, f))
	jumpLabelName := f.newLabel("if_jump")
	f.addEntry(*NewJumpIfFalseEntry(nil, jumpLabelName, *statement.GetToken()))

	f.pushScope()
	for _, s := range statement.Statements {
		stmt := s
		c.processStatement(&stmt, f)
	}
	f.popScope()

	jumpToEndLabelName := f.newLabel("if_end")
	f.addEntry(*NewJumpEntry(nil, jumpToEndLabelName, *statement.GetToken()))
	f.setNextLabel(&jumpLabelName)

	if len(statement.ElseStatements) > 0 {
		f.pushScope()
		for _, s := range statement.ElseStatements {
			stmt := s
			c.processStatement(&stmt, f)
		}
		f.popScope()
	}

	f.setNextLabel(&jumpToEndLabelName)
	f.addEntry(*NewNoOpEntry(nil, *statement.GetToken()))
}

func (c *Compiler) processWhileStatement(statement *parser.WhileStatement, f *FunctionInfo) {
	startLabel := f.newLabel("while_start")
	endLabel := f.newLabel("while_end")
	tok := *statement.GetToken()

	f.setNextLabel(&startLabel)
	f.addEntry(*NewNoOpEntry(nil, tok))
	f.addEntries(c.processExpression(&statement.Condition, f))
	f.addEntry(*NewJumpIfFalseEntry(nil, endLabel, tok))

	c.loopStack = append(c.loopStack, loopContext{continueLabel: startLabel, breakLabel: endLabel})
	f.pushScope()
	for _, s := range statement.Statements {
		stmt := s
		c.processStatement(&stmt, f)
	}
	f.popScope()
	c.loopStack = c.loopStack[:len(c.loopStack)-1]

	f.addEntry(*NewJumpEntry(nil, startLabel, tok))
	f.setNextLabel(&endLabel)
	f.addEntry(*NewNoOpEntry(nil, tok))
}

func (c *Compiler) processForStatement(statement *parser.ForStatement, f *FunctionInfo) {
	tok := *statement.GetToken()
	f.pushScope()
	defer f.popScope()
	if statement.Init != nil {
		initStmt := statement.Init
		c.processStatement(&initStmt, f)
	}

	condLabel := f.newLabel("for_cond")
	postLabel := f.newLabel("for_post")
	endLabel := f.newLabel("for_end")

	f.setNextLabel(&condLabel)
	f.addEntry(*NewNoOpEntry(nil, tok))
	if statement.Condition != nil {
		cond := statement.Condition
		f.addEntries(c.processExpression(&cond, f))
		f.addEntry(*NewJumpIfFalseEntry(nil, endLabel, tok))
	}

	c.loopStack = append(c.loopStack, loopContext{continueLabel: postLabel, breakLabel: endLabel})
	f.pushScope()
	for _, s := range statement.Statements {
		stmt := s
		c.processStatement(&stmt, f)
	}
	f.popScope()
	c.loopStack = c.loopStack[:len(c.loopStack)-1]

	f.setNextLabel(&postLabel)
	f.addEntry(*NewNoOpEntry(nil, tok))
	if statement.Post != nil {
		postStmt := statement.Post
		c.processStatement(&postStmt, f)
	}
	f.addEntry(*NewJumpEntry(nil, condLabel, tok))

	f.setNextLabel(&endLabel)
	f.addEntry(*NewNoOpEntry(nil, tok))
}

func (c *Compiler) processBreakStatement(statement *parser.BreakStatement, f *FunctionInfo) {
	if len(c.loopStack) == 0 {
		c.fail("break statement outside of loop")
		return
	}
	target := c.loopStack[len(c.loopStack)-1].breakLabel
	f.addEntry(*NewJumpEntry(nil, target, *statement.GetToken()))
}

func (c *Compiler) processContinueStatement(statement *parser.ContinueStatement, f *FunctionInfo) {
	if len(c.loopStack) == 0 {
		c.fail("continue statement outside of loop")
		return
	}
	target := c.loopStack[len(c.loopStack)-1].continueLabel
	f.addEntry(*NewJumpEntry(nil, target, *statement.GetToken()))
}

func (c *Compiler) processIdentifierExpression(expression *parser.IdentifierExpression, f *FunctionInfo) AssemblyEntry {
	name := expression.Identifier.Value
	if ref, ok := f.lookupIdentifier(name); ok {
		return *NewPushFromRegisterEntry(nil, ref.register, *expression.GetToken())
	}
	if c.fields[name] {
		idx := f.addString(name)
		return *NewLoadFieldEntry(nil, idx, *expression.GetToken())
	}
	c.fail("undeclared identifier: %s", name)
	return *NewPushNilEntry(nil, *expression.GetToken())
}

func (c *Compiler) processContextExpression(expression *parser.ContextExpression, f *FunctionInfo) AssemblyEntry {
	objectIdx := f.addString(expression.Context.Value)
	return *NewPushContextEntry(nil, objectIdx, *expression.GetToken())
}

func (c *Compiler) processVariableDeclarationStatement(statement *parser.VariableDeclarationStatement, f *FunctionInfo) {
	typ := AnyType
	if statement.GetType().Name != "" {
		var ok bool
		typ, ok = typToType[statement.GetType().Name]
		if !ok {
			c.fail("unknown variable type: %s", statement.GetType().Name)
			return
		}
	}
	tok := *statement.GetToken()
	var rhs []AssemblyEntry
	if val := statement.GetValue(); val != nil {
		// Compile RHS before binding the new local variable so shadowing (var x = x + 1) reads outer/field x.
		rhs = c.processExpression(val, f)
	} else {
		// Initialize register to zero value so reading it never crashes on nil interface
		switch typ {
		case IntType:
			rhs = []AssemblyEntry{*NewPushNumberEntry(nil, 0, tok)}
		case StringType:
			idx := f.addString("")
			rhs = []AssemblyEntry{*NewPushStringEntry(nil, idx, tok)}
		case BoolType:
			rhs = []AssemblyEntry{*NewPushBoolEntry(nil, false, tok)}
		case ArrayType:
			rhs = []AssemblyEntry{*NewMakeArrayEntry(nil, 0, tok)}
		case MapType:
			rhs = []AssemblyEntry{*NewMakeMapEntry(nil, 0, tok)}
		default:
			rhs = []AssemblyEntry{*NewPushNilEntry(nil, tok)}
		}
	}
	f.addIdentifier(statement.GetVariableName(), typ)
	f.addEntries(rhs)
	f.addEntry(*NewPopToRegisterEntry(nil, f.getRegisterOf(statement.GetVariableName()), tok))
}

func (c *Compiler) processVariableAssignmentStatement(statement *parser.VariableAssignmentStatement, f *FunctionInfo) {
	name := statement.GetVariableName()
	f.addEntries(c.processExpression(statement.GetExpression(), f))
	if ref, ok := f.lookupIdentifier(name); ok {
		f.addEntry(*NewPopToRegisterEntry(nil, ref.register, *statement.GetToken()))
		return
	}
	if c.fields[name] {
		idx := f.addString(name)
		f.addEntry(*NewStoreFieldEntry(nil, idx, *statement.GetToken()))
		return
	}
	c.fail("assignment to undeclared identifier: %s", name)
}

func (c *Compiler) processIndexAssignmentStatement(statement *parser.IndexAssignmentStatement, f *FunctionInfo) {
	f.addEntries(c.processExpression(&statement.Target, f))
	f.addEntries(c.processExpression(&statement.Index, f))
	f.addEntries(c.processExpression(&statement.Value, f))
	f.addEntry(*NewIndexSetEntry(nil, *statement.GetToken()))
}

func (c *Compiler) processVariableCreateAndAssignStatement(statement *parser.VariableCreateAndAssignStatement, f *FunctionInfo) {
	// Compile RHS before binding the new local variable so shadowing (x := x + 1) reads outer/field x.
	rhs := c.processExpression(statement.GetExpression(), f)
	f.addIdentifier(statement.GetVariableName(), AnyType)
	f.addEntries(rhs)
	f.addEntry(*NewPopToRegisterEntry(nil, f.getRegisterOf(statement.GetVariableName()), *statement.GetToken()))
}

func (c *Compiler) processReturnStatement(statement *parser.ReturnStatement, functionInfo *FunctionInfo) {
	val := statement.GetValue()
	if val != nil && len(functionInfo.returns) == 0 {
		c.fail("unexpected return value in void function %q", functionInfo.name)
		return
	}
	if val == nil && len(functionInfo.returns) > 0 {
		c.fail("missing return value in function %q", functionInfo.name)
		return
	}
	if val != nil {
		functionInfo.addEntries(c.processExpression(val, functionInfo))
	}
	functionInfo.addEntry(*NewReturnEntry(nil, *statement.GetToken()))
}
