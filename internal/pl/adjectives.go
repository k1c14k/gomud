package pl

import "strings"

// DeclineAdjective inflects a Polish adjective given its masculine-singular nominative (mascSg)
// and masculine-personal plural nominative (mascPl) into any gender, case, and number.
func DeclineAdjective(mascSg, mascPl string, gender Gender, c Case, plural bool) string {
	mascSg = strings.TrimSpace(mascSg)
	mascPl = strings.TrimSpace(mascPl)
	if mascSg == "" {
		return ""
	}
	if mascPl == "" {
		mascPl = mascSg
	}

	runes := []rune(mascSg)
	n := len(runes)
	if n < 2 {
		return mascSg
	}

	last := runes[n-1]
	prev := runes[n-2]

	// Determine stem and whether adjective takes soft -i- endings (e.g. -ki, -gi, -ni, -ci, -si, -zi).
	stem := string(runes[:n-1])
	isVelar := last == 'i' && (prev == 'k' || prev == 'g')
	isSoft := last == 'i' && !isVelar
	// For velar (-ki, -gi): stem ends in k/g and uses 'i' before e/m/ch (ciezkiego, ciezkim, ciezkiej, ciezkie).
	// For soft non-velar (e.g. ostatni): stem ends in consonant + 'i' kept before endings.
	// For hard (-y, e.g. czerwony, wojskowy): stem has -y stripped, uses 'y' in NAR/MIE/pl.

	if plural {
		if isVelar {
			switch c {
			case MIA:
				if gender == MeskiOs {
					return mascPl
				}
				return stem + "ie"
			case DOP, MIE:
				return stem + "ich"
			case CEL:
				return stem + "im"
			case BIE:
				if gender == MeskiOs {
					return stem + "ich"
				}
				return stem + "ie"
			case NAR:
				return stem + "imi"
			}
		} else if isSoft {
			base := string(runes) // includes 'i'
			switch c {
			case MIA:
				if gender == MeskiOs {
					return mascPl
				}
				return base + "e"
			case DOP, MIE:
				return base + "ch"
			case CEL:
				return base + "m"
			case BIE:
				if gender == MeskiOs {
					return base + "ch"
				}
				return base + "e"
			case NAR:
				return base + "mi"
			}
		} else {
			switch c {
			case MIA:
				if gender == MeskiOs {
					return mascPl
				}
				return stem + "e"
			case DOP, MIE:
				return stem + "ych"
			case CEL:
				return stem + "ym"
			case BIE:
				if gender == MeskiOs {
					return stem + "ych"
				}
				return stem + "e"
			case NAR:
				return stem + "ymi"
			}
		}
	}

	// Singular
	switch gender {
	case Zenski:
		if isVelar {
			switch c {
			case MIA:
				return stem + "a"
			case DOP, CEL, MIE:
				return stem + "iej"
			case BIE, NAR:
				return stem + "ą"
			}
		} else if isSoft {
			base := string(runes)
			switch c {
			case MIA:
				return base + "a"
			case DOP, CEL, MIE:
				return base + "ej"
			case BIE, NAR:
				return base + "ą"
			}
		} else {
			switch c {
			case MIA:
				return stem + "a"
			case DOP, CEL, MIE:
				return stem + "ej"
			case BIE, NAR:
				return stem + "ą"
			}
		}

	case NijakiOs, NijakiNos:
		if isVelar {
			switch c {
			case MIA, BIE:
				return stem + "ie"
			case DOP:
				return stem + "iego"
			case CEL:
				return stem + "iemu"
			case NAR, MIE:
				return stem + "im"
			}
		} else if isSoft {
			base := string(runes)
			switch c {
			case MIA, BIE:
				return base + "e"
			case DOP:
				return base + "ego"
			case CEL:
				return base + "emu"
			case NAR, MIE:
				return base + "m"
			}
		} else {
			switch c {
			case MIA, BIE:
				return stem + "e"
			case DOP:
				return stem + "ego"
			case CEL:
				return stem + "emu"
			case NAR, MIE:
				return stem + "ym"
			}
		}

	default: // MeskiOs, MeskiNosZyw, MeskiNosNzyw
		animate := gender == MeskiOs || gender == MeskiNosZyw
		if isVelar {
			switch c {
			case MIA:
				return mascSg
			case DOP:
				return stem + "iego"
			case CEL:
				return stem + "iemu"
			case BIE:
				if animate {
					return stem + "iego"
				}
				return mascSg
			case NAR, MIE:
				return stem + "im"
			}
		} else if isSoft {
			base := string(runes)
			switch c {
			case MIA:
				return mascSg
			case DOP:
				return base + "ego"
			case CEL:
				return base + "emu"
			case BIE:
				if animate {
					return base + "ego"
				}
				return mascSg
			case NAR, MIE:
				return base + "m"
			}
		} else {
			switch c {
			case MIA:
				return mascSg
			case DOP:
				return stem + "ego"
			case CEL:
				return stem + "emu"
			case BIE:
				if animate {
					return stem + "ego"
				}
				return mascSg
			case NAR, MIE:
				return stem + "ym"
			}
		}
	}

	return mascSg
}

// AllAdjectiveForms returns the normalized set of all inflected forms of an adjective across a given gender.
func AllAdjectiveForms(adj Adjective, gender Gender) map[string]bool {
	forms := make(map[string]bool, 16)
	forms[Normalize(adj.MascSg)] = true
	if adj.MascPl != "" {
		forms[Normalize(adj.MascPl)] = true
	}
	for _, plFlag := range []bool{false, true} {
		for c := MIA; c <= MIE; c++ {
			f := DeclineAdjective(adj.MascSg, adj.MascPl, gender, c, plFlag)
			if f != "" {
				forms[Normalize(f)] = true
			}
		}
	}
	return forms
}

// MatchSimpleKeyword checks if query matches any keyword in list (case & diacritic insensitive).
func MatchSimpleKeyword(query string, keywords []string) bool {
	nq := Normalize(query)
	if nq == "" {
		return false
	}
	for _, kw := range keywords {
		if Normalize(kw) == nq {
			return true
		}
	}
	return false
}
