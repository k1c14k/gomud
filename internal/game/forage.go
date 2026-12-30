package game

import (
	"goMud/internal/pl"
	"math/rand"
	"strings"
)

// ForageDrop represents a weighted item entry in a room's scavenging/foraging loot table.
type ForageDrop struct {
	ItemPath string
	Weight   int
}

// ForageConfig configures room foraging/scavenging modes.
type ForageConfig struct {
	Mode       string // mudlib-registered mode key (e.g. "scrap", "gather")
	MaxCharges int
	Charges    int
	PhysCost   int
	MentCost   int
	Drops      []ForageDrop
}

func (fc *ForageConfig) pickDrop() string {
	total := 0
	for _, d := range fc.Drops {
		w := d.Weight
		if w <= 0 {
			w = 1
		}
		total += w
	}
	if total <= 0 {
		return ""
	}
	roll := rand.Intn(total)
	acc := 0
	for _, d := range fc.Drops {
		w := d.Weight
		if w <= 0 {
			w = 1
		}
		acc += w
		if roll < acc {
			return d.ItemPath
		}
	}
	return fc.Drops[len(fc.Drops)-1].ItemPath
}

func (w *World) tickForage() {
	for _, r := range w.Rooms {
		if r.Forage != nil && r.Forage.Charges < r.Forage.MaxCharges {
			r.Forage.Charges++
		}
	}
}

func (w *World) cmdForage(p *Player, verb, _ string) {
	r := p.Room
	if r == nil {
		return
	}
	if r.Forage == nil || len(r.Forage.Drops) == 0 {
		if verb == "zbierz" || verb == "zbieraj" {
			p.Send("Nie widać tu niczego wartego zbierania.")
		} else {
			p.Send("Rozglądasz się uważnie, ale nie ma tu niczego wartego przeszukania.")
		}
		return
	}
	if p.InCombat {
		p.Send("Nie możesz teraz szukać — walczysz o życie!")
		return
	}
	if r.IsDark() {
		p.Send("Jest tu zbyt ciemno, żeby cokolwiek wypatrzeć.")
		return
	}

	fc := r.Forage
	physCost := fc.PhysCost
	if physCost <= 0 {
		physCost = 110
	}
	mentCost := fc.MentCost
	if mentCost <= 0 {
		mentCost = 90
	}

	fem := p.Gender == "female"
	if p.PhysicalFatigue >= p.MaxPhysicalFatigue() || (p.PhysicalFatiguePct() >= 94 && p.PhysicalFatigue+physCost > p.MaxPhysicalFatigue()) {
		if fem {
			p.Send("Jesteś zbyt wyczerpana fizycznie, by dalej szukać. Musisz chwilę odpocząć.")
		} else {
			p.Send("Jesteś zbyt wyczerpany fizycznie, by dalej szukać. Musisz chwilę odpocząć.")
		}
		return
	}
	if p.MentalFatigue >= p.MaxMentalFatigue() || (p.MentalFatiguePct() >= 94 && p.MentalFatigue+mentCost > p.MaxMentalFatigue()) {
		if fem {
			p.Send("Jesteś zbyt rozkojarzona i wyczerpana psychicznie, by wypatrzeć coś użytecznego. Musisz chwilę odpocząć.")
		} else {
			p.Send("Jesteś zbyt rozkojarzony i wyczerpany psychicznie, by wypatrzeć coś użytecznego. Musisz chwilę odpocząć.")
		}
		return
	}

	if p.Resting || p.Meditating {
		p.Resting = false
		p.Meditating = false
		p.Send("Podnosisz się z miejsca i zabierasz do przeszukiwania okolicy.")
	}

	var modeSpec *ForageModeSpec
	if w.Config != nil && w.Config.ForageModes != nil {
		modeSpec = w.Config.ForageModes[strings.ToLower(fc.Mode)]
	}
	if modeSpec == nil {
		modeSpec = &ForageModeSpec{
			EmptyMsg:    "W tym miejscu nie zostało już nic wartościowego do znalezienia. Wróć tu później.",
			MissSelfMsg: "Przeszukujesz uważnie okolicę, ale tym razem nie znajdujesz nic użytecznego.",
			MissRoomMsg: "%s uważnie przeszukuje okolicę, ale niczego nie znajduje.",
			FindSelfMsg: "Po chwili poszukiwań odnajdujesz %s.",
			FindDropMsg: "Po chwili poszukiwań odnajdujesz %s, ale nie uniesiesz już więcej — odkładasz znalezisko na ziemię.",
			FindRoomMsg: "%s przeszukuje okolicę i odnajduje %s.",
		}
	}

	if fc.Charges <= 0 {
		p.Send(modeSpec.EmptyMsg)
		return
	}

	p.AddFatigue(physCost, mentCost)

	// ~18% chance to come up empty-handed (without depleting a room charge)
	if rand.Intn(100) < 18 {
		p.Send(modeSpec.MissSelfMsg)
		r.BroadcastVisibleFor(func(viewer *Player) string {
			return safeFmtString(modeSpec.MissRoomMsg, viewer.PlayerNameFor(p, pl.MIA, true))
		}, p)
		return
	}

	itemPath := fc.pickDrop()
	it, err := w.CloneItem(itemPath)
	if err != nil || it == nil {
		p.Send("Nie udało się znaleźć nic przydatnego.")
		return
	}
	fc.Charges--
	p.GainExp(18)

	placedOnGround := false
	if err := p.AddItem(it); err != nil {
		r.AddItem(it)
		placedOnGround = true
	}

	if placedOnGround {
		p.Send(safeFmtString(modeSpec.FindDropMsg, it.Desc.ShortForm(pl.BIE, false)))
	} else {
		p.Send(safeFmtString(modeSpec.FindSelfMsg, it.Desc.ShortForm(pl.BIE, false)))
	}
	r.BroadcastVisibleFor(func(viewer *Player) string {
		return safeFmtString(modeSpec.FindRoomMsg, viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.BIE, false))
	}, p)
	w.pushGMCPCharVitals(p, false)
}
