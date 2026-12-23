package game

import (
	"goMud/internal/vm"
	"strings"
	"testing"
)

func TestTransportStagecoachFullCycle(t *testing.T) {
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("dom_a/osada/brama")
}
func Preload() {
	world.Preload("dom_a/osada/brama")
	world.Preload("dom_b/szlak/step")
	world.Preload("dom_b/miasto/targowisko")
	ok := world.RegisterTransport("dom_b/szlak/dylizans")
	world.RegisterTransport("dom_b/szlak/dylizans")
	if !ok {
		world.Preload("bad/path")
	}
}
`)
	writeFixture(t, mudlib, "dom_a/osada/brama.gms", `
func Init() {
	room.SetShort("Brama Osady Zachodniej")
	room.SetLong("Brama osady.")
	room.AddExit("wschod", "dom_b/szlak/step")
}
`)
	writeFixture(t, mudlib, "dom_b/szlak/step.gms", `
func Init() {
	room.SetShort("Szeroki Step")
	room.SetLong("Szeroki step.")
	room.AddExit("zachod", "dom_a/osada/brama")
	room.AddExit("wschod", "dom_b/miasto/targowisko")
}
`)
	writeFixture(t, mudlib, "dom_b/miasto/targowisko.gms", `
func Init() {
	room.SetShort("Wielkie Targowisko")
	room.SetLong("Neutralny plac handlowy.")
	room.AddExit("zachod", "dom_b/szlak/step")
}
`)
	writeFixture(t, mudlib, "dom_b/szlak/dylizans.gms", `
func Init() {
	transport.SetName(
		["dyliżans", "dyliżansu", "dyliżansowi", "dyliżans", "dyliżansem", "dyliżansie"],
		["dyliżanse", "dyliżansów", "dyliżansom", "dyliżanse", "dyliżansami", "dyliżansach"],
		"PL_MESKI_NOS_NZYW"
	)
	transport.AddAdjective("opancerzony", "opancerzeni")
	transport.SetExteriorDesc("Opancerzony dyliżans ze stalowymi okiennicami.")
	transport.SetDriverTitle("Woźnica")
	transport.SetFare(25)
	transport.SetMode("pingpong")
	transport.AddStop("dom_a/osada/brama", "Osada Zachodnia", 6, 2)
	transport.AddWaypoint("dom_b/szlak/step", 2)
	transport.AddStop("dom_b/miasto/targowisko", "Wielkie Targowisko", 6, 2)

	room.SetShort("Wnętrze opancerzonego dyliżansu")
	room.SetLong("Siedzisz na skórzanej ławie wewnątrz kabiny.")
	room.AddItem(["okno", "okna"], "Okratowane okno z widokiem na szlak.")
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

	if len(w.Transports) != 1 {
		t.Fatalf("expected 1 registered transport, got %d", len(w.Transports))
	}

	// Player 1: passenger at Rdzawe Rozdroże
	p1 := connectTestClient(t, w)
	p1.send("Pasazer")
	p1.waitFor("Nowa postać")
	p1.send("pass123")
	p1.waitFor("Wybierz płeć")
	p1.send("m")
	p1.waitFor("Stoi tu opancerzony dyliżans")

	// Player 2: pedestrian walking out to the trail
	p2 := connectTestClient(t, w)
	p2.send("Pieszy")
	p2.waitFor("Nowa postać")
	p2.send("pass456")
	p2.waitFor("Wybierz płeć")
	p2.send("m")
	p2.waitFor("Brama Osady Zachodniej")
	p2.send("e")
	p2.waitFor("Szeroki Step")

	// Examine parked stagecoach & check schedule
	p1.send("obejrzyj dylizans")
	p1.waitFor("stalowymi okiennicami")
	p1.send("rozklad")
	p1.waitFor("Cena przejazdu: 25 monet")

	// Board stagecoach (deducts 25 coins from starting 200 -> 175)
	p1.send("wsiadz do dylizansu")
	p1.waitFor("Płacisz 25 monet")
	cabinOut := p1.waitFor("Wnętrze opancerzonego dyliżansu")
	if strings.Contains(cabinOut, "=== Wnętrze") {
		t.Errorf("room title should not be wrapped in ===, got: %s", cabinOut)
	}
	if strings.Contains(cabinOut, "Komendy:") || strings.Contains(cabinOut, "Postój na przystanku:") {
		t.Errorf("vehicle cabin look should not show mechanical command hints or passenger info board, got: %s", cabinOut)
	}

	tickN := func(n int) {
		for i := 0; i < n; i++ {
			_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
				w.Tick()
				return nil
			})
		}
	}

	tickN(6)
	p1.waitFor("Za chwilę ruszamy — kierunek Wielkie Targowisko! Wsiadać, kto jedzie!")
	p1.waitFor("rusza w drogę")

	p1.send("wysiadz")
	p1.waitFor("Nie możesz wysiąść w pełnym pędzie")

	tickN(2)
	p2.waitFor("przejeżdża tędy opancerzony dyliżans")
	p1.waitFor("Za oknem przesuwa się Szeroki Step")

	p1.send("wyjrzyj")
	outView := p1.waitFor("Szeroki Step")
	if strings.Contains(outView, "===") || strings.Contains(outView, "W drodze w stronę") {
		t.Errorf("wyjrzyj should not wrap title in === or show destination ticker, got: %s", outView)
	}

	tickN(2)
	p1.waitFor("Wielkie Targowisko! Można wysiadać!")

	p1.send("wysiadz")
	p1.waitFor("Wielkie Targowisko")

	p1.send("ekwipunek")
	p1.waitFor("Wiele monet")
	var coinsLeft int
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		for _, plObj := range w.Players {
			if plObj.Room != nil && strings.Contains(plObj.Room.Path, "targowisko") {
				coinsLeft = plObj.GetMoney()
			}
		}
		return nil
	})
	if coinsLeft != 175 {
		t.Fatalf("expected 175 coins left after 25 fare, got %d", coinsLeft)
	}

	tickN(10)
	p2.waitFor("przejeżdża tędy opancerzony dyliżans")

	p1.send("rozklad")
	p1.waitFor("stoi na przystanku Osada Zachodnia")
}
