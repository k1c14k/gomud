package vm

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestVirtualMachineAbortsCommandOnMissingMethodWithoutConsumingStaleArgs(t *testing.T) {
	dir := t.TempDir()
	runnerSrc := "func Run() {\n\tplayer.Send(room.Missing(\"stale-argument\"))\n\tplayer.Send(\"should-not-execute\")\n}\n"
	roomSrc := "func GetDescription() string {\n\treturn \"ok\"\n}\n"

	if err := os.WriteFile(filepath.Join(dir, "runner.gms"), []byte(runnerSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "room.gms"), []byte(roomSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	setTestMudlib(t, dir)
	machine := NewVirtualMachine()
	go machine.Run()
	defer machine.Stop()

	runner, err := machine.NewObject("runner")
	if err != nil {
		t.Fatalf("failed to load runner: %v", err)
	}
	roomObj, err := machine.NewObject("room")
	if err != nil {
		t.Fatalf("failed to load room: %v", err)
	}

	var mu sync.Mutex
	var sent []string
	playerClass := NewEmptyClass("<player>")
	playerClass.RegisterInternalMethod("Send", 1, 0, func(args []Value) []Value {
		mu.Lock()
		sent = append(sent, args[0].String())
		mu.Unlock()
		return nil
	})
	playerObj := NewObjectFromClass(*playerClass)

	ctx := &stubContextProvider{
		objects: map[string]*ObjectValue{
			"player": NewObjectValue(playerObj),
			"room":   NewObjectValue(roomObj),
		},
	}

	machine.commandChannel <- NewMethodCallCommand(*runner, "Run", nil, ctx)

	// Flush VM command queue and verify VM is still healthy.
	done := make(chan struct{})
	probeClass := NewEmptyClass("<probe>")
	probeClass.RegisterInternalMethod("Ping", 0, 0, func(_ []Value) []Value {
		close(done)
		return nil
	})
	probe := NewObjectFromClass(*probeClass)
	machine.commandChannel <- NewMethodCallCommand(*probe, "Ping", nil, ctx)
	<-done

	mu.Lock()
	defer mu.Unlock()
	if len(sent) != 0 {
		t.Fatalf("expected failed room.Missing() call to abort command before player.Send, but got sent=%v", sent)
	}
}

func TestVirtualMachineAbortsCommandOnNilObjectWithoutConsumingStaleArgs(t *testing.T) {
	dir := t.TempDir()
	runnerSrc := "func Run() {\n\tplayer.Send(room.GetDescription(\"stale-argument\"))\n\tplayer.Send(\"should-not-execute\")\n}\n"

	if err := os.WriteFile(filepath.Join(dir, "runner.gms"), []byte(runnerSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	setTestMudlib(t, dir)
	machine := NewVirtualMachine()
	go machine.Run()
	defer machine.Stop()

	runner, err := machine.NewObject("runner")
	if err != nil {
		t.Fatalf("failed to load runner: %v", err)
	}

	var mu sync.Mutex
	var sent []string
	playerClass := NewEmptyClass("<player>")
	playerClass.RegisterInternalMethod("Send", 1, 0, func(args []Value) []Value {
		mu.Lock()
		sent = append(sent, args[0].String())
		mu.Unlock()
		return nil
	})
	playerObj := NewObjectFromClass(*playerClass)

	// Context provides a non-nil ObjectValue wrapper whose underlying *Object is nil.
	ctx := &stubContextProvider{
		objects: map[string]*ObjectValue{
			"player": NewObjectValue(playerObj),
			"room":   NewObjectValue(nil),
		},
	}

	machine.commandChannel <- NewMethodCallCommand(*runner, "Run", nil, ctx)

	done := make(chan struct{})
	probeClass := NewEmptyClass("<probe>")
	probeClass.RegisterInternalMethod("Ping", 0, 0, func(_ []Value) []Value {
		close(done)
		return nil
	})
	probe := NewObjectFromClass(*probeClass)
	machine.commandChannel <- NewMethodCallCommand(*probe, "Ping", nil, ctx)
	<-done

	mu.Lock()
	defer mu.Unlock()
	if len(sent) != 0 {
		t.Fatalf("expected failed call on nil room object to abort command before player.Send, but got sent=%v", sent)
	}
}

func TestVirtualMachineAbortsNestedFramesOnCallError(t *testing.T) {
	dir := t.TempDir()
	outerSrc := "func Outer() {\n\titem.Inner()\n\tplayer.Send(\"outer-after-error\")\n}\n"
	innerSrc := "func Inner() {\n\tplayer.Send(room.Missing(\"nested-stale\"))\n\tplayer.Send(\"inner-after-error\")\n}\n"
	roomSrc := "func GetDescription() string {\n\treturn \"ok\"\n}\n"

	if err := os.WriteFile(filepath.Join(dir, "outer.gms"), []byte(outerSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "inner.gms"), []byte(innerSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "room.gms"), []byte(roomSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	setTestMudlib(t, dir)
	machine := NewVirtualMachine()
	go machine.Run()
	defer machine.Stop()

	outerObj, err := machine.NewObject("outer")
	if err != nil {
		t.Fatalf("failed to load outer: %v", err)
	}
	innerObj, err := machine.NewObject("inner")
	if err != nil {
		t.Fatalf("failed to load inner: %v", err)
	}
	roomObj, err := machine.NewObject("room")
	if err != nil {
		t.Fatalf("failed to load room: %v", err)
	}

	var mu sync.Mutex
	var sent []string
	playerClass := NewEmptyClass("<player>")
	playerClass.RegisterInternalMethod("Send", 1, 0, func(args []Value) []Value {
		mu.Lock()
		sent = append(sent, args[0].String())
		mu.Unlock()
		return nil
	})
	playerObj := NewObjectFromClass(*playerClass)

	ctx := &stubContextProvider{
		objects: map[string]*ObjectValue{
			"player": NewObjectValue(playerObj),
			"item":   NewObjectValue(innerObj),
			"room":   NewObjectValue(roomObj),
		},
	}

	machine.commandChannel <- NewMethodCallCommand(*outerObj, "Outer", nil, ctx)

	done := make(chan struct{})
	probeClass := NewEmptyClass("<probe>")
	probeClass.RegisterInternalMethod("Ping", 0, 0, func(_ []Value) []Value {
		close(done)
		return nil
	})
	probe := NewObjectFromClass(*probeClass)
	machine.commandChannel <- NewMethodCallCommand(*probe, "Ping", nil, ctx)
	<-done

	mu.Lock()
	defer mu.Unlock()
	if len(sent) != 0 {
		t.Fatalf("expected nested call failure to abort all frames, but got sent=%v", sent)
	}
}

func TestExecutionFrameCallValidationErrors(t *testing.T) {
	cls := NewEmptyClass("TestClass")
	cls.RegisterInternalMethod("TakesOne", 1, 0, func(args []Value) []Value {
		return nil
	})
	obj := NewObjectFromClass(*cls)

	tests := []struct {
		name   string
		object ObjectValue
		method Value
	}{
		{
			name:   "nil method value",
			object: *NewObjectValue(obj),
			method: nil,
		},
		{
			name:   "non-string method value",
			object: *NewObjectValue(obj),
			method: NewNumberValue(42),
		},
		{
			name:   "nil object value",
			object: *NewObjectValue(nil),
			method: NewStringValue("TakesOne"),
		},
		{
			name:   "missing method on class",
			object: *NewObjectValue(obj),
			method: NewStringValue("DoesNotExist"),
		},
		{
			name:   "insufficient arguments on stack",
			object: *NewObjectValue(obj),
			method: NewStringValue("TakesOne"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ef := NewExecutionFrame(nil)
			if err := ef.call(tc.object, tc.method); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
