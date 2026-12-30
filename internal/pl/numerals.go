package pl

import (
	"fmt"
	"strconv"
	"strings"
)

// MaxQuickCount returns the maximum number of identical items a character with the given
// Intelligence can immediately perceive at a glance; larger amounts appear as "wiele ...".
func MaxQuickCount(intel int) int {
	switch {
	case intel < 15:
		return 5
	case intel < 23:
		return 8
	case intel < 31:
		return 12
	case intel < 43:
		return 18
	case intel < 56:
		return 25
	case intel < 71:
		return 35
	default:
		return 50
	}
}

// CountStepForInt returns how many items per tick a character counts during 'policz',
// scaled by Intelligence.
func CountStepForInt(intel int) int {
	switch {
	case intel < 16:
		return 2
	case intel < 24:
		return 5
	case intel < 35:
		return 10
	case intel < 50:
		return 20
	case intel < 70:
		return 25
	default:
		return 50
	}
}

// UsesNominativePlural reports whether a Polish cardinal numeral n governs MIA/BIE plural
// (2, 3, 4, 22, 23, 24, ...) vs DOP plural (5..21, 25..31, ...).
func UsesNominativePlural(n int) bool {
	if n < 2 {
		return false
	}
	mod100 := n % 100
	if mod100 >= 12 && mod100 <= 14 {
		return false
	}
	mod10 := n % 10
	return mod10 >= 2 && mod10 <= 4
}

func smallCardinal(n int, gender Gender, c Case) string {
	switch n {
	case 1:
		switch gender {
		case Zenski:
			switch c {
			case MIA:
				return "jedna"
			case DOP, CEL, MIE:
				return "jednej"
			case BIE, NAR:
				return "jedną"
			}
		case NijakiOs, NijakiNos:
			switch c {
			case MIA, BIE:
				return "jedno"
			case DOP:
				return "jednego"
			case CEL:
				return "jednemu"
			case NAR, MIE:
				return "jednym"
			}
		default:
			switch c {
			case MIA:
				return "jeden"
			case DOP:
				return "jednego"
			case CEL:
				return "jednemu"
			case BIE:
				if gender == MeskiOs || gender == MeskiNosZyw {
					return "jednego"
				}
				return "jeden"
			case NAR, MIE:
				return "jednym"
			}
		}
	case 2:
		switch c {
		case MIA:
			switch gender {
			case Zenski:
				return "dwie"
			case MeskiOs:
				return "dwaj"
			default:
				return "dwa"
			}
		case BIE:
			switch gender {
			case Zenski:
				return "dwie"
			case MeskiOs:
				return "dwóch"
			default:
				return "dwa"
			}
		case DOP, MIE:
			return "dwóch"
		case CEL:
			return "dwóm"
		case NAR:
			if gender == Zenski {
				return "dwiema"
			}
			return "dwoma"
		}
	case 3:
		switch c {
		case MIA:
			if gender == MeskiOs {
				return "trzej"
			}
			return "trzy"
		case BIE:
			if gender == MeskiOs {
				return "trzech"
			}
			return "trzy"
		case DOP, MIE:
			return "trzech"
		case CEL:
			return "trzem"
		case NAR:
			return "trzema"
		}
	case 4:
		switch c {
		case MIA:
			if gender == MeskiOs {
				return "czterej"
			}
			return "cztery"
		case BIE:
			if gender == MeskiOs {
				return "czterech"
			}
			return "cztery"
		case DOP, MIE:
			return "czterech"
		case CEL:
			return "czterem"
		case NAR:
			return "czterema"
		}
	}

	// 5..19
	nom5to19 := map[int]string{
		5: "pięć", 6: "sześć", 7: "siedem", 8: "osiem", 9: "dziewięć",
		10: "dziesięć", 11: "jedenaście", 12: "dwanaście", 13: "trzynaście", 14: "czternaście",
		15: "piętnaście", 16: "szesnaście", 17: "siedemnaście", 18: "osiemnaście", 19: "dziewiętnaście",
	}
	obl5to19 := map[int]string{
		5: "pięciu", 6: "sześciu", 7: "siedmiu", 8: "ośmiu", 9: "dziewięciu",
		10: "dziesięciu", 11: "jedenastu", 12: "dwunastu", 13: "trzynastu", 14: "czternastu",
		15: "piętnastu", 16: "szesnastu", 17: "siedemnastu", 18: "ośmiunastu", 19: "dziewiętnastu",
	}
	obl5to19[18] = "osiemnastu"
	if nom, ok := nom5to19[n]; ok {
		if (c == MIA || c == BIE) && gender != MeskiOs {
			return nom
		}
		if c == MIA && gender == MeskiOs {
			return obl5to19[n]
		}
		return obl5to19[n]
	}
	return strconv.Itoa(n)
}

// CardinalWord formats a positive Polish cardinal numeral (1..99) in the requested gender and case.
func CardinalWord(n int, gender Gender, c Case) string {
	if n <= 0 {
		return "zero"
	}
	if n < 20 {
		return smallCardinal(n, gender, c)
	}
	if n >= 100 {
		return strconv.Itoa(n)
	}
	tens := (n / 10) * 10
	ones := n % 10

	tensNom := map[int]string{
		20: "dwadzieścia", 30: "trzydzieści", 40: "czterdzieści", 50: "pięćdziesiąt",
		60: "sześćdziesiąt", 70: "siedemdziesiąt", 80: "osiemdziesiąt", 90: "dziewięćdziesiąt",
	}
	tensObl := map[int]string{
		20: "dwudziestu", 30: "trzydziestu", 40: "czterdziestu", 50: "pięćdziesięciu",
		60: "sześćdziesięciu", 70: "siedemdziesięciu", 80: "osiemdziesięciu", 90: "dziewięćdziesięciu",
	}

	useObl := (c != MIA && c != BIE) || gender == MeskiOs
	tWord := tensNom[tens]
	if useObl {
		tWord = tensObl[tens]
	}
	if ones == 0 {
		return tWord
	}
	// Compound numerals ending in 1 (21, 31, ...) always keep invariant "jeden".
	if ones == 1 {
		return tWord + " jeden"
	}
	// Compound masculine-personal numerals ending in 2..4 (22..24, 32..34, ...)
	// take "dwóch"/"trzech"/"czterech" even in nominative ("dwudziestu dwóch").
	onesCase := c
	if gender == MeskiOs && c == MIA && ones >= 2 && ones <= 4 {
		onesCase = DOP
	}
	return tWord + " " + smallCardinal(ones, gender, onesCase)
}

// FormatCounted renders a Polish item/object description with a Polish cardinal numeral
// (or "wiele"/"wielu" when maxQuickCount > 0 && count > maxQuickCount).
func FormatCounted(desc *Descriptor, count int, c Case, maxQuickCount int, capitalize bool) string {
	if desc == nil || count <= 0 {
		return ""
	}
	g := desc.Gender()
	var out string
	if count == 1 {
		out = desc.ShortForm(c, false)
	} else if maxQuickCount > 0 && count > maxQuickCount {
		if c == MIA || c == BIE {
			if g == MeskiOs {
				out = "wielu " + desc.ShortForm(DOP, true)
			} else {
				out = "wiele " + desc.ShortForm(DOP, true)
			}
		} else {
			out = "wielu " + desc.ShortForm(c, true)
		}
	} else {
		numWord := CardinalWord(count, g, c)
		nounCase := c
		if c == MIA {
			if g == MeskiOs {
				// 2..4 take "dwaj/trzej/czterej" + nominative plural; 5+ take genitive plural.
				if count >= 5 {
					nounCase = DOP
				}
			} else if !UsesNominativePlural(count) {
				nounCase = DOP
			}
		} else if c == BIE {
			if g == MeskiOs || !UsesNominativePlural(count) {
				nounCase = DOP
			}
		}
		out = numWord + " " + desc.ShortForm(nounCase, true)
	}
	if capitalize {
		return Capitalize(out)
	}
	return out
}

// FormatNounExact renders an exact numeric count with proper Polish noun declension.
func FormatNounExact(n int, c Case, sg [6]string, plForms [6]string) string {
	idx := int(c)
	if idx < 0 || idx >= 6 {
		idx = 0
	}
	absN := n
	if absN < 0 {
		absN = -absN
	}
	if absN == 1 {
		return fmt.Sprintf("%d %s", n, sg[idx])
	}
	if (c == MIA || c == BIE) && UsesNominativePlural(absN) {
		return fmt.Sprintf("%d %s", n, plForms[idx])
	}
	if c == MIA || c == BIE {
		return fmt.Sprintf("%d %s", n, plForms[int(DOP)])
	}
	return fmt.Sprintf("%d %s", n, plForms[idx])
}

// FormatFloorVerb returns "Leży tu" (singular / 5+ / wiele) or "Leżą tu" (2..4 within quick count).
func FormatFloorVerb(count int, maxQuickCount int) string {
	if count <= 1 {
		return "Leży tu"
	}
	if maxQuickCount > 0 && count > maxQuickCount {
		return "Leży tu"
	}
	if UsesNominativePlural(count) {
		return "Leżą tu"
	}
	return "Leży tu"
}

var polishCardinalWords = map[string]int{
	"jeden": 1, "jedna": 1, "jedno": 1, "jednego": 1, "jednej": 1,
	"dwa": 2, "dwie": 2, "dwaj": 2, "dwoch": 2, "dwom": 2, "dwoma": 2,
	"trzy": 3, "trzej": 3, "trzech": 3,
	"cztery": 4, "czterej": 4, "czterech": 4,
	"piec": 5, "pieciu": 5,
	"szesc": 6, "szesciu": 6,
	"siedem": 7, "siedmiu": 7,
	"osiem": 8, "osmiu": 8,
	"dziewiec": 9, "dziewieciu": 9,
	"dziesiec": 10, "dziesieciu": 10,
	"jedenascie": 11, "jedenastu": 11,
	"dwanascie": 12, "dwunastu": 12,
	"trzynascie": 13, "trzynastu": 13,
	"czternascie": 14, "czternastu": 14,
	"pietnascie": 15, "pietnastu": 15,
	"szesnascie": 16, "szesnastu": 16,
	"siedemnascie": 17, "siedemnastu": 17,
	"osiemnascie": 18, "osiemnastu": 18,
	"dziewietnascie": 19, "dziewietnastu": 19,
	"dwadziescia": 20, "dwudziestu": 20,
	"trzydziesci": 30, "trzydziestu": 30,
	"czterdziesci": 40, "czterdziestu": 40,
	"piecdziesiat": 50, "piecdziesieciu": 50,
	"szescdziesiat": 60, "szescdziesieciu": 60,
	"siedemdziesiat": 70, "siedemdziesieciu": 70,
	"osiemdziesiat": 80, "osiemdziesieciu": 80,
	"dziewiecdziesiat": 90, "dziewiecdziesieciu": 90,
	"sto": 100, "stu": 100,
}

var polishAllWords = map[string]bool{
	"wszystko": true, "wszystkie": true, "wszystkich": true, "wszystkimi": true,
}

// ParseCardinalPrefix extracts an optional leading quantity from a Polish object query
// (e.g. "3 sprezyny", "cztery przewody", "25 monet", "wszystkie sprezyny", "wszystko").
// Note: ordinal dot notation ("2. flara") is NOT treated as a quantity.
func ParseCardinalPrefix(query string) (isAll bool, exactQty int, clean string) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return false, 0, ""
	}
	fields := strings.Fields(trimmed)
	firstNorm := Normalize(fields[0])

	if polishAllWords[firstNorm] {
		if len(fields) == 1 {
			return true, 0, ""
		}
		return true, 0, strings.Join(fields[1:], " ")
	}

	if len(fields) >= 2 && !strings.HasSuffix(firstNorm, ".") {
		if n, err := strconv.Atoi(firstNorm); err == nil && n >= 1 {
			return false, n, strings.Join(fields[1:], " ")
		}
		if n, ok := polishCardinalWords[firstNorm]; ok {
			// Check two-word cardinal like "dwadziescia piec monet"
			if n >= 20 && n%10 == 0 && len(fields) >= 3 {
				secondNorm := Normalize(fields[1])
				if n2, ok2 := polishCardinalWords[secondNorm]; ok2 && n2 >= 1 && n2 <= 9 {
					return false, n + n2, strings.Join(fields[2:], " ")
				}
			}
			return false, n, strings.Join(fields[1:], " ")
		}
	}

	return false, 0, trimmed
}
