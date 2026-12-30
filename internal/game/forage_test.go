package game

import (
	"goMud/internal/vm"
	"strings"
	"testing"
)

func TestForageScrapGatherFatigueReplenishAndRegionalShopPremium(t *testing.T) {
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("west/wraki")
	world.RegisterForageMode("scrap",
		"To miejsce jest już doszczętnie ogołocone.",
		"Przeszukujesz teren, lecz tym razem nie znajdujesz nic przydatnego.",
		"%s przeszukuje teren, lecz niczego nie znajduje.",
		"Przeszukujesz teren i wygrzebujesz %s!",
		"Wygrzebujesz %s, lecz nie możesz już więcej unieść.",
		"%s wygrzebuje %s.")
	world.RegisterForageMode("gather",
		"Tu nie zostało już nic do zebrania.",
		"Przeczesujesz okolicę, ale nie trafiasz na nic wartego zebrania.",
		"%s przeczesuje okolicę bez rezultatu.",
		"Przeczesujesz okolicę i zbierasz %s!",
		"Zbierasz %s, lecz nie możesz już więcej unieść.",
		"%s zbiera %s.")
}
func Preload() {
	world.Preload("west/wraki")
	world.Preload("west/sklep")
	world.Preload("west/sklad")
	world.Preload("plains/pole")
	world.Preload("plains/hala")
	world.Preload("plains/sklad")
}
`)
	writeFixture(t, mudlib, "west/sprezyna.gms", `
func Init() {
	item.SetName(["sprężyna", "sprężyny", "sprężynie", "sprężynę", "sprężyną", "sprężynie"],
	             ["sprężyny", "sprężyn", "sprężynom", "sprężyny", "sprężynami", "sprężynach"], "PL_ZENSKI")
	item.SetLong("Zardzewiała sprężyna.")
	item.SetValue(20)
	item.SetWeight(400)
	item.AddProp("category", "scrap")
}
`)
	writeFixture(t, mudlib, "plains/zboze.gms", `
func Init() {
	item.SetName(["zboże", "zboża", "zbożu", "zboże", "zbożem", "zbożu"],
	             ["zboża", "zbóż", "zbożom", "zboża", "zbożami", "zbożach"], "PL_NIJAKI_NOS")
	item.SetLong("Dzikie zboże.")
	item.SetValue(20)
	item.SetWeight(300)
	item.AddProp("category", "grain")
}
`)
	writeFixture(t, mudlib, "west/wraki.gms", `
func Init() {
	room.SetShort("Wraki przy drodze")
	room.SetLong("Mnóstwo złomu.")
	room.EnableForage("scrap", 2, 100, 80)
	room.AddForageDrop("west/sprezyna", 100)
	room.AddExit("wschod", "west/sklep")
	room.AddExit("polnoc", "plains/pole")
}
`)
	writeFixture(t, mudlib, "west/sklep.gms", `
func Init() {
	room.SetShort("Warsztat Zachodni")
	room.SetLong("Skup złomu.")
	room.EnableShop("west/sklad", 100, 50)
	room.SetShopCategorySellMult("scrap", 65)
	room.SetShopCategorySellMult("grain", 125)
	room.AddExit("zachod", "west/wraki")
}
`)
	writeFixture(t, mudlib, "west/sklad.gms", `
func Init() {
	room.SetShort("Skład Zachodni")
	room.SetLong("Zaplecze.")
}
`)
	writeFixture(t, mudlib, "plains/pole.gms", `
func Init() {
	room.SetShort("Łany Zboża")
	room.SetLong("Łany zboża.")
	room.EnableForage("gather", 1, 100, 80)
	room.AddForageDrop("plains/zboze", 100)
	room.AddExit("poludnie", "west/wraki")
	room.AddExit("wschod", "plains/hala")
}
`)
	writeFixture(t, mudlib, "plains/hala.gms", `
func Init() {
	room.SetShort("Hala Targowa")
	room.SetLong("Wielki skup.")
	room.EnableShop("plains/sklad", 100, 55)
	room.SetShopCategorySellMult("grain", 65)
	room.SetShopCategorySellMult("scrap", 125)
	room.AddExit("zachod", "plains/pole")
}
`)
	writeFixture(t, mudlib, "plains/sklad.gms", `
func Init() {
	room.SetShort("Skład Hali")
	room.SetLong("Zaplecze.")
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

	p := connectTestClient(t, w)
	p.send("Zbieracz")
	p.waitFor("Nowa postać")
	p.send("pass123")
	p.waitFor("Wybierz płeć")
	p.send("m")
	p.waitFor("Wraki przy drodze")

	// Scavenge until both charges are depleted (accounting for ~18% miss chance)
	foundScrap := 0
	depleted := false
	for i := 0; i < 20; i++ {
		p.send("szukaj")
		out := p.waitForAny("wygrzebujesz", "nie znajdujesz", "doszczętnie ogołocone")
		if strings.Contains(out, "wygrzebujesz") {
			foundScrap++
		}
		if strings.Contains(out, "doszczętnie ogołocone") {
			depleted = true
			break
		}
	}
	if foundScrap != 2 || !depleted {
		t.Fatalf("expected 2 scrap items and depletion, got found=%d depleted=%v", foundScrap, depleted)
	}

	// Verify fatigue increased
	var physF, mentF int
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		plObj := w.Players["zbieracz"]
		physF, mentF = plObj.PhysicalFatigue, plObj.MentalFatigue
		return nil
	})
	if physF == 0 || mentF == 0 {
		t.Fatalf("expected foraging to add physical and mental fatigue, got phys=%d ment=%d", physF, mentF)
	}

	// Verify 90 ticks replenish a charge
	for i := 0; i < 90; i++ {
		_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
			w.Tick()
			return nil
		})
	}
	var chargesAfter int
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		chargesAfter = w.Rooms["west/wraki"].Forage.Charges
		return nil
	})
	if chargesAfter != 1 {
		t.Fatalf("expected 1 charge replenished after 90 ticks, got %d", chargesAfter)
	}

	// Sell 1st spring locally -> 65% of 20 = 13 monet
	p.send("e")
	p.waitFor("Warsztat Zachodni")
	p.send("wycen sprezyne")
	p.waitFor("13 monet")
	p.send("sprzedaj sprezyne")
	p.waitFor("Sprzedajesz sprężynę za 13 monet")

	p.send("w")
	p.waitFor("Wraki przy drodze")
	p.send("n")
	p.waitFor("Łany Zboża")

	gathered := false
	for i := 0; i < 15; i++ {
		p.send("zbierz")
		out := p.waitForAny("zbierasz", "nie trafiasz")
		if strings.Contains(out, "zbierasz") {
			gathered = true
			break
		}
	}
	if !gathered {
		t.Fatalf("failed to gather grain item")
	}

	p.send("e")
	p.waitFor("Hala Targowa")
	p.send("wycen sprezyne")
	p.waitFor("Rzadki towar z daleka! Zapłacę za to 25 monet")
	p.send("sprzedaj sprezyne")
	p.waitFor("Sprzedajesz sprężynę za 25 monet")

	p.send("sprzedaj zboze")
	p.waitFor("Sprzedajesz zboże za 13 monet")
}
