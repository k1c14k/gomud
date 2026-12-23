package pl

import "testing"

func TestDeclineAdjective(t *testing.T) {
	tests := []struct {
		mascSg string
		mascPl string
		gender Gender
		c      Case
		plural bool
		want   string
	}{
		{"czerwony", "czerwoni", Zenski, MIA, false, "czerwona"},
		{"czerwony", "czerwoni", Zenski, DOP, false, "czerwonej"},
		{"czerwony", "czerwoni", Zenski, BIE, false, "czerwoną"},
		{"czerwony", "czerwoni", MeskiNosNzyw, BIE, false, "czerwony"},
		{"czerwony", "czerwoni", MeskiOs, BIE, false, "czerwonego"},
		{"czerwony", "czerwoni", MeskiOs, MIA, true, "czerwoni"},
		{"czerwony", "czerwoni", Zenski, MIA, true, "czerwone"},
		{"ciezki", "ciezcy", Zenski, MIA, false, "ciezka"},
		{"ciezki", "ciezcy", Zenski, DOP, false, "ciezkiej"},
		{"ciezki", "ciezcy", MeskiOs, DOP, false, "ciezkiego"},
		{"ciezki", "ciezcy", MeskiOs, NAR, false, "ciezkim"},
		{"ciezki", "ciezcy", MeskiOs, MIA, true, "ciezcy"},
		{"ciezki", "ciezcy", NijakiNos, MIA, false, "ciezkie"},
		{"jednooki", "jednoocy", MeskiOs, BIE, false, "jednookiego"},
		{"zmutowany", "zmutowani", MeskiOs, CEL, false, "zmutowanemu"},
	}

	for _, tc := range tests {
		got := DeclineAdjective(tc.mascSg, tc.mascPl, tc.gender, tc.c, tc.plural)
		if got != tc.want {
			t.Errorf("DeclineAdjective(%q,%q,%v,%v,%v) = %q, want %q",
				tc.mascSg, tc.mascPl, tc.gender, tc.c, tc.plural, got, tc.want)
		}
	}
}

func TestDescriptorShortAndMatching(t *testing.T) {
	flara := NewDescriptor()
	flara.SetName(NewNounForms(
		[]string{"flara", "flary", "flarze", "flarę", "flarą", "flarze"},
		[]string{"flary", "flar", "flarom", "flary", "flarami", "flarach"},
		Zenski,
	))
	flara.AddAdjective("czerwony", "czerwoni")
	flara.AddAdjective("wojskowy", "wojskowi")

	if got := flara.ShortForm(MIA, false); got != "czerwona wojskowa flara" {
		t.Fatalf("ShortForm MIA = %q", got)
	}
	if got := flara.ShortForm(BIE, false); got != "czerwoną wojskową flarę" {
		t.Fatalf("ShortForm BIE = %q", got)
	}
	if got := flara.CapShort(MIA); got != "Czerwona wojskowa flara" {
		t.Fatalf("CapShort MIA = %q", got)
	}

	for _, q := range []string{
		"flara", "flare", "flarę", "flary",
		"czerwona flara", "czerwona flare", "czerwoną flarę",
		"wojskowa flare", "czerwona wojskowa flare", "wojskowa czerwona flara",
	} {
		if !flara.Matches(q) {
			t.Errorf("expected flara to match %q", q)
		}
	}
	if flara.Matches("maczeta") || flara.Matches("zielona flara") {
		t.Error("flara matched unrelated query")
	}
}

func TestOrdinalMatching(t *testing.T) {
	makeGanger := func(id string) struct {
		id   string
		desc *Descriptor
	} {
		d := NewDescriptor()
		d.SetShort(NewNounForms(
			[]string{"ganger z Hegemonii", "gangera z Hegemonii", "gangerowi z Hegemonii", "gangera z Hegemonii", "gangerem z Hegemonii", "gangerze z Hegemonii"},
			[]string{"gangerzy z Hegemonii", "gangerów z Hegemonii", "gangerom z Hegemonii", "gangerów z Hegemonii", "gangerami z Hegemonii", "gangerach z Hegemonii"},
			MeskiOs,
		))
		d.AddName(NewNounForms(
			[]string{"ganger", "gangera", "gangerowi", "gangera", "gangerem", "gangerze"},
			[]string{"gangerzy", "gangerów", "gangerom", "gangerów", "gangerami", "gangerach"},
			MeskiOs,
		))
		d.AddAdjective("brutalny", "brutalni")
		return struct {
			id   string
			desc *Descriptor
		}{id: id, desc: d}
	}

	list := []struct {
		id   string
		desc *Descriptor
	}{makeGanger("g1"), makeGanger("g2")}

	got, ok := MatchFromList(list, func(x struct {
		id   string
		desc *Descriptor
	}) *Descriptor {
		return x.desc
	}, "drugiego brutalnego gangera")
	if !ok || got.id != "g2" {
		t.Fatalf("expected g2 for 'drugiego brutalnego gangera', got %+v ok=%v", got, ok)
	}

	got2, ok2 := MatchFromList(list, func(x struct {
		id   string
		desc *Descriptor
	}) *Descriptor {
		return x.desc
	}, "2. ganger z Hegemonii")
	if !ok2 || got2.id != "g2" {
		t.Fatalf("expected g2 for '2. ganger z Hegemonii', got %+v ok=%v", got2, ok2)
	}
}
