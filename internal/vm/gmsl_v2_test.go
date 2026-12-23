package vm

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGMSLv2Features(t *testing.T) {
	dir := t.TempDir()
	src := `
// Class-level fields with initializers
var counter = 0
var searched = false
var items = ["a", "b"]
var meta = {"name": "test"}

func Helper(x int) int {
	return x * 2
}

func TestPrecedenceAndOps() int {
	// 2 + 3 * 4 = 14, (2 + 3) * 4 = 20, -(-6) = 6, (1 | 4) = 5, (7 & 3) = 3
	a := 2 + 3 * 4
	b := (2 + 3) * 4
	c := -(-6)
	d := 1 | 4
	e := 7 & 3
	return a + b + c + d + e // 14 + 20 + 6 + 5 + 3 = 48
}

func TestStringsAndBuiltins() string {
	s := "Hello" + " " + "World" + " #" + 42
	arr := split(lower(trim("  Foo,Bar,Baz  ")), ",")
	arr = append(arr, "qux")
	return s + "|" + join(arr, "-") + "|" + str(len(arr)) + "|" + str(contains(arr, "bar"))
}

func TestShortCircuit() bool {
	var obj = nil
	// Must NOT call obj.Missing() due to short-circuit!
	a := obj == nil || obj.Missing()
	b := obj != nil && obj.Missing()
	return a && !b
}

func TestLoopsAndControl() int {
	sum := 0
	for i := 0; i < 10; i += 1 {
		if i == 2 {
			continue
		}
		if i == 7 {
			break
		}
		sum += i
	}
	// 0+1+3+4+5+6 = 19
	n := 3
	while n > 0 {
		sum += 10
		n -= 1
	}
	// 19 + 30 = 49
	return sum
}

func TestElseIfAndBareReturn(v int) string {
	if v < 0 {
		return "neg"
	} else if v == 0 {
		return "zero"
	} else {
		return "pos"
	}
}

func TestBareReturnVoid() {
	if true {
		return
	}
	counter = 999
}

func Increment(by int) int {
	counter += by
	return Helper(counter)
}

func TestContainers() string {
	arr := [10, 20, 30]
	arr[1] = 25
	m := {"x": 1, "y": 2}
	m["z"] = arr[1] + m["x"]
	return str(arr[0]) + ":" + str(arr[1]) + ":" + str(m["z"]) + ":" + str(has(m, "z")) + ":" + join(keys(m), ",")
}

func DivideByZero() int {
	return 10 / 0
}
`
	if err := os.WriteFile(filepath.Join(dir, "v2.gms"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	machine := NewVirtualMachine()
	obj1, err := machine.NewObjectFromPath(dir, "v2")
	if err != nil {
		t.Fatalf("failed loading v2.gms: %v", err)
	}
	obj2, err := machine.NewObjectFromPath(dir, "v2")
	if err != nil {
		t.Fatalf("failed loading second instance: %v", err)
	}

	// 1. Precedence & ops
	res, err := machine.Call(obj1, "TestPrecedenceAndOps", nil, nil)
	if err != nil || len(res) != 1 || res[0].String() != "48" {
		t.Fatalf("TestPrecedenceAndOps: got res=%v err=%v, want 48", res, err)
	}

	// 2. Strings & builtins
	res, err = machine.Call(obj1, "TestStringsAndBuiltins", nil, nil)
	wantStr := "Hello World #42|foo-bar-baz-qux|4|true"
	if err != nil || len(res) != 1 || res[0].String() != wantStr {
		t.Fatalf("TestStringsAndBuiltins: got res=%v err=%v, want %q", res, err, wantStr)
	}

	// 3. Short-circuit
	res, err = machine.Call(obj1, "TestShortCircuit", nil, nil)
	if err != nil || len(res) != 1 || res[0].String() != "true" {
		t.Fatalf("TestShortCircuit: got res=%v err=%v, want true", res, err)
	}

	// 4. Loops & break/continue
	res, err = machine.Call(obj1, "TestLoopsAndControl", nil, nil)
	if err != nil || len(res) != 1 || res[0].String() != "49" {
		t.Fatalf("TestLoopsAndControl: got res=%v err=%v, want 49", res, err)
	}

	// 5. Else-if
	for _, tc := range []struct {
		in   int
		want string
	}{{-5, "neg"}, {0, "zero"}, {7, "pos"}} {
		res, err = machine.Call(obj1, "TestElseIfAndBareReturn", []Value{NewNumberValue(tc.in)}, nil)
		if err != nil || len(res) != 1 || res[0].String() != tc.want {
			t.Fatalf("TestElseIfAndBareReturn(%d): got res=%v err=%v, want %q", tc.in, res, err, tc.want)
		}
	}

	// 6. Bare return void
	if _, err := machine.Call(obj1, "TestBareReturnVoid", nil, nil); err != nil {
		t.Fatalf("TestBareReturnVoid err=%v", err)
	}
	if obj1.GetField("counter").String() != "0" {
		t.Fatalf("expected counter=0 after bare return, got %v", obj1.GetField("counter"))
	}

	// 7. Instance field isolation + self Helper call
	res1, err := machine.Call(obj1, "Increment", []Value{NewNumberValue(5)}, nil)
	if err != nil || len(res1) != 1 || res1[0].String() != "10" {
		t.Fatalf("obj1.Increment(5): got res=%v err=%v, want 10", res1, err)
	}
	res2, err := machine.Call(obj2, "Increment", []Value{NewNumberValue(2)}, nil)
	if err != nil || len(res2) != 1 || res2[0].String() != "4" {
		t.Fatalf("obj2.Increment(2): got res=%v err=%v, want 4", res2, err)
	}

	// 8. Arrays & maps
	res, err = machine.Call(obj1, "TestContainers", nil, nil)
	wantCont := "10:25:26:true:x,y,z"
	if err != nil || len(res) != 1 || res[0].String() != wantCont {
		t.Fatalf("TestContainers: got res=%v err=%v, want %q", res, err, wantCont)
	}

	// 9. Division by zero returns error safely
	if _, err := machine.Call(obj1, "DivideByZero", nil, nil); err == nil {
		t.Fatal("expected error on division by zero, got nil")
	}
}
