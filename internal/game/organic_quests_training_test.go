package game

import (
	"goMud/internal/vm"
	"strings"
	"testing"
)

func TestOrganicQuestAskGivePlayerToPlayerAndExpTraining(t *testing.T) {
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("town/brama")
}
func Preload() {
	world.Preload("town/brama")
}
`)
	writeFixture(t, mudlib, "town/filtr.gms", `
func Init() {
	item.SetName(["filtr", "filtra", "filtrowi", "filtr", "filtrem", "filtrze"],
	             ["filtry", "filtrów", "filtrom", "filtry", "filtrami", "filtrach"], "PL_MESKI_NOS_NZYW")
	item.SetLong("Solidny filtr.")
	item.SetValue(30)
	item.SetWeight(500)
}
`)
	writeFixture(t, mudlib, "town/przewod.gms", `
func Init() {
	item.SetName(["przewód", "przewodu", "przewodowi", "przewód", "przewodem", "przewodzie"],
	             ["przewody", "przewodów", "przewodom", "przewody", "przewodami", "przewodach"], "PL_MESKI_NOS_NZYW")
	item.SetLong("Miedziany przewód.")
	item.SetValue(18)
	item.SetWeight(300)
}
`)
	writeFixture(t, mudlib, "town/kamien.gms", `
func Init() {
	item.SetName(["kamień", "kamienia", "kamieniowi", "kamień", "kamieniem", "kamieniu"],
	             ["kamienie", "kamieni", "kamieniom", "kamienie", "kamieniami", "kamieniach"], "PL_MESKI_NOS_NZYW")
	item.SetLong("Zwykły kamień.")
	item.SetValue(1)
	item.SetWeight(200)
}
`)
	writeFixture(t, mudlib, "town/straznik.gms", `
func Init() {
	npc.SetName(["strażnik", "strażnika", "strażnikowi", "strażnika", "strażnikiem", "strażniku"],
	            ["strażnicy", "strażników", "strażnikom", "strażników", "strażnikami", "strażnikach"], "PL_MESKI_OS")
	npc.SetLong("Czujny strażnik.")
	npc.AddAskCallback(["pompe", "pompa"], "AskPompa")
}

func AskPompa(topic string) string {
	if player.GetFlag("pompa_done") > 0 {
		return "Pompa działa jak nowa!"
	}
	if player.GetFlag("pompa_filtr") == 0 {
		return "Potrzebuję filtra i dwóch przewodów."
	}
	return "Filtr już mam — daj jeszcze dwa przewody!"
}

func OnGive(itemPath string) bool {
	if player.GetFlag("pompa_done") > 0 {
		return false
	}
	if itemPath == "town/filtr" && player.GetFlag("pompa_filtr") < 1 {
		player.SetFlag("pompa_filtr", 1)
		player.Send("Strażnik bierze filtr.")
		return true
	}
	if itemPath == "town/przewod" && player.GetFlag("pompa_przewody") < 2 {
		player.IncFlag("pompa_przewody", 1)
		if player.GetFlag("pompa_filtr") >= 1 && player.GetFlag("pompa_przewody") >= 2 {
			player.SetFlag("pompa_done", 1)
			player.AddMoney(65)
			player.Send("Strażnik dziękuje i wręcza 65 monet!")
			player.GainExp(450)
		}
		return true
	}
	return false
}
`)
	writeFixture(t, mudlib, "town/brama.gms", `
var st = nil
func Init() {
	room.SetShort("Brama Osady")
	room.SetLong("Brama ze strażnikiem.")
	room.EnableTrainer("Strażnik", "monety")
	room.AddTrainStat("sila", 34)
	room.AddTrainSkill("parry", 30)
	st = world.SpawnNPC("town/straznik", room)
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

	p1 := connectTestClient(t, w)
	p1.send("Marek")
	p1.waitFor("Nowa postać")
	p1.send("pass123")
	p1.waitFor("Wybierz płeć")
	p1.send("m")
	p1.waitFor("Brama Osady")

	p2 := connectTestClient(t, w)
	p2.send("Ania")
	p2.waitFor("Nowa postać")
	p2.send("pass456")
	p2.waitFor("Wybierz płeć")
	p2.send("k")
	p2.waitFor("Brama Osady")

	// 1. Dynamic NPC ask before delivering items
	p1.send("zapytaj straznika o pompe")
	p1.waitFor("Potrzebuję filtra i dwóch przewodów.")

	// Give Marek quest items + 1 extra wire + 1 useless stone
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		plObj := w.Players["marek"]
		f, _ := w.CloneItem("town/filtr")
		plObj.ForceAddItem(f)
		for i := 0; i < 3; i++ {
			pr, _ := w.CloneItem("town/przewod")
			plObj.ForceAddItem(pr)
		}
		km, _ := w.CloneItem("town/kamien")
		plObj.ForceAddItem(km)
		return nil
	})

	// 2. Unwanted item is rejected and stays in inventory
	p1.send("daj kamien straznikowi")
	p1.waitFor("Tego mi nie trzeba")

	// 3. Player-to-player give (coins) after introducing each other
	p1.send("przedstaw sie")
	p2.waitFor("przedstawia ci się jako Marek.")
	p2.send("przedstaw sie")
	p1.waitFor("przedstawia ci się jako Ania.")
	p1.send("daj 10 monet ania")
	p1.waitFor("Wręczasz dziesięć monet")
	p2.waitFor("Marek wręcza ci dziesięć monet.")

	// 4. Partial delivery -> dynamic ask reflects progress!
	p1.send("daj filtr straznikowi")
	p1.waitFor("Strażnik bierze filtr.")
	p1.send("zapytaj straznika o pompe")
	p1.waitFor("Filtr już mam — daj jeszcze dwa przewody!")

	// 5. Plural give with surplus (Marek has 3 wires, quest needs 2 -> takes 2, completes, leaves 1 surplus!)
	p1.send("daj przewody straznikowi")
	p1.waitFor("Strażnik dziękuje i wręcza 65 monet!")
	p1.waitFor("Czujesz, że zdobyłeś cenne doświadczenie!")

	var remainingWires int
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		for _, it := range w.Players["marek"].Inventory {
			if it.ScriptPath == "town/przewod" {
				remainingWires++
			}
		}
		return nil
	})
	if remainingWires != 1 {
		t.Fatalf("expected 1 surplus wire left in inventory, got %d", remainingWires)
	}

	// Post-completion ask
	p1.send("zapytaj straznika o pompe")
	p1.waitFor("Pompa działa jak nowa!")

	// 6. Status shows descriptive EXP (NO raw number 450!)
	p1.send("stan")
	statOut := p1.waitFor("Doświadczenie : sporo doświadczenia gotowego na trening")
	if strings.Contains(statOut, "450") {
		t.Errorf("stan leaked raw EXP number:\n%s", statOut)
	}

	// 7. Training list shows descriptive readiness (NO raw EXP costs!)
	p1.send("trening")
	trainList := p1.waitFor("gotowe do treningu")
	if strings.Contains(trainList, "380") || strings.Contains(trainList, "165") {
		t.Errorf("trening leaked raw EXP costs:\n%s", trainList)
	}

	// 8. Train Parowanie (+4) and verify EXP spent, fee deducted, fatigue added, skill raised
	p1.send("trenuj parowanie")
	p1.waitFor("Twoja biegłość w „Parowanie” rośnie!")

	var parryAfter, expAfter int
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		plObj := w.Players["marek"]
		parryAfter = plObj.Skill(SkillParry)
		expAfter = plObj.Exp
		return nil
	})
	if parryAfter != 19 { // 15 + 4
		t.Fatalf("expected parry=19 after training, got %d", parryAfter)
	}
	if expAfter >= 450 {
		t.Fatalf("expected EXP to decrease after training, still %d", expAfter)
	}

	// 9. Train Siła without enough EXP now (450 - 165 = 285 < 380) -> refused descriptively
	p1.send("trenuj sile")
	p1.waitFor("za mało praktycznego doświadczenia")

	// Grant enough EXP for 2 stat trainings -> reach trainer cap 34, then 3rd fails with cap message
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		plObj := w.Players["marek"]
		plObj.GainExp(1200)
		plObj.PhysicalFatigue = 0
		return nil
	})
	p1.send("trenuj sile")
	p1.waitFor("Twoja Siła wyraźnie wzrasta!")
	p1.send("trenuj sile")
	p1.waitFor("Twoja Siła wyraźnie wzrasta!")
	p1.send("trenuj sile")
	p1.waitFor("Niczego więcej już cię w tej dziedzinie nie nauczę")

	// 10. Save & reload -> verify Flags, Exp, TotalExp and raised STR/Parry persist!
	p1.send("zapisz")
	p1.waitFor("Postać została zapisana.")
	p1.send("zakoncz")
	p1.waitFor("Do zobaczenia")

	p1Re := connectTestClient(t, w)
	p1Re.send("Marek")
	p1Re.waitFor("Podaj hasło")
	p1Re.send("pass123")
	p1Re.waitFor("Witaj w świecie gry, Marek!")

	p1Re.send("zapytaj straznika o pompe")
	p1Re.waitFor("Pompa działa jak nowa!")

	var persistedStr, persistedParry, persistedDone int
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		plObj := w.Players["marek"]
		persistedStr = plObj.Stats[StatSTR]
		persistedParry = plObj.Skill(SkillParry)
		persistedDone = plObj.GetFlag("pompa_done")
		return nil
	})
	if persistedStr != 34 || persistedParry != 19 || persistedDone != 1 {
		t.Fatalf("persistence mismatch: STR=%d parry=%d done=%d", persistedStr, persistedParry, persistedDone)
	}
}
