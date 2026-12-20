package vm

import (
	"errors"
	"goMud/internal/config"
	"goMud/internal/gmsl/parser"
	"os"
	"path/filepath"
	"testing"
)

func setTestMudlib(t *testing.T, dir string) {
	t.Helper()
	mudlib := dir
	config.SetOverrides(nil, nil, &mudlib)
	t.Cleanup(func() {
		config.SetOverrides(nil, nil, nil)
	})
}

func TestVirtualMachineSkipsInvalidMudlibFilesWithoutPanicking(t *testing.T) {
	dir := t.TempDir()
	locationsDir := filepath.Join(dir, "locations")
	if err := os.MkdirAll(locationsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	validSrc := "func GetDescription() string {\n\treturn \"Valid room\"\n}\n"
	brokenSrc := "func GetDescription() string {\n\treturn \"Unterminated\n}\n"

	if err := os.WriteFile(filepath.Join(locationsDir, "valid_room.gms"), []byte(validSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locationsDir, "broken_room.gms"), []byte(brokenSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	setTestMudlib(t, dir)
	machine := NewVirtualMachine()

	// Loading the broken file must return a ParseError instead of panicking.
	obj, err := machine.NewObject("locations/broken_room")
	if err == nil {
		t.Fatalf("expected error loading broken_room, got obj=%v", obj)
	}
	if obj != nil {
		t.Errorf("expected nil object for broken_room, got %v", obj)
	}
	var parseErr *parser.ParseError
	if !errors.As(err, &parseErr) {
		t.Errorf("expected wrapped *parser.ParseError, got %T: %v", err, err)
	}

	// Loading a missing file must also return an error instead of panicking.
	if obj, err := machine.NewObject("locations/nonexistent"); err == nil || obj != nil {
		t.Fatalf("expected error and nil object for missing file, got obj=%v err=%v", obj, err)
	}

	// Valid mudlib files must still load cleanly alongside broken ones.
	validObj, err := machine.NewObject("locations/valid_room")
	if err != nil {
		t.Fatalf("expected valid_room to load cleanly, got error: %v", err)
	}
	if validObj == nil {
		t.Fatal("expected non-nil valid_room object")
	}
	cls := validObj.GetClass()
	if cls.GetMethod("GetDescription") == nil {
		t.Fatal("expected valid_room to have GetDescription method")
	}

	// Fixing the previously broken file should allow loading it because failed classes are not cached.
	if err := os.WriteFile(filepath.Join(locationsDir, "broken_room.gms"), []byte(validSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	fixedObj, err := machine.NewObject("locations/broken_room")
	if err != nil {
		t.Fatalf("expected fixed broken_room to load after repair, got error: %v", err)
	}
	if fixedObj == nil {
		t.Fatal("expected non-nil object after repair")
	}
}

type stubContextProvider struct {
	objects map[string]*ObjectValue
}

func (s *stubContextProvider) GetObjectValueFromContext(name string) *ObjectValue {
	return s.objects[name]
}

func TestVirtualMachineExecuteRecoversFromMissingContext(t *testing.T) {
	dir := t.TempDir()
	src := "func Run() {\n\troom.GetDescription()\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "runner.gms"), []byte(src), 0o600); err != nil {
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

	// Context intentionally omits "room" (simulating skipped broken starting room).
	ctx := &stubContextProvider{objects: map[string]*ObjectValue{}}
	machine.commandChannel <- NewMethodCallCommand(*runner, "Run", nil, ctx)

	// Verify VM is still alive and able to handle subsequent commands.
	done := make(chan struct{})
	probeClass := NewEmptyClass("<probe>")
	probeClass.RegisterInternalMethod("Ping", 0, 0, func(_ []Value) []Value {
		close(done)
		return nil
	})
	probe := NewObjectFromClass(*probeClass)
	machine.commandChannel <- NewMethodCallCommand(*probe, "Ping", nil, ctx)
	<-done
}
