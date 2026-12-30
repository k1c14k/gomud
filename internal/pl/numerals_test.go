package pl

import "testing"

func TestPolishNumeralsAndCountedFormatting(t *testing.T) {
	sprezyna := NewDescriptor()
	sprezyna.SetName(NewNounForms(
		[]string{"sprężyna", "sprężyny", "sprężynie", "sprężynę", "sprężyną", "sprężynie"},
		[]string{"sprężyny", "sprężyn", "sprężynom", "sprężyny", "sprężynami", "sprężynach"},
		Zenski,
	))
	sprezyna.AddAdjective("zardzewiały", "zardzewiali")
	sprezyna.AddAdjective("stalowy", "stalowi")

	cases := []struct {
		count    int
		c        Case
		maxQuick int
		cap      bool
		want     string
	}{
		{1, MIA, 12, true, "Zardzewiała stalowa sprężyna"},
		{2, MIA, 12, true, "Dwie zardzewiałe stalowe sprężyny"},
		{4, MIA, 12, true, "Cztery zardzewiałe stalowe sprężyny"},
		{5, MIA, 12, true, "Pięć zardzewiałych stalowych sprężyn"},
		{12, BIE, 12, false, "dwanaście zardzewiałych stalowych sprężyn"},
		{13, MIA, 12, true, "Wiele zardzewiałych stalowych sprężyn"},
		{200, BIE, 12, false, "wiele zardzewiałych stalowych sprężyn"},
	}
	for _, tc := range cases {
		if got := FormatCounted(sprezyna, tc.count, tc.c, tc.maxQuick, tc.cap); got != tc.want {
			t.Errorf("FormatCounted(%d, %v) = %q, want %q", tc.count, tc.c, got, tc.want)
		}
	}

	moneta := NewDescriptor()
	moneta.SetName(NewNounForms(
		[]string{"moneta", "monety", "monecie", "monetę", "monetą", "monecie"},
		[]string{"monety", "monet", "monetom", "monety", "monetami", "monetach"},
		Zenski,
	))
	if got := FormatCounted(moneta, 2, MIA, 12, true); got != "Dwie monety" {
		t.Errorf("got %q, want %q", got, "Dwie monety")
	}
	if got := FormatCounted(moneta, 200, MIA, MaxQuickCount(24), true); got != "Wiele monet" {
		t.Errorf("got %q, want %q", got, "Wiele monet")
	}

	// Plural query matching: "sprezyny" -> all 4, "sprezyne" -> 1, "3 sprezyny" -> ExactQty=3
	list := []*Descriptor{sprezyna, sprezyna, sprezyna, sprezyna}
	selAll := MatchManyFromList(list, func(d *Descriptor) *Descriptor { return d }, "sprezyny")
	if !selAll.IsPlural || len(selAll.Items) != 4 {
		t.Errorf("expected 'sprezyny' to match all 4 as plural, got %+v", selAll)
	}
	selOne := MatchManyFromList(list, func(d *Descriptor) *Descriptor { return d }, "sprezyne")
	if selOne.IsPlural || len(selOne.Items) != 1 {
		t.Errorf("expected 'sprezyne' to match 1 singular, got %+v", selOne)
	}
	selThree := MatchManyFromList(list, func(d *Descriptor) *Descriptor { return d }, "trzy sprezyny")
	if selThree.ExactQty != 3 || len(selThree.Items) != 4 {
		t.Errorf("expected 'trzy sprezyny' ExactQty=3, got %+v", selThree)
	}
}
