package game

import (
	"goMud/internal/vm"
	"strings"
	"testing"
)

func TestSanityDescriptionsSanctuaryAndCurvedTrail(t *testing.T) {
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("north/port/rynek")
}
func Preload() {
	world.Preload("north/port/rynek")
	world.Preload("north/port/kaplica")
	world.Preload("north/zatoka/przystan")
	world.LoadRoute("north/szlak/trakt.yaml")
}
`)
	writeFixture(t, mudlib, "north/port/rynek.gms", `
func Init() {
	room.SetShort("Rynek Portowy")
	room.SetLong("Brukowany plac tonie w wieczornej mgle znad rzeki.")
	room.SetSanityLong(250, "W wilgotnych zaciekach na murach majaczą dziwne kształty.")
	room.AddExit("poludnie", "north/port/kaplica")
	room.AddExit("wschod", "north/szlak/km_005")
}
`)
	writeFixture(t, mudlib, "north/port/kaplica.gms", `
func Init() {
	room.SetShort("Cicha Kaplica")
	room.SetLong("Ciepłe, spokojne wnętrze pachnące ziołami.")
	room.SetInside(true)
	room.SetSanctuary(true)
	room.AddExit("polnoc", "north/port/rynek")
}
`)
	writeFixture(t, mudlib, "north/zatoka/przystan.gms", `
func Init() {
	room.SetShort("Zamglona Przystań")
	room.SetLong("Opuszczone molo pachnie solą i wodorostami.")
	room.SetSanityLong(200, "Za brudnymi szybami majaczą nieruchome cienie.")
	room.AddExit("polnocny-zachod", "north/szlak/km_015")
}
`)
	writeFixture(t, mudlib, "north/szlak/trakt.yaml", `
id: trakt_test
seed: 99
km_per_room: 5
forward_dir: wschod
backward_dir: zachod
start_room: north/port/rynek
start_label: "Port"
end_room: north/zatoka/przystan
end_label: "Przystań"
segments:
  - name: "Nadmorski Trakt"
    window_view: "Za oknem widać mgliste wybrzeże."
    prefix: "north/szlak/km_"
    count: 3
    dirs: ["wschod", "poludniowy-wschod", "poludniowy-wschod"]
    shorts: ["Nadmorski Trakt"]
    openings: ["Kręta droga wije się wzdłuż skalistego brzegu."]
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

	p := connectTestClient(t, w)
	p.send("Badacz")
	p.waitFor("Nowa postać")
	p.send("pass123")
	p.waitFor("Wybierz płeć")
	p.send("m")

	// 1. Sane player (SanityLoss = 0) does NOT see SetSanityLong text
	startOut := p.waitFor("Rynek Portowy")
	if strings.Contains(startOut, "majaczą dziwne kształty") {
		t.Fatalf("sane player should not see sanity-loss room extra text: %s", startOut)
	}

	// 2. Shaken player (SanityLoss = 300 >= 250) DOES see SetSanityLong text
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		w.Players["badacz"].AddSanityLoss(300)
		return nil
	})
	p.send("spojrz")
	shakenOut := p.waitFor("majaczą dziwne kształty")
	if !strings.Contains(shakenOut, "Brukowany plac tonie") {
		t.Errorf("expected base Long plus SanityLong, got: %s", shakenOut)
	}

	// 3. Sanctuary heals SanityLoss much faster during 'odpocznij'
	p.send("s")
	p.waitFor("Cicha Kaplica")
	p.send("odpocznij")
	p.waitFor("Siadasz")

	for i := 0; i < 12; i++ {
		_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
			w.Tick()
			return nil
		})
	}
	var sanAfter int
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		sanAfter = w.Players["badacz"].SanityLoss
		return nil
	})
	if sanAfter >= 200 {
		t.Fatalf("expected Sanctuary rest to recover SanityLoss well below 200 (from 300), got %d", sanAfter)
	}

	// 4. Walk curved coastal trail to Przystań and back
	p.send("wstan")
	p.waitFor("Podnosisz się na nogi")
	p.send("n")
	p.waitFor("Rynek Portowy")
	for _, dir := range []string{"e", "e", "se", "se"} {
		p.send(dir)
	}
	p.waitFor("Zamglona Przystań")
	for _, dir := range []string{"nw", "nw", "w", "w"} {
		p.send(dir)
	}
	p.waitFor("Rynek Portowy")

	// 5. Hallucination helper returns empty below 350 and non-empty strings above 350
	var gotBelow string
	gotAbove := false
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		plObj := w.Players["badacz"]
		plObj.SanityLoss = 100
		gotBelow = w.maybeSanityHallucination(plObj)
		plObj.SanityLoss = 700
		for i := 0; i < 200; i++ {
			if m := w.maybeSanityHallucination(plObj); m != "" {
				gotAbove = true
				break
			}
		}
		return nil
	})
	if gotBelow != "" {
		t.Fatalf("expected no hallucination at SanityLoss=100, got %q", gotBelow)
	}
	if !gotAbove {
		t.Fatalf("expected severe sanity hallucination to trigger within 200 rolls at SanityLoss=700")
	}
}
