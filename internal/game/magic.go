package game

import (
	"fmt"
	"goMud/internal/pl"
	"math/rand"
	"strings"
)

// EffectiveMagicZone returns the active magical regime of a Room:
// "enabled", "mythic", "restricted", "suppressed", or "forbidden".
func (r *Room) EffectiveMagicZone() string {
	if r == nil {
		return "restricted"
	}
	if r.MagicZone != "" {
		return r.MagicZone
	}
	if r.WorldRef != nil && r.WorldRef.Config != nil {
		if dc := r.WorldRef.Config.Domain(domainCodeFromPath(r.Path)); dc != nil && dc.MagicMode != "" {
			return dc.MagicMode
		}
	}
	return "restricted"
}

func (p *Player) canUseSpell(sp SpellSpec) bool {
	if p.Skill(SkillMagic) >= sp.MinSkill {
		return true
	}
	if sp.UnlockFlag != "" && p.GetFlag(sp.UnlockFlag) > 0 && p.Skill(SkillMagic) >= sp.MinSkill-sp.UnlockSkillDelta {
		return true
	}
	return false
}

func (w *World) cmdMeditate(p *Player) {
	if p.InCombat {
		p.Send("Nie możesz medytować w trakcie walki!")
		return
	}
	ml := p.magicLabels()
	if p.Meditating {
		p.Send("Już trwasz w głębokiej medytacji.")
		return
	}
	p.Resting = true
	p.Meditating = true
	p.RestedNotified = false
	if p.Room != nil && p.Room.NodePower > 0 {
		p.Send(ml.MeditateNodeMsg)
	} else {
		p.Send(ml.MeditateIdleMsg)
	}
	w.pushGMCPCharStatus(p, false)
	if p.Room != nil {
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s siada nieruchomo i pogrąża się w głębokiej medytacji.", viewer.PlayerNameFor(p, pl.MIA, true))
		}, p)
		w.pushGMCPRoomEntitiesToRoom(p.Room)
	}
}

func (w *World) cmdSpells(p *Player) {
	ml := p.magicLabels()
	var b strings.Builder
	b.WriteString(fmt.Sprintf("=== %s ===\n", ml.SkillName))
	b.WriteString(fmt.Sprintf("%-12s : %s\n", ml.ResourceName, p.ManaDesc()))
	if p.Paradox > 0 {
		b.WriteString(fmt.Sprintf("%-12s : %s\n", ml.TensionName, p.ParadoxDesc()))
	}
	if p.Room != nil && p.Room.NodePower > 0 {
		b.WriteString("Otoczenie    : " + ml.NodeDetectMsg + "\n")
	}

	knownCount := 0
	if w.Config != nil {
		for _, sp := range w.Config.Spells {
			if p.canUseSpell(sp) {
				if knownCount == 0 {
					b.WriteString("Znane zaklęcia:\n")
				}
				b.WriteString(fmt.Sprintf("  %-10s — %s (%s)\n", sp.Key, sp.Name, sp.Summary))
				knownCount++
			}
		}
	}
	if knownCount == 0 {
		b.WriteString(ml.NoSpellsHint)
	}
	p.Send(strings.TrimRight(b.String(), "\n"))
}

func (w *World) cmdCast(p *Player, args string) {
	if !p.Alive {
		p.Send("Nie możesz rzucać zaklęć w tym stanie.")
		return
	}
	r := p.Room
	if r == nil {
		return
	}
	clean := strings.TrimSpace(args)
	if clean == "" {
		w.cmdSpells(p)
		return
	}
	if w.tickCount-p.LastCastTick < 2 {
		p.Send("Musisz złapać oddech przed rzuceniem kolejnego zaklęcia.")
		return
	}

	ml := p.magicLabels()
	fields := strings.Fields(clean)
	if w.Config == nil {
		p.Send("Magia nie jest dostępna w tym świecie.")
		return
	}
	sp, ok := w.Config.ResolveSpell(fields[0])
	if !ok {
		p.Send("Nie znasz takiego zaklęcia. Wpisz 'czary', aby przejrzeć opanowane zaklęcia.")
		return
	}
	if !p.canUseSpell(sp) {
		p.Send(fmt.Sprintf("Nie opanowałeś jeszcze zaklęcia „%s” — potrzebujesz głębszej praktyki.", sp.Name))
		return
	}

	targetQuery := ""
	if len(fields) > 1 {
		targetQuery = strings.TrimSpace(clean[len(fields[0]):])
	}

	zone := r.EffectiveMagicZone()
	manaCost := sp.ManaCost
	if zone == "suppressed" {
		manaCost = (manaCost * 14) / 10
	}

	if p.MaxMana <= 0 {
		p.MaxMana = p.ComputeMaxMana()
	}
	if p.Mana < manaCost {
		p.Send(fmt.Sprintf("Masz w sobie zbyt mało zasobu (%s), by ukształtować to zaklęcie. Odetchnij lub pomedytuj.", strings.ToLower(ml.ResourceName)))
		return
	}

	// Resolve combat target before spending mana for offensive spell
	var targetNPC *NPC
	if sp.EffectKind == "damage" {
		if r.IsDark() {
			p.Send("W tych ciemnościach nie widzisz nikogo, w kogo mógłbyś wycelować zaklęcie.")
			return
		}
		if targetQuery == "" {
			if p.InCombat && p.CombatTarget != nil && p.CombatTarget.NPCRef != nil && p.CombatTarget.Alive {
				targetNPC = p.CombatTarget.NPCRef
			} else {
				p.Send(fmt.Sprintf("W kogo chcesz rzucić zaklęcie „%s”?", sp.Name))
				return
			}
		} else {
			found, ok := pl.MatchFromList(r.NPCs, func(x *NPC) *pl.Descriptor { return x.Desc }, targetQuery)
			if !ok || !found.Alive {
				p.Send("Nie widzisz tu nikogo takiego.")
				return
			}
			targetNPC = found
		}
	}

	p.LastCastTick = w.tickCount
	p.Resting = false
	p.Meditating = false
	w.cancelCounting(p, false)
	p.SpendMana(manaCost)
	p.AddFatigue(15, 30)

	// Calculate tension/paradox gain based on spell vulgarity, zone, and skill
	paradoxGain := 15
	if sp.Vulgar {
		paradoxGain = 110
		switch zone {
		case "enabled":
			paradoxGain = 65
		case "mythic":
			paradoxGain = 85
		case "restricted":
			paradoxGain = 160
		case "suppressed":
			paradoxGain = 185
		case "forbidden":
			paradoxGain = 200
		}
	} else {
		switch zone {
		case "enabled":
			paradoxGain = 0
		case "mythic":
			paradoxGain = 10
		case "restricted":
			paradoxGain = 25
		case "suppressed":
			paradoxGain = 35
		case "forbidden":
			paradoxGain = 55
		}
	}
	// Higher magic skill reduces tension slightly
	skillRed := p.Skill(SkillMagic) / 3
	if paradoxGain > 0 {
		paradoxGain -= skillRed
		if paradoxGain < 10 {
			paradoxGain = 10
		}
	}
	if paradoxGain > 0 {
		p.AddParadox(paradoxGain)
	}

	// Domain-specific consequences for vulgar magic
	if sp.Vulgar {
		dc := w.Config.Domain(domainCodeFromPath(r.Path))
		if zone == "forbidden" {
			loss := 45
			forbMsg := "Magia w tych stronach brzmi fałszywie i obco — czujesz, jak niepojęty chłód wdziera się w zakamarki twojego umysłu."
			if dc != nil {
				if dc.MagicForbiddenSanityLoss > 0 {
					loss = dc.MagicForbiddenSanityLoss
				}
				if dc.MagicForbiddenMsg != "" {
					forbMsg = dc.MagicForbiddenMsg
				}
			}
			p.AddSanityLoss(loss)
			p.Send(forbMsg)
		}
		if dc != nil && dc.AlertFlag != "" && matchesDomainAlert(dc, r.Path, "") {
			p.IncFlag(dc.AlertFlag, 2)
			if dc.AlertSpellMsg != "" {
				p.Send(dc.AlertSpellMsg)
			}
		}
	}

	// Execute spell effect
	magicPower := p.Skill(SkillMagic) + p.Stats[StatINT]/2 + p.Stats[StatWIS]/2
	if zone == "suppressed" {
		magicPower = (magicPower * 7) / 10
	} else if zone == "enabled" {
		magicPower = (magicPower * 12) / 10
	}

	switch sp.EffectKind {
	case "light":
		wasDark := r.IsDark()
		p.ArcaneLightTicks = 45 + p.Skill(SkillMagic)/2
		selfMsg := sp.CastSelfMsg
		if selfMsg == "" {
			selfMsg = fmt.Sprintf("Rzucasz zaklęcie %s — nad twoją dłonią zapala się jasne światło.", sp.Name)
		}
		roomMsg := sp.CastRoomMsg
		if roomMsg == "" {
			roomMsg = "Nad dłonią %s rozbłyska jasne, magiczne światło."
		}
		p.Send(selfMsg)
		r.BroadcastFor(func(viewer *Player) string {
			return safeFmtString(roomMsg, viewer.PlayerNameFor(p, pl.DOP, false))
		}, p)
		if wasDark && !r.IsDark() {
			p.Send(r.FormatForPlayer(p))
		}

	case "heal":
		heal := 8 + magicPower/8
		p.HP += heal
		if p.HP > p.MaxHP {
			p.HP = p.MaxHP
		}
		p.RecoverFatigue(0, 140+magicPower*2)
		selfMsg := sp.CastSelfMsg
		if selfMsg == "" {
			selfMsg = "Skupiasz swoją moc — zmęczenie ustępuje, a drobne rany delikatnie się zasklepiają."
		}
		roomMsg := sp.CastRoomMsg
		if roomMsg == "" {
			roomMsg = "%s bierze głęboki oddech, a wokół jego dłoni migocze łagodna poświata."
		}
		p.Send(selfMsg)
		r.BroadcastVisibleFor(func(viewer *Player) string {
			return safeFmtString(roomMsg, viewer.PlayerNameFor(p, pl.MIA, true))
		}, p)

	case "ward":
		p.WardPower = 5 + magicPower/14
		p.WardTicks = 25 + p.Skill(SkillMagic)/3
		selfMsg := sp.CastSelfMsg
		if selfMsg == "" {
			selfMsg = fmt.Sprintf("Tkasz wokół siebie ochronne zaklęcie %s.", sp.Name)
		}
		roomMsg := sp.CastRoomMsg
		if roomMsg == "" {
			roomMsg = "Powietrze wokół %s zadrżało lekko, tworząc ledwie widoczną osłonę."
		}
		p.Send(selfMsg)
		r.BroadcastVisibleFor(func(viewer *Player) string {
			return safeFmtString(roomMsg, viewer.PlayerNameFor(p, pl.DOP, false))
		}, p)

	case "damage":
		dmg := 14 + magicPower/4 + rand.Intn(10)
		targetNPC.HP -= dmg
		selfMsg := sp.CastSelfMsg
		if selfMsg == "" {
			selfMsg = fmt.Sprintf("Wyciągasz dłoń i ciskasz zaklęciem %s prosto w %%s!", sp.Name)
		}
		roomMsg := sp.CastRoomMsg
		if roomMsg == "" {
			roomMsg = "Z dłoni %s wystrzeliwuje gwałtowne wyładowanie energii, uderzając w %s!"
		}
		p.Send(safeFmtString(selfMsg, targetNPC.Desc.ShortForm(pl.BIE, false)))
		r.BroadcastVisibleFor(func(viewer *Player) string {
			return safeFmtString(roomMsg,
				viewer.PlayerNameFor(p, pl.DOP, false), targetNPC.Desc.ShortForm(pl.BIE, false))
		}, p)
		if targetNPC.HP <= 0 {
			w.handleDeath(p.Living, targetNPC.Living)
		} else {
			w.startCombat(p.Living, targetNPC.Living)
		}
	}

	// Tension/Paradox Backlash check on vulgar magic when high
	if sp.Vulgar && p.Paradox >= 600 && p.Alive {
		chance := 35
		if p.Paradox >= 850 {
			chance = 75
		}
		if rand.Intn(100) < chance {
			w.triggerParadoxBacklash(p, sp)
		}
	}

	w.pushGMCPCharVitals(p, false)
	w.pushGMCPCharStatus(p, false)
	if r != nil {
		w.pushGMCPRoomEntitiesToRoom(r)
	}
}

func (w *World) triggerParadoxBacklash(p *Player, sp SpellSpec) {
	backlashDmg := 8 + p.Paradox/70
	p.HP -= backlashDmg
	p.AddFatigue(40, 120)
	p.ReduceParadox(280)
	selfMsg := sp.BacklashSelfMsg
	if selfMsg == "" {
		selfMsg = "Powietrze pęka z ogłuszającym trzaskiem — gwałtowne odbicie mocy szarpie twoim ciałem i umysłem!"
	}
	roomMsg := sp.BacklashRoomMsg
	if roomMsg == "" {
		roomMsg = "Przestrzeń wokół %s pęka z oślepiającym błyskiem i głuchym hukiem wyładowania!"
	}
	p.Send(selfMsg)
	if p.Room != nil {
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return safeFmtString(roomMsg, viewer.PlayerNameFor(p, pl.DOP, false))
		}, p)
	}
	if p.HP <= 0 {
		w.handleDeath(nil, p.Living)
	}
}
