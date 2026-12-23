package game

import (
	"goMud/internal/vm"
	"strings"
	"testing"
)

func TestPluralSellGroupedInventoryPhysicalMoneyAndTimedCount(t *testing.T) {
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("town/sklep")
}
func Preload() {
	world.Preload("town/sklep")
	world.Preload("town/sklad")
}
`)
	writeFixture(t, mudlib, "town/sprezyna.gms", `
func Init() {
	item.SetName(["sprężyna", "sprężyny", "sprężynie", "sprężynę", "sprężyną", "sprężynie"],
	             ["sprężyny", "sprężyn", "sprężynom", "sprężyny", "sprężynami", "sprężynach"], "PL_ZENSKI")
	item.AddAdjective("zardzewiały", "zardzewiali")
	item.AddAdjective("stalowy", "stalowi")
	item.SetLong("Zardzewiała stalowa sprężyna.")
	item.SetValue(12)
	item.SetWeight(450)
	item.AddProp("category", "metal")
}
`)
	writeFixture(t, mudlib, "town/przewod.gms", `
func Init() {
	item.SetName(["przewód", "przewodu", "przewodowi", "przewód", "przewodem", "przewodzie"],
	             ["przewody", "przewodów", "przewodom", "przewody", "przewodami", "przewodach"], "PL_MESKI_NOS_NZYW")
	item.AddAdjective("miedziany", "miedziani")
	item.SetLong("Miedziany przewód.")
	item.SetValue(18)
	item.SetWeight(350)
	item.AddProp("category", "metal")
}
`)
	writeFixture(t, mudlib, "town/sklep.gms", `
func Init() {
	room.SetShort("Sklep Rzemieślnika")
	room.SetLong("Skup metalu.")
	room.EnableShop("town/sklad", 100, 50)
	room.SetShopCategorySellMult("metal", 65)
	room.AddExit("zaplecze", "town/sklad")
}
`)
	writeFixture(t, mudlib, "town/sklad.gms", `
func Init() {
	room.SetShort("Skład")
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
	p.send("Handlarz")
	p.waitFor("Nowa postać")
	p.send("pass123")
	p.waitFor("Wybierz płeć")
	p.send("m")
	p.waitFor("Sklep Rzemieślnika")

	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		plObj := w.Players["handlarz"]
		for i := 0; i < 4; i++ {
			it, _ := w.CloneItem("town/sprezyna")
			plObj.ForceAddItem(it)
		}
		for i := 0; i < 3; i++ {
			it, _ := w.CloneItem("town/przewod")
			plObj.ForceAddItem(it)
		}
		return nil
	})

	// 1. Grouped inventory shows Polish numerals & "Wiele monet" (no raw "200")
	p.send("ekwipunek")
	invOut := p.waitFor("Cztery zardzewiałe stalowe sprężyny")
	if !strings.Contains(invOut, "Trzy miedziane przewody") {
		t.Errorf("expected grouped wires in inventory, got:\n%s", invOut)
	}
	if !strings.Contains(invOut, "Wiele monet") {
		t.Errorf("expected 'Wiele monet' for 200 coins at INT=24, got:\n%s", invOut)
	}
	if strings.Contains(invOut, "200") {
		t.Errorf("inventory should not show raw number 200 for coins:\n%s", invOut)
	}

	// 2. Physical coins: drop 1, drop 5 -> 6 on floor
	p.send("odloz monete")
	p.waitFor("Kładziesz monetę na ziemi.")
	p.send("odloz 5 monet")
	p.waitFor("Kładziesz pięć monet na ziemi.")
	p.send("spojrz")
	p.waitFor("Leży tu sześć monet.")

	p.send("wez 2 monety")
	p.waitFor("Podnosisz dwie monety.")
	p.send("spojrz")
	p.waitFor("Leżą tu cztery monety.")

	p.send("wez monety")
	p.waitFor("Podnosisz cztery monety.")

	// 3. Plural sell
	p.send("sprzedaj sprezyny")
	p.waitFor("Sprzedajesz cztery zardzewiałe stalowe sprężyny za 32 monety.")

	p.send("sprzedaj przewody")
	p.waitFor("Sprzedajesz trzy miedziane przewody za 36 monet.")

	p.send("przejrzyj")
	shopOut := p.waitFor("szt.: 4")
	if !strings.Contains(shopOut, "monet") {
		t.Errorf("expected numeric shop prices in przejrzyj, got:\n%s", shopOut)
	}

	// 4. Timed 'policz monety' at INT=24 (step=10 per tick -> 27 ticks for 268 coins)
	p.send("policz monety")
	p.waitFor("Zaczynasz uważnie liczyć monety")

	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		w.Tick()
		return nil
	})
	p.waitFor("... 10 ...")

	for i := 0; i < 26; i++ {
		_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
			w.Tick()
			return nil
		})
	}
	p.waitFor("Doliczyłeś się dokładnie 268 monet.")

	// 5. Higher INT counts faster + 'przerwij' stops counting
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		w.Players["handlarz"].Stats[StatINT] = 55
		return nil
	})
	p.send("policz monety")
	p.waitFor("Zaczynasz uważnie liczyć monety")
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		w.Tick()
		return nil
	})
	p.waitFor("... 25 ...")

	p.send("przerwij")
	p.waitFor("Przerywasz liczenie.")
}
