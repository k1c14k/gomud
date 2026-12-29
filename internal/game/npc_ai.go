package game

import (
	"fmt"
	"goMud/internal/pl"
	"math/rand"
)

func (w *World) checkAggressiveNPCs(r *Room, preferred *Player) {
	if r == nil || r.Sanctuary || r.IsDark() || len(r.Players) == 0 || len(r.NPCs) == 0 {
		return
	}
	var target *Player
	if preferred != nil && preferred.Alive && preferred.WizardLevel == 0 && preferred.State >= StatePlaying && preferred.Room == r {
		target = preferred
	} else {
		for _, p := range r.Players {
			if p.Alive && p.WizardLevel == 0 && p.State >= StatePlaying {
				target = p
				break
			}
		}
	}
	if target == nil {
		return
	}
	for _, n := range r.NPCs {
		if !n.Alive || !n.Aggressive || n.InCombat {
			continue
		}
		target.Send(fmt.Sprintf("%s rzuca się na ciebie!", n.Desc.CapShort(pl.MIA)))
		r.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s rzuca się na %s!", n.Desc.CapShort(pl.MIA), viewer.PlayerNameFor(target, pl.BIE, false))
		}, target)
		w.startCombat(n.Living, target.Living)
	}
}

func (w *World) tickNPCAI() {
	for _, r := range w.Rooms {
		if len(r.Players) == 0 {
			// Save cycles when nobody is in the room to hear/see ambient chat/acts.
			continue
		}
		w.checkAggressiveNPCs(r, nil)
		for _, n := range r.NPCs {
			if !n.Alive {
				continue
			}

			if n.InCombat {
				if n.CombatChatInterval > 0 && len(n.CombatChats) > 0 {
					n.CombatChatTimer++
					if n.CombatChatTimer >= n.CombatChatInterval {
						n.CombatChatTimer = 0
						line := n.CombatChats[rand.Intn(len(n.CombatChats))]
						r.Broadcast(fmt.Sprintf("%s krzyczy: %s", n.Desc.CapShort(pl.MIA), line))
					}
				}
			} else {
				if n.ChatInterval > 0 && len(n.Chats) > 0 {
					n.ChatTimer++
					if n.ChatTimer >= n.ChatInterval {
						n.ChatTimer = 0
						line := n.Chats[rand.Intn(len(n.Chats))]
						r.Broadcast(fmt.Sprintf("%s mówi: %s", n.Desc.CapShort(pl.MIA), line))
					}
				}
			}

			if n.ActInterval > 0 && len(n.Acts) > 0 {
				n.ActTimer++
				if n.ActTimer >= n.ActInterval {
					n.ActTimer = 0
					act := n.Acts[rand.Intn(len(n.Acts))]
					r.BroadcastVisible(formatActionLine(n, act))
				}
			}
		}
	}
}
