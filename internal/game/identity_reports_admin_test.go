package game

import (
	"encoding/json"
	"goMud/internal/vm"
	"strings"
	"testing"
	"time"
)

const testChargenScript = `
var step = ""
var isMig = false
var gender = "male"

func adjs() array {
	return [
		["czarnowłosy", "czarnowłosi"],
		["czarnooki", "czarnoocy"],
		["rudowłosy", "rudowłosi"],
		["niski", "niscy"]
	]
}

func Start() {
	isMig = false
	step = "gender"
	player.Send("CHARGEN_GENDER")
}

func StartMigration(reason string) {
	isMig = true
	gender = player.Gender()
	step = "appearance"
	player.Send("CHARGEN_MIGRATION_" + reason)
}

func OnInput(line string) {
	var t = world.NormalizePL(line)
	if step == "gender" {
		if t == "k" {
			gender = "female"
		} else {
			gender = "male"
		}
		player.SetGender(gender)
		step = "appearance"
		player.Send("CHARGEN_APPEARANCE")
		return
	}
	if step == "appearance" {
		var list = self.adjs()
		var toks = world.Fields(t)
		if len(toks) < 2 {
			player.Send("CHARGEN_NEED_TWO")
			return
		}
		var i1 = int(toks[0]) - 1
		var i2 = int(toks[1]) - 1
		player.SetAppearance([list[i1], list[i2]])
		player.Send("APPEARANCE_OK: " + player.GetAppearanceDesc())
		if isMig {
			player.FinishChargen("")
			return
		}
		player.SetStats([30, 28, 32, 24, 24, 26])
		player.SetNeeds(800, 800)
		player.AddMoney(200)
		player.SetHomeRoom("dom/city/plac")
		player.FinishChargen("dom/city/plac")
	}
}
`

func writeIdentityFixture(t *testing.T, mudlib string) {
	t.Helper()
	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("dom/city/plac")
	world.SetChargenScript("chargen")
}
func Preload() {
	world.Preload("dom/city/plac")
	world.Preload("dom/city/gospoda")
	world.Preload("dom/city/sklep")
	world.Preload("dom/city/magazyn")
}
`)
	writeFixture(t, mudlib, "chargen.gms", testChargenScript)
	writeFixture(t, mudlib, "dom/city/plac.gms", `
func Init() {
	room.SetShort("Plac Centralny")
	room.SetLong("Szeroki plac.")
	room.AddExit("wschod", "dom/city/gospoda")
	room.AddExit("zachod", "dom/city/sklep")
	var box = world.CloneItem("dom/items/skrzynka")
	room.AddObject(box)
	world.SpawnNPC("dom/npc/straznik", room)
}
`)
	writeFixture(t, mudlib, "dom/city/gospoda.gms", `
func Init() {
	room.SetShort("Gospoda Testowa")
	room.SetLong("Ciepła gospoda.")
	room.EnablePub()
	room.AddFood("zupa", [["preriowy", "preriowi"], ["gorący", "gorący"]], 240, 20, "PL_ZENSKI", "gorącą miskę zupy preriowej")
	room.AddFood("polewka", [["gorący", "gorący"]], 200, 10, "PL_ZENSKI", "miskę gorącej polewki")
	room.AddDrink("kawy", "kawa", "kubek gorącej kawy", "mocnej kawy", [["gorący", "gorący"]], 0, 200, 2, 30, 5, "PL_ZENSKI", "Termos kawy.")
	room.AddExit("zachod", "dom/city/plac")
}
`)
	writeFixture(t, mudlib, "dom/city/sklep.gms", `
func Init() {
	room.SetShort("Sklep Testowy")
	room.SetLong("Sklep z wyposażeniem.")
	room.EnableShop("dom/city/magazyn", 100, 50)
	room.AddExit("wschod", "dom/city/plac")
}
`)
	writeFixture(t, mudlib, "dom/city/magazyn.gms", `
func Init() {
	room.SetShort("Magazyn")
	room.SetLong("Zaplecze.")
	room.EnsureStock("dom/items/latarnia", 2)
}
`)
	writeFixture(t, mudlib, "dom/items/skrzynka.gms", `
func Init() {
	item.SetName(["skrzynka", "skrzynki", "skrzynce", "skrzynkę", "skrzynką", "skrzynce"],
		["skrzynki", "skrzynek", "skrzynkom", "skrzynki", "skrzynkami", "skrzynkach"], "PL_ZENSKI")
	item.AddAdjective("mały", "mali")
	item.AddAdjective("metalowy", "metalowi")
	item.SetLong("Mała metalowa skrzynka.")
	item.SetValue(20)
	item.SetWeight(500)
}
`)
	writeFixture(t, mudlib, "dom/items/latarnia.gms", `
func Init() {
	item.SetName(["latarnia", "latarni", "latarni", "latarnię", "latarnią", "latarni"],
		["latarnie", "latarni", "latarniom", "latarnie", "latarniami", "latarniach"], "PL_ZENSKI")
	item.AddAdjective("naftowy", "naftowi")
	item.SetLong("Solidna latarnia naftowa.")
	item.SetValue(40)
	item.SetWeight(600)
}
`)
	writeFixture(t, mudlib, "dom/npc/straznik.gms", `
func Init() {
	npc.SetName(["strażnik", "strażnika", "strażnikowi", "strażnika", "strażnikiem", "strażniku"],
		["strażnicy", "strażników", "strażnikom", "strażników", "strażnikami", "strażnikach"], "PL_MESKI_OS")
	npc.SetLong("Uważny strażnik.")
}
`)
}

func TestChargenUnknownDescriptionsIntroduceRememberAndMigration(t *testing.T) {
	mudlib := t.TempDir()
	dataDir := t.TempDir()
	writeIdentityFixture(t, mudlib)

	machine := vm.NewVirtualMachine()
	w, err := NewWorld(mudlib, dataDir, "", 900, machine)
	if err != nil {
		t.Fatalf("NewWorld failed: %v", err)
	}
	defer func() {
		w.Stop()
		machine.Stop()
	}()

	// Connect Alice with GMCP channel to verify ECHO off/on & Room.Entities masking
	aIn := make(chan string, 32)
	aOut := make(chan string, 128)
	aGMCPIn := make(chan GMCPMessage, 16)
	aGMCPOut := make(chan GMCPMessage, 128)
	w.AttachSessionWithGMCP(aIn, aOut, aGMCPIn, aGMCPOut)
	alice := &testClient{t: t, in: aIn, out: aOut}
	aGMCPIn <- GMCPMessage{Control: GMCPControlEnable}

	alice.waitFor("Podaj imię")
	alice.send("Alicja")
	alice.waitFor("Nowa postać")

	// Verify GMCPControlEchoOff was sent before password prompt
	sawEchoOff := false
	deadline := time.After(2 * time.Second)
	for !sawEchoOff {
		select {
		case m := <-aGMCPOut:
			if m.Control == GMCPControlEchoOff {
				sawEchoOff = true
			}
		case <-deadline:
			t.Fatalf("expected GMCPControlEchoOff before password prompt")
		}
	}

	alice.send("haslo123")
	alice.waitFor("CHARGEN_GENDER")

	// Verify GMCPControlEchoOn was sent after password entry
	sawEchoOn := false
	deadline = time.After(2 * time.Second)
	for !sawEchoOn {
		select {
		case m := <-aGMCPOut:
			if m.Control == GMCPControlEchoOn {
				sawEchoOn = true
			}
		case <-deadline:
			t.Fatalf("expected GMCPControlEchoOn after password entry")
		}
	}

	alice.send("k")
	alice.waitFor("CHARGEN_APPEARANCE")
	alice.send("3 4") // rudowłosa niska kobieta
	alice.waitFor("APPEARANCE_OK: rudowłosa niska kobieta")
	alice.waitFor("Plac Centralny")

	// Connect Bob through mudlib chargen: czarnowłosy czarnooki mężczyzna
	bob := connectTestClient(t, w)
	bob.send("Bolek")
	bob.waitFor("Nowa postać")
	bob.send("pass123")
	bob.waitFor("CHARGEN_GENDER")
	bob.send("m")
	bob.waitFor("CHARGEN_APPEARANCE")
	bob.send("1 2")
	bob.waitFor("APPEARANCE_OK: czarnowłosy czarnooki mężczyzna")
	bob.waitFor("Plac Centralny")

	// Alice must see Bob by physical description (NOT "Bolek")!
	alice.waitFor("Czarnowłosy czarnooki mężczyzna przychodzi tutaj.")

	// Check GMCP Room.Entities for Alice shows unknown description, not "Bolek"
	var ent gmcpRoomEntities
	deadline = time.After(2 * time.Second)
	foundEnt := false
	for !foundEnt {
		select {
		case m := <-aGMCPOut:
			if m.Package == "Room.Entities" && strings.Contains(string(m.Data), "Czarnowłosy czarnooki mężczyzna") {
				_ = json.Unmarshal(m.Data, &ent)
				foundEnt = true
			}
		case <-deadline:
			t.Fatalf("expected GMCP Room.Entities with unknown physical description")
		}
	}
	if strings.Contains(ent.Players[0].Name, "Bolek") {
		t.Fatalf("GMCP Room.Entities leaked real username: %+v", ent.Players)
	}

	// Bob looks around -> sees Rudowłosa niska kobieta, NOT Alicja
	bob.send("spojrz")
	lookBob := bob.waitFor("Rudowłosa niska kobieta stoi tutaj.")
	if strings.Contains(lookBob, "Alicja") {
		t.Fatalf("room look leaked unintroduced username Alicja: %s", lookBob)
	}

	// Bob cannot inspect Alice by secret name before introduction, but CAN inspect by physical description
	bob.send("obejrzyj Alicja")
	bob.waitFor("Nie widzisz tu nic takiego.")
	bob.send("obejrzyj rudowlosa niska kobiete")
	inspBob := bob.waitFor("Rudowłosa niska kobieta")
	if strings.Contains(inspBob, "Alicja") {
		t.Fatalf("inspect leaked username Alicja: %s", inspBob)
	}

	// 'kto' hides unintroduced username
	bob.send("kto")
	whoOut := bob.waitFor("Rudowłosa niska kobieta")
	if strings.Contains(whoOut, "Alicja") {
		t.Fatalf("'kto' leaked unintroduced username Alicja: %s", whoOut)
	}

	// Bob cannot remember NPC or unintroduced player
	bob.send("zapamietaj straznika")
	bob.waitFor("wyłącznie innych graczy")
	bob.send("zapamietaj kobiete")
	bob.waitFor("musi się najpierw przedstawić")

	// Alice introduces herself -> Bob now sees "Alicja" in speech and look
	alice.send("przedstaw sie")
	alice.waitFor("Przedstawiasz się obecnym jako Alicja.")
	bob.waitFor("Rudowłosa niska kobieta przedstawia ci się jako Alicja.")

	alice.send("mow Hej!")
	bob.waitFor("Alicja mówi: Hej!")

	// Bob remembers Alice -> persists across relogin
	bob.send("zapamietaj Alicja")
	bob.waitFor("Zapamiętujesz Alicja.")
	bob.send("zapamietani")
	bob.waitFor("Alicja")

	// Bob disconnects and reconnects -> still knows Alice (remembered), while Alice forgets Bob (only session)
	bob.send("zakoncz")
	bob.waitFor("Do zobaczenia")

	bob2 := connectTestClient(t, w)
	bob2.send("Bolek")
	bob2.waitFor("Podaj hasło")
	bob2.send("pass123")
	bob2.waitFor("Alicja stoi tutaj.")

	// Test INT-based memory cap: set Bob's INT=12 (max 3), fill 3 slots, 4th rejected
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		b := w.Players["bolek"]
		b.Stats[StatINT] = 12
		b.Remembered = []string{"osoba1", "osoba2", "osoba3"}
		b.Introduced["alicja"] = true
		return nil
	})
	bob2.send("zapamietaj Alicja")
	bob2.waitFor("Nie zdołasz zapamiętać większej liczby osób")
	bob2.send("zapomnij osoba1")
	bob2.waitFor("Zapominasz Osoba1.")
	bob2.send("zapamietaj Alicja")
	bob2.waitFor("Zapamiętujesz Alicja.")

	// Legacy account without AppearanceAdjs must be forced through StartMigration("appearance") on first login
	salt, _ := generateSalt()
	if err := w.Accounts.Save(&SavedAccount{
		Username:     "Stary",
		PasswordSalt: salt,
		PasswordHash: hashPassword("oldpass", salt),
		Gender:       "male",
		RoomPath:     "dom/city/plac",
		Stats:        [6]int{25, 25, 25, 25, 25, 25},
		HP:           100,
		MaxHP:        100,
	}); err != nil {
		t.Fatalf("save legacy account failed: %v", err)
	}
	legacy := connectTestClient(t, w)
	legacy.send("Stary")
	legacy.waitFor("Podaj hasło")
	legacy.send("oldpass")
	legacy.waitFor("CHARGEN_MIGRATION_appearance")
	legacy.send("1 4")
	legacy.waitFor("APPEARANCE_OK: czarnowłosy niski mężczyzna")
	legacy.waitFor("Plac Centralny")
}

func TestPubDeclensionBugReportsAndAdminCLI(t *testing.T) {
	mudlib := t.TempDir()
	dataDir := t.TempDir()
	writeIdentityFixture(t, mudlib)

	machine := vm.NewVirtualMachine()
	w, err := NewWorld(mudlib, dataDir, "", 900, machine)
	if err != nil {
		t.Fatalf("NewWorld failed: %v", err)
	}
	defer func() {
		w.Stop()
		machine.Stop()
	}()

	// Create player Mareczek via chargen
	p := connectTestClient(t, w)
	p.send("Mareczek")
	p.waitFor("Nowa postać")
	p.send("pass123")
	p.waitFor("CHARGEN_GENDER")
	p.send("m")
	p.waitFor("CHARGEN_APPEARANCE")
	p.send("1 2")
	p.waitFor("Plac Centralny")

	// 1. Pub accusative / genitive / post-nominal adjective ordering
	p.send("e")
	p.waitFor("Gospoda Testowa")
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		w.Players["mareczek"].Hunger = 100
		w.Players["mareczek"].Thirst = 100
		return nil
	})
	p.send("zamow zupe")
	p.waitFor("Zamawiasz i zjadasz gorącą miskę zupy preriowej")
	p.send("zamow kawe")
	p.waitFor("Zamawiasz i wypijasz kubek gorącej kawy")
	p.send("kup kawe")
	p.waitFor("Kupujesz na wynos podróżny bukłak (kawa)")

	// 2. Shop post-nominal adjective ("kup latarnie naftowa")
	p.send("w")
	p.waitFor("Plac Centralny")
	p.send("w")
	p.waitFor("Sklep Testowy")
	p.send("kup latarnie naftowa")
	p.waitFor("Kupujesz naftową latarnię")

	// 3. Bug reports: room multi-line & item inline
	p.send("e")
	p.waitFor("Plac Centralny")

	p.send("zglos błąd w lokacji")
	p.waitFor("Zgłoszenie dotyczy: lokacja: Plac Centralny")
	p.send("Brak opisu studni na placu.")
	p.send(".")
	p.waitFor("Zgłoszenie #1 (Plac Centralny) zostało wysłane do skrzynki czarodziejów.")

	p.send("zglos błąd w małej metalowej skrzynce: nie da się jej otworzyć")
	p.waitFor("Zgłoszenie #2 (mała metalowa skrzynka) zostało wysłane do skrzynki czarodziejów.")

	// Non-wizard cannot view wizard inbox
	p.send("zgloszenia")
	p.waitFor("wyłącznie czarodzieje")

	// 4. Promote online player via service CLI function + live admin queue
	if _, err := SetPlayerWizardLevel(dataDir, "Mareczek", 1); err != nil {
		t.Fatalf("SetPlayerWizardLevel failed: %v", err)
	}
	wizards, err := ListWizards(dataDir)
	if err != nil || len(wizards) != 1 || wizards[0].Username != "Mareczek" || wizards[0].WizardLevel != 1 {
		t.Fatalf("unexpected ListWizards result: %+v, err=%v", wizards, err)
	}

	// Process live admin queue on VM tick -> online player promoted immediately
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		w.tickAdminQueue()
		return nil
	})
	p.waitFor("Zostałeś mianowany czarodziejem (poziom 1)")

	// Wizard inspects and closes reports
	p.send("zgloszenia")
	listOut := p.waitFor("mała metalowa skrzynka")
	if !strings.Contains(listOut, "#1 [OPEN]") || !strings.Contains(listOut, "#2 [OPEN]") {
		t.Fatalf("expected both open reports in list, got:\n%s", listOut)
	}
	p.send("zgloszenie 2")
	readOut := p.waitFor("dom/items/skrzynka")
	if !strings.Contains(readOut, "nie da się jej otworzyć") {
		t.Fatalf("expected report body in zgloszenie 2, got:\n%s", readOut)
	}
	p.send("zamknij_zgloszenie 2")
	p.waitFor("Zgłoszenie #2 zostało oznaczone jako rozwiązane.")

	// Verify SavePlayer preserves WizardLevel=1 (not overwritten back to 0)
	p.send("zapisz")
	p.waitFor("Postać została zapisana.")
	reloaded, err := w.Accounts.Load("Mareczek")
	if err != nil || reloaded.WizardLevel != 1 {
		t.Fatalf("expected WizardLevel=1 preserved after SavePlayer, got %+v err=%v", reloaded, err)
	}
}
