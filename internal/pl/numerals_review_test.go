package pl

import "testing"

func TestMeskiOsNumeralsAndCompoundEdgeCases(t *testing.T) {
	ganger := NewDescriptor()
	ganger.SetName(NewNounForms(
		[]string{"ganger", "gangera", "gangerowi", "gangera", "gangerem", "gangerze"},
		[]string{"gangerzy", "gangerów", "gangerom", "gangerów", "gangerami", "gangerach"},
		MeskiOs,
	))

	cases := []struct {
		count    int
		c        Case
		maxQuick int
		want     string
	}{
		{2, MIA, 10, "dwaj gangerzy"},
		{3, MIA, 10, "trzej gangerzy"},
		{4, MIA, 10, "czterej gangerzy"},
		{2, BIE, 10, "dwóch gangerów"},
		{5, MIA, 10, "pięciu gangerów"},
		{21, MIA, 50, "dwudziestu jeden gangerów"},
		{22, MIA, 50, "dwudziestu dwóch gangerów"},
		{23, MIA, 50, "dwudziestu trzech gangerów"},
		{24, MIA, 50, "dwudziestu czterech gangerów"},
		{15, MIA, 10, "wielu gangerów"},
		{15, BIE, 10, "wielu gangerów"},
		{15, CEL, 10, "wielu gangerom"},
	}

	for _, tc := range cases {
		got := FormatCounted(ganger, tc.count, tc.c, tc.maxQuick, false)
		if got != tc.want {
			t.Errorf("FormatCounted(ganger, %d, %d, %d) = %q, want %q", tc.count, tc.c, tc.maxQuick, got, tc.want)
		}
	}

	moneta := NewDescriptor()
	moneta.SetName(NewNounForms(
		[]string{"moneta", "monety", "monecie", "monetę", "monetą", "monecie"},
		[]string{"monety", "monet", "monetom", "monety", "monetami", "monetach"},
		Zenski,
	))
	if got := FormatCounted(moneta, 21, DOP, 50, false); got != "dwudziestu jeden monet" {
		t.Errorf("FormatCounted(moneta, 21, DOP) = %q, want %q", got, "dwudziestu jeden monet")
	}
}

func TestFormatNounExactBoundsAndAllWords(t *testing.T) {
	sg := [6]string{"kamień", "kamienia", "kamieniowi", "kamień", "kamieniem", "kamieniu"}
	plF := [6]string{"kamienie", "kamieni", "kamieniom", "kamienie", "kamieniami", "kamieniach"}

	if got := FormatNounExact(1, Case(99), sg, plF); got != "1 kamień" {
		t.Errorf("out-of-bounds Case(99) = %q, want %q", got, "1 kamień")
	}
	if got := FormatNounExact(2, Case(-1), sg, plF); got != "2 kamienie" {
		t.Errorf("out-of-bounds Case(-1) = %q, want %q", got, "2 kamienie")
	}

	if isAll, _, clean := ParseCardinalPrefix("caly chleb"); isAll || clean != "caly chleb" {
		t.Errorf("expected 'caly chleb' not to trigger isAll, got isAll=%v clean=%q", isAll, clean)
	}
	if isAll, _, clean := ParseCardinalPrefix("all items"); isAll || clean != "all items" {
		t.Errorf("expected 'all items' not to trigger isAll, got isAll=%v clean=%q", isAll, clean)
	}
	if isAll, _, clean := ParseCardinalPrefix("wszystkie kamienie"); !isAll || clean != "kamienie" {
		t.Errorf("expected 'wszystkie kamienie' to trigger isAll, got isAll=%v clean=%q", isAll, clean)
	}
}
