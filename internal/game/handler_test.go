package game

import (
	"errors"
	"goMud/internal/config"
	"goMud/internal/gmsl/parser"
	"goMud/internal/vm"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var startTestVMOnce sync.Once

func ensureTestVMRunning() {
	startTestVMOnce.Do(func() {
		go vm.GetVirtualMachine().Run()
	})
}

func setupGameTestMudlib(t *testing.T, playerHandler, roomA, roomB string) {
	t.Helper()
	dir := t.TempDir()
	locationsDir := filepath.Join(dir, "locations")
	if err := os.MkdirAll(locationsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "player_handler.gms"), []byte(playerHandler), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locationsDir, "room_a.gms"), []byte(roomA), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locationsDir, "room_b.gms"), []byte(roomB), 0o600); err != nil {
		t.Fatal(err)
	}

	vm.GetVirtualMachine().ClearClasses()
	instanceMu.Lock()
	instance = nil
	instanceMu.Unlock()

	mudlib := dir
	config.SetOverrides(nil, nil, &mudlib)
	t.Cleanup(func() {
		config.SetOverrides(nil, nil, nil)
		vm.GetVirtualMachine().ClearClasses()
		instanceMu.Lock()
		instance = nil
		instanceMu.Unlock()
	})
}

func TestHandlerSkipsBrokenRoomWithoutCrashing(t *testing.T) {
	ensureTestVMRunning()

	playerHandlerSrc := `func HandleLine(line string) {
    if line == "north" {
        room.TryMove("north")
    } else {
        player.Send("other")
    }
    player.Send(room.GetDescription())
}
`
	roomASrc := `func GetDescription() string {
    return "In room A"
}

func TryMove(direction string) {
    if direction == "north" {
        player.MoveTo("locations/room_b")
    } else {
        player.Send("nope")
    }
}
`
	brokenRoomBSrc := `func GetDescription() string {
    return "unterminated
}
`

	setupGameTestMudlib(t, playerHandlerSrc, roomASrc, brokenRoomBSrc)

	inCh := make(chan string, 2)
	outCh := make(chan string, 4)
	t.Cleanup(func() { close(inCh) })

	handler, err := NewHandler(inCh, outCh)
	if err != nil {
		t.Fatalf("expected NewHandler to succeed with valid player_handler, got error: %v", err)
	}
	if handler == nil {
		t.Fatal("expected non-nil handler")
	}

	// Attempting to move into broken room_b must skip room_b and keep the player in room_a.
	inCh <- "north"
	select {
	case msg := <-outCh:
		if !strings.Contains(msg, "In room A") {
			t.Errorf("expected player to stay in room A after broken room_b skipped, got %q", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for handler response after broken room load")
	}

	// Subsequent commands must continue working normally.
	inCh <- "look"
	select {
	case msg := <-outCh:
		if msg != "other" {
			t.Errorf("expected 'other' on subsequent command, got %q", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for first subsequent command response")
	}
	select {
	case msg := <-outCh:
		if !strings.Contains(msg, "In room A") {
			t.Errorf("expected room A description on subsequent command, got %q", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for subsequent command description")
	}
}

func TestHandlerSkipsBrokenStartingLocationWithoutCrashing(t *testing.T) {
	ensureTestVMRunning()

	playerHandlerSrc := `func HandleLine(line string) {
    player.Send(line)
}
`
	brokenRoomASrc := `func GetDescription( {`
	validRoomBSrc := `func GetDescription() string {
    return "In room B"
}
`

	setupGameTestMudlib(t, playerHandlerSrc, brokenRoomASrc, validRoomBSrc)

	inCh := make(chan string, 2)
	outCh := make(chan string, 4)
	t.Cleanup(func() { close(inCh) })

	handler, err := NewHandler(inCh, outCh)
	if err != nil {
		t.Fatalf("expected NewHandler to succeed even when starting room is broken, got error: %v", err)
	}
	if handler == nil {
		t.Fatal("expected non-nil handler")
	}

	inCh <- "hello"
	select {
	case msg := <-outCh:
		if msg != "hello" {
			t.Errorf("expected hello, got %q", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for handler response when starting location was skipped")
	}
}

func TestNewHandlerReturnsErrorForBrokenPlayerHandler(t *testing.T) {
	setupGameTestMudlib(t, "func Broken( {", "func GetDescription() string {\n\treturn \"A\"\n}\n", "func GetDescription() string {\n\treturn \"B\"\n}\n")

	inCh := make(chan string)
	outCh := make(chan string)

	handler, err := NewHandler(inCh, outCh)
	if err == nil {
		t.Fatalf("expected error for broken player_handler, got handler=%v", handler)
	}
	if handler != nil {
		t.Errorf("expected nil handler on error, got %v", handler)
	}
	var parseErr *parser.ParseError
	if !errors.As(err, &parseErr) {
		t.Errorf("expected wrapped *parser.ParseError, got %T: %v", err, err)
	}
}

func TestGetOrInitializeRoomSkipsInvalidFile(t *testing.T) {
	dir := t.TempDir()
	locationsDir := filepath.Join(dir, "locations")
	if err := os.MkdirAll(locationsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locationsDir, "bad_room.gms"), []byte("func Broken( {"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locationsDir, "good_room.gms"), []byte("func GetDescription() string {\n\treturn \"ok\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	vm.GetVirtualMachine().ClearClasses()
	instanceMu.Lock()
	instance = nil
	instanceMu.Unlock()

	mudlib := dir
	config.SetOverrides(nil, nil, &mudlib)
	t.Cleanup(func() {
		config.SetOverrides(nil, nil, nil)
		vm.GetVirtualMachine().ClearClasses()
		instanceMu.Lock()
		instance = nil
		instanceMu.Unlock()
	})

	if room, err := getOrInitializeRoom("locations/bad_room"); err == nil || room != nil {
		t.Fatalf("expected error and nil room for bad_room, got room=%v err=%v", room, err)
	}
	if _, cached := getRoomRepository().rooms["locations/bad_room"]; cached {
		t.Error("expected failed room not to be cached in RoomRepository")
	}

	goodRoom, err := getOrInitializeRoom("locations/good_room")
	if err != nil || goodRoom == nil {
		t.Fatalf("expected good_room to load cleanly, got room=%v err=%v", goodRoom, err)
	}
}
