package game

import (
	"strings"
	"testing"
)

func TestDayNightLightAndRegionalWeather(t *testing.T) {
	w := newGenericTestWorld(t)
	w.Config.EnsureDomain("desert").Weather = []WeatherState{
		{Code: "clear", Desc: "bezchmurne niebo"},
		{Code: "sandstorm", Desc: "burza piaskowa", ExtraPhys: 10, ExtraMent: 8, ExtraThirst: 2},
	}
	w.Config.EnsureDomain("coast").Weather = []WeatherState{
		{Code: "clear", Desc: "lekki wiatr"},
		{Code: "fog", Desc: "gęsta mgła", ExtraPhys: 2, ExtraMent: 8},
	}

	trail := NewRoom("desert/szlak/km_005", nil)
	trail.WorldRef = w
	trail.BaseLight = 1
	trail.Inside = false
	trail.LitAtNight = false

	plaza := NewRoom("desert/miasto/plac", nil)
	plaza.WorldRef = w
	plaza.BaseLight = 1
	plaza.Inside = false
	plaza.LitAtNight = true

	// Morning daylight -> both lit
	w.SetGameHour(10)
	if trail.IsDark() || plaza.IsDark() {
		t.Fatalf("expected outdoor rooms to be lit during daytime")
	}

	// Deep night (hour 23) -> unlit trail is dark, lamp-lit city square stays lit
	w.SetGameHour(23)
	if !trail.IsDark() {
		t.Fatalf("expected unlit trail to be dark at night")
	}
	if plaza.IsDark() {
		t.Fatalf("expected LitAtNight plaza to stay lit at night")
	}

	// Player with ArcaneLight illuminates the dark trail at night
	p := NewPlayerSession(w, make(chan string, 16), make(chan string, 64))
	p.SetIdentity("Wedrowiec", "male")
	p.ArcaneLightTicks = 20
	trail.AddPlayer(p)
	if trail.IsDark() {
		t.Fatalf("expected player arcane light to illuminate dark night trail")
	}

	// Regional weather differs per domain & adds fatigue in sandstorm
	w.SetDomainWeather("desert", "sandstorm")
	w.SetDomainWeather("coast", "fog")
	if got := w.WeatherFor("desert").Code; got != "sandstorm" {
		t.Fatalf("expected desert weather sandstorm, got %q", got)
	}
	if got := w.WeatherFor("coast").Code; got != "fog" {
		t.Fatalf("expected coast weather fog, got %q", got)
	}

	trail.Props["virtual_route"] = "test"
	physStorm, _, _ := travelFatigueCost(p, trail, trail)
	w.SetDomainWeather("desert", "clear")
	physClear, _, _ := travelFatigueCost(p, trail, trail)
	if physStorm <= physClear {
		t.Fatalf("expected sandstorm travel fatigue (%d) > clear (%d)", physStorm, physClear)
	}

	outCh := p.outCh
	for len(outCh) > 0 {
		<-outCh
	}
	w.cmdTimeWeather(p)
	msg := <-outCh
	if !strings.Contains(strings.ToLower(msg), "noc") {
		t.Fatalf("expected night description in cmdTimeWeather, got: %q", msg)
	}
}
