package game

import (
	"goMud/internal/pl"
	"goMud/internal/vm"
	"strings"
	"testing"
)

func newGenericTestWorld(t *testing.T) *World {
	t.Helper()
	machine := vm.NewVirtualMachine()
	w, err := NewWorld(t.TempDir(), t.TempDir(), "", 900, machine)
	if err != nil {
		t.Fatalf("NewWorld failed: %v", err)
	}
	t.Cleanup(func() {
		w.Stop()
		machine.Stop()
	})
	return w
}

func registerStandardTestSpells(w *World) {
	w.Config.Spells = []SpellSpec{
		{
			Key:        "swiatlo",
			Aliases:    []string{"blysk"},
			Name:       "Błysk Światła",
			EffectKind: "light",
			Vulgar:     false,
			ManaCost:   20,
			MinSkill:   10,
			Summary:    "przywołuje magiczne światło",
		},
		{
			Key:        "ukojenie",
			Aliases:    []string{"leczenie"},
			Name:       "Ukojenie",
			EffectKind: "heal",
			Vulgar:     false,
			ManaCost:   30,
			MinSkill:   15,
			Summary:    "koi zmęczenie i drobne rany",
		},
		{
			Key:              "tarcza",
			Aliases:          []string{"oslona"},
			Name:             "Magiczna Osłona",
			EffectKind:       "ward",
			Vulgar:           false,
			ManaCost:         35,
			MinSkill:         25,
			UnlockFlag:       "mage_init",
			UnlockSkillDelta: 10,
			Summary:          "tworzy ochronną tarczę",
		},
		{
			Key:              "iskra",
			Aliases:          []string{"blyskawica"},
			Name:             "Magiczna Iskra",
			EffectKind:       "damage",
			Vulgar:           true,
			ManaCost:         45,
			MinSkill:         30,
			UnlockFlag:       "mage_init",
			UnlockSkillDelta: 10,
			Summary:          "ciska wyładowaniem energii",
		},
	}
}

func TestMultiDenominationCurrencySpendAndFormat(t *testing.T) {
	w := newGenericTestWorld(t)
	w.Currencies.RegisterCurrency("korony", "korony królewskie", 1, []string{"korona", "korony"})
	w.Currencies.RegisterCoin("zlote", "korony", 100, 4, "Złota moneta.",
		[]string{"złota korona", "złotej korony", "złotej koronie", "złotą koronę", "złotą koroną", "złotej koronie"},
		[]string{"złote korony", "złotych koron", "złotym koronom", "złote korony", "złotymi koronami", "złotych koronach"},
		"", "", pl.Zenski, nil, []string{"korona", "korony"})
	w.Currencies.RegisterCoin("srebrne", "korony", 10, 3, "Srebrna moneta.",
		[]string{"srebrny grosz", "srebrnego grosza", "srebrnemu groszowi", "srebrnego grosza", "srebrnym groszem", "srebrnym groszu"},
		[]string{"srebrne grosze", "srebrnych groszy", "srebrnym groszom", "srebrne grosze", "srebrnymi groszami", "srebrnych groszach"},
		"", "", pl.MeskiNosZyw, nil, []string{"grosz", "grosze"})
	w.Currencies.RegisterCoin("miedziaki", "korony", 1, 2, "Miedziany fenig.",
		[]string{"fenig", "feniga", "fenigowi", "feniga", "fenigiem", "fenigu"},
		[]string{"fenigi", "fenigów", "fenigom", "fenigi", "fenigami", "fenigach"},
		"", "", pl.MeskiNosZyw, nil, []string{"fenig", "fenigi"})

	p := NewPlayerSession(w, make(chan string, 16), make(chan string, 64))
	p.SetIdentity("Magus", "male")

	p.AddCurrency("korony", 235)
	if got := p.GetCoinCount("zlote"); got != 2 {
		t.Fatalf("expected 2 gold coins, got %d", got)
	}
	if got := p.GetCoinCount("srebrne"); got != 3 {
		t.Fatalf("expected 3 silver coins, got %d", got)
	}
	if got := p.GetCoinCount("miedziaki"); got != 5 {
		t.Fatalf("expected 5 copper coins, got %d", got)
	}

	if !p.SpendCurrency("korony", 12) {
		t.Fatalf("expected SpendCurrency to succeed")
	}
	if got := p.GetCurrency("korony"); got != 223 {
		t.Fatalf("expected 223 base units remaining, got %d", got)
	}

	formatted := w.Currencies.FormatExactCurrency("korony", 125, pl.MIA)
	if !strings.Contains(formatted, "korona") || !strings.Contains(formatted, "grosze") || !strings.Contains(formatted, "fenigów") {
		t.Fatalf("unexpected formatted multi-denomination currency: %q", formatted)
	}
}

func TestMagicNodeMeditateAndSpells(t *testing.T) {
	w := newGenericTestWorld(t)
	registerStandardTestSpells(w)
	w.Config.EnsureDomain("arcana").MagicMode = "enabled"

	p := NewPlayerSession(w, make(chan string, 16), make(chan string, 64))
	p.SetIdentity("Celeste", "female")
	p.SetSkill(SkillMagic, 35)
	p.State = StatePlaying
	w.Players["celeste"] = p

	darkNode := NewRoom("arcana/wieza/komnata", nil)
	darkNode.WorldRef = w
	darkNode.Short = "Komnata Mocy"
	darkNode.Long = "Ciche sanktuarium."
	darkNode.BaseLight = 0
	darkNode.NodePower = 2
	w.Rooms[darkNode.Path] = darkNode
	darkNode.AddPlayer(p)

	if !darkNode.IsDark() {
		t.Fatalf("expected room to be dark before casting swiatlo")
	}

	startMana := p.Mana
	w.cmdCast(p, "swiatlo")
	if darkNode.IsDark() {
		t.Fatalf("expected ArcaneLight to illuminate dark room")
	}
	if p.Mana >= startMana {
		t.Fatalf("expected mana to decrease after casting swiatlo")
	}

	// Immediate second cast should be blocked by 1-round (2-tick) cast cooldown
	w.cmdCast(p, "tarcza")
	if p.WardTicks != 0 {
		t.Fatalf("expected cast cooldown to block back-to-back cast on same tick")
	}

	w.tickCount += 2
	w.cmdCast(p, "tarcza")
	if p.WardTicks <= 0 || p.WardPower <= 0 {
		t.Fatalf("expected tarcza to activate ward (ticks=%d, power=%d)", p.WardTicks, p.WardPower)
	}

	p.HP = p.MaxHP - 20
	p.AddFatigue(0, 200)
	hpBefore := p.HP
	mentBefore := p.MentalFatigue
	w.tickCount += 2
	w.cmdCast(p, "ukojenie")
	if p.HP <= hpBefore || p.MentalFatigue >= mentBefore {
		t.Fatalf("expected ukojenie to heal and reduce mental fatigue")
	}

	npc := NewNPC("npc_1", "arcana/test/wrog", nil)
	npc.Desc.SetName(pl.NewSimpleNoun("widmo", pl.NijakiNos))
	npc.MaxHP = 200
	npc.HP = 200
	darkNode.AddNPC(npc)

	w.tickCount += 2
	w.cmdCast(p, "iskra widmo")
	if npc.HP >= 200 {
		t.Fatalf("expected iskra to deal damage to NPC")
	}
	if p.Paradox <= 0 {
		t.Fatalf("expected vulgar spell iskra to generate tension/paradox")
	}
	w.clearCombat(p.Living)

	manaBefore := p.Mana
	paradoxBefore := p.Paradox
	w.cmdMeditate(p)
	w.tickFatigue()
	if p.Mana <= manaBefore {
		t.Fatalf("expected meditating in node to restore mana (before=%d, after=%d)", manaBefore, p.Mana)
	}
	if p.Paradox >= paradoxBefore {
		t.Fatalf("expected meditating in node to reduce paradox (before=%d, after=%d)", paradoxBefore, p.Paradox)
	}
}

func TestMagicForbiddenZoneSanityAndPersistence(t *testing.T) {
	w := newGenericTestWorld(t)
	registerStandardTestSpells(w)
	dc := w.Config.EnsureDomain("cursed")
	dc.MagicMode = "forbidden"
	dc.MagicForbiddenSanityLoss = 45
	dc.MagicForbiddenMsg = "Zakazana magia wstrząsa twoim umysłem."

	p := NewPlayerSession(w, make(chan string, 16), make(chan string, 64))
	p.SetIdentity("Badacz", "male")
	p.SetSkill(SkillMagic, 40)
	p.State = StatePlaying
	w.Players["badacz"] = p

	r := NewRoom("cursed/miasto/rynek", nil)
	r.WorldRef = w
	r.Short = "Stary Rynek"
	w.Rooms[r.Path] = r
	r.AddPlayer(p)

	if r.EffectiveMagicZone() != "forbidden" {
		t.Fatalf("expected cursed room magic zone to be forbidden, got %q", r.EffectiveMagicZone())
	}

	npc := NewNPC("npc_2", "cursed/test/wrog", nil)
	npc.Desc.SetName(pl.NewSimpleNoun("zjawa", pl.Zenski))
	npc.MaxHP = 200
	npc.HP = 200
	r.AddNPC(npc)

	w.cmdCast(p, "iskra zjawa")
	if p.SanityLoss <= 0 {
		t.Fatalf("expected vulgar magic in forbidden zone to cause SanityLoss")
	}

	if err := w.SavePlayer(p); err != nil {
		t.Fatalf("SavePlayer failed: %v", err)
	}
	acc, err := w.Accounts.Load("Badacz")
	if err != nil {
		t.Fatalf("Load account failed: %v", err)
	}
	if acc.Mana != p.Mana || acc.Paradox != p.Paradox || acc.MaxMana != p.MaxMana {
		t.Fatalf("persisted magic state mismatch: got mana=%d/%d paradox=%d, want %d/%d %d",
			acc.Mana, acc.MaxMana, acc.Paradox, p.Mana, p.MaxMana, p.Paradox)
	}
}
