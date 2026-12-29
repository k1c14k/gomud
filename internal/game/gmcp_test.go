package game

import (
	"encoding/json"
	"goMud/internal/vm"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitForGMCP(t *testing.T, ch <-chan GMCPMessage, wantPkg string) GMCPMessage {
	t.Helper()
	var seen []string
	deadline := time.After(3 * time.Second)
	for {
		select {
		case msg, ok := <-ch:
			if !ok {
				t.Fatalf("gmcpOut closed while waiting for %q (seen: %v)", wantPkg, seen)
			}
			seen = append(seen, msg.Package)
			if msg.Package == wantPkg {
				return msg
			}
		case <-deadline:
			t.Fatalf("timed out waiting for GMCP package %q (seen: %v)", wantPkg, seen)
		}
	}
}

func TestGMCPMudletProtocolFlowPrivacyAndSchemaFile(t *testing.T) {
	// 1. Validate docs/gmcp/schema.json is valid JSON containing all expected Mudlet packages
	schemaPath := filepath.Join("..", "..", "docs", "gmcp", "schema.json")
	rawSchema, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("failed to read GMCP schema %s: %v", schemaPath, err)
	}
	var parsedSchema map[string]any
	if err := json.Unmarshal(rawSchema, &parsedSchema); err != nil {
		t.Fatalf("docs/gmcp/schema.json is not valid JSON: %v", err)
	}
	props, ok := parsedSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("schema missing top-level properties")
	}
	for _, pkg := range []string{
		"Core.Hello", "Core.Supports.Set", "Core.Ping", "Core.KeepAlive",
		"Char.Info", "Char.Vitals", "Char.Status", "Char.Stats", "Char.Money",
		"Room.Info", "Room.Entities", "Transport.Info", "Comm.Channel.Text", "World.Time",
	} {
		if _, exists := props[pkg]; !exists {
			t.Errorf("docs/gmcp/schema.json missing package definition %q", pkg)
		}
	}

	// 2. End-to-end GMCP session test simulating Mudlet
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("kraina/miasto/rynek/plac")
	world.SetDomainDisplayName("kraina", "Kraina Testowa")
}
func Preload() {
	world.Preload("kraina/miasto/rynek/plac")
	world.Preload("kraina/miasto/rynek/brama")
}
`)
	writeFixture(t, mudlib, "kraina/miasto/rynek/plac.gms", `
func Init() {
	room.SetShort("Plac Centralny")
	room.SetLong("Centralny plac miasta.")
	room.EnableWaterSource(["z pompy"])
	room.AddExit("poludnie", "kraina/miasto/rynek/brama")
}
`)
	writeFixture(t, mudlib, "kraina/miasto/rynek/brama.gms", `
func Init() {
	room.SetShort("Południowa Brama")
	room.SetLong("Brama na południu.")
	room.AddExit("polnoc", "kraina/miasto/rynek/plac")
}
`)

	machine := vm.NewVirtualMachine()
	w, err := NewWorld(mudlib, dataDir, "", 900, machine)
	if err != nil {
		t.Fatalf("NewWorld failed: %v", err)
	}
	defer func() {
		w.Stop()
		machine.Stop()
	}()

	inCh := make(chan string, 32)
	outCh := make(chan string, 128)
	gmcpIn := make(chan GMCPMessage, 32)
	gmcpOut := make(chan GMCPMessage, 128)

	w.AttachSessionWithGMCP(inCh, outCh, gmcpIn, gmcpOut)
	tc := &testClient{t: t, in: inCh, out: outCh}
	tc.waitFor("Podaj imię")

	// Mudlet handshake before login
	gmcpIn <- GMCPMessage{Control: GMCPControlEnable}
	gmcpIn <- GMCPMessage{Package: "Core.Hello", Data: []byte(`{"client":"Mudlet","version":"4.17"}`)}
	gmcpIn <- GMCPMessage{Package: "Core.Supports.Set", Data: []byte(`["Core 1","Char 1","Room 1","Transport 1","Comm 1"]`)}

	// Core.Ping must echo back
	gmcpIn <- GMCPMessage{Package: "Core.Ping"}
	waitForGMCP(t, gmcpOut, "Core.Ping")

	// Register character -> must trigger initial GMCP state sync
	tc.send("Mudleciarz")
	tc.waitFor("Nowa postać")
	tc.send("pass123")
	tc.waitFor("Wybierz płeć")
	tc.send("m")
	tc.waitFor("Plac Centralny")

	// Collect initial batch of GMCP data packages (ignoring out-of-band Telnet control frames like EchoOff/EchoOn)
	got := make(map[string][]byte)
	deadline := time.After(2 * time.Second)
	for len(got) < 7 {
		select {
		case m := <-gmcpOut:
			if m.Package == "" {
				continue
			}
			got[m.Package] = m.Data
		case <-deadline:
			t.Fatalf("expected 7 initial GMCP packages, got only: %v", got)
		}
	}

	// Verify Room.Info for Mudlet Generic Mapper
	var roomInfo gmcpRoomInfo
	if err := json.Unmarshal(got["Room.Info"], &roomInfo); err != nil {
		t.Fatalf("unmarshal Room.Info: %v", err)
	}
	if roomInfo.Num == 0 || roomInfo.Num > 0x7fffffff || roomInfo.ID != "kraina/miasto/rynek/plac" || roomInfo.Domain != "kraina" {
		t.Errorf("unexpected Room.Info: %+v", roomInfo)
	}
	bramaNum := RoomNum("kraina/miasto/rynek/brama")
	if bramaNum == 0 || bramaNum > 0x7fffffff {
		t.Fatalf("RoomNum must fit in positive signed 32-bit int for Mudlet TRoomDB, got %d", bramaNum)
	}
	if roomInfo.Exits["s"] != bramaNum {
		t.Errorf("expected Mudlet exit 's' -> %d, got exits=%+v", bramaNum, roomInfo.Exits)
	}

	// Verify privacy: Char.Vitals, Char.Stats, Char.Money must NOT leak raw numbers (200 coins, raw HP/EXP/stat values)
	vitalsStr := string(got["Char.Vitals"])
	if !strings.Contains(vitalsStr, `"w pełni sił"`) || strings.Contains(vitalsStr, "maxhp") {
		t.Errorf("unexpected Char.Vitals: %s", vitalsStr)
	}
	statsStr := string(got["Char.Stats"])
	if !strings.Contains(statsStr, `"Parowanie"`) || strings.Contains(statsStr, "unarm_combat") || strings.Contains(statsStr, "parry") {
		t.Errorf("Char.Stats leaked raw skill keys or missed Polish names: %s", statsStr)
	}
	moneyStr := string(got["Char.Money"])
	if !strings.Contains(moneyStr, `"wiele monet"`) || strings.Contains(moneyStr, "200") {
		t.Errorf("Char.Money leaked exact 200 coins above Intelligence threshold: %s", moneyStr)
	}

	// Move south -> must emit updated Room.Info pointing to brama with exit 'n' back to plac
	tc.send("s")
	tc.waitFor("Południowa Brama")
	movedRoom := waitForGMCP(t, gmcpOut, "Room.Info")
	var bramaInfo gmcpRoomInfo
	if err := json.Unmarshal(movedRoom.Data, &bramaInfo); err != nil {
		t.Fatalf("unmarshal moved Room.Info: %v", err)
	}
	if bramaInfo.ID != "kraina/miasto/rynek/brama" || bramaInfo.Exits["n"] != RoomNum("kraina/miasto/rynek/plac") {
		t.Errorf("unexpected moved Room.Info: %+v", bramaInfo)
	}
	if strings.Contains(string(movedRoom.Data), `"details":null`) || !strings.Contains(string(movedRoom.Data), `"details":[]`) {
		t.Errorf("Room.Info details must serialize as [] (never null, which becomes yajl.null in Mudlet): %s", string(movedRoom.Data))
	}

	// Comm.Channel.Text on 'mow'
	tc.send("mow Cześć Mudlet!")
	commMsg := waitForGMCP(t, gmcpOut, "Comm.Channel.Text")
	if !strings.Contains(string(commMsg.Data), `"Cześć Mudlet!"`) {
		t.Errorf("unexpected Comm.Channel.Text: %s", string(commMsg.Data))
	}

	// Char.Status on 'odpocznij'
	tc.send("odpocznij")
	statusMsg := waitForGMCP(t, gmcpOut, "Char.Status")
	if !strings.Contains(string(statusMsg.Data), `"resting":true`) {
		t.Errorf("expected resting:true in Char.Status, got: %s", string(statusMsg.Data))
	}
}
