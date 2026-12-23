package game

import (
	"goMud/internal/pl"
	"goMud/internal/vm"
	"strings"
)

type NPCKind int

const (
	NPCMonster NPCKind = iota
	NPCCreature
)

type AskTopic struct {
	Keywords []string
	Answer   string
	Callback string // optional GMSL method name on NPC VMObject
}

type NaturalAttack struct {
	Slot       int
	Hit        int
	Pen        int
	DamageType int
	Weight     int
	Desc       string
}

type HitLocSpec struct {
	Slot   int
	AC     [3]int
	Weight int
	Desc   string
}

// NPC represents a monster (humanoid using weapons/armour) or creature (unarmed natural attacks/hitlocs).
type NPC struct {
	*Living
	ID         string
	ScriptPath string
	VMObject   *vm.Object
	Kind       NPCKind
	RaceForms  pl.NounForms

	Chats              []string
	ChatInterval       int
	ChatTimer          int
	CombatChats        []string
	CombatChatInterval int
	CombatChatTimer    int
	Acts               []string
	ActInterval        int
	ActTimer           int

	AskTopics     []AskTopic
	DefaultAnswer string
	Aggressive    bool

	UnarmedAttacks []NaturalAttack
	CustomHitLocs  []HitLocSpec
}

func NewNPC(id, scriptPath string, vmObj *vm.Object) *NPC {
	desc := pl.NewDescriptor()
	liv := NewLiving(desc)
	npc := &NPC{
		Living:     liv,
		ID:         id,
		ScriptPath: scriptPath,
		VMObject:   vmObj,
		Kind:       NPCMonster,
	}
	liv.NPCRef = npc
	return npc
}

func (n *NPC) FindAskTopic(topic string) (*AskTopic, bool) {
	norm := pl.Normalize(topic)
	if norm == "" {
		return nil, false
	}
	for i := range n.AskTopics {
		t := &n.AskTopics[i]
		for _, kw := range t.Keywords {
			nkw := pl.Normalize(kw)
			if nkw == "" {
				continue
			}
			if nkw == norm {
				return t, true
			}
			if len(nkw) < 4 {
				if hasWholeWord(norm, nkw) {
					return t, true
				}
			} else if strings.Contains(norm, nkw) {
				return t, true
			}
		}
	}
	return nil, false
}

func (n *NPC) Ask(topic string) string {
	if t, ok := n.FindAskTopic(topic); ok {
		return t.Answer
	}
	if n.DefaultAnswer != "" {
		return n.DefaultAnswer
	}
	return "Nie wiem nic na ten temat."
}

func (n *NPC) InspectText() string {
	var b strings.Builder
	b.WriteString(strings.TrimRight(n.Long, "\n"))
	b.WriteString("\n")
	b.WriteString(n.Desc.CapShort(pl.MIA) + " jest " + n.HealthDesc() + ".\n")
	if len(n.Wielded) > 0 {
		names := make([]string, len(n.Wielded))
		for i, w := range n.Wielded {
			names[i] = w.Short(pl.BIE)
		}
		b.WriteString("Dzierży: " + strings.Join(names, ", ") + ".\n")
	}
	if len(n.Worn) > 0 {
		names := make([]string, len(n.Worn))
		for i, a := range n.Worn {
			names[i] = a.Short(pl.BIE)
		}
		b.WriteString("Ma na sobie: " + strings.Join(names, ", ") + ".\n")
	}
	return strings.TrimRight(b.String(), "\n")
}
