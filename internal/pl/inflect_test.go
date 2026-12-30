package pl

import "testing"

func TestInflectNounAndFlexibleAdjectiveOrder(t *testing.T) {
	// 1. Feminine pub nouns (zupa, kawa, polewka, konserwa, pieczeń)
	zupa := NewDescriptor()
	zupa.SetName(InflectNoun("zupa", Zenski))
	zupa.AddAdjective("gorący", "gorący")
	zupa.AddAdjective("preriowy", "preriowi")

	for _, q := range []string{"zupa", "zupy", "zupę", "zupe", "gorącą zupę", "zupę preriową", "goraca zupe preriowa"} {
		if !zupa.Matches(q) {
			t.Errorf("expected zupa descriptor to match %q", q)
		}
	}

	kawa := NewDescriptor()
	kawa.SetName(InflectNoun("kawa", Zenski))
	for _, q := range []string{"kawa", "kawy", "kawę", "kawe"} {
		if !kawa.Matches(q) {
			t.Errorf("expected kawa descriptor to match %q", q)
		}
	}

	polewka := NewDescriptor()
	polewka.SetName(InflectNoun("polewka", Zenski))
	for _, q := range []string{"polewka", "polewki", "polewkę", "polewke"} {
		if !polewka.Matches(q) {
			t.Errorf("expected polewka descriptor to match %q", q)
		}
	}

	pieczen := NewDescriptor()
	pieczen.SetName(InflectNoun("pieczeń", Zenski))
	for _, q := range []string{"pieczeń", "pieczen", "pieczeni"} {
		if !pieczen.Matches(q) {
			t.Errorf("expected pieczen descriptor to match %q", q)
		}
	}

	// 2. Masculine animate / inanimate (stek, szczur)
	stek := NewDescriptor()
	stek.SetName(InflectNoun("stek", MeskiNosZyw))
	stek.AddAdjective("pieczony", "pieczeni")
	for _, q := range []string{"stek", "steka", "pieczony stek", "pieczonego steka", "steka pieczonego"} {
		if !stek.Matches(q) {
			t.Errorf("expected stek descriptor to match %q", q)
		}
	}

	// 3. Shop item with post-nominal adjective (latarnia naftowa / latarnie naftowe)
	latarnia := NewDescriptor()
	latarnia.SetName(NewNounForms(
		[]string{"latarnia", "latarni", "latarni", "latarnię", "latarnią", "latarni"},
		[]string{"latarnie", "latarni", "latarniom", "latarnie", "latarniami", "latarniach"},
		Zenski,
	))
	latarnia.AddAdjective("naftowy", "naftowi")
	for _, q := range []string{"latarnię naftową", "naftową latarnię", "latarnie naftowa"} {
		if !latarnia.Matches(q) {
			t.Errorf("expected latarnia descriptor to match %q", q)
		}
	}
	if !latarnia.MatchesPluralQuery("latarnie naftowe") {
		t.Errorf("expected 'latarnie naftowe' to match plural query")
	}
}
