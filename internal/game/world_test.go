package game

import (
	"goMud/internal/vm"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFixture(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func buildTestWorld(t *testing.T) (*World, *vm.VirtualMachine) {
	t.Helper()
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("rooms/plac")
}
func Preload() {
	world.Preload("rooms/plac")
	world.Preload("rooms/warsztat")
	world.Preload("rooms/magazyn")
	world.Preload("rooms/knajpa")
	world.Preload("rooms/poczta")
	world.Preload("rooms/piwnica")
}
`)

	writeFixture(t, mudlib, "items/flara.gms", `
func Init() {
	item.SetName(["flara", "flary", "flarze", "flarę", "flarą", "flarze"],
	             ["flary", "flar", "flarom", "flary", "flarami", "flarach"], "PL_ZENSKI")
	item.AddAdjective("czerwony", "czerwoni")
	item.SetLong("Przedwojenna flara wojskowa.")
	item.SetTorch(60, 2)
	item.SetValue(90)
	item.SetWeight(350)
	item.SetVolume(300)
}
`)

	writeFixture(t, mudlib, "items/maczeta.gms", `
func Init() {
	item.SetName(["maczeta", "maczety", "maczecie", "maczetę", "maczetą", "maczecie"],
	             ["maczety", "maczet", "maczetom", "maczety", "maczetami", "maczetach"], "PL_ZENSKI")
	item.AddAdjective("zardzewiały", "zardzewiali")
	item.SetLong("Ciężka maczeta wykuta z resoru.")
	item.SetWeapon(24, 30, "sword", 1, 1)
	item.SetValue(60)
	item.SetWeight(1400)
	item.SetVolume(280)
}
`)

	writeFixture(t, mudlib, "items/skrzynia.gms", `
func Init() {
	item.SetName(["skrzynia", "skrzyni", "skrzyni", "skrzynię", "skrzynią", "skrzyni"],
	             ["skrzynie", "skrzyń", "skrzyniom", "skrzynie", "skrzyniami", "skrzyniach"], "PL_ZENSKI")
	item.AddAdjective("wojskowy", "wojskowi")
	item.SetLong("Oliwkowa skrzynia wojskowa.")
	item.SetContainer(true, 100000, 100000)
	item.SetNoGet(true)
	item.SetWeight(45000)
}
`)

	writeFixture(t, mudlib, "npcs/szczur.gms", `
func Init() {
	npc.SetCreature()
	npc.SetRace(["szczur", "szczura", "szczurowi", "szczura", "szczurem", "szczurze"],
	            ["szczury", "szczurów", "szczurom", "szczury", "szczurami", "szczurach"], "PL_MESKI_NOS_ZYW")
	npc.AddAdjective("wielki", "wielcy")
	npc.SetLong("Wielki zmutowany szczur.")
	npc.SetStats([10, 10, 6, 5, 5, 5])
	npc.SetSkill("defence", 5)
	npc.SetAttackUnarmed(0, 10, 8, 4, 100, "zębami")
	npc.SetHitLocUnarmed(0, [2, 2, 2], 100, "grzbiet")
	npc.SetChatTime(1)
	npc.AddChat("Pisk!")
	npc.SetActTime(1)
	npc.AddAct("emote węszy przy ziemi.")
	npc.AddAsk(["osada", "ruiny"], "Pisk o ruinach!")
	npc.SetDefaultAnswer("Szczur tylko piszczy.")
	npc.AddMoney(35)
	npc.AddItem("items/flara")
}
`)

	writeFixture(t, mudlib, "rooms/plac.gms", `
var przeszukane = false

func Init() {
	room.SetShort("Plac osady")
	room.SetLong("Centralny plac z pompą i stertą złomu.")
	room.AddItem(["pompe", "zbiornik"], "Stara pompa z wodą.")
	room.AddCmdItem(["tablice", "ogloszenia"], ["czytaj", "przeczytaj"], "OGLOSZENIA OSADY")
	room.AddCmdItem(["zlom", "wraki"], ["przeszukaj", "szukaj"], "Przeszukaj")
	room.EnableWaterSource(["ze zbiornika", "z pompy"])
	room.AddExit("zachod", "rooms/warsztat")
	room.AddExit("wschod", "rooms/knajpa")
	room.AddExit("poludniowy-wschod", "rooms/poczta")
	room.AddExit("dol", "rooms/piwnica")
}

func Reset() {
	przeszukane = false
}

func DrinkEffect(place string) {
	player.Send("Pijesz chłodną wodę z pompy (" + place + ").")
	room.SayExcept(player, player.NameCase("MIA") + " pije z pompy.")
}

func Przeszukaj() {
	if przeszukane {
		player.Send("Nic już tu nie ma.")
		return
	}
	przeszukane = true
	f := world.CloneItem("items/flara")
	if !player.GiveItem(f) {
		room.AddObject(f)
	}
	player.Send("Znalazłeś przedwojenną flarę!")
}
`)

	writeFixture(t, mudlib, "rooms/warsztat.gms", `
func Init() {
	room.SetShort("Warsztat U Śruby")
	room.SetLong("Garaż pełen sprzętu.")
	room.SetInside(true)
	room.EnableShop("rooms/magazyn", 100, 50)
	room.AddCmdItem(["tabliczke"], ["czytaj", "przeczytaj"], "Sign")
	room.AddExit("wschod", "rooms/plac")
	room.AddExit("zachod", "rooms/magazyn")
}

func Sign() string {
	return room.StandardShopSign()
}
`)

	writeFixture(t, mudlib, "rooms/magazyn.gms", `
func Init() {
	room.SetShort("Magazyn warsztatu")
	room.SetLong("Zaplecze warsztatu.")
	room.SetInside(true)
	room.AddExit("wschod", "rooms/warsztat")
	self.Reset()
}

func Reset() {
	room.EnsureStock("items/maczeta", 2)
	room.EnsureStock("items/flara", 2)
}

func OnEnter() {
	if !player.IsWizard() {
		player.Send("Śruba wyprasza cię z zaplecza!")
		player.MoveTo("rooms/warsztat")
	}
}
`)

	writeFixture(t, mudlib, "rooms/knajpa.gms", `
func Init() {
	room.SetShort("Knajpa Pod Zardzewiałym Tłokiem")
	room.SetLong("Zadymiona knajpa.")
	room.SetInside(true)
	room.EnablePub()
	room.AddDrink("bimbru", "bimber", "szklankę bimbru", "mocnego bimbru", [["pustynny", "pustynni"]], 18, 100, 2, 120, 40, "PL_MESKI_NOS_NZYW", "Wojskowa manierka.")
	room.AddFood("stek", [["pieczony", "pieczeni"]], 320, 35, "PL_MESKI_NOS_ZYW", "talerz ze stekiem")
	room.AddTakeawayFood(
		["racja", "racji", "racji", "rację", "racją", "racji"],
		["racje", "racji", "racjom", "racje", "racjami", "racjach"],
		[["wojskowy", "wojskowi"]], 350, 60, "Wojskowa racja żywnościowa.", "PL_ZENSKI")
	room.AddCmdItem(["menu"], ["czytaj", "przeczytaj"], "Menu")
	room.AddExit("zachod", "rooms/plac")
}

func Menu() string {
	return "MENU KNAJPY: stek, bimber, racja"
}
`)

	writeFixture(t, mudlib, "rooms/poczta.gms", `
func Init() {
	room.SetShort("Poczta kurierska")
	room.SetLong("Barak poczty kurierskiej.")
	room.SetInside(true)
	room.EnablePostOffice()
	room.AddExit("polnocny-zachod", "rooms/plac")
}
`)

	writeFixture(t, mudlib, "rooms/piwnica.gms", `
var potwor = nil
var skrzynia = nil

func Init() {
	room.SetShort("Ciemna piwnica")
	room.SetLong("Podziemny schron ze skrzynią.")
	room.SetInside(true)
	room.SetLight(0)
	room.AddExit("gora", "rooms/plac")
	self.Reset()
}

func Reset() {
	if potwor == nil || !potwor.IsAlive() {
		potwor = world.SpawnNPC("npcs/szczur", room)
	}
	if skrzynia == nil {
		skrzynia = world.CloneItem("items/skrzynia")
		room.AddObject(skrzynia)
	}
	if !skrzynia.Present("maczeta") {
		m := world.CloneItem("items/maczeta")
		skrzynia.AddObject(m)
	}
}
`)

	machine := vm.NewVirtualMachine()
	w, err := NewWorld(mudlib, dataDir, "rooms/plac", 900, machine)
	if err != nil {
		t.Fatalf("NewWorld failed: %v", err)
	}
	t.Cleanup(func() {
		w.Stop()
		machine.Stop()
	})
	return w, machine
}

type testClient struct {
	t   *testing.T
	in  chan string
	out chan string
}

func connectTestClient(t *testing.T, w *World) *testClient {
	t.Helper()
	in := make(chan string, 64)
	out := make(chan string, 256)
	w.AttachSession(in, out)
	tc := &testClient{t: t, in: in, out: out}
	tc.waitFor("Podaj imię")
	return tc
}

func (c *testClient) send(cmd string) {
	c.in <- cmd
}

func (c *testClient) waitFor(substr string) string {
	c.t.Helper()
	var collected []string
	deadline := time.After(3 * time.Second)
	for {
		select {
		case msg, ok := <-c.out:
			if !ok {
				c.t.Fatalf("output channel closed while waiting for %q (got: %v)", substr, collected)
			}
			collected = append(collected, msg)
			if strings.Contains(msg, substr) {
				return msg
			}
		case <-deadline:
			c.t.Fatalf("timed out waiting for %q; collected:\n%s", substr, strings.Join(collected, "\n---\n"))
		}
	}
}

func (c *testClient) register(name, pass, gender string) {
	c.send(name)
	c.waitFor("Nowa postać")
	c.send(pass)
	c.waitFor("Wybierz płeć")
	c.send(gender)
	c.waitFor("Witaj w świecie gry")
	c.waitFor("Plac osady")
}

func TestWorldFullFeatureParity(t *testing.T) {
	w, _ := buildTestWorld(t)

	// 1. Register two players (multi-player)
	p1 := connectTestClient(t, w)
	p1.register("Marek", "sekret123", "m")

	p2 := connectTestClient(t, w)
	p2.register("Ania", "haslo456", "k")

	// Player 1 sees Player 2 arrive as stranger until Player 2 introduces herself
	p1.waitFor("Nieznajoma kobieta przychodzi")
	p2.send("przedstaw sie")
	p1.waitFor("Nieznajoma kobieta przedstawia ci się jako Ania.")
	p2.send("mow Cześć na szlaku!")
	p1.waitFor("Ania mówi: Cześć na szlaku!")

	// 2. Static & dynamic room cmd_items + water pump DrinkEffect
	p1.send("czytaj tablice")
	p1.waitFor("OGLOSZENIA OSADY")

	p1.send("napij się z pompy")
	p1.waitFor("Pijesz chłodną wodę z pompy")
	// Already completely quenched (800 + 300 -> 1000): second drink must be refused!
	p1.send("napij się z pompy")
	p1.waitFor("nie zmieścisz ani kropli więcej")

	// Search scrapyard -> gets flare; second search -> empty; Reset -> refills
	p1.send("przeszukaj zlom")
	p1.waitFor("Znalazłeś przedwojenną flarę!")
	p1.send("przeszukaj zlom")
	p1.waitFor("Nic już tu nie ma.")

	// 3. Shop & Store Room ejection
	p1.send("zachod")
	p1.waitFor("Warsztat U Śruby")
	p1.send("czytaj tabliczke")
	p1.waitFor("ZASADY HANDLU W SKLEPIE")
	p1.send("przejrzyj")
	p1.waitFor("Zardzewiała maczeta")
	p1.send("kup zardzewiala maczete")
	p1.waitFor("Kupujesz zardzewiałą maczetę")
	p1.send("wycen flare")
	p1.waitFor("Mogę za to zapłacić 45 monet")
	p1.send("sprzedaj flare")
	p1.waitFor("Sprzedajesz czerwoną flarę za 45 monet")
	// Buy it back after verifying sell+buy loop
	p1.send("kup czerwona flare")
	p1.waitFor("Kupujesz czerwoną flarę za 90 monet")

	// Attempt to enter magazyn -> ejected back to warsztat
	p1.send("zachod")
	p1.waitFor("Śruba wyprasza cię z zaplecza!")
	p1.waitFor("Warsztat U Śruby")

	// Wield weapon
	p1.send("dobadz maczety")
	p1.waitFor("Dobywasz zardzewiałej maczety")

	// 4. Pub (on-site + takeaway + refill vessel at pump)
	p1.send("wschod")
	p1.waitFor("Plac osady")
	p1.send("wschod")
	p1.waitFor("Knajpa Pod Zardzewiałym Tłokiem")
	p1.send("czytaj menu")
	p1.waitFor("MENU KNAJPY")
	p1.send("zamow stek")
	p1.waitFor("talerz ze stekiem")
	p1.send("kup racje")
	p1.waitFor("Kupujesz na wynos wojskową rację")
	// Already completely full after steak (800 + 280 -> 1000): cannot eat ration OR order another steak!
	p1.send("zjedz wojskowa racje")
	p1.waitFor("nie przełkniesz ani kęsa więcej")
	p1.send("zamow stek")
	p1.waitFor("nie przełkniesz ani kęsa więcej")
	// Once hungry again, eating the takeaway ration works (was not consumed when full)
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		w.Players["marek"].Hunger = 500
		return nil
	})
	p1.send("zjedz wojskowa racje")
	p1.waitFor("Zjadasz wojskową rację")

	// 5. Courier Mail between P1 and P2
	p1.send("zachod")
	p1.waitFor("Plac osady")
	p1.send("se")
	p1.waitFor("Poczta kurierska")
	p1.send("napisz Ania")
	p1.waitFor("Podaj temat")
	p1.send("Spotkanie na placu")
	p1.waitFor("Wpisz treść")
	p1.send("Czekam przy bramie.")
	p1.send(".")
	p1.waitFor("został nadany pocztą kurierską")

	// P2 gets live notification, walks to post office, lists, reads, deletes
	p2.waitFor("NOWA wiadomość")
	p2.send("se")
	p2.waitFor("Poczta kurierska")
	p2.send("listy")
	p2.waitFor("Spotkanie na placu")
	p2.send("przeczytaj 1")
	p2.waitFor("Czekam przy bramie.")
	p2.send("usun 1")
	p2.waitFor("Usunięto list nr 1")

	// 6. Darkness + Light Source (Flara) + Container (Skrzynia) + NPC Ask + Combat + Loot + Respawn
	p1.send("nw")
	p1.waitFor("Plac osady")
	p1.send("dol")
	p1.waitFor("Jest tu całkowicie ciemno")

	// Light the flare -> room becomes visible!
	p1.send("zapal czerwona flare")
	p1.waitFor("Zapalasz czerwoną flarę")
	p1.waitFor("Ciemna piwnica")

	// Container NO_GET + open + take from container
	p1.send("wez wojskowa skrzynie")
	p1.waitFor("Nie możesz podnieść")
	p1.send("otworz wojskowa skrzynie")
	p1.waitFor("Otwierasz wojskową skrzynię")
	p1.send("obejrzyj skrzynie")
	p1.waitFor("zardzewiałą maczetę")
	p1.send("wez maczete z skrzyni")
	p1.waitFor("Wyjmujesz zardzewiałą maczetę z wojskowej skrzyni")

	// Ask NPC
	p1.send("zapytaj wielkiego szczura o osada")
	p1.waitFor("Pisk o ruinach!")

	// Fight NPC until death (trigger combat ticks directly to avoid waiting wall-clock seconds)
	p1.send("zabij wielkiego szczura")
	p1.waitFor("Rzucasz się na wielkiego szczura!")

	for i := 0; i < 20; i++ {
		_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
			w.Tick()
			return nil
		})
	}
	p1.waitFor("Pokonujesz wielkiego szczura!")

	// Loot corpse (physical coin stack inside corpse)
	p1.send("wez wszystko z zwlok")
	p1.waitFor("wiele monet")

	// Reset room -> respawns NPC and refills chest!
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		w.ResetAllRooms()
		return nil
	})
	p1.send("spojrz")
	p1.waitFor("Wielki szczur znajduje się tutaj.")

	// 7. Save, disconnect, reconnect with password and verify persistence
	p1.send("zapisz")
	p1.waitFor("Postać została zapisana.")
	p1.send("zakoncz")
	p1.waitFor("Do zobaczenia")

	p1Re := connectTestClient(t, w)
	p1Re.send("Marek")
	p1Re.waitFor("Podaj hasło")
	p1Re.send("sekret123")
	p1Re.waitFor("Witaj w świecie gry, Marek!")
	p1Re.send("ekwipunek")
	p1Re.waitFor("Zardzewiała maczeta")
}

func TestWorldLoadDomainAndNestedAreaPaths(t *testing.T) {
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("dom/miasto/osada/brama")
}
func Preload() {
	ok1 := world.LoadDomain("dom")
	// Idempotent second load
	ok2 := world.LoadDomain("dom")
	// Broken domain must be skipped gracefully without crashing world startup
	bad := world.LoadDomain("broken")
	if !ok1 || !ok2 || bad {
		world.Preload("should/not/run")
	}
}
`)
	writeFixture(t, mudlib, "broken/domain.gms", `func Init( {`)
	writeFixture(t, mudlib, "dom/domain.gms", `
func Init() {}
func Preload() {
	world.Preload("dom/miasto/osada/brama")
}
`)
	writeFixture(t, mudlib, "dom/sprzet/flara.gms", `
func Init() {
	item.SetName(["flara", "flary", "flarze", "flarę", "flarą", "flarze"],
	             ["flary", "flar", "flarom", "flary", "flarami", "flarach"], "PL_ZENSKI")
	item.SetLong("Jasna flara.")
	item.SetTorch(120, 2)
	item.SetValue(90)
}
`)
	writeFixture(t, mudlib, "dom/miasto/osada/straznik.gms", `
func Init() {
	npc.SetShort(["strażnik", "strażnika", "strażnikowi", "strażnika", "strażnikiem", "strażniku"],
	             ["strażnicy", "strażników", "strażnikom", "strażników", "strażnikami", "strażnikach"], "PL_MESKI_OS")
	npc.SetLong("Czujny strażnik.")
	npc.AddItem("dom/sprzet/flara")
}
`)
	writeFixture(t, mudlib, "dom/miasto/osada/brama.gms", `
var straznik = nil
func Init() {
	room.SetShort("Brama osady")
	room.SetLong("Brama osady.")
	room.AddExit("polnoc", "dom/miasto/droga/wjazd")
	self.Reset()
}
func Reset() {
	if straznik == nil || !straznik.IsAlive() {
		straznik = world.SpawnNPC("dom/miasto/osada/straznik", room)
	}
}
`)
	writeFixture(t, mudlib, "dom/miasto/droga/wjazd.gms", `
func Init() {
	room.SetShort("Trakt Północny")
	room.SetLong("Szeroki trakt.")
	room.AddExit("poludnie", "dom/miasto/osada/brama")
}
`)

	machine := vm.NewVirtualMachine()
	w, err := NewWorld(mudlib, dataDir, "", 900, machine)
	if err != nil {
		t.Fatalf("NewWorld with LoadDomain failed: %v", err)
	}
	defer func() {
		w.Stop()
		machine.Stop()
	}()

	if !w.LoadedDomains["dom"] {
		t.Fatal("expected domain 'dom' to be marked loaded")
	}
	if w.LoadedDomains["broken"] {
		t.Fatal("expected broken domain not to be marked loaded")
	}
	if _, ok := w.Rooms["dom/miasto/osada/brama"]; !ok {
		t.Fatal("expected dom/miasto/osada/brama to be preloaded by dom/domain.gms")
	}

	c := connectTestClient(t, w)
	c.send("Tester")
	c.waitFor("Nowa postać")
	c.send("pass123")
	c.waitFor("Wybierz płeć")
	c.send("m")
	c.waitFor("Brama osady")
	c.send("n")
	c.waitFor("Trakt Północny")
}
