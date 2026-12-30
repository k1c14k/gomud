package game

import (
	"goMud/internal/vm"
	"strings"
	"testing"
	"time"
)

func (c *testClient) waitForAny(subs ...string) string {
	c.t.Helper()
	var collected []string
	deadline := time.After(3 * time.Second)
	for {
		select {
		case msg, ok := <-c.out:
			if !ok {
				c.t.Fatalf("output channel closed while waiting for %v (got: %v)", subs, collected)
			}
			collected = append(collected, msg)
			for _, sub := range subs {
				if strings.Contains(msg, sub) {
					return msg
				}
			}
		case <-deadline:
			c.t.Fatalf("timed out waiting for %v; collected:\n%s", subs, strings.Join(collected, "\n---\n"))
		}
	}
}

func TestTrail490RoomsTakesThreeRestsUnencumberedAndSlowRestRecovery(t *testing.T) {
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("west/brama")
}
func Preload() {
	world.Preload("west/brama")
	world.Preload("east/meta")
	world.LoadRoute("east/szlak.yaml")
}
`)
	writeFixture(t, mudlib, "west/brama.gms", `
func Init() {
	room.SetShort("Brama Osady")
	room.SetLong("Brama na wschód.")
	room.AddExit("wschod", "west/szlak/km_005")
}
`)
	writeFixture(t, mudlib, "east/meta.gms", `
func Init() {
	room.SetShort("Meta Szlaku")
	room.SetLong("Koniec długiego szlaku.")
	room.AddExit("zachod", "west/szlak/km_2450")
}
`)
	writeFixture(t, mudlib, "east/szlak.yaml", `
id: szlak_fatigue
seed: 99
km_per_room: 5
forward_dir: wschod
backward_dir: zachod
start_room: west/brama
start_label: "Zachód"
end_room: east/meta
end_label: "Wschód"
segments:
  - name: "Pustynia"
    prefix: "west/szlak/km_"
    count: 490
    shorts: ["Gorący trakt pustynny"]
    openings: ["Idziesz w upale przez piaski."]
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
	p.send("Piechur")
	p.waitFor("Nowa postać")
	p.send("pass123")
	p.waitFor("Wybierz płeć")
	p.send("m")
	p.waitFor("Brama Osady")

	// Walk all 490 rooms unencumbered, resting whenever exhausted:
	// should require exactly 3 full rests between start and end!
	rests := 0
	stepsWalked := 0
	reachedMeta := false

	for iter := 0; iter < 600; iter++ {
		p.send("e")
		out := p.waitForAny("Gorący trakt pustynny", "Meta Szlaku", "wyczerpany fizycznie")
		if strings.Contains(out, "Meta Szlaku") {
			reachedMeta = true
			break
		}
		if strings.Contains(out, "Gorący trakt pustynny") {
			stepsWalked++
			continue
		}

		// Exhausted! Check that 1st exhaustion happens around 120-135 steps
		if rests == 0 && (stepsWalked < 115 || stepsWalked > 140) {
			t.Fatalf("expected 1st exhaustion around 120-135 steps, got %d steps", stepsWalked)
		}
		rests++

		// Verify slow rest recovery: after 40s of resting, player must NOT be fully recovered yet
		p.send("odpocznij")
		p.waitFor("Siadasz na chwilę")

		for i := 0; i < 40; i++ {
			_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
				w.Tick()
				return nil
			})
		}
		var midFatigue int
		_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
			midFatigue = w.Players["piechur"].PhysicalFatigue
			return nil
		})
		if midFatigue <= 0 {
			t.Fatalf("rest recovery is too fast: fully recovered in <= 40s")
		}

		// Finish full rest (~2.5-3 min total = ~180 ticks); keep daytime & clear weather for baseline fatigue balance test
		for i := 0; i < 160; i++ {
			_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
				w.Tick()
				w.SetGameHour(10)
				w.SetDomainWeather("west", "clear")
				return nil
			})
		}
		p.waitFor("w pełni odzyskałeś siły i jasność umysłu")
	}

	if !reachedMeta {
		t.Fatalf("failed to reach Meta Szlaku (walked %d steps, %d rests)", stepsWalked, rests)
	}
	if rests != 3 {
		t.Fatalf("expected exactly 3 rests to cross 490-room trail unencumbered, got %d rests", rests)
	}

	// Test mental fatigue block explicitly
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		plObj := w.Players["piechur"]
		plObj.PhysicalFatigue = 0
		plObj.MentalFatigue = plObj.MaxMentalFatigue()
		return nil
	})
	p.send("w")
	p.waitFor("wyczerpany psychicznie")
}
