package game

import (
	"fmt"
	"goMud/internal/pl"
	"math/rand"
)

func (w *World) tickNPCAI() {
	for _, r := range w.Rooms {
		if len(r.Players) == 0 {
			// Save cycles when nobody is in the room to hear/see ambient chat/acts.
			continue
		}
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
