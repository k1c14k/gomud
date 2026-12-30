package game

import (
	"fmt"
	"goMud/internal/pl"
	"strings"
)

// BuildUnknownDescriptor constructs a Polish inflected Descriptor for an unintroduced player
// based on their gender and chosen appearance adjectives (e.g. "czarnowłosy czarnooki mężczyzna").
func BuildUnknownDescriptor(gender string, adjs [][2]string) *pl.Descriptor {
	d := pl.NewDescriptor()
	if gender == "female" {
		d.SetName(pl.NewNounForms(
			[]string{"kobieta", "kobiety", "kobiecie", "kobietę", "kobietą", "kobiecie"},
			[]string{"kobiety", "kobiet", "kobietom", "kobiety", "kobietami", "kobietach"},
			pl.Zenski,
		))
	} else {
		d.SetName(pl.NewNounForms(
			[]string{"mężczyzna", "mężczyzny", "mężczyźnie", "mężczyznę", "mężczyzną", "mężczyźnie"},
			[]string{"mężczyźni", "mężczyzn", "mężczyznom", "mężczyzn", "mężczyznami", "mężczyznach"},
			pl.MeskiOs,
		))
	}
	if len(adjs) > 0 {
		for _, pair := range adjs {
			if strings.TrimSpace(pair[0]) != "" {
				d.AddAdjective(pair[0], pair[1])
			}
		}
	} else {
		d.AddAdjective("nieznajomy", "nieznajomi")
	}
	return d
}

// RebuildUnknownDesc refreshes the player's physical description descriptor from Gender + AppearanceAdjs.
func (p *Player) RebuildUnknownDesc() {
	if p == nil {
		return
	}
	p.UnknownDesc = BuildUnknownDescriptor(p.Gender, p.AppearanceAdjs)
}

// SetAppearance updates the player's chosen physical adjectives and rebuilds UnknownDesc.
func (p *Player) SetAppearance(adjs [][2]string) {
	if p == nil {
		return
	}
	copied := make([][2]string, 0, len(adjs))
	for _, pair := range adjs {
		sg := strings.TrimSpace(pair[0])
		plForm := strings.TrimSpace(pair[1])
		if sg == "" {
			continue
		}
		if plForm == "" {
			plForm = sg
		}
		copied = append(copied, [2]string{sg, plForm})
	}
	p.AppearanceAdjs = copied
	p.RebuildUnknownDesc()
}

// MaxRemembered returns the maximum number of other players this character can persistently remember
// across sessions, scaled by Intelligence (StatINT). Does not apply to in-session introductions or NPCs.
func (p *Player) MaxRemembered() int {
	if p == nil {
		return 5
	}
	intel := p.Stats[StatINT]
	switch {
	case intel < 16:
		return 3
	case intel < 24:
		return 5
	case intel < 32:
		return 8
	case intel < 45:
		return 12
	case intel < 60:
		return 18
	case intel < 75:
		return 25
	default:
		return 35
	}
}

// IsRemembered reports whether p has persistently remembered username across sessions.
func (p *Player) IsRemembered(username string) bool {
	if p == nil {
		return false
	}
	key := strings.ToLower(strings.TrimSpace(username))
	if key == "" {
		return false
	}
	for _, r := range p.Remembered {
		if strings.ToLower(r) == key {
			return true
		}
	}
	return false
}

// KnowsPlayer reports whether viewer currently knows target by name (self, wizard, introduced this session, or remembered).
func (p *Player) KnowsPlayer(target *Player) bool {
	if p == nil || target == nil || p == target {
		return true
	}
	if p.WizardLevel > 0 {
		return true
	}
	key := strings.ToLower(target.Username)
	if key == "" {
		return false
	}
	if p.Introduced != nil && p.Introduced[key] {
		return true
	}
	return p.IsRemembered(key)
}

// PlayerNameFor formats target's name or unknown physical description as perceived by viewer p.
func (p *Player) PlayerNameFor(target *Player, c pl.Case, capitalize bool) string {
	if target == nil {
		return ""
	}
	if p == nil || p.KnowsPlayer(target) {
		if capitalize {
			return target.Desc.CapShort(c)
		}
		return target.Desc.ShortForm(c, false)
	}
	if target.UnknownDesc == nil {
		target.RebuildUnknownDesc()
	}
	if capitalize {
		return target.UnknownDesc.CapShort(c)
	}
	return target.UnknownDesc.ShortForm(c, false)
}

// InspectTextFor formats a character examination description tailored to what viewer knows about p.
func (p *Player) InspectTextFor(viewer *Player) string {
	if p.UnknownDesc == nil {
		p.RebuildUnknownDesc()
	}
	var b strings.Builder
	if viewer == nil || viewer == p || viewer.KnowsPlayer(p) {
		b.WriteString(fmt.Sprintf("%s (%s) — %s (%s).\n",
			p.Desc.CapShort(pl.MIA), p.UnknownDesc.ShortForm(pl.MIA, false), p.DisplayTitle(), p.HealthDesc()))
	} else {
		b.WriteString(fmt.Sprintf("%s (%s).\n", p.UnknownDesc.CapShort(pl.MIA), p.HealthDesc()))
	}
	if len(p.Wielded) > 0 {
		names := make([]string, len(p.Wielded))
		for i, w := range p.Wielded {
			names[i] = w.Short(pl.BIE)
		}
		b.WriteString("Dzierży: " + strings.Join(names, ", ") + ".\n")
	}
	if len(p.Worn) > 0 {
		names := make([]string, len(p.Worn))
		for i, a := range p.Worn {
			names[i] = a.Short(pl.BIE)
		}
		b.WriteString("Ma na sobie: " + strings.Join(names, ", ") + ".\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// matchPlayerFor matches a Polish query (including ordinals) against candidates according to what viewer knows.
// Unknown players match ONLY by their physical description (never leaking their real username).
func matchPlayerFor(viewer *Player, candidates []*Player, query string) (*Player, bool) {
	ord, clean := pl.ParseOrdinal(query)
	if clean == "" {
		return nil, false
	}
	seen := 0
	for _, cand := range candidates {
		if cand == nil {
			continue
		}
		if cand.UnknownDesc == nil {
			cand.RebuildUnknownDesc()
		}
		matched := false
		if viewer == nil || viewer.KnowsPlayer(cand) {
			if cand.Desc != nil && cand.Desc.Matches(clean) {
				matched = true
			}
		}
		if !matched && cand.UnknownDesc != nil && cand.UnknownDesc.Matches(clean) {
			matched = true
		}
		if matched {
			seen++
			if seen == ord {
				return cand, true
			}
		}
	}
	return nil, false
}

func (w *World) cmdIntroduce(p *Player, args string) {
	r := p.Room
	if r == nil {
		return
	}
	if r.IsDark() {
		p.Send("Jest zbyt ciemno, żeby ktokolwiek zdołał cię rozpoznać.")
		return
	}

	fields := strings.Fields(strings.TrimSpace(args))
	if len(fields) > 0 && pl.Normalize(fields[0]) == "sie" {
		fields = fields[1:]
	}
	targetQuery := strings.Join(fields, " ")

	others := make([]*Player, 0, len(r.Players))
	for _, plObj := range r.Players {
		if plObj != p {
			others = append(others, plObj)
		}
	}

	introduceTo := func(other *Player) {
		prior := other.PlayerNameFor(p, pl.MIA, true)
		already := other.KnowsPlayer(p)
		if other.Introduced == nil {
			other.Introduced = make(map[string]bool)
		}
		other.Introduced[strings.ToLower(p.Username)] = true
		if already {
			other.Send(fmt.Sprintf("%s przypomina ci swoje imię.", p.Desc.CapShort(pl.MIA)))
		} else {
			other.Send(fmt.Sprintf("%s przedstawia ci się jako %s.", prior, p.Username))
		}
		w.pushGMCPRoomEntitiesToPlayer(other, r)
	}

	if targetQuery == "" {
		if len(others) == 0 {
			if p.Gender == "female" {
				p.Send("Nie ma tu nikogo, komu mogłabyś się przedstawić.")
			} else {
				p.Send("Nie ma tu nikogo, komu mógłbyś się przedstawić.")
			}
			return
		}
		for _, other := range others {
			introduceTo(other)
		}
		p.Send(fmt.Sprintf("Przedstawiasz się obecnym jako %s.", p.Username))
		return
	}

	target, ok := matchPlayerFor(p, others, targetQuery)
	if !ok {
		if _, isNPC := pl.MatchFromList(r.NPCs, func(x *NPC) *pl.Descriptor { return x.Desc }, targetQuery); isNPC {
			p.Send("Nie musisz się przedstawiać tutejszym mieszkańcom.")
			return
		}
		p.Send("Nie widzisz tu nikogo takiego.")
		return
	}

	introduceTo(target)
	p.Send(fmt.Sprintf("Przedstawiasz się %s jako %s.", p.PlayerNameFor(target, pl.CEL, false), p.Username))
	r.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s przedstawia się %s.", viewer.PlayerNameFor(p, pl.MIA, true), viewer.PlayerNameFor(target, pl.CEL, false))
	}, p, target)
}

func (w *World) cmdRemember(p *Player, args string) {
	query := strings.TrimSpace(args)
	if query == "" {
		p.Send("Kogo chcesz zapamiętać? Użycie: zapamietaj <osoba>")
		return
	}
	r := p.Room
	if r == nil {
		return
	}
	if r.IsDark() {
		p.Send("W tych ciemnościach nie widzisz nikogo, kogo mógłbyś zapamiętać.")
		return
	}

	others := make([]*Player, 0, len(r.Players))
	for _, plObj := range r.Players {
		if plObj != p {
			others = append(others, plObj)
		}
	}

	target, ok := matchPlayerFor(p, others, query)
	if !ok {
		if _, isNPC := pl.MatchFromList(r.NPCs, func(x *NPC) *pl.Descriptor { return x.Desc }, query); isNPC {
			p.Send("Nie możesz zapamiętać tej postaci — zapamiętywać między sesjami można wyłącznie innych graczy.")
			return
		}
		p.Send("Nie widzisz tu nikogo takiego.")
		return
	}

	key := strings.ToLower(target.Username)
	if p.IsRemembered(key) {
		p.Send(fmt.Sprintf("Już pamiętasz %s.", target.Username))
		return
	}
	if p.Introduced == nil || !p.Introduced[key] {
		p.Send("Nie znasz jeszcze imienia tej osoby — musi się najpierw przedstawić.")
		return
	}
	if len(p.Remembered) >= p.MaxRemembered() {
		p.Send("Nie zdołasz zapamiętać większej liczby osób — najpierw zapomnij kogoś ('zapomnij <imię>').")
		return
	}

	p.Remembered = append(p.Remembered, key)
	_ = w.SavePlayer(p)
	p.Send(fmt.Sprintf("Zapamiętujesz %s.", target.Username))
}

func (w *World) cmdForget(p *Player, args string) {
	query := strings.TrimSpace(args)
	if query == "" {
		p.Send("Kogo chcesz zapomnieć? Użycie: zapomnij <imię>")
		return
	}
	nq := pl.Normalize(query)
	idx := -1
	for i, name := range p.Remembered {
		if pl.Normalize(name) == nq {
			idx = i
			break
		}
	}
	if idx < 0 {
		p.Send("Nie masz takiej osoby wśród zapamiętanych.")
		return
	}
	removed := pl.Capitalize(p.Remembered[idx])
	p.Remembered = append(p.Remembered[:idx], p.Remembered[idx+1:]...)
	_ = w.SavePlayer(p)
	p.Send(fmt.Sprintf("Zapominasz %s.", removed))
}

func (w *World) cmdRemembered(p *Player) {
	if len(p.Remembered) == 0 {
		p.Send("Nie pamiętasz jeszcze żadnych imion innych wędrowców.")
		return
	}
	var b strings.Builder
	b.WriteString("=== Zapamiętane osoby ===\n")
	for _, name := range p.Remembered {
		b.WriteString("  - " + pl.Capitalize(name) + "\n")
	}
	limit := p.MaxRemembered()
	switch {
	case len(p.Remembered) >= limit:
		b.WriteString("Twoja pamięć jest już pełna — aby zapamiętać kogoś nowego, musisz najpierw kogoś zapomnieć.")
	case len(p.Remembered)*4 >= limit*3:
		b.WriteString("Pamiętasz już sporo imion — niedługo zacznie ci brakować miejsca w pamięci.")
	default:
		b.WriteString("Bez trudu zapamiętasz jeszcze kolejne osoby.")
	}
	p.Send(b.String())
}
