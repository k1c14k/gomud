package game

import (
	"fmt"
	"goMud/internal/pl"
	"math/rand"
	"strings"
)

func matchesDomainAlert(dc *DomainConfig, roomPath, targetScript string) bool {
	if dc == nil {
		return false
	}
	if dc.AlertExcludeSubstr != "" {
		if strings.Contains(roomPath, dc.AlertExcludeSubstr) || (targetScript != "" && strings.Contains(targetScript, dc.AlertExcludeSubstr)) {
			return false
		}
	}
	if dc.AlertIncludeSubstr != "" && !strings.Contains(roomPath, dc.AlertIncludeSubstr) {
		return false
	}
	return true
}

func (w *World) startCombat(attacker, defender *Living) {
	if attacker == nil || defender == nil || attacker == defender || !attacker.Alive || !defender.Alive {
		return
	}
	if attacker.Resting || attacker.Meditating {
		attacker.Resting = false
		attacker.Meditating = false
	}
	if attacker.IsPlayer && attacker.PlayerRef != nil {
		w.cancelCounting(attacker.PlayerRef, false)
	}
	if defender.Resting || defender.Meditating {
		defender.Resting = false
		defender.Meditating = false
		if defender.IsPlayer && defender.PlayerRef != nil {
			defender.PlayerRef.Send("Zrywasz się na równe nogi do walki!")
		}
	}
	if defender.IsPlayer && defender.PlayerRef != nil {
		w.cancelCounting(defender.PlayerRef, false)
	}
	attacker.InCombat = true
	attacker.CombatTarget = defender
	if !defender.InCombat || defender.CombatTarget == nil || !defender.CombatTarget.Alive {
		defender.InCombat = true
		defender.CombatTarget = attacker
	}
	if attacker.IsPlayer && attacker.PlayerRef != nil {
		if attacker.Room != nil && !attacker.Room.IsDark() && defender.NPCRef != nil && w.Config != nil {
			if dc := w.Config.Domain(domainCodeFromPath(attacker.Room.Path)); dc != nil && dc.AlertFlag != "" && matchesDomainAlert(dc, attacker.Room.Path, defender.NPCRef.ScriptPath) {
				attacker.PlayerRef.IncFlag(dc.AlertFlag, 2)
				if dc.AlertCombatMsg != "" {
					attacker.PlayerRef.Send(dc.AlertCombatMsg)
				}
			}
		}
		w.pushGMCPCharStatus(attacker.PlayerRef, false)
	}
	if defender.IsPlayer && defender.PlayerRef != nil {
		w.pushGMCPCharStatus(defender.PlayerRef, false)
	}
	if attacker.Room != nil {
		w.pushGMCPRoomEntitiesToRoom(attacker.Room)
	}
}

func (w *World) clearCombat(liv *Living) {
	if liv == nil {
		return
	}
	wasInCombat := liv.InCombat
	liv.InCombat = false
	liv.CombatTarget = nil
	room := liv.Room
	if room != nil {
		var changedPlayers []*Player
		for _, p := range room.Players {
			if p.CombatTarget == liv {
				p.InCombat = false
				p.CombatTarget = nil
				changedPlayers = append(changedPlayers, p)
			}
		}
		for _, n := range room.NPCs {
			if n.CombatTarget == liv {
				n.InCombat = false
				n.CombatTarget = nil
				if n.Alive {
					// Re-target another alive combatant still attacking this NPC (multiplayer combat)
					var nextTarget *Living
					for _, p := range room.Players {
						if p.Alive && p.InCombat && p.CombatTarget == n.Living {
							nextTarget = p.Living
							break
						}
					}
					if nextTarget == nil {
						for _, other := range room.NPCs {
							if other != n && other.Alive && other.InCombat && other.CombatTarget == n.Living {
								nextTarget = other.Living
								break
							}
						}
					}
					if nextTarget != nil {
						n.InCombat = true
						n.CombatTarget = nextTarget
					}
				}
			}
		}
		for _, p := range changedPlayers {
			w.pushGMCPCharStatus(p, false)
		}
		w.pushGMCPRoomEntitiesToRoom(room)
	}
	if wasInCombat && liv.IsPlayer && liv.PlayerRef != nil {
		w.pushGMCPCharStatus(liv.PlayerRef, false)
	}
}

func (w *World) tickCombat() {
	// Snapshot active combatants to safely handle deaths/moves during iteration.
	var combatants []*Living
	for _, r := range w.Rooms {
		for _, p := range r.Players {
			if p.Alive && p.InCombat && p.CombatTarget != nil {
				combatants = append(combatants, p.Living)
			}
		}
		for _, n := range r.NPCs {
			if n.Alive && n.InCombat && n.CombatTarget != nil {
				combatants = append(combatants, n.Living)
			}
		}
	}

	for _, atk := range combatants {
		if !atk.Alive || !atk.InCombat || atk.CombatTarget == nil {
			continue
		}
		def := atk.CombatTarget
		if !def.Alive || def.Room == nil || def.Room != atk.Room {
			atk.InCombat = false
			atk.CombatTarget = nil
			continue
		}
		w.executeCombatRound(atk, def)
	}
}

type chosenAttack struct {
	hit        int
	pen        int
	dmgType    int
	skill      string
	weaponDesc string // instrumental phrase ("maczetą", "kłami", "pięściami")
	firearm    *Item
}

func pickAttack(atk *Living) chosenAttack {
	// Creature with unarmed natural attacks
	if atk.NPCRef != nil && len(atk.NPCRef.UnarmedAttacks) > 0 && len(atk.Wielded) == 0 {
		totalWeight := 0
		for _, na := range atk.NPCRef.UnarmedAttacks {
			w := na.Weight
			if w <= 0 {
				w = 10
			}
			totalWeight += w
		}
		roll := rand.Intn(totalWeight)
		acc := 0
		for _, na := range atk.NPCRef.UnarmedAttacks {
			w := na.Weight
			if w <= 0 {
				w = 10
			}
			acc += w
			if roll < acc {
				return chosenAttack{
					hit:        na.Hit,
					pen:        na.Pen,
					dmgType:    na.DamageType,
					skill:      SkillUnarmCombat,
					weaponDesc: na.Desc,
				}
			}
		}
	}

	// Wielded weapon
	if len(atk.Wielded) > 0 {
		wep := atk.Wielded[rand.Intn(len(atk.Wielded))]
		ca := chosenAttack{
			hit:        wep.Hit,
			pen:        wep.Pen,
			dmgType:    wep.DamageTypes,
			skill:      WeaponTypeToSkill(wep.WeaponType),
			weaponDesc: wep.Desc.ShortForm(pl.NAR, false),
		}
		if wep.IsFirearm {
			ca.firearm = wep
		}
		return ca
	}

	// Default bare-handed combat
	return chosenAttack{
		hit:        12,
		pen:        10,
		dmgType:    DmgBludgeon,
		skill:      SkillUnarmCombat,
		weaponDesc: "pięściami",
	}
}

func dmgTypeIndex(mask int) int {
	// Pick one damage type index: 0=slash, 1=bludgeon, 2=impale
	var opts []int
	if mask&DmgSlash != 0 {
		opts = append(opts, 0)
	}
	if mask&DmgBludgeon != 0 {
		opts = append(opts, 1)
	}
	if mask&DmgImpale != 0 {
		opts = append(opts, 2)
	}
	if len(opts) == 0 {
		return 1
	}
	return opts[rand.Intn(len(opts))]
}

func pickHitLoc(def *Living) (string, [3]int) {
	if def.NPCRef != nil && len(def.NPCRef.CustomHitLocs) > 0 {
		totalW := 0
		for _, hl := range def.NPCRef.CustomHitLocs {
			w := hl.Weight
			if w <= 0 {
				w = 10
			}
			totalW += w
		}
		roll := rand.Intn(totalW)
		acc := 0
		for _, hl := range def.NPCRef.CustomHitLocs {
			w := hl.Weight
			if w <= 0 {
				w = 10
			}
			acc += w
			if roll < acc {
				return hl.Desc, hl.AC
			}
		}
	}

	// Standard humanoid hit location distribution
	roll := rand.Intn(100)
	var loc HitLoc
	switch {
	case roll < 15:
		loc = LocHead
	case roll < 55:
		loc = LocBody
	case roll < 75:
		loc = LocArms
	case roll < 90:
		loc = LocLegs
	default:
		loc = LocFeet
	}
	return HitLocPolishBIE(loc), def.EffectiveAC(loc)
}

func livingNameForViewer(viewer *Player, liv *Living, c pl.Case, cap bool) string {
	if liv == nil {
		return ""
	}
	if liv.IsPlayer && liv.PlayerRef != nil {
		return viewer.PlayerNameFor(liv.PlayerRef, c, cap)
	}
	if cap {
		return liv.Desc.CapShort(c)
	}
	return liv.Desc.ShortForm(c, false)
}

func (w *World) executeCombatRound(atk, def *Living) {
	room := atk.Room
	if room == nil {
		return
	}

	ca := pickAttack(atk)

	// Firearm regional rules & ammunition consumption
	if ca.firearm != nil {
		zone := room.EffectiveFirearmZone()
		var dc *DomainConfig
		if w.Config != nil {
			dc = w.Config.Domain(domainCodeFromPath(room.Path))
		}
		if zone == "disabled" {
			jamMsg := "Naciskasz spust, ale rozlega się tylko głuche kliknięcie — broń palna nie wypala!"
			if dc != nil && dc.FirearmJamMsg != "" {
				jamMsg = dc.FirearmJamMsg
			}
			if atk.IsPlayer && atk.PlayerRef != nil {
				atk.PlayerRef.Send(jamMsg)
			}
			room.BroadcastVisibleFor(func(viewer *Player) string {
				return fmt.Sprintf("%s naciska spust, ale broń palna zacina się głucho.", livingNameForViewer(viewer, atk, pl.MIA, true))
			}, atk.PlayerRef)
			return
		}
		if ca.firearm.AmmoLoaded <= 0 {
			if atk.IsPlayer && atk.PlayerRef != nil {
				atk.PlayerRef.Send("Iglica klika pusto — musisz przeładować broń albo sięgnąć po inny oręż!")
			}
			ca.hit = 6
			ca.pen = 6
			ca.dmgType = DmgBludgeon
			ca.skill = SkillWepClub
			ca.weaponDesc = "kolbą"
		} else {
			ca.firearm.AmmoLoaded--
			if atk.IsPlayer && atk.PlayerRef != nil && dc != nil && matchesDomainAlert(dc, room.Path, "") {
				if dc.AlertFlag != "" {
					atk.PlayerRef.IncFlag(dc.AlertFlag, 2)
				}
				if dc.AlertFirearmMsg != "" {
					atk.PlayerRef.Send(dc.AlertFirearmMsg)
				} else if dc.FirearmAlertMsg != "" {
					atk.PlayerRef.Send(dc.FirearmAlertMsg)
				}
			}
		}
	}

	atkPenalty := 0
	if atk.IsPlayer {
		if atk.PhysicalFatiguePct() >= 85 || atk.MentalFatiguePct() >= 85 {
			atkPenalty = 24
		} else if atk.PhysicalFatiguePct() >= 70 || atk.MentalFatiguePct() >= 70 {
			atkPenalty = 12
		}
		atk.AddFatigue(35, 20)
	}
	defPenalty := 0
	if def.IsPlayer {
		if def.PhysicalFatiguePct() >= 85 || def.MentalFatiguePct() >= 85 {
			defPenalty = 24
		} else if def.PhysicalFatiguePct() >= 70 || def.MentalFatiguePct() >= 70 {
			defPenalty = 12
		}
		def.AddFatigue(20, 20)
	}
	atkRoll := atk.Stats[StatDEX] + atk.Skill(ca.skill) + ca.hit + rand.Intn(40) - atkPenalty
	defRoll := def.Stats[StatDEX] + def.Skill(SkillDefence) + def.Skill(SkillParry)/2 + def.ShieldBlockBonus()*3 + rand.Intn(40) - defPenalty

	if atkRoll < defRoll {
		// Miss / parry
		if atk.IsPlayer {
			atk.PlayerRef.Send(fmt.Sprintf("Chybiasz %s, atakując %s.", ca.weaponDesc, livingNameForViewer(atk.PlayerRef, def, pl.BIE, false)))
		}
		if def.IsPlayer {
			def.PlayerRef.Send(fmt.Sprintf("%s atakuje cię %s, ale udaje ci się uniknąć ciosu.", livingNameForViewer(def.PlayerRef, atk, pl.MIA, true), ca.weaponDesc))
		}
		room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s próbuje trafić %s %s, lecz chybia.",
				livingNameForViewer(viewer, atk, pl.MIA, true),
				livingNameForViewer(viewer, def, pl.BIE, false),
				ca.weaponDesc)
		}, atk.PlayerRef, def.PlayerRef)
		return
	}

	locDesc, locAC := pickHitLoc(def)
	dtIdx := dmgTypeIndex(ca.dmgType)
	armor := locAC[dtIdx]

	rawDmg := (ca.pen + atk.Stats[StatSTR]/2 + rand.Intn(12)) - armor/2
	if rawDmg < 2 {
		rawDmg = 2
	}
	if def.WardTicks > 0 && def.WardPower > 0 {
		absorbed := def.WardPower
		if absorbed > rawDmg-1 {
			absorbed = rawDmg - 1
		}
		if absorbed > 0 {
			rawDmg -= absorbed
			if def.IsPlayer && def.PlayerRef != nil {
				wardMsg := "Twoja magiczna osłona rozbłyska, łagodząc siłę uderzenia!"
				if w.Config != nil && w.Config.Magic.WardBlockMsg != "" {
					wardMsg = w.Config.Magic.WardBlockMsg
				}
				def.PlayerRef.Send(wardMsg)
			}
		}
	}
	def.HP -= rawDmg

	severity := "lekko draśnięciem raniąc"
	switch {
	case rawDmg >= 28:
		severity = "potężnie miażdżąc"
	case rawDmg >= 18:
		severity = "ciężko raniąc"
	case rawDmg >= 10:
		severity = "poważnie raniąc"
	case rawDmg >= 5:
		severity = "raniąc"
	}

	if atk.IsPlayer {
		atk.PlayerRef.Send(fmt.Sprintf("Trafiasz %s %s w %s, %s!", livingNameForViewer(atk.PlayerRef, def, pl.BIE, false), ca.weaponDesc, locDesc, severity))
	}
	if def.IsPlayer {
		def.PlayerRef.Send(fmt.Sprintf("%s trafia cię %s w %s, %s! Czujesz, że jesteś %s.", livingNameForViewer(def.PlayerRef, atk, pl.MIA, true), ca.weaponDesc, locDesc, severity, def.HealthDesc()))
		w.pushGMCPCharVitals(def.PlayerRef, false)
	}
	if atk.IsPlayer {
		w.pushGMCPCharVitals(atk.PlayerRef, false)
	}
	w.pushGMCPRoomEntitiesToRoom(room)
	room.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s trafia %s %s w %s.",
			livingNameForViewer(viewer, atk, pl.MIA, true),
			livingNameForViewer(viewer, def, pl.BIE, false),
			ca.weaponDesc, locDesc)
	}, atk.PlayerRef, def.PlayerRef)

	if def.HP <= 0 {
		w.handleDeath(atk, def)
	}
}

func (w *World) handleDeath(killer, victim *Living) {
	room := victim.Room
	victim.Alive = false
	w.clearCombat(victim)

	if victim.IsPlayer {
		p := victim.PlayerRef
		if room != nil {
			room.BroadcastVisibleFor(func(viewer *Player) string {
				return fmt.Sprintf("%s pada bez przytomności na ziemię!", viewer.PlayerNameFor(p, pl.MIA, true))
			}, p)
		}
		p.Send("Świat wiruje ci przed oczami i tracisz przytomność...")
		respawnRoom := p.HomeRoom
		respawnMsg := ""
		if room != nil && w.Config != nil {
			if dc := w.Config.Domain(domainCodeFromPath(room.Path)); dc != nil {
				if dc.RespawnRoom != "" {
					respawnRoom = dc.RespawnRoom
				}
				if dc.RespawnMsg != "" {
					respawnMsg = dc.RespawnMsg
				}
			}
		}
		if respawnRoom == "" {
			respawnRoom = w.StartingRoom
		}
		if respawnMsg == "" {
			if w.Config != nil && w.Config.DefaultDeathMsg != "" {
				respawnMsg = w.Config.DefaultDeathMsg
			} else {
				respawnMsg = "Po chwili budzisz się w bezpiecznym miejscu, cudem uchodząc z życiem."
			}
		}
		p.Send(respawnMsg)
		p.Alive = true
		p.Resting = false
		p.PhysicalFatigue = p.MaxPhysicalFatigue() / 2
		p.MentalFatigue = p.MaxMentalFatigue() / 2
		p.HP = p.MaxHP / 2
		if p.HP < 10 {
			p.HP = 10
		}
		_ = w.MovePlayer(p, respawnRoom, "", false)
		return
	}

	// NPC death -> create corpse container with all inventory & money
	npc := victim.NPCRef
	if room != nil {
		if killer != nil && killer.IsPlayer && killer.PlayerRef != nil {
			kp := killer.PlayerRef
			kp.Send(fmt.Sprintf("Pokonujesz %s! %s pada martwy na ziemię.", npc.Desc.ShortForm(pl.BIE, false), npc.Desc.CapShort(pl.MIA)))
			statSum := 0
			for _, s := range npc.Stats {
				statSum += s
			}
			skillSum := 0
			for _, v := range npc.Skills {
				skillSum += v
			}
			expGain := 40 + statSum/2 + skillSum/2
			kp.GainExp(expGain)
			if kp.Gender == "female" {
				kp.Send("Czujesz, że zdobyłaś cenne doświadczenie bojowe.")
			} else {
				kp.Send("Czujesz, że zdobyłeś cenne doświadczenie bojowe.")
			}
			w.pushGMCPCharVitals(kp, false)
			w.pushGMCPCharStatus(kp, false)
			// Share combat EXP with party members present in the same room
			if kp.Party != nil {
				shared := (expGain * 7) / 10
				if shared < 10 {
					shared = 10
				}
				for _, m := range kp.Party.Members {
					if m != kp && m.Alive && m.Room == room {
						m.GainExp(shared)
						m.Send("Dzielisz z drużyną cenne doświadczenie z pokonanego przeciwnika.")
						w.pushGMCPCharVitals(m, false)
					}
				}
			}
		}
		var killerPlayer *Player
		if killer != nil {
			killerPlayer = killer.PlayerRef
		}
		room.BroadcastVisible(fmt.Sprintf("%s pada martwy na ziemię!", npc.Desc.CapShort(pl.MIA)), killerPlayer)

		corpse := w.createCorpse(npc)
		room.AddItem(corpse)
		room.RemoveNPC(npc)
		w.pushGMCPRoomEntitiesToRoom(room)
	}
}

func (w *World) createCorpse(npc *NPC) *Item {
	corpse := NewItem(w.nextID("corpse"), "corpse", nil)
	genName := npc.Desc.ShortForm(pl.DOP, false)
	corpse.Desc.SetName(pl.NewNounForms(
		[]string{"zwłoki", "zwłok", "zwłokom", "zwłoki", "zwłokami", "zwłokach"},
		[]string{"zwłoki", "zwłok", "zwłokom", "zwłoki", "zwłokami", "zwłokach"},
		pl.NijakiNos,
	))
	corpse.Desc.AddName(pl.NewNounForms(
		[]string{"ciało", "ciała", "ciału", "ciało", "ciałem", "ciele"},
		[]string{"ciała", "ciał", "ciałom", "ciała", "ciałami", "ciałach"},
		pl.NijakiNos,
	))
	corpse.Desc.SetShort(pl.NewNounForms(
		[]string{"zwłoki " + genName, "zwłok " + genName, "zwłokom " + genName, "zwłoki " + genName, "zwłokami " + genName, "zwłokach " + genName},
		[]string{"zwłoki " + genName, "zwłok " + genName, "zwłokom " + genName, "zwłoki " + genName, "zwłokami " + genName, "zwłokach " + genName},
		pl.NijakiNos,
	))
	corpse.Long = fmt.Sprintf("Martwe ciało (%s). Możesz je obejrzeć i zabrać ekwipunek.", npc.Desc.ShortForm(pl.MIA, false))
	corpse.IsContainer = true
	corpse.Open = true
	corpse.NoGet = true
	corpse.IsCorpse = true
	corpse.DecaySeconds = 300
	_ = npc.GetMoney() // materialize legacy Money into physical coins stack if present
	reg := activeCurrencies(w)
	for _, it := range npc.Inventory {
		corpse.AddItem(it, reg)
	}
	npc.Inventory = nil
	npc.Wielded = nil
	npc.Worn = nil
	npc.Money = 0
	return corpse
}

func (w *World) cmdFlee(p *Player) {
	if !p.InCombat {
		p.Send("Przecież z nikim nie walczysz.")
		return
	}
	if p.Room == nil || len(p.Room.Exits) == 0 {
		p.Send("Nie masz dokąd uciec!")
		return
	}
	ex := p.Room.Exits[rand.Intn(len(p.Room.Exits))]
	p.Resting = false
	p.AddFatigue(90, 70)
	p.Send("Rzucasz się do panicznej ucieczki!")
	p.Room.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s rzuca się do ucieczki!", viewer.PlayerNameFor(p, pl.MIA, true))
	}, p)
	_ = w.MovePlayer(p, ex.TargetRoom, ex.Direction, false)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func formatActionLine(npc *NPC, act string) string {
	trimmed := strings.TrimSpace(act)
	if strings.HasPrefix(strings.ToLower(trimmed), "emote ") {
		body := strings.TrimSpace(trimmed[6:])
		return npc.Desc.CapShort(pl.MIA) + " " + body
	}
	return npc.Desc.CapShort(pl.MIA) + " " + trimmed
}
