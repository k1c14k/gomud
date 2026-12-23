package parser

import "bytes"

func writeTabs(buf *bytes.Buffer, tabs int) {
	for i := 0; i < tabs; i++ {
		buf.WriteString("\t")
	}
}

func (c *Class) PrettyPrint(tabs int) string {
	var buffer bytes.Buffer
	buffer.WriteString("class")
	buffer.WriteString("\n\n")
	for _, i := range c.Imports {
		buffer.WriteString(i.PrettyPrint(tabs))
		buffer.WriteString("\n")
	}
	for _, fl := range c.Fields {
		buffer.WriteString(fl.PrettyPrint(tabs))
	}
	if len(c.Fields) > 0 {
		buffer.WriteString("\n")
	}
	for _, f := range c.Functions {
		buffer.WriteString(f.PrettyPrint(tabs))
		buffer.WriteString("\n")
	}
	return buffer.String()
}

func (f *FieldDeclaration) PrettyPrint(tabs int) string {
	var buffer bytes.Buffer
	writeTabs(&buffer, tabs)
	buffer.WriteString("var ")
	buffer.WriteString(f.Name.String())
	if f.Typ.Name != "" {
		buffer.WriteString(" ")
		buffer.WriteString(f.Typ.String())
	}
	if f.Value != nil {
		buffer.WriteString(" = ")
		buffer.WriteString(f.Value.PrettyPrint(0))
	}
	buffer.WriteString("\n")
	return buffer.String()
}

func (s *SingleImportDeclaration) PrettyPrint(_ int) string {
	var buffer bytes.Buffer
	buffer.WriteString("import \"")
	buffer.WriteString(s.Name.String())
	buffer.WriteString("\"\n")
	return buffer.String()
}

func (i *ImportDeclarationList) PrettyPrint(_ int) string {
	var buffer bytes.Buffer
	buffer.WriteString("import (\n")
	for _, imp := range i.Imports {
		buffer.WriteString("\"")
		buffer.WriteString(imp.String())
		buffer.WriteString("\"\n")
	}
	buffer.WriteString(")\n")
	return buffer.String()
}

func (f *FunctionDeclaration) PrettyPrint(tabs int) string {
	var buffer bytes.Buffer
	buffer.WriteString("func ")
	buffer.WriteString(f.Name.String())
	buffer.WriteString(" (")
	for idx, a := range f.Arguments {
		if idx > 0 {
			buffer.WriteString(", ")
		}
		buffer.WriteString(a.PrettyPrint(tabs))
	}
	buffer.WriteString(") {\n")
	for _, s := range f.Statements {
		buffer.WriteString(s.PrettyPrint(tabs + 1))
	}
	buffer.WriteString("}\n")
	return buffer.String()
}

func (a *ArgumentDeclaration) PrettyPrint(_ int) string {
	var buffer bytes.Buffer
	buffer.WriteString(a.Name.String())
	buffer.WriteString(" ")
	buffer.WriteString(a.Typ.String())
	return buffer.String()
}

func (e *ExpressionStatement) PrettyPrint(tabs int) string {
	var buffer bytes.Buffer
	writeTabs(&buffer, tabs)
	buffer.WriteString(e.ExpressionValue.PrettyPrint(0))
	buffer.WriteString("\n")
	return buffer.String()
}

func (b *BinaryExpression) PrettyPrint(_ int) string {
	return b.Left.PrettyPrint(0) + " " + b.token.GetRawValue() + " " + b.Right.PrettyPrint(0)
}

func (u *UnaryExpression) PrettyPrint(_ int) string {
	return u.token.GetRawValue() + u.Operand.PrettyPrint(0)
}

func (m *MethodCallExpression) PrettyPrint(_ int) string {
	var buffer bytes.Buffer
	if m.ObjectName.Value != "" {
		buffer.WriteString(m.ObjectName.String())
	} else if m.Receiver != nil {
		buffer.WriteString(m.Receiver.PrettyPrint(0))
	}
	buffer.WriteString(".")
	buffer.WriteString(m.MethodName.String())
	buffer.WriteString("(")
	for i, a := range m.Arguments {
		buffer.WriteString(a.PrettyPrint(0))
		if i < len(m.Arguments)-1 {
			buffer.WriteString(", ")
		}
	}
	buffer.WriteString(")")
	return buffer.String()
}

func (c *CallExpression) PrettyPrint(_ int) string {
	var buffer bytes.Buffer
	buffer.WriteString(c.Name.String())
	buffer.WriteString("(")
	for i, a := range c.Arguments {
		buffer.WriteString(a.PrettyPrint(0))
		if i < len(c.Arguments)-1 {
			buffer.WriteString(", ")
		}
	}
	buffer.WriteString(")")
	return buffer.String()
}

func (s *StringLiteralExpression) PrettyPrint(_ int) string {
	return "\"" + s.Value + "\""
}

func (b *BoolLiteralExpression) PrettyPrint(_ int) string {
	return b.String()
}

func (n *NilLiteralExpression) PrettyPrint(_ int) string {
	return "nil"
}

func (a *ArrayLiteralExpression) PrettyPrint(_ int) string {
	var buffer bytes.Buffer
	buffer.WriteString("[")
	for i, el := range a.Elements {
		if i > 0 {
			buffer.WriteString(", ")
		}
		buffer.WriteString(el.PrettyPrint(0))
	}
	buffer.WriteString("]")
	return buffer.String()
}

func (m *MapLiteralExpression) PrettyPrint(_ int) string {
	var buffer bytes.Buffer
	buffer.WriteString("{")
	for i, e := range m.Entries {
		if i > 0 {
			buffer.WriteString(", ")
		}
		buffer.WriteString(e.Key.PrettyPrint(0))
		buffer.WriteString(": ")
		buffer.WriteString(e.Value.PrettyPrint(0))
	}
	buffer.WriteString("}")
	return buffer.String()
}

func (idx *IndexExpression) PrettyPrint(_ int) string {
	return idx.Target.PrettyPrint(0) + "[" + idx.Index.PrettyPrint(0) + "]"
}

func (s *IndexAssignmentStatement) PrettyPrint(tabs int) string {
	var buffer bytes.Buffer
	writeTabs(&buffer, tabs)
	buffer.WriteString(s.Target.PrettyPrint(0))
	buffer.WriteString("[")
	buffer.WriteString(s.Index.PrettyPrint(0))
	buffer.WriteString("] = ")
	buffer.WriteString(s.Value.PrettyPrint(0))
	buffer.WriteString("\n")
	return buffer.String()
}

func (i *IfStatement) PrettyPrint(tabs int) string {
	var buffer bytes.Buffer
	writeTabs(&buffer, tabs)
	buffer.WriteString("if ")
	buffer.WriteString(i.Condition.PrettyPrint(0))
	buffer.WriteString(" {\n")
	for _, s := range i.Statements {
		buffer.WriteString(s.PrettyPrint(tabs + 1))
	}
	writeTabs(&buffer, tabs)
	buffer.WriteString("} else {\n")
	for _, s := range i.ElseStatements {
		buffer.WriteString(s.PrettyPrint(tabs + 1))
	}
	writeTabs(&buffer, tabs)
	buffer.WriteString("}\n")
	return buffer.String()
}

func (w *WhileStatement) PrettyPrint(tabs int) string {
	var buffer bytes.Buffer
	writeTabs(&buffer, tabs)
	buffer.WriteString("while ")
	buffer.WriteString(w.Condition.PrettyPrint(0))
	buffer.WriteString(" {\n")
	for _, s := range w.Statements {
		buffer.WriteString(s.PrettyPrint(tabs + 1))
	}
	writeTabs(&buffer, tabs)
	buffer.WriteString("}\n")
	return buffer.String()
}

func (f *ForStatement) PrettyPrint(tabs int) string {
	var buffer bytes.Buffer
	writeTabs(&buffer, tabs)
	buffer.WriteString("for {\n")
	for _, s := range f.Statements {
		buffer.WriteString(s.PrettyPrint(tabs + 1))
	}
	writeTabs(&buffer, tabs)
	buffer.WriteString("}\n")
	return buffer.String()
}

func (b *BreakStatement) PrettyPrint(tabs int) string {
	var buffer bytes.Buffer
	writeTabs(&buffer, tabs)
	buffer.WriteString("break\n")
	return buffer.String()
}

func (c *ContinueStatement) PrettyPrint(tabs int) string {
	var buffer bytes.Buffer
	writeTabs(&buffer, tabs)
	buffer.WriteString("continue\n")
	return buffer.String()
}

func (i *IdentifierExpression) PrettyPrint(_ int) string {
	return i.Identifier.String()
}

func (c *ContextExpression) PrettyPrint(_ int) string {
	return c.Context.String()
}

func (n *NumericLiteralExpression) PrettyPrint(_ int) string {
	return n.token.GetRawValue()
}
