package game

import (
	"fmt"
	"goMud/internal/pl"
	"strings"
)

// CountTask tracks an active timed 'policz' action for items whose quantity is perceived as "wiele".
type CountTask struct {
	Location   string // "inv" or "room"
	RoomPath   string
	GroupKey   string
	SampleDesc *pl.Descriptor
	Counted    int
	Total      int
	StepSize   int
}

func (w *World) cancelCounting(p *Player, notify bool) {
	if p == nil || p.Counting == nil {
		return
	}
	p.Counting = nil
	if notify {
		p.Send("Przerywasz liczenie.")
	}
}

func countMatchingGroupTotal(items []*Item, owner *Living, groupKey string) int {
	total := 0
	for _, it := range items {
		if itemGroupKey(it, owner) == groupKey {
			total += it.UnitQty()
		}
	}
	return total
}

func formatExactNounPhrase(desc *pl.Descriptor, n int, c pl.Case) string {
	if desc == nil {
		return fmt.Sprintf("%d", n)
	}
	if n == 1 {
		return fmt.Sprintf("1 %s", desc.ShortForm(c, false))
	}
	nounCase := c
	if c == pl.MIA || c == pl.BIE {
		if desc.Gender() == pl.MeskiOs || !pl.UsesNominativePlural(n) {
			nounCase = pl.DOP
		}
	}
	return fmt.Sprintf("%d %s", n, desc.ShortForm(nounCase, true))
}

func (w *World) cmdCount(p *Player, args string) {
	query := strings.TrimSpace(args)
	if query == "" {
		p.Send("Co chcesz policzyć? Użycie: policz <przedmiot>")
		return
	}
	if p.InCombat {
		p.Send("Nie masz głowy do liczenia w trakcie walki!")
		return
	}
	if p.Room != nil && p.Room.IsDark() {
		p.Send("Jest zbyt ciemno, żeby cokolwiek policzyć.")
		return
	}

	_ = p.GetMoney()

	// Find matching group in inventory first, then on room floor
	loc := ""
	var matchedGroup *ItemGroup
	for _, g := range GroupItems(p.Inventory, p.Living) {
		if g.Sample.Desc.Matches(query) {
			copyG := g
			matchedGroup = &copyG
			loc = "inv"
			break
		}
	}
	if matchedGroup == nil && p.Room != nil {
		for _, g := range GroupItems(p.Room.Items, nil) {
			if g.Sample.Desc.Matches(query) {
				copyG := g
				matchedGroup = &copyG
				loc = "room"
				break
			}
		}
	}
	if matchedGroup == nil {
		p.Send("Nie widzisz tu niczego takiego do policzenia.")
		return
	}

	intel := p.Stats[StatINT]
	maxQuick := pl.MaxQuickCount(intel)
	if matchedGroup.Count <= maxQuick {
		if loc == "inv" {
			p.Send(fmt.Sprintf("Nie musisz liczyć — od razu widzisz, że masz przy sobie %s.",
				pl.FormatCounted(matchedGroup.Sample.Desc, matchedGroup.Count, pl.BIE, maxQuick, false)))
		} else {
			p.Send(fmt.Sprintf("Nie musisz liczyć — od razu widzisz, że %s %s.",
				strings.ToLower(pl.FormatFloorVerb(matchedGroup.Count, maxQuick)),
				pl.FormatCounted(matchedGroup.Sample.Desc, matchedGroup.Count, pl.MIA, maxQuick, false)))
		}
		return
	}

	if p.MentalFatiguePct() >= 94 {
		if p.Gender == "female" {
			p.Send("Jesteś zbyt wyczerpana psychicznie, by skupić się na liczeniu. Odpocznij chwilę.")
		} else {
			p.Send("Jesteś zbyt wyczerpany psychicznie, by skupić się na liczeniu. Odpocznij chwilę.")
		}
		return
	}

	step := pl.CountStepForInt(intel)
	roomPath := ""
	if p.Room != nil {
		roomPath = p.Room.Path
	}
	owner := p.Living
	if loc == "room" {
		owner = nil
	}

	p.Counting = &CountTask{
		Location:   loc,
		RoomPath:   roomPath,
		GroupKey:   itemGroupKey(matchedGroup.Sample, owner),
		SampleDesc: matchedGroup.Sample.Desc,
		Counted:    0,
		Total:      matchedGroup.Count,
		StepSize:   step,
	}
	p.Send(fmt.Sprintf("Zaczynasz uważnie liczyć %s...", matchedGroup.Sample.Desc.ShortForm(pl.BIE, true)))
	w.pushGMCPCharStatus(p, false)
	if p.Room != nil {
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s pochyla się i zaczyna skrupulatnie liczyć %s.",
				viewer.PlayerNameFor(p, pl.MIA, true), matchedGroup.Sample.Desc.ShortForm(pl.BIE, true))
		}, p)
	}
}

func (w *World) tickCounting() {
	for _, p := range w.Players {
		task := p.Counting
		if task == nil {
			continue
		}
		if !p.Alive || p.InCombat {
			w.cancelCounting(p, false)
			continue
		}
		if p.Room == nil || p.Room.Path != task.RoomPath || p.Room.IsDark() {
			w.cancelCounting(p, true)
			continue
		}

		// Verify items are still present in the same location
		var currentTotal int
		if task.Location == "inv" {
			currentTotal = countMatchingGroupTotal(p.Inventory, p.Living, task.GroupKey)
		} else {
			currentTotal = countMatchingGroupTotal(p.Room.Items, nil, task.GroupKey)
		}
		if currentTotal != task.Total || currentTotal <= 0 {
			w.cancelCounting(p, true)
			continue
		}

		if p.MentalFatiguePct() >= 98 {
			p.Counting = nil
			if p.Gender == "female" {
				p.Send("Gubisz rachubę ze zmęczenia psychicznego i przerywasz liczenie.")
			} else {
				p.Send("Gubisz rachubę ze zmęczenia psychicznego i przerywasz liczenie.")
			}
			continue
		}

		p.AddFatigue(0, 6)
		task.Counted += task.StepSize
		if task.Counted < task.Total {
			p.Send(fmt.Sprintf("Liczysz %s: ... %d ...", task.SampleDesc.ShortForm(pl.BIE, true), task.Counted))
			continue
		}

		// Finished!
		p.Counting = nil
		exactPhrase := formatExactNounPhrase(task.SampleDesc, task.Total, pl.DOP)
		if p.Gender == "female" {
			p.Send(fmt.Sprintf("Doliczyłaś się dokładnie %s.", exactPhrase))
		} else {
			p.Send(fmt.Sprintf("Doliczyłeś się dokładnie %s.", exactPhrase))
		}
		w.pushGMCPCharStatus(p, false)
		w.pushGMCPCharVitals(p, false)
	}
}
