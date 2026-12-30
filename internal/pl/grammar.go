package pl

import (
	"strings"
	"unicode"
)

// Case represents the 6 grammatical cases used in Polish MUD commands and messages.
type Case int

const (
	MIA Case = iota // Mianownik (kto? co?)
	DOP             // Dopełniacz (kogo? czego?)
	CEL             // Celownik (komu? czemu?)
	BIE             // Biernik (kogo? co?)
	NAR             // Narzędnik (z kim? z czym?)
	MIE             // Miejscownik (o kim? o czym?)
)

// Gender represents Polish grammatical genders (matching Arkadia <pl.h>).
type Gender int

const (
	MeskiOs      Gender = iota // PL_MESKI_OS (męskoosobowy)
	MeskiNosZyw                // PL_MESKI_NOS_ZYW (męskozwierzęcy / żywotny)
	MeskiNosNzyw               // PL_MESKI_NOS_NZYW (męskorzeczowy)
	Zenski                     // PL_ZENSKI (żeński)
	NijakiOs                   // PL_NIJAKI_OS (nijaki osobowy)
	NijakiNos                  // PL_NIJAKI_NOS (nijaki nieosobowy)
)

func ParseCase(s string) Case {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "MIA", "PL_MIA", "0":
		return MIA
	case "DOP", "PL_DOP", "1":
		return DOP
	case "CEL", "PL_CEL", "2":
		return CEL
	case "BIE", "PL_BIE", "3":
		return BIE
	case "NAR", "PL_NAR", "4":
		return NAR
	case "MIE", "PL_MIE", "5":
		return MIE
	default:
		return MIA
	}
}

func ParseGender(s string) Gender {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "MESKI_OS", "PL_MESKI_OS":
		return MeskiOs
	case "MESKI_NOS_ZYW", "PL_MESKI_NOS_ZYW":
		return MeskiNosZyw
	case "MESKI_NOS_NZYW", "PL_MESKI_NOS_NZYW":
		return MeskiNosNzyw
	case "ZENSKI", "PL_ZENSKI":
		return Zenski
	case "NIJAKI_OS", "PL_NIJAKI_OS":
		return NijakiOs
	case "NIJAKI_NOS", "PL_NIJAKI_NOS":
		return NijakiNos
	default:
		return MeskiNosNzyw
	}
}

// NounForms stores 6 grammatical case forms for singular and plural plus grammatical gender.
type NounForms struct {
	Singular [6]string
	Plural   [6]string
	Gender   Gender
}

// NewNounForms builds a NounForms from slices (padding missing cases with the first form).
func NewNounForms(sg []string, pl []string, gender Gender) NounForms {
	nf := NounForms{Gender: gender}
	for i := 0; i < 6; i++ {
		if i < len(sg) && sg[i] != "" {
			nf.Singular[i] = sg[i]
		} else if len(sg) > 0 {
			nf.Singular[i] = sg[0]
		}
		if i < len(pl) && pl[i] != "" {
			nf.Plural[i] = pl[i]
		} else if len(pl) > 0 {
			nf.Plural[i] = pl[0]
		} else {
			nf.Plural[i] = nf.Singular[i]
		}
	}
	return nf
}

// NewSimpleNoun builds a NounForms from a single invariant name (e.g., player proper name or simple fallback).
func NewSimpleNoun(name string, gender Gender) NounForms {
	return NewNounForms([]string{name}, []string{name}, gender)
}

// InflectNoun heuristically inflects a Polish singular nominative noun into all 6 singular cases
// based on its grammatical gender and ending (used for pub menu items, takeaway food/drinks, etc.).
func InflectNoun(nom string, gender Gender) NounForms {
	nom = strings.TrimSpace(nom)
	if nom == "" {
		return NounForms{Gender: gender}
	}
	runes := []rune(nom)
	n := len(runes)
	if n < 2 {
		return NewSimpleNoun(nom, gender)
	}
	last := unicode.ToLower(runes[n-1])
	prev := unicode.ToLower(runes[n-2])

	sg := []string{nom, nom, nom, nom, nom, nom}
	switch gender {
	case Zenski:
		if last == 'a' {
			stem := string(runes[:n-1])
			dop := stem + "y"
			cel := stem + "ie"
			bie := stem + "ę"
			nar := stem + "ą"
			if prev == 'k' || prev == 'g' {
				dop = stem + "i"
				if prev == 'k' {
					cel = string(runes[:n-2]) + "ce"
				} else {
					cel = string(runes[:n-2]) + "dze"
				}
			} else if prev == 'i' || prev == 'j' || prev == 'y' {
				dop = stem + "i"
				cel = stem + "i"
			} else if prev == 'c' || prev == 'z' || prev == 'ż' || prev == 'ź' || prev == 's' || prev == 'ś' || prev == 'r' || prev == 'l' || prev == 'ł' {
				if prev == 't' {
					cel = string(runes[:n-2]) + "cie"
				}
				if prev == 'd' {
					cel = string(runes[:n-2]) + "dzie"
				}
			} else if prev == 't' {
				cel = string(runes[:n-2]) + "cie"
			} else if prev == 'd' {
				cel = string(runes[:n-2]) + "dzie"
			}
			sg = []string{nom, dop, cel, bie, nar, cel}
		} else if last == 'ń' {
			stem := string(runes[:n-1]) + "n"
			sg = []string{nom, stem + "i", stem + "i", nom, stem + "ią", stem + "i"}
		} else if last == 'n' || last == 'ć' || last == 'ś' || last == 'ź' {
			stem := nom
			switch last {
			case 'ć':
				stem = string(runes[:n-1]) + "c"
			case 'ś':
				stem = string(runes[:n-1]) + "s"
			case 'ź':
				stem = string(runes[:n-1]) + "z"
			}
			sg = []string{nom, stem + "i", stem + "i", nom, stem + "ią", stem + "i"}
		}
	case NijakiNos, NijakiOs:
		if last == 'o' {
			stem := string(runes[:n-1])
			nar := stem + "em"
			if prev == 'k' || prev == 'g' {
				nar = stem + "iem"
			}
			sg = []string{nom, stem + "a", stem + "u", nom, nar, stem + "ie"}
		} else if last == 'e' {
			stem := string(runes[:n-1])
			sg = []string{nom, stem + "a", stem + "u", nom, stem + "em", stem + "u"}
		}
	case MeskiOs, MeskiNosZyw:
		if last == 'a' {
			stem := string(runes[:n-1])
			sg = []string{nom, stem + "y", stem + "ie", stem + "ę", stem + "ą", stem + "ie"}
		} else {
			nar := nom + "em"
			if last == 'k' || last == 'g' {
				nar = nom + "iem"
			}
			sg = []string{nom, nom + "a", nom + "owi", nom + "a", nar, nom + "u"}
		}
	default: // MeskiNosNzyw
		if last != 'a' && last != 'o' && last != 'e' && last != 'y' {
			nar := nom + "em"
			if last == 'k' || last == 'g' {
				nar = nom + "iem"
			}
			sg = []string{nom, nom + "u", nom + "owi", nom, nar, nom + "u"}
		}
	}
	return NewNounForms(sg, sg, gender)
}

func (nf NounForms) Form(c Case, plural bool) string {
	idx := int(c)
	if idx < 0 || idx >= 6 {
		idx = 0
	}
	if plural {
		if nf.Plural[idx] != "" {
			return nf.Plural[idx]
		}
	}
	return nf.Singular[idx]
}

// Adjective stores masculine singular and masculine-personal plural nominative forms.
type Adjective struct {
	MascSg string
	MascPl string
}

// Descriptor describes any Polish-named in-game object, item, NPC, or player.
type Descriptor struct {
	Short      *NounForms
	Names      []NounForms
	Adjectives []Adjective
}

func NewDescriptor() *Descriptor {
	return &Descriptor{}
}

// SetName sets the primary noun (replaces index 0 if present, preserving extra aliases).
func (d *Descriptor) SetName(nf NounForms) {
	if len(d.Names) == 0 {
		d.Names = []NounForms{nf}
	} else {
		d.Names[0] = nf
	}
}

// AddName adds an alias noun declension.
func (d *Descriptor) AddName(nf NounForms) {
	d.Names = append(d.Names, nf)
}

// SetShort explicitly sets the full short description declension (ustaw_shorty).
func (d *Descriptor) SetShort(nf NounForms) {
	copyNf := nf
	d.Short = &copyNf
}

// AddAdjective registers an adjective (dodaj_przym).
func (d *Descriptor) AddAdjective(mascSg, mascPl string) {
	d.Adjectives = append(d.Adjectives, Adjective{MascSg: mascSg, MascPl: mascPl})
}

// Gender returns the grammatical gender of the descriptor.
func (d *Descriptor) Gender() Gender {
	if d.Short != nil {
		return d.Short.Gender
	}
	if len(d.Names) > 0 {
		return d.Names[0].Gender
	}
	return MeskiNosNzyw
}

// ShortForm returns the inflected short description in the requested case and number.
func (d *Descriptor) ShortForm(c Case, plural bool) string {
	if d == nil {
		return ""
	}
	if d.Short != nil {
		return d.Short.Form(c, plural)
	}
	if len(d.Names) == 0 {
		return ""
	}
	primary := d.Names[0]
	noun := primary.Form(c, plural)
	if len(d.Adjectives) == 0 {
		return noun
	}
	parts := make([]string, 0, len(d.Adjectives)+1)
	for _, adj := range d.Adjectives {
		parts = append(parts, DeclineAdjective(adj.MascSg, adj.MascPl, primary.Gender, c, plural))
	}
	parts = append(parts, noun)
	return strings.Join(parts, " ")
}

// Capitalize uppercases the first rune of a UTF-8 string (QCIMIE equivalent).
func Capitalize(s string) string {
	if s == "" {
		return ""
	}
	runes := []rune(s)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

// CapShort returns the capitalized short form in the requested case (QCIMIE).
func (d *Descriptor) CapShort(c Case) string {
	return Capitalize(d.ShortForm(c, false))
}

var polishFoldMap = map[rune]rune{
	'ą': 'a', 'Ą': 'a',
	'ć': 'c', 'Ć': 'c',
	'ę': 'e', 'Ę': 'e',
	'ł': 'l', 'Ł': 'l',
	'ń': 'n', 'Ń': 'n',
	'ó': 'o', 'Ó': 'o',
	'ś': 's', 'Ś': 's',
	'ź': 'z', 'Ź': 'z',
	'ż': 'z', 'Ż': 'z',
}

// Normalize lowercases and strips Polish diacritics for forgiving command matching.
func Normalize(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.TrimSpace(s) {
		if repl, ok := polishFoldMap[r]; ok {
			b.WriteRune(repl)
		} else {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}
