package game

import (
	"goMud/internal/pl"
	"goMud/internal/vm"
	"strings"
	"testing"
)

func TestThreeWayCurrencyExchangeCurvedRouteAndDomainAlert(t *testing.T) {
	mudlib := t.TempDir()
	dataDir := t.TempDir()

	writeFixture(t, mudlib, "world.gms", `
func Init() {
	world.SetStartingRoom("hub/plac")
	world.RegisterCurrency("miedz", "miedziaki", 1, ["miedz", "miedziaki"])
	world.RegisterCoin("miedziaki", "miedz", 1, 2, "Miedziana moneta.",
		["miedziak", "miedziaka", "miedziakowi", "miedziaka", "miedziakiem", "miedziaku"],
		["miedziaki", "miedziaków", "miedziakom", "miedziaki", "miedziakami", "miedziakach"],
		"", "", "PL_MESKI_NOS_ZYW", ["miedziak", "miedziaki"])

	world.RegisterCurrency("srebro", "srebrniki", 4, ["srebro", "srebrniki"])
	world.RegisterCoin("grzywny", "srebro", 12, 4, "Srebrna grzywna.",
		["grzywna", "grzywny", "grzywnie", "grzywnę", "grzywną", "grzywnie"],
		["grzywny", "grzywien", "grzywnom", "grzywny", "grzywnami", "grzywnach"],
		"srebrny", "srebrni", "PL_ZENSKI", ["grzywna", "grzywny"])
	world.RegisterCoin("srebrniki", "srebro", 1, 3, "Srebrny grosz.",
		["srebrnik", "srebrnika", "srebrnikowi", "srebrnika", "srebrnikiem", "srebrniku"],
		["srebrniki", "srebrników", "srebrnikom", "srebrniki", "srebrnikami", "srebrnikach"],
		"", "", "PL_MESKI_NOS_ZYW", ["srebrnik", "srebrniki"])

	world.RegisterCurrency("talary", "talary cesarskie", 2, ["talary", "talar"])
	world.RegisterCoin("dukaty", "talary", 40, 4, "Złoty dukat.",
		["dukat", "dukata", "dukatowi", "dukata", "dukatem", "dukacie"],
		["dukaty", "dukatów", "dukatom", "dukaty", "dukatami", "dukatach"],
		"złoty", "złoci", "PL_MESKI_NOS_ZYW", ["dukat", "dukaty"])
	world.RegisterCoin("talary", "talary", 4, 3, "Talar cesarski.",
		["talar", "talara", "talarowi", "talara", "talarem", "talarze"],
		["talary", "talarów", "talarom", "talary", "talarami", "talarach"],
		"", "", "PL_MESKI_NOS_ZYW", ["talar", "talary"])
	world.RegisterCoin("szelagi", "talary", 1, 2, "Drobny szeląg.",
		["szeląg", "szeląga", "szelągowi", "szeląga", "szelągiem", "szelągu"],
		["szelągi", "szelągów", "szelągom", "szelągi", "szelągami", "szelągach"],
		"", "", "PL_MESKI_NOS_ZYW", ["szelag", "szelagi"])

	world.SetDefaultCurrency("miedz")
	world.SetDomainAlertRule("citadel", "city_alert", "/dzicz/", "",
		"Rozlega się dźwięk rogu — straż miejska podnosi alarm!",
		"Huk wystrzału ściąga uwagę straży miejskiej!",
		"Magiczne wyładowanie uruchamia alarm w cytadeli!", true)
}
func Preload() {
	world.Preload("hub/plac")
	world.Preload("citadel/miasto/brama")
	world.LoadRoute("citadel/szlak/trakt.yaml")
	world.RegisterTransport("citadel/szlak/woz")
}
`)
	writeFixture(t, mudlib, "hub/plac.gms", `
func Init() {
	room.SetShort("Zaułek Kantoru")
	room.SetLong("Cienisty zaułek z kantorem wymiany monet.")
	room.EnableExchange("Bankier", ["miedz", "srebro", "talary"])
	room.AddExit("wschod", "citadel/szlak/km_005")
}
`)
	writeFixture(t, mudlib, "citadel/postoj.gms", `
func Init() {
	room.SetShort("Zajazd na Rozdrożu")
	room.SetLong("Zajazd w połowie drogi.")
}
`)
	writeFixture(t, mudlib, "citadel/miasto/brama.gms", `
var straznik = nil
func Init() {
	room.SetShort("Brama Cytadeli")
	room.SetLong("Kamienny posterunek bramy.")
	room.SetInside(true)
	room.AddExit("polnocny-zachod", "citadel/szlak/km_030")
	self.Reset()
}
func Reset() {
	if straznik == nil || !straznik.IsAlive() {
		straznik = world.SpawnNPC("citadel/miasto/straznik", room)
	}
}
`)
	writeFixture(t, mudlib, "citadel/miasto/straznik.gms", `
func Init() {
	npc.SetShort(
		["strażnik bramy", "strażnika bramy", "strażnikowi bramy", "strażnika bramy", "strażnikiem bramy", "strażniku bramy"],
		["strażnicy bramy", "strażników bramy", "strażnikom bramy", "strażników bramy", "strażnikami bramy", "strażnikach bramy"],
		"PL_MESKI_OS"
	)
	npc.SetName(
		["strażnik", "strażnika", "strażnikowi", "strażnika", "strażnikiem", "strażniku"],
		["strażnicy", "strażników", "strażnikom", "strażników", "strażnikami", "strażnikach"],
		"PL_MESKI_OS"
	)
	npc.SetLong("Czujny strażnik w kolczudze.")
	npc.SetStats([30, 30, 30, 30, 30, 30])
}
`)
	writeFixture(t, mudlib, "citadel/szlak/trakt.yaml", `
id: trakt_cytadeli
seed: 77
km_per_room: 5
forward_dir: wschod
backward_dir: zachod
start_room: hub/plac
start_label: "Kantor"
end_room: citadel/miasto/brama
end_label: "Cytadela"
landmarks_by_km:
  15: citadel/postoj
segments:
  - name: "Trakt Królewski"
    window_view: "Za oknem widać szerokie pola i sady."
    prefix: "citadel/szlak/km_"
    count: 6
    dirs: ["wschod", "poludniowy-wschod", "poludnie", "wschod", "poludniowy-wschod", "poludniowy-wschod"]
    shorts: ["Trakt Królewski"]
    openings: ["Kamienna droga wije się na wschód i południe."]
`)
	writeFixture(t, mudlib, "citadel/szlak/woz.gms", `
func Init() {
	transport.SetName(
		["powóz", "powozu", "powozowi", "powóz", "powozem", "powozie"],
		["powozy", "powozów", "powozom", "powozy", "powozami", "powozach"],
		"PL_MESKI_NOS_NZYW"
	)
	transport.SetDriverTitle("Woźnica")
	transport.SetFare(20)
	transport.SetCurrency("miedz")
	transport.SetAltFare("talary", 12)
	transport.SetMode("pingpong")
	transport.AddStop("hub/plac", "Zaułek Kantoru", 4, 1)
	transport.AddVirtualRoute("trakt_cytadeli", 2, 1)
	transport.MarkStop("citadel/postoj", "Zajazd na Rozdrożu", 3)
	transport.AddStop("citadel/miasto/brama", "Brama Cytadeli", 4, 1)
	room.SetShort("Wnętrze powozu")
	room.SetLong("Wygodne ławy wewnątrz powozu.")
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

	// Verify multi-denomination formatting & quote invariants
	if got := w.Currencies.FormatExactCurrency("talary", 45, pl.MIA); got != "1 złoty dukat, 1 talar, 1 szeląg" {
		t.Fatalf("unexpected talary split for 45 szelagi: %q", got)
	}
	cMiedz, _ := w.Currencies.CoinByID("miedziaki")
	cSzelag, _ := w.Currencies.CoinByID("szelagi")
	qOut, rate := QuoteExchange(w.Currencies, cMiedz, cSzelag, 100, 100)
	if rate > 0.49 || qOut >= 25 {
		t.Fatalf("expected broker rate <= 0.48 (<=24 szelagi for 100 miedziaki), got %d (rate=%.2f)", qOut, rate)
	}

	p := connectTestClient(t, w)
	p.send("Podroznik")
	p.waitFor("Nowa postać")
	p.send("pass123")
	p.waitFor("Wybierz płeć")
	p.send("k")
	p.waitFor("Zaułek Kantoru")

	// 1. Verify 3-way exchange quotes & exchanging miedziaki -> talary
	p.send("kurs")
	kursOut := p.waitFor("talary cesarskie")
	if !strings.Contains(kursOut, "srebrniki <-> talary cesarskie") {
		t.Errorf("expected 3-way exchange rates in kurs output, got:\n%s", kursOut)
	}
	p.send("wymien 80 miedziakow na talary")
	p.waitFor("talar")

	var talarBal int
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		talarBal = w.Players["podroznik"].GetCurrency("talary")
		return nil
	})
	if talarBal <= 0 {
		t.Fatalf("expected positive talary balance after exchange, got %d", talarBal)
	}

	// 2. Walk curved trail & back using exact reverse exits
	for _, dir := range []string{"e", "e", "se", "s", "e", "se", "se"} {
		p.send(dir)
	}
	p.waitFor("Brama Cytadeli")
	for _, dir := range []string{"nw", "nw", "w", "n", "nw", "w", "w"} {
		p.send(dir)
	}
	p.waitFor("Zaułek Kantoru")

	// 3. Test 3-stop transport + SanityLoss + declarative domain alert flag
	p.send("wsiadz")
	p.waitFor("Wnętrze powozu")
	for i := 0; i < 11; i++ {
		_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
			w.Tick()
			return nil
		})
	}
	p.waitFor("Zajazd na Rozdrożu! Można wysiadać!")
	p.waitFor("Brama Cytadeli! Można wysiadać!")
	p.send("wysiadz")
	p.waitFor("Brama Cytadeli")

	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		w.Players["podroznik"].AddSanityLoss(400)
		return nil
	})
	p.send("stan")
	stanOut := p.waitFor("Poczytalność")
	if !strings.Contains(stanOut, "roztrzęsiona") {
		t.Errorf("expected feminine descriptive sanity 'roztrzęsiona', got:\n%s", stanOut)
	}

	p.send("zabij straznika")
	p.waitFor("straż miejska podnosi alarm")
	var alertVal int
	_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
		alertVal = w.Players["podroznik"].GetFlag("city_alert")
		return nil
	})
	if alertVal < 2 {
		t.Fatalf("expected city_alert >= 2 after attacking guard in citadel, got %d", alertVal)
	}
}
