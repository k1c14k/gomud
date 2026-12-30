package game

import (
	"fmt"
	"goMud/internal/pl"
	"goMud/internal/vm"
	"strings"
)

func (w *World) cmdDrinkWater(p *Player, args string) {
	r := p.Room
	if r == nil {
		return
	}

	// Clean leading "sie" / "się" safely for UTF-8
	fields := strings.Fields(strings.TrimSpace(args))
	if len(fields) > 0 && pl.Normalize(fields[0]) == "sie" {
		fields = fields[1:]
	}
	clean := strings.Join(fields, " ")

	// 1. Check if drinking from a water source in the room
	if r.Water != nil {
		matchedPlace := ""
		if clean == "" {
			if len(r.Water.Places) > 0 {
				matchedPlace = r.Water.Places[0]
			} else {
				matchedPlace = "wody"
			}
		} else {
			normClean := pl.Normalize(clean)
			for _, place := range r.Water.Places {
				np := pl.Normalize(place)
				if np == normClean || strings.Contains(np, normClean) || strings.Contains(normClean, np) ||
					normClean == "wody" || normClean == "wode" {
					matchedPlace = place
					break
				}
			}
		}
		if matchedPlace != "" {
			if p.IsFullDrink() {
				p.Send(p.FullDrinkMsg())
				return
			}
			p.Thirst = minInt(MaxThirst, p.Thirst+300)
			p.RecoverFatigue(80, 60)
			w.pushGMCPCharVitals(p, false)
			if r.VMObject != nil && r.VMObject.HasMethod("DrinkEffect") {
				ctx := w.newContext(p, r, nil, nil)
				if _, err := w.VM.Call(r.VMObject, "DrinkEffect", []vm.Value{vm.NewStringValue(matchedPlace)}, ctx); err == nil {
					return
				}
			}
			p.Send("Gasząc pragnienie, pijesz chłodną wodę.")
			r.BroadcastVisibleFor(func(viewer *Player) string {
				return fmt.Sprintf("%s pije wodę %s.", viewer.PlayerNameFor(p, pl.MIA, true), matchedPlace)
			}, p)
			return
		}
	}

	// 2. Otherwise check if drinking from an item in inventory
	if clean != "" {
		w.cmdDrinkItem(p, clean)
		return
	}

	p.Send("Nie ma tu źródła wody, z którego można by się napić.")
}

func (w *World) cmdFillVessel(p *Player, query string) {
	r := p.Room
	if r == nil || r.Water == nil {
		p.Send("Nie ma tu źródła wody, żeby cokolwiek napełnić.")
		return
	}
	if query == "" {
		p.Send("Co chcesz napełnić wodą?")
		return
	}
	it, ok := pl.MatchFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if !ok {
		p.Send("Nie masz przy sobie takiego pojemnika.")
		return
	}
	if !it.Refillable {
		p.Send(fmt.Sprintf("Nie możesz napełnić %s wodą.", it.Desc.ShortForm(pl.DOP, false)))
		return
	}
	it.Servings = it.MaxServings
	it.DrinkValue = 220
	it.AlcoValue = 0
	it.DrinkName = "czysta woda"
	p.Send(fmt.Sprintf("Napełniasz %s chłodną, czystą wodą.", it.Desc.ShortForm(pl.BIE, false)))
	r.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s napełnia %s wodą.", viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.BIE, false))
	}, p)
}
