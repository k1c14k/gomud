package parser

type ExpressionTree struct {
	root    Expression
	current *Expression
}

func NewExpressionTree() *ExpressionTree {
	return &ExpressionTree{}
}

func (et *ExpressionTree) GetExpression() Expression {
	return et.root
}

func (et *ExpressionTree) AddExpression(expression Expression) error {
	if et.root == nil {
		et.root = expression
		return nil
	}
	switch e := expression.(type) {
	case *BinaryExpression:
		e.Left, et.root = et.root, e
		return nil
	default:
		bin, ok := et.root.(*BinaryExpression)
		if !ok {
			return &ParseError{
				Message: "cannot add operand without binary operator",
				Token:   expression.GetToken(),
			}
		}
		bin.Right = expression
		return nil
	}
}

func (et *ExpressionTree) CanAddLeaf() bool {
	if et.root == nil {
		return true
	}

	elem := et.root
	if _, ok := elem.(*BinaryExpression); ok {
		return elem.(*BinaryExpression).Right == nil
	}

	return false
}

func (et *ExpressionTree) CanAddBranch() bool {
	return !et.CanAddLeaf()
}
