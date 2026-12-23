package game

import (
	"goMud/internal/pl"
	"goMud/internal/vm"
	"strings"
	"testing"
)

func TestDenominationsChangeMakingAndBrokerAlwaysWorseThanBarter(t *testing.T) {
	// 1. Mathematical check on £/s/d-style 3-tier denominations: 1 złota = 20 srebrnych = 240 brązowych, 1 brązowy = 4 miedziaki
	reg := NewCurrencyRegistry()
	reg.RegisterCurrency("miedz", "miedziaki", 1, []string{"miedz", "miedziaki"})
	reg.RegisterCoin("miedziaki", "miedz", 1, 2, "Miedziana moneta.",
		[]string{"miedziak", "miedziaka", "miedziakowi", "miedziaka", "miedziakiem", "miedziaku"},
		[]string{"miedziaki", "miedziaków", "miedziakom", "miedziaki", "miedziakami", "miedziakach"},
		"", "", pl.MeskiNosZyw, nil, []string{"miedziak", "miedziaki"})

	reg.RegisterCurrency("korony", "monety królewskie", 4, []string{"korony", "korona"})
	reg.RegisterCoin("sztabki", "korony", 240, 8, "Złota sztabka.",
		[]string{"sztabka", "sztabki", "sztabce", "sztabkę", "sztabką", "sztabce"},
		[]string{"sztabki", "sztabek", "sztabkom", "sztabki", "sztabkami", "sztabkach"},
		"złoty", "złoci", pl.Zenski, nil, []string{"sztabka", "sztabki"})
	reg.RegisterCoin("grosze", "korony", 12, 4, "Srebrny grosz.",
		[]string{"grosz", "grosza", "groszowi", "grosza", "groszem", "groszu"},
		[]string{"grosze", "groszy", "groszom", "grosze", "groszami", "groszach"},
		"srebrny", "srebrni", pl.MeskiNosZyw, nil, []string{"grosz", "grosze"})
	reg.RegisterCoin("fenigi", "korony", 1, 2, "Miedziany fenig.",
		[]string{"fenig", "feniga", "fenigowi", "feniga", "fenigiem", "fenigu"},
		[]string{"fenigi", "fenigów", "fenigom", "fenigi", "fenigami", "fenigach"},
		"", "", pl.MeskiNosZyw, nil, []string{"fenig", "fenigi"})

	if got := reg.FormatExactCurrency("korony", 240, pl.MIA); got != "1 złota sztabka" {
		t.Errorf("240 fenigs = %q, want '1 złota sztabka'", got)
	}
	if got := reg.FormatExactCurrency("korony", 255, pl.MIA); got != "1 złota sztabka, 1 srebrny grosz, 3 fenigi" {
		t.Errorf("255 fenigs = %q, want '1 złota sztabka, 1 srebrny grosz, 3 fenigi'", got)
	}
	if got := reg.FormatExactCurrency("korony", 12, pl.MIA); got != "1 srebrny grosz" {
		t.Errorf("12 fenigs = %q, want '1 srebrny grosz'", got)
	}

	cMiedz, _ := reg.CoinByID("miedziaki")
	cFenig, _ := reg.CoinByID("fenigi")
	cSztabka, _ := reg.CoinByID("sztabki")

	// 2. Mathematical invariant: for ANY haggle skill 0..100, broker exchange is strictly worse than barter (55% sell mult)
	for _, haggle := range []int{0, 10, 50, 80, 100} {
		brokerFenigs, _ := QuoteExchange(reg, cMiedz, cFenig, 100, haggle)
		barterFenigs := reg.ConvertValueToCurrency(100, "korony", 0.55)
		if brokerFenigs >= barterFenigs {
			t.Fatalf("haggle=%d: broker gave %d fenigs for 100 miedziaki, must be < barter (%d)",
				haggle, brokerFenigs, barterFenigs)
		}

		brokerMiedz, _ := QuoteExchange(reg, cSztabka, cMiedz, 1, haggle)
		barterMiedz := reg.ConvertValueToCurrency(960, "miedz", 0.55)
		if brokerMiedz >= barterMiedz {
			t.Fatalf("haggle=%d: broker gave %d miedziaki for 1 sztabka, must be < barter (%d)",
				haggle, brokerMiedz, barterMiedz)
		}
	}

	// 3. Full integration test: multi-currency shops, broker, change-making & persistence
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("market/plac")
	world.RegisterCurrency("miedz", "miedziaki", 1, ["miedz", "miedziaki"])
	world.RegisterCoin("miedziaki", "miedz", 1, 2, "Miedziana moneta.",
		["miedziak", "miedziaka", "miedziakowi", "miedziaka", "miedziakiem", "miedziaku"],
		["miedziaki", "miedziaków", "miedziakom", "miedziaki", "miedziakami", "miedziakach"],
		"", "", "PL_MESKI_NOS_ZYW", ["miedziak", "miedziaki"])
	world.RegisterCurrency("korony", "monety królewskie", 4, ["korony", "korona"])
	world.RegisterCoin("sztabki", "korony", 240, 8, "Złota sztabka.",
		["sztabka", "sztabki", "sztabce", "sztabkę", "sztabką", "sztabce"],
		["sztabki", "sztabek", "sztabkom", "sztabki", "sztabkami", "sztabkach"],
		"złoty", "złoci", "PL_ZENSKI", ["sztabka", "sztabki"])
	world.RegisterCoin("grosze", "korony", 12, 4, "Srebrny grosz.",
		["grosz", "grosza", "groszowi", "grosza", "groszem", "groszu"],
		["grosze", "groszy", "groszom", "grosze", "groszami", "groszach"],
		"srebrny", "srebrni", "PL_MESKI_NOS_ZYW", ["grosz", "grosze"])
	world.RegisterCoin("fenigi", "korony", 1, 2, "Miedziany fenig.",
		["fenig", "feniga", "fenigowi", "feniga", "fenigiem", "fenigu"],
		["fenigi", "fenigów", "fenigom", "fenigi", "fenigami", "fenigach"],
		"", "", "PL_MESKI_NOS_ZYW", ["fenig", "fenigi"])
	world.SetDefaultCurrency("miedz")
}
func Preload() {
	world.Preload("market/plac")
	world.Preload("market/kram_a")
	world.Preload("market/sklad_a")
	world.Preload("market/kram_b")
	world.Preload("market/sklad_b")
	world.Preload("market/kantor")
	world.Preload("market/karczma")
}
`)
	writeFixture(t, mudlib, "items/miecz.gms", `
func Init() {
	item.SetName(["maczeta", "maczety", "maczecie", "maczetę", "maczetą", "maczecie"],
	             ["maczety", "maczet", "maczetom", "maczety", "maczetami", "maczetach"], "PL_ZENSKI")
	item.SetLong("Solidna maczeta.")
	item.SetWeapon(24, 30, "sword", 1, 1)
	item.SetValue(100)
	item.SetWeight(1200)
}
`)
	writeFixture(t, mudlib, "market/plac.gms", `
func Init() {
	room.SetShort("Plac Targowy")
	room.SetLong("Plac handlowy.")
	room.AddExit("zachod", "market/kram_a")
	room.AddExit("wschod", "market/kram_b")
	room.AddExit("poludnie", "market/kantor")
	room.AddExit("polnoc", "market/karczma")
}
`)
	writeFixture(t, mudlib, "market/kram_a.gms", `
func Init() {
	room.SetShort("Kram Zachodni")
	room.SetLong("Handlarz przyjmujący miedziaki.")
	room.EnableShop("market/sklad_a", 100, 55)
	room.SetShopCurrency("miedz")
	room.AddExit("wschod", "market/plac")
}
`)
	writeFixture(t, mudlib, "market/sklad_a.gms", `
func Init() {
	room.SetShort("Skład Zachodni")
	room.SetLong("Zaplecze.")
	room.EnsureStock("items/miecz", 2)
}
`)
	writeFixture(t, mudlib, "market/kram_b.gms", `
func Init() {
	room.SetShort("Kram Królewski")
	room.SetLong("Handlarz przyjmujący korony.")
	room.EnableShop("market/sklad_b", 100, 55)
	room.SetShopCurrency("korony")
	room.AddExit("zachod", "market/plac")
}
`)
	writeFixture(t, mudlib, "market/sklad_b.gms", `
func Init() {
	room.SetShort("Skład Królewski")
	room.SetLong("Zaplecze.")
}
`)
	writeFixture(t, mudlib, "market/kantor.gms", `
func Init() {
	room.SetShort("Kantor Wymiany")
	room.SetLong("Kantor.")
	room.EnableExchange("Bankier", ["miedz", "korony"])
	room.AddExit("polnoc", "market/plac")
}
`)
	writeFixture(t, mudlib, "market/karczma.gms", `
func Init() {
	room.SetShort("Karczma Pod Koroną")
	room.SetLong("Karczma za fenigi.")
	room.EnablePub()
	room.SetPubCurrency("korony")
	room.AddDrink("piwa", "piwo", "kufel ciemnego piwa", "ciemnego piwa", [], 5, 200, 2, 12, 5, "PL_NIJAKI_NOS", "Bukłak piwa.")
	room.AddExit("poludnie", "market/plac")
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
	p.send("Kupiec")
	p.waitFor("Nowa postać")
	p.send("pass123")
	p.waitFor("Wybierz płeć")
	p.send("m")
	p.waitFor("Plac Targowy")

	p.send("w")
	p.waitFor("Kram Zachodni")
	p.send("kup maczete")
	p.waitFor("Kupujesz maczetę za 100 miedziaków.")

	p.send("e")
	p.waitFor("Plac Targowy")
	p.send("e")
	p.waitFor("Kram Królewski")
	p.send("sprzedaj maczete")
	p.waitFor("Sprzedajesz maczetę za 1 srebrnego grosza, 2 fenigi.")

	p.send("ekwipunek")
	invOut := p.waitFor("Srebrny grosz")
	if !strings.Contains(invOut, "Dwa fenigi") || !strings.Contains(invOut, "Wiele miedziaków") {
		t.Errorf("expected separate physical stacks of miedziaki, grosz, and fenigi, got:\n%s", invOut)
	}

	p.send("w")
	p.waitFor("Plac Targowy")
	p.send("n")
	p.waitFor("Karczma Pod Koroną")
	p.send("zamow piwo")
	p.waitFor("płacisz 5 fenigów")

	var balAfter int
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		balAfter = w.Players["kupiec"].GetCurrency("korony")
		return nil
	})
	if balAfter != 9 {
		t.Fatalf("expected 9 fenigs left after spending 5 from 14, got %d", balAfter)
	}

	p.send("odloz 2 fenigi")
	p.waitFor("Kładziesz dwa fenigi na ziemi.")
	p.send("wez fenigi")
	p.waitFor("Podnosisz dwa fenigi.")

	p.send("s")
	p.waitFor("Plac Targowy")
	p.send("s")
	p.waitFor("Kantor Wymiany")

	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		w.Players["kupiec"].SetSkill(SkillHaggle, 100)
		return nil
	})
	p.send("kurs")
	kursOut := p.waitFor("miedziaki <-> monety królewskie")
	if !strings.Contains(kursOut, "100 miedziaków") || !strings.Contains(kursOut, "-> 1 srebrny grosz") {
		t.Errorf("unexpected exchange rates output:\n%s", kursOut)
	}

	p.send("wymien 100 miedziakow na fenigi")
	p.waitFor("wymieniasz u Bankier 100 miedziaków na 12 fenigów.")

	p.send("zapisz")
	p.waitFor("Postać została zapisana.")
	p.send("zakoncz")
	p.waitFor("Do zobaczenia")

	pRe := connectTestClient(t, w)
	pRe.send("Kupiec")
	pRe.waitFor("Podaj hasło")
	pRe.send("pass123")
	pRe.waitFor("Witaj w świecie gry, Kupiec!")

	var reloadedBal int
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		reloadedBal = w.Players["kupiec"].GetCurrency("korony")
		return nil
	})
	if reloadedBal != 21 {
		t.Fatalf("expected 21 fenigs persisted after reconnect, got %d", reloadedBal)
	}
}
