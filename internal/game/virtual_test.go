package game

import (
	"goMud/internal/vm"
	"strings"
	"testing"
)

func TestVirtualRoute490RoomsFileOverrideAndStagecoach(t *testing.T) {
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("west/brama")
}
func Preload() {
	world.Preload("west/brama")
	world.Preload("east/miasto")
	okR := world.LoadRoute("east/szlak.yaml")
	okT := world.RegisterTransport("east/dylizans")
	if !okR || !okT {
		world.Preload("bad/fail")
	}
}
`)
	writeFixture(t, mudlib, "west/brama.gms", `
func Init() {
	room.SetShort("Brama Zachodnia")
	room.SetLong("Brama startowa.")
	room.AddExit("wschod", "west/szlak/km_005")
}
`)
	writeFixture(t, mudlib, "west/szlak/km_010.gms", `
func Init() {
	room.SetShort("Ręczna oaza na 10 km")
	room.SetLong("Ręcznie opisany przystanek nadpisujący wirtualną lokację km_010.")
}
`)
	writeFixture(t, mudlib, "west/szlak/przelecz.gms", `
func Init() {
	room.SetShort("Przełęcz Kanionów")
	room.SetLong("Wielka przełęcz na 650 km.")
}
`)
	writeFixture(t, mudlib, "east/miasto.gms", `
func Init() {
	room.SetShort("Targowisko Wschodnie")
	room.SetLong("Meta szlaku.")
	room.AddExit("zachod", "east/szlak/km_2450")
}
`)
	writeFixture(t, mudlib, "east/szlak.yaml", `
id: szlak_test
seed: 42
km_per_room: 5
forward_dir: wschod
backward_dir: zachod
start_room: west/brama
start_label: "Zachód"
end_room: east/miasto
end_label: "Wschód"
landmarks_by_km:
  650: west/szlak/przelecz
segments:
  - name: "Pustynia Zachodnia"
    prefix: "west/szlak/km_"
    count: 130
    shorts: ["Trakt Pustynny A", "Trakt Pustynny B"]
    openings: ["Idziesz spaloną pustynią.", "Droga tnie pylistą równinę."]
    details: ["Widać koleiny wozów."]
    atmospheres: ["Gorący wiatr niesie pył."]
  - name: "Rozległe Równiny"
    window_view: "Za oknem widać falujące trawy równin."
    prefix: "east/szlak/km_"
    count: 360
    shorts: ["Step Równin A", "Step Równin B"]
    openings: ["Trawy falują po horyzont."]
    details: ["Z daleka widać wzgórza."]
    atmospheres: ["Wieje chłodny wiatr."]
`)
	writeFixture(t, mudlib, "east/dylizans.gms", `
func Init() {
	transport.SetName(
		["dyliżans", "dyliżansu", "dyliżansowi", "dyliżans", "dyliżansem", "dyliżansie"],
		["dyliżanse", "dyliżansów", "dyliżansom", "dyliżanse", "dyliżansami", "dyliżansach"],
		"PL_MESKI_NOS_NZYW"
	)
	transport.SetFare(25)
	transport.SetMode("pingpong")
	transport.AddStop("west/brama", "Brama Zachodnia", 6, 1)
	transport.AddVirtualRoute("szlak_test", 2, 1)
	transport.AddStop("east/miasto", "Targowisko Wschodnie", 6, 1)
	room.SetShort("Kabina dyliżansu")
	room.SetLong("Wnętrze kabiny.")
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

	vr := w.Routes["szlak_test"]
	if vr == nil || len(vr.Steps) != 490 || vr.TotalKm != 2450 {
		t.Fatalf("expected 490 steps / 2450 km, got %+v", vr)
	}

	// Verify File-Overrides-Virtual + signpost + landmark wiring
	p := connectTestClient(t, w)
	p.send("Wedrowiec")
	p.waitFor("Nowa postać")
	p.send("pass123")
	p.waitFor("Wybierz płeć")
	p.send("m")
	p.waitFor("Brama Zachodnia")

	// Walk to virtual km_005: room Short & Long must NOT leak kilometer numbers; only reading milestone shows them.
	p.send("e")
	roomOut := p.waitFor("kamień milowy")
	if strings.Contains(strings.ToLower(roomOut), "km") {
		t.Errorf("virtual trail room description should not reveal kilometer numbers, got: %s", roomOut)
	}
	p.send("czytaj kamien")
	p.waitFor("KM 5 / 2450")

	// Walk to km_010 -> must load physical override west/szlak/km_010.gms AND auto-wire wschod/zachod!
	p.send("e")
	p.waitFor("Ręczna oaza na 10 km")
	p.send("e")
	p.waitFor("Trakt Pustynny")

	p.send("w")
	p.waitFor("Ręczna oaza na 10 km")
	p.send("w")
	p.waitFor("Trakt Pustynny")
	p.send("w")
	p.waitFor("Brama Zachodnia")

	p.send("wsiadz")
	p.waitFor("Płacisz 25 monet")

	// Tick 6 (depart) + 250 travel ticks -> must traverse all 490 virtual rooms (~4 min) & dock at destination!
	for i := 0; i < 6; i++ {
		_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
			w.Tick()
			return nil
		})
	}
	p.waitFor("rusza w drogę")

	// Mid-ride check after 20 ticks (40 rooms = km 200): descriptive travel progress, no numeric minutes/seconds or km.
	for i := 0; i < 20; i++ {
		_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
			w.Tick()
			return nil
		})
	}
	p.send("wyjrzyj")
	out := p.waitFor("Wyglądasz na zewnątrz:")
	if strings.Contains(out, "===") || strings.Contains(out, "W drodze w stronę") {
		t.Errorf("wyjrzyj should not use === header or passenger-info destination line, got: %s", out)
	}
	if strings.Contains(out, " min") || strings.Contains(out, " km") {
		t.Errorf("wyjrzyj should not leak numeric minutes or kilometers, got: %s", out)
	}

	// Finish remaining 226 ticks (20 + 226 = 246 total travel ticks) to dock right at destination!
	for i := 0; i < 226; i++ {
		_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
			w.Tick()
			return nil
		})
	}
	p.waitFor("Za oknem mija powoli Przełęcz Kanionów.")
	p.waitFor("Za oknem widać falujące trawy równin.")
	p.waitFor("Targowisko Wschodnie! Można wysiadać!")

	p.send("wysiadz")
	p.waitFor("Targowisko Wschodnie")

	// Walk one step west from Targowisko -> km_2450 (no km in Short/Long, only on milestone)
	p.send("w")
	westOut := p.waitFor("Step Równin")
	if strings.Contains(strings.ToLower(westOut), "km") {
		t.Errorf("km_2450 room description should not contain km, got: %s", westOut)
	}
	p.send("czytaj kamien")
	p.waitFor("KM 2450 / 2450")
}

func TestVirtualGrid2DNavigationZonesAndOverride(t *testing.T) {
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("west/pustynia/p_00_00")
}
func Preload() {
	world.LoadGrid("west/pustynia.yaml")
}
`)
	writeFixture(t, mudlib, "west/pustynia.yaml", `
id: desert_grid
prefix: "west/pustynia/p_"
width: 3
height: 3
seed: 7
default_biome:
  name: "Pustynia"
  shorts: ["Spalona pustynia"]
  openings: ["Płaska, sucha pustynia."]
zones:
  - x1: 1
    y1: 1
    x2: 2
    y2: 2
    biome:
      name: "Słone Jezioro"
      shorts: ["Wyschnięte słone jezioro"]
      openings: ["Biała skorupa soli chrzęści pod stopami."]
portals:
  - x: 0
    y: 0
    dir: polnoc
    target: west/baza
`)
	writeFixture(t, mudlib, "west/baza.gms", `
func Init() {
	room.SetShort("Baza Pustynna")
	room.SetLong("Baza na skraju siatki.")
	room.AddExit("poludnie", "west/pustynia/p_00_00")
}
`)
	writeFixture(t, mudlib, "west/pustynia/p_01_00.gms", `
func Init() {
	room.SetShort("Ruiny strażnicy")
	room.SetLong("Ręcznie opisane ruiny.")
	room.AddExit("zachod", "west/pustynia/p_00_00")
	room.AddExit("poludnie", "west/pustynia/p_01_01")
}
`)

	machine := vm.NewVirtualMachine()
	w, err := NewWorld(mudlib, dataDir, "", 900, machine)
	if err != nil {
		t.Fatalf("NewWorld grid failed: %v", err)
	}
	defer func() {
		w.Stop()
		machine.Stop()
	}()

	p := connectTestClient(t, w)
	p.send("Zwiadowca")
	p.waitFor("Nowa postać")
	p.send("pass123")
	p.waitFor("Wybierz płeć")
	p.send("k")
	gridStart := p.waitFor("Spalona pustynia")
	if strings.Contains(gridStart, "[0,0]") {
		t.Errorf("virtual grid room should not expose raw [0,0] coordinates: %s", gridStart)
	}

	// Portal north -> Baza Pustynna -> back south
	p.send("n")
	p.waitFor("Baza Pustynna")
	p.send("s")
	p.waitFor("Spalona pustynia")

	// East -> file override (1,0) -> south -> zone biome (1,1)
	p.send("e")
	p.waitFor("Ruiny strażnicy")
	p.send("s")
	zoneOut := p.waitFor("Wyschnięte słone jezioro")
	if strings.Contains(zoneOut, "[1,1]") {
		t.Errorf("virtual grid zone room should not expose raw [1,1] coordinates: %s", zoneOut)
	}
}
