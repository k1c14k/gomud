package pl

import (
	"strconv"
	"strings"
)

var polishOrdinals = map[string]int{
	"pierwszy": 1, "pierwsza": 1, "pierwsze": 1, "pierwszego": 1, "pierwszej": 1, "pierwszemu": 1, "pierwszym": 1,
	"drugi": 2, "druga": 2, "drugie": 2, "drugiego": 2, "drugiej": 2, "drugiemu": 2, "drugim": 2,
	"trzeci": 3, "trzecia": 3, "trzecie": 3, "trzeciego": 3, "trzeciej": 3, "trzeciemu": 3, "trzecim": 3,
	"czwarty": 4, "czwarta": 4, "czwarte": 4, "czwartego": 4, "czwartej": 4, "czwartemu": 4, "czwartym": 4,
	"piaty": 5, "piata": 5, "piate": 5, "piatego": 5, "piatej": 5, "piatemu": 5, "piatym": 5,
}

// ParseOrdinal extracts an optional 1-based ordinal index from a Polish target query.
// Examples: "2. flara" -> (2, "flara"), "drugiego gangera" -> (2, "gangera"), "flara 2" -> (2, "flara").
func ParseOrdinal(query string) (int, string) {
	fields := strings.Fields(strings.TrimSpace(query))
	if len(fields) < 2 {
		return 1, strings.TrimSpace(query)
	}

	firstNorm := Normalize(fields[0])
	// "2. flara" or "2 flara"
	trimmedDot := strings.TrimSuffix(firstNorm, ".")
	if n, err := strconv.Atoi(trimmedDot); err == nil && n >= 1 {
		return n, strings.Join(fields[1:], " ")
	}
	// "drugi ganger", "drugiego gangera"
	if n, ok := polishOrdinals[firstNorm]; ok {
		return n, strings.Join(fields[1:], " ")
	}
	// Trailing number: "flara 2"
	lastNorm := Normalize(fields[len(fields)-1])
	if n, err := strconv.Atoi(lastNorm); err == nil && n >= 1 {
		return n, strings.Join(fields[:len(fields)-1], " ")
	}

	return 1, strings.TrimSpace(query)
}

// Matches checks whether query refers to this Descriptor (matching short, any alias noun, or adjectives + noun).
func (d *Descriptor) Matches(query string) bool {
	if d == nil {
		return false
	}
	nq := Normalize(query)
	if nq == "" {
		return false
	}

	// 1. Direct match against full ShortForm (all cases, sg & pl)
	if d.Short != nil {
		for c := MIA; c <= MIE; c++ {
			if Normalize(d.Short.Form(c, false)) == nq || Normalize(d.Short.Form(c, true)) == nq {
				return true
			}
		}
	}
	for c := MIA; c <= MIE; c++ {
		if Normalize(d.ShortForm(c, false)) == nq || Normalize(d.ShortForm(c, true)) == nq {
			return true
		}
	}

	// 2. Direct match against any noun alias (all cases, sg & pl)
	nounMatch := func(phrase string) bool {
		for _, nf := range d.Names {
			for c := MIA; c <= MIE; c++ {
				if Normalize(nf.Form(c, false)) == phrase || Normalize(nf.Form(c, true)) == phrase {
					return true
				}
			}
		}
		if d.Short != nil {
			for c := MIA; c <= MIE; c++ {
				if Normalize(d.Short.Form(c, false)) == phrase || Normalize(d.Short.Form(c, true)) == phrase {
					return true
				}
			}
		}
		return false
	}

	if nounMatch(nq) {
		return true
	}

	// 3. Match subset of adjectives + noun (e.g. "czerwona flare", "wojskowa czerwona flara")
	words := strings.Fields(nq)
	if len(words) < 2 {
		return false
	}

	// Collect all valid adjective forms across all genders of our nouns/short.
	adjForms := make(map[string]bool)
	genders := []Gender{d.Gender()}
	for _, nf := range d.Names {
		genders = append(genders, nf.Gender)
	}
	for _, adj := range d.Adjectives {
		for _, g := range genders {
			for f := range AllAdjectiveForms(adj, g) {
				adjForms[f] = true
			}
		}
	}

	// Match any contiguous noun phrase with leading and/or trailing adjectives
	// (e.g. "czerwona flare", "zupe preriowa", "goraca zupe preriowa", "latarnie naftowa").
	for start := 0; start < len(words); start++ {
		for end := start + 1; end <= len(words); end++ {
			if start == 0 && end == len(words) {
				continue
			}
			allOuterAdj := true
			for i := 0; i < len(words); i++ {
				if i >= start && i < end {
					continue
				}
				if !adjForms[words[i]] {
					allOuterAdj = false
					break
				}
			}
			if !allOuterAdj {
				continue
			}
			phrase := strings.Join(words[start:end], " ")
			if nounMatch(phrase) {
				return true
			}
		}
	}

	return false
}

// MatchFromList finds the N-th matching item from a slice using Polish ordinal + case/adjective matching.
func MatchFromList[T any](items []T, descFn func(T) *Descriptor, query string) (T, bool) {
	var zero T
	ord, clean := ParseOrdinal(query)
	if clean == "" {
		return zero, false
	}
	seen := 0
	for _, item := range items {
		d := descFn(item)
		if d != nil && d.Matches(clean) {
			seen++
			if seen == ord {
				return item, true
			}
		}
	}
	return zero, false
}

// MatchesPluralQuery reports whether query matches a plural form of this Descriptor
// and is NOT a singular MIA/BIE form (so feminine nouns like "sprężyny" or masculine "przewody"
// / "monety" are recognized as plural targets in commands like "sprzedaj sprezyny").
func (d *Descriptor) MatchesPluralQuery(query string) bool {
	if d == nil {
		return false
	}
	nq := Normalize(query)
	if nq == "" {
		return false
	}

	isSgMiaBie := func(phrase string) bool {
		if d.Short != nil {
			if Normalize(d.Short.Form(MIA, false)) == phrase || Normalize(d.Short.Form(BIE, false)) == phrase {
				return true
			}
		}
		if Normalize(d.ShortForm(MIA, false)) == phrase || Normalize(d.ShortForm(BIE, false)) == phrase {
			return true
		}
		for _, nf := range d.Names {
			if Normalize(nf.Form(MIA, false)) == phrase || Normalize(nf.Form(BIE, false)) == phrase {
				return true
			}
		}
		return false
	}

	isPlAny := func(phrase string) bool {
		if d.Short != nil {
			for c := MIA; c <= MIE; c++ {
				if Normalize(d.Short.Form(c, true)) == phrase {
					return true
				}
			}
		}
		for c := MIA; c <= MIE; c++ {
			if Normalize(d.ShortForm(c, true)) == phrase {
				return true
			}
		}
		for _, nf := range d.Names {
			for c := MIA; c <= MIE; c++ {
				if Normalize(nf.Form(c, true)) == phrase {
					return true
				}
			}
		}
		return false
	}

	if isSgMiaBie(nq) {
		return false
	}
	if isPlAny(nq) {
		return true
	}

	// Check adjective(s) + plural noun
	words := strings.Fields(nq)
	if len(words) < 2 {
		return false
	}
	adjPlForms := make(map[string]bool)
	adjSgForms := make(map[string]bool)
	genders := []Gender{d.Gender()}
	for _, nf := range d.Names {
		genders = append(genders, nf.Gender)
	}
	for _, adj := range d.Adjectives {
		for _, g := range genders {
			for c := MIA; c <= MIE; c++ {
				adjPlForms[Normalize(DeclineAdjective(adj.MascSg, adj.MascPl, g, c, true))] = true
				adjSgForms[Normalize(DeclineAdjective(adj.MascSg, adj.MascPl, g, c, false))] = true
			}
		}
	}
	for start := 0; start < len(words); start++ {
		for end := start + 1; end <= len(words); end++ {
			if start == 0 && end == len(words) {
				continue
			}
			allOuterAdjPl := true
			hasUnambiguousPlAdj := false
			for i := 0; i < len(words); i++ {
				if i >= start && i < end {
					continue
				}
				if !adjPlForms[words[i]] {
					allOuterAdjPl = false
					break
				}
				if !adjSgForms[words[i]] {
					hasUnambiguousPlAdj = true
				}
			}
			if !allOuterAdjPl {
				continue
			}
			phrase := strings.Join(words[start:end], " ")
			if isPlAny(phrase) && (hasUnambiguousPlAdj || !isSgMiaBie(phrase)) {
				return true
			}
		}
	}
	return false
}

// QuantitySelection describes what items a Polish quantity/plural query selected.
type QuantitySelection[T any] struct {
	Items     []T
	ExactQty  int  // >0 when user explicitly asked for N units (e.g. "3 sprezyny", "10 monet")
	IsPlural  bool // true when user asked for all matching items ("sprezyny", "wszystkie ...", "wszystko")
	IsAllBare bool // true when user literally typed "wszystko" without a noun
}

// MatchManyFromList matches one, N, or all matching items from a slice using Polish cardinal numerals,
// "wszystkie"/"wszystko", ordinals ("2. flara"), and plural noun detection ("sprezyny", "przewody", "monety").
func MatchManyFromList[T any](items []T, descFn func(T) *Descriptor, query string) QuantitySelection[T] {
	isAll, exactQty, clean := ParseCardinalPrefix(query)

	if isAll && clean == "" {
		res := make([]T, len(items))
		copy(res, items)
		return QuantitySelection[T]{Items: res, IsPlural: true, IsAllBare: true}
	}

	if exactQty > 0 {
		var matched []T
		for _, it := range items {
			d := descFn(it)
			if d != nil && d.Matches(clean) {
				matched = append(matched, it)
			}
		}
		return QuantitySelection[T]{Items: matched, ExactQty: exactQty, IsPlural: exactQty > 1}
	}

	if isAll {
		var matched []T
		for _, it := range items {
			d := descFn(it)
			if d != nil && d.Matches(clean) {
				matched = append(matched, it)
			}
		}
		return QuantitySelection[T]{Items: matched, IsPlural: true}
	}

	// Check ordinal like "2. flara" or "druga sprezyna"
	ord, ordClean := ParseOrdinal(query)
	if ord > 1 {
		if single, ok := MatchFromList(items, descFn, query); ok {
			return QuantitySelection[T]{Items: []T{single}, ExactQty: 1}
		}
		return QuantitySelection[T]{}
	}

	// Collect all matching items and check if the query is plural (e.g. "sprezyny", "przewody", "monety")
	var matched []T
	pluralMatched := false
	for _, it := range items {
		d := descFn(it)
		if d != nil && d.Matches(ordClean) {
			matched = append(matched, it)
			if d.MatchesPluralQuery(ordClean) {
				pluralMatched = true
			}
		}
	}
	if len(matched) == 0 {
		return QuantitySelection[T]{}
	}
	if pluralMatched {
		return QuantitySelection[T]{Items: matched, IsPlural: true}
	}
	return QuantitySelection[T]{Items: matched[:1], ExactQty: 1}
}
