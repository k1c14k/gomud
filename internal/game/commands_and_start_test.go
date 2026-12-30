package game

import (
	"goMud/internal/vm"
	"strings"
	"testing"
)

func TestPolishOnlyCommandsAliasesSpeechPrefixChooseStartAndDomainRespawn(t *testing.T) {
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetWorldName("Testowa Kraina")
	world.RegisterCurrency("miedz", "miedziaki", 1, ["miedz"])
	world.RegisterCoin("miedziaki", "miedz", 1, 2, "Miedziak.",
		["miedziak", "miedziaka", "miedziakowi", "miedziaka", "miedziakiem", "miedziaku"],
		["miedziaki", "miedziaków", "miedziakom", "miedziaki", "miedziakami", "miedziakach"],
		"", "", "PL_MESKI_NOS_ZYW", ["miedziak", "miedziaki"])
	world.RegisterCurrency("srebro", "srebrniki", 4, ["srebro"])
	world.RegisterCoin("srebrniki", "srebro", 1, 3, "Srebrnik.",
		["srebrnik", "srebrnika", "srebrnikowi", "srebrnika", "srebrnikiem", "srebrniku"],
		["srebrniki", "srebrników", "srebrnikom", "srebrniki", "srebrnikami", "srebrnikach"],
		"", "", "PL_MESKI_NOS_ZYW", ["srebrnik", "srebrniki"])
	world.SetDefaultCurrency("miedz")

	world.AddStartingLocation("zachod", "Osada Zachodnia", "Pustynna osada startowa.", "dom_a/plac", "miedz", 200)
	world.AddStartingLocation("polnoc", "Gród Północny", "Górska twierdza startowa.", "dom_b/plac", "srebro", 50)

	world.SetDomainRespawn("dom_a", "dom_a/plac", "Ocknąłeś się przy bramie Osady Zachodniej.")
	world.SetDomainRespawn("dom_b", "dom_b/plac", "Ocknąłeś się na dziedzińcu Grodu Północnego.")
}
func Preload() {
	world.Preload("dom_a/plac")
	world.Preload("dom_b/plac")
	world.Preload("dom_b/las")
}
`)
	writeFixture(t, mudlib, "dom_a/plac.gms", `
func Init() {
	room.SetShort("Plac Osady Zachodniej")
	room.SetLong("Piaszczysty plac.")
	room.AddExit("polnoc", "dom_b/plac")
}
`)
	writeFixture(t, mudlib, "dom_b/plac.gms", `
func Init() {
	room.SetShort("Dziedziniec Grodu Północnego")
	room.SetLong("Kamienny dziedziniec.")
	room.EnableTrainer("Mistrz Broni", "srebro")
	room.AddTrainStat("sila", 40)
	room.AddTrainSkill("parry", 40)
	room.AddExit("poludnie", "dom_a/plac")
	room.AddExit("wschod", "dom_b/las")
}
`)
	writeFixture(t, mudlib, "dom_b/las.gms", `
func Init() {
	room.SetShort("Ciemny Las")
	room.SetLong("Gęsty las na wschód od grodu.")
	room.AddExit("zachod", "dom_b/plac")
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

	// 1. Character creation prompts for starting location & grants local currency
	p := connectTestClient(t, w)
	p.send("Rycerz")
	p.waitFor("Nowa postać")
	p.send("pass123")
	p.waitFor("Wybierz płeć")
	p.send("m")
	startMenu := p.waitFor("Wybierz miejsce")
	if !strings.Contains(startMenu, "Osada Zachodnia") || !strings.Contains(startMenu, "Gród Północny") {
		t.Fatalf("starting location menu missing registered hubs: %s", startMenu)
	}
	p.send("2")
	p.waitFor("Dziedziniec Grodu Północnego")

	var srebroBal, miedzBal int
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		plObj := w.Players["rycerz"]
		srebroBal = plObj.GetCurrency("srebro")
		miedzBal = plObj.GetCurrency("miedz")
		return nil
	})
	if srebroBal != 50 || miedzBal != 0 {
		t.Fatalf("expected 50 srebro and 0 miedz for Gród Północny start, got srebro=%d miedz=%d", srebroBal, miedzBal)
	}

	// 2. Leading apostrophe shorthand for 'powiedz'
	p.send("'Witajcie w grodzie!")
	p.waitFor("Mówisz: Witajcie w grodzie!")

	// 3. New Polish aliases 'sp' and 'um' work
	p.send("sp")
	p.waitFor("Dziedziniec Grodu Północnego")
	p.send("um")
	p.waitFor("Kondycja")

	// 4. Universal compass short direction 'e' works, while full English 'east' is rejected
	p.send("e")
	p.waitFor("Ciemny Las")
	p.send("west")
	p.waitFor("Nie rozumiem tej komendy")
	p.send("w")
	p.waitFor("Dziedziniec Grodu Północnego")

	// 5. Removed English aliases, ek, staty, stop, and emote/me are all rejected
	for _, badCmd := range []string{"look", "l", "inv", "i", "ek", "score", "staty", "emote macha", "me macha", "say hi", "who", "quit", "help", "stop"} {
		p.send(badCmd)
		p.waitFor("Nie rozumiem tej komendy")
	}

	// 6. Training rejects English keys ('str', 'parry') and accepts Polish names ('sila', 'parowanie')
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		w.Players["rycerz"].GainExp(1000)
		return nil
	})
	p.send("trenuj parry")
	p.waitFor("Nie rozpoznaję")
	p.send("trenuj str")
	p.waitFor("Nie rozpoznaję")
	p.send("trenuj parowanie")
	p.waitFor("Twoja biegłość w „Parowanie” rośnie!")

	// 7. Player death in dom_b respawns in dom_b's hub (NOT dom_a!)
	p.send("e")
	p.waitFor("Ciemny Las")
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		w.handleDeath(nil, w.Players["rycerz"].Living)
		return nil
	})
	p.waitFor("Ocknąłeś się na dziedzińcu Grodu Północnego.")
	p.waitFor("Dziedziniec Grodu Północnego")
}
