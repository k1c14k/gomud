package vm

import (
	"goMud/internal/gmsl/compiler"
	"goMud/internal/gmsl/lexer"
	"goMud/internal/gmsl/parser"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func compileTestSource(src string) (*compiler.Assembly, error) {
	l := lexer.NewLexer(src)
	p := parser.NewParser(l)
	ast, err := p.Parse()
	if err != nil {
		return nil, err
	}
	c := compiler.NewCompiler(ast)
	return c.CompileWithError()
}

func loadTestObject(t *testing.T, name, src string) (*VirtualMachine, *Object) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name+".gms"), []byte(src), 0o600); err != nil {
		t.Fatalf("write fixture failed: %v", err)
	}
	m := NewVirtualMachine()
	obj, err := m.NewObjectFromPath(dir, name)
	if err != nil {
		t.Fatalf("NewObjectFromPath(%q) failed: %v", name, err)
	}
	return m, obj
}

func TestGMSLParserAndCompilerHardening(t *testing.T) {
	// 1. Type conversion syntax int("42")
	t.Run("IntConversion", func(t *testing.T) {
		m, obj := loadTestObject(t, "conv", `
func Run() int {
	return int("42")
}
`)
		res, err := m.Call(obj, "Run", nil, nil)
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if len(res) != 1 {
			t.Fatalf("expected 1 return value, got %d", len(res))
		}
		if n, ok := UnwrapNumber(res[0]); !ok || n != 42 {
			t.Fatalf("expected 42, got %v", res[0])
		}
	})

	// 2. Bitwise & and | precedence higher than ==
	t.Run("BitwisePrecedence", func(t *testing.T) {
		m, obj := loadTestObject(t, "prec", `
func Check() bool {
	return (6 & 2 == 2) && (4 | 1 == 5)
}
`)
		res, err := m.Call(obj, "Check", nil, nil)
		if err != nil {
			t.Fatalf("Check failed: %v", err)
		}
		if !IsTruthy(res[0]) {
			t.Fatalf("expected bitwise & / | to bind tighter than ==")
		}
	})

	// 3. Field shadowing: var x = x + 1 reads field x before binding local x
	t.Run("FieldShadowingRHS", func(t *testing.T) {
		m, obj := loadTestObject(t, "shadow", `
var x int = 10
func Inc() int {
	var x = x + 5
	return x
}
`)
		res, err := m.Call(obj, "Inc", nil, nil)
		if err != nil {
			t.Fatalf("Inc failed: %v", err)
		}
		if n, ok := UnwrapNumber(res[0]); !ok || n != 15 {
			t.Fatalf("expected 15, got %v", res[0])
		}
	})

	// 4. Undeclared identifier is a compile error
	t.Run("UndeclaredIdentifier", func(t *testing.T) {
		_, err := compileTestSource(`
func Bad() int {
	return nope + 1
}
`)
		if err == nil || !strings.Contains(err.Error(), "undeclared") {
			t.Fatalf("expected undeclared identifier error, got: %v", err)
		}
	})

	// 5. Block-scoped local is not visible after block closes
	t.Run("BlockScopeIsolation", func(t *testing.T) {
		_, err := compileTestSource(`
func Bad() int {
	if true {
		var tmp = 1
	}
	return tmp
}
`)
		if err == nil || !strings.Contains(err.Error(), "undeclared") {
			t.Fatalf("expected undeclared error for out-of-scope tmp, got: %v", err)
		}
	})

	// 6. Deeply nested parens rejected by parser depth limit
	t.Run("ParserDepthLimit", func(t *testing.T) {
		src := "func Deep() int { return " + strings.Repeat("(", 300) + "1" + strings.Repeat(")", 300) + " }"
		_, err := compileTestSource(src)
		if err == nil || !strings.Contains(err.Error(), "nesting depth") {
			t.Fatalf("expected nesting depth error, got: %v", err)
		}
	})

	// 7. Return arity mismatch rejected at compile time
	t.Run("ReturnArityCheck", func(t *testing.T) {
		_, err := compileTestSource(`
func Bad() int {
	return
}
`)
		if err == nil || !strings.Contains(err.Error(), "return") {
			t.Fatalf("expected return arity error, got: %v", err)
		}
	})
}

func TestVMStepLimitVoidCallStringCapAndCyclicValues(t *testing.T) {
	// 1. Infinite loop aborts via step budget
	t.Run("InfiniteLoopBudget", func(t *testing.T) {
		m, obj := loadTestObject(t, "spin", `
func Spin() int {
	var i = 0
	while true {
		i = i + 1
	}
	return i
}
`)
		_, err := m.Call(obj, "Spin", nil, nil)
		if err == nil || !strings.Contains(err.Error(), "maximum execution steps") {
			t.Fatalf("expected step limit error, got: %v", err)
		}
	})

	// 2. Calling void method inside expression returns error
	t.Run("VoidInExpression", func(t *testing.T) {
		m, obj := loadTestObject(t, "voidexpr", `
func DoNothing() {
}
func Bad() int {
	var x = DoNothing()
	return x
}
`)
		_, err := m.Call(obj, "Bad", nil, nil)
		if err == nil || !strings.Contains(err.Error(), "void") {
			t.Fatalf("expected void return error, got: %v", err)
		}
	})

	// 3. String repeat cap returns error instead of panicking/OOM
	t.Run("StringRepeatCap", func(t *testing.T) {
		m, obj := loadTestObject(t, "huge", `
func Huge() string {
	return "a" * 2000000
}
`)
		_, err := m.Call(obj, "Huge", nil, nil)
		if err == nil || !strings.Contains(err.Error(), "maximum length") {
			t.Fatalf("expected string size cap error, got: %v", err)
		}
	})

	// 4. Cyclic ArrayValue and MapValue equality & String() do not stack-overflow
	t.Run("CyclicArrayAndMap", func(t *testing.T) {
		a1 := NewArrayValue([]Value{NewNumberValue(1)})
		a1.Elements = append(a1.Elements, a1)
		a2 := NewArrayValue([]Value{NewNumberValue(1)})
		a2.Elements = append(a2.Elements, a2)

		if !ValueEqual(a1, a2) {
			t.Errorf("expected structurally identical cyclic arrays to be equal")
		}
		if !strings.Contains(a1.String(), "[...]") {
			t.Errorf("expected cycle marker in array String(), got %q", a1.String())
		}

		m1 := NewMapValue(map[string]Value{"k": NewNumberValue(7)})
		m1.Entries["self"] = m1
		m2 := NewMapValue(map[string]Value{"k": NewNumberValue(7)})
		m2.Entries["self"] = m2
		if !ValueEqual(m1, m2) {
			t.Errorf("expected structurally identical cyclic maps to be equal")
		}
		if !strings.Contains(m1.String(), "{...}") {
			t.Errorf("expected cycle marker in map String(), got %q", m1.String())
		}
	})

	// 5. Stop() on never-started VM does not hang
	t.Run("StopUnstartedVM", func(t *testing.T) {
		m := NewVirtualMachine()
		m.Stop()
		if ok := m.Submit(func(_ *VirtualMachine) {}); ok {
			t.Errorf("expected Submit on stopped VM to return false")
		}
	})
}
