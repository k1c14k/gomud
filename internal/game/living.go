package game

import (
	"fmt"
	"goMud/internal/pl"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	MaxHunger           = 1000
	MaxThirst           = 1000
	FullHungerThreshold = 950
	FullThirstThreshold = 950
	MaxSanityLoss       = 1000
	MaxParadox          = 1000
)

// Living represents shared state for Players and NPCs.
type Living struct {
	Desc      *pl.Descriptor
	Long      string
	Gender    string // "male", "female", "neuter"
	Stats     [6]int // STR, DEX, CON, INT, WIS, DIS
	HP        int
	MaxHP     int
	Skills          map[string]int
	Money           int
	Exp             int
	TotalExp        int
	Weight          int
	Height    int
	Hunger          int // 0 (głodny) .. 1000 (najedzony)
	Thirst          int // 0 (spragniony) .. 1000 (napojony)
	Intox           int // 0 (trzeźwy) .. 200 (pijany)
	PhysicalFatigue  int // 0 (wypoczęty) .. MaxPhysicalFatigue()
	MentalFatigue    int // 0 (skupiony) .. MaxMentalFatigue()
	SanityLoss       int // 0 (zrównoważony) .. MaxSanityLoss (bliski obłędu)
	Mana             int // 0 .. MaxMana
	MaxMana          int
	Paradox          int // 0 .. MaxParadox
	WardPower        int // temporary arcane shield absorption
	WardTicks        int // ticks remaining for arcane shield
	ArcaneLightTicks int // ticks remaining for arcane light spell
	Resting          bool
	Meditating       bool
	RestedNotified   bool
	Inventory       []*Item
	Wielded   []*Item
	Worn      []*Item

	Room         *Room
	WorldRef     *World
	InCombat     bool
	CombatTarget *Living
	Alive        bool
	IsPlayer     bool
	PlayerRef    *Player
	NPCRef       *NPC
}

func NewLiving(desc *pl.Descriptor) *Living {
	l := &Living{
		Desc:   desc,
		Gender: "male",
		Stats:  [6]int{25, 25, 25, 25, 25, 25},
		Skills: make(map[string]int),
		Weight: 75000,
		Height: 175,
		Hunger: 700,
		Thirst: 700,
		Alive:  true,
	}
	l.MaxHP = l.ComputeMaxHP()
	l.HP = l.MaxHP
	l.MaxMana = l.ComputeMaxMana()
	l.Mana = l.MaxMana
	return l
}

func (l *Living) ComputeMaxMana() int {
	m := 60 + l.Stats[StatINT]*2 + l.Stats[StatWIS]*2 + l.Stats[StatDIS] + l.Skill(SkillMagic)*2
	if m < 40 {
		m = 40
	}
	return m
}

func (l *Living) SpendMana(amount int) bool {
	if amount <= 0 {
		return true
	}
	if l.Mana < amount {
		return false
	}
	l.Mana -= amount
	return true
}

func (l *Living) RecoverMana(amount int) {
	if amount <= 0 {
		return
	}
	if l.MaxMana <= 0 {
		l.MaxMana = l.ComputeMaxMana()
	}
	l.Mana += amount
	if l.Mana > l.MaxMana {
		l.Mana = l.MaxMana
	}
}

func (l *Living) AddParadox(amount int) {
	if amount <= 0 {
		return
	}
	l.Paradox += amount
	if l.Paradox > MaxParadox {
		l.Paradox = MaxParadox
	}
}

func (l *Living) ReduceParadox(amount int) {
	if amount <= 0 {
		return
	}
	l.Paradox -= amount
	if l.Paradox < 0 {
		l.Paradox = 0
	}
}

func (l *Living) ManaPct() int {
	if l.MaxMana <= 0 {
		l.MaxMana = l.ComputeMaxMana()
	}
	if l.MaxMana <= 0 {
		return 100
	}
	pct := (l.Mana * 100) / l.MaxMana
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func (l *Living) currencies() *CurrencyRegistry {
	if l != nil && l.WorldRef != nil && l.WorldRef.Currencies != nil {
		return l.WorldRef.Currencies
	}
	return sharedFallbackCurrencies
}

func (l *Living) magicLabels() *MagicLabels {
	if l != nil && l.WorldRef != nil && l.WorldRef.Config != nil {
		return &l.WorldRef.Config.Magic
	}
	return &defaultWorldConfigForFallback.Magic
}

var defaultWorldConfigForFallback = NewDefaultWorldConfig()

func (l *Living) ManaDesc() string {
	ml := l.magicLabels()
	pct := l.ManaPct()
	idx := 0
	switch {
	case pct >= 90:
		idx = 5
	case pct >= 70:
		idx = 4
	case pct >= 45:
		idx = 3
	case pct >= 20:
		idx = 2
	case pct > 0:
		idx = 1
	default:
		idx = 0
	}
	if l.Gender == "female" && ml.ManaDescsFemale[idx] != "" {
		return ml.ManaDescsFemale[idx]
	}
	return ml.ManaDescs[idx]
}

func (l *Living) ParadoxDesc() string {
	ml := l.magicLabels()
	switch {
	case l.Paradox < 120:
		return ml.TensionDescs[0]
	case l.Paradox < 320:
		return ml.TensionDescs[1]
	case l.Paradox < 600:
		return ml.TensionDescs[2]
	case l.Paradox < 850:
		return ml.TensionDescs[3]
	default:
		return ml.TensionDescs[4]
	}
}

func (l *Living) ComputeMaxHP() int {
	con := l.Stats[StatCON]
	str := l.Stats[StatSTR]
	hp := 40 + con*4 + str
	if hp < 20 {
		hp = 20
	}
	return hp
}

func (l *Living) MaxPhysicalFatigue() int {
	v := 800 + l.Stats[StatCON]*30 + l.Stats[StatSTR]*10
	if v < 600 {
		v = 600
	}
	return v
}

func (l *Living) MaxMentalFatigue() int {
	v := 800 + l.Stats[StatWIS]*20 + l.Stats[StatDIS]*20 + l.Stats[StatINT]*10
	if v < 600 {
		v = 600
	}
	return v
}

func (l *Living) PhysicalFatiguePct() int {
	maxF := l.MaxPhysicalFatigue()
	if maxF <= 0 {
		return 0
	}
	pct := (l.PhysicalFatigue * 100) / maxF
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func (l *Living) MentalFatiguePct() int {
	maxF := l.MaxMentalFatigue()
	if maxF <= 0 {
		return 0
	}
	pct := (l.MentalFatigue * 100) / maxF
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func (l *Living) AddFatigue(phys, ment int) {
	if phys > 0 {
		l.PhysicalFatigue += phys
		if maxF := l.MaxPhysicalFatigue(); l.PhysicalFatigue > maxF {
			l.PhysicalFatigue = maxF
		}
		l.RestedNotified = false
	}
	if ment > 0 {
		l.MentalFatigue += ment
		if maxF := l.MaxMentalFatigue(); l.MentalFatigue > maxF {
			l.MentalFatigue = maxF
		}
		l.RestedNotified = false
	}
}

func (l *Living) RecoverFatigue(phys, ment int) {
	if phys > 0 {
		l.PhysicalFatigue -= phys
		if l.PhysicalFatigue < 0 {
			l.PhysicalFatigue = 0
		}
	}
	if ment > 0 {
		l.MentalFatigue -= ment
		if l.MentalFatigue < 0 {
			l.MentalFatigue = 0
		}
	}
}

func (l *Living) SetStats(stats [6]int) {
	l.Stats = stats
	l.MaxHP = l.ComputeMaxHP()
	l.HP = l.MaxHP
	l.MaxMana = l.ComputeMaxMana()
	l.Mana = l.MaxMana
}

func (l *Living) GainExp(amount int) {
	if amount <= 0 {
		return
	}
	l.Exp += amount
	l.TotalExp += amount
}

func (l *Living) ExpDesc() string {
	return ExpDesc(l.Exp)
}

func (l *Living) Skill(name string) int {
	if l.Skills == nil {
		return 0
	}
	return l.Skills[strings.ToLower(name)]
}

func (l *Living) SetSkill(name string, val int) {
	if l.Skills == nil {
		l.Skills = make(map[string]int)
	}
	k := strings.ToLower(name)
	l.Skills[k] = val
	if k == SkillMagic {
		newMax := l.ComputeMaxMana()
		if newMax > l.MaxMana {
			l.Mana += newMax - l.MaxMana
		}
		l.MaxMana = newMax
		if l.Mana > l.MaxMana {
			l.Mana = l.MaxMana
		}
	}
}

func (l *Living) MaxCarryWeight() int {
	return 20000 + l.Stats[StatSTR]*1000
}

func (l *Living) CarryingWeight() int {
	total := 0
	for _, it := range l.Inventory {
		total += it.TotalWeight()
	}
	return total
}

func (l *Living) AddItem(it *Item) error {
	if l.CarryingWeight()+it.TotalWeight() > l.MaxCarryWeight() {
		return fmt.Errorf("Nie udźwigniesz już więcej.")
	}
	l.ForceAddItem(it)
	return nil
}

func (l *Living) ForceAddItem(it *Item) {
	if it.IsMoney {
		reg := l.currencies()
		cid := it.effectiveCoinID(reg)
		for _, existing := range l.Inventory {
			if existing.IsMoney && existing.effectiveCoinID(reg) == cid {
				existing.Quantity += it.UnitQty()
				l.SyncMoney()
				return
			}
		}
	}
	l.Inventory = append(l.Inventory, it)
	if it.IsMoney {
		l.SyncMoney()
	}
}

func (l *Living) RemoveItem(it *Item) bool {
	l.Unwield(it)
	l.RemoveArmour(it)
	for i, cur := range l.Inventory {
		if cur == it {
			l.Inventory = append(l.Inventory[:i], l.Inventory[i+1:]...)
			if it.IsMoney {
				l.SyncMoney()
			}
			return true
		}
	}
	return false
}

func (l *Living) nextCoinID() string {
	if l != nil && l.WorldRef != nil {
		return l.WorldRef.nextID("coin")
	}
	return "coin"
}

func (l *Living) SyncMoney() {
	reg := l.currencies()
	defSys := reg.DefaultSystemID()
	total := 0
	for _, it := range l.Inventory {
		if it.IsMoney && it.effectiveCurrencyID(reg) == defSys {
			if cs, ok := reg.CoinByID(it.effectiveCoinID(reg)); ok {
				total += it.UnitQty() * cs.UnitsInSystem
			}
		}
	}
	l.Money = total
}

func (l *Living) GetCoinCount(coinID string) int {
	reg := l.currencies()
	if cs, ok := reg.CoinByID(coinID); ok && cs.SystemID == reg.DefaultSystemID() {
		_ = l.GetMoney()
	}
	total := 0
	for _, it := range l.Inventory {
		if it.IsMoney && it.effectiveCoinID(reg) == coinID {
			total += it.UnitQty()
		}
	}
	return total
}

func (l *Living) GetMoney() int {
	reg := l.currencies()
	defSys := reg.DefaultSystemID()
	hasStack := false
	total := 0
	for _, it := range l.Inventory {
		if it.IsMoney && it.effectiveCurrencyID(reg) == defSys {
			hasStack = true
			if cs, ok := reg.CoinByID(it.effectiveCoinID(reg)); ok {
				total += it.UnitQty() * cs.UnitsInSystem
			}
		}
	}
	if !hasStack && l.Money > 0 {
		for _, ca := range reg.SplitIntoCoins(defSys, l.Money) {
			l.Inventory = append(l.Inventory, reg.NewCoinItem(l.nextCoinID(), ca.Coin.ID, ca.Qty))
		}
		return l.Money
	}
	l.Money = total
	return total
}

// GetCurrency returns the total value held in the given currency system (in its base units).
func (l *Living) GetCurrency(systemID string) int {
	reg := l.currencies()
	sys := reg.GetSystem(systemID)
	if sys.ID == reg.DefaultSystemID() {
		return l.GetMoney()
	}
	total := 0
	for _, it := range l.Inventory {
		if it.IsMoney && it.effectiveCurrencyID(reg) == sys.ID {
			if cs, ok := reg.CoinByID(it.effectiveCoinID(reg)); ok {
				total += it.UnitQty() * cs.UnitsInSystem
			}
		}
	}
	return total
}

func (l *Living) AddMoney(amount int) {
	l.AddCurrency(l.currencies().DefaultSystemID(), amount)
}

func (l *Living) AddCurrency(systemID string, baseUnits int) {
	if baseUnits == 0 {
		return
	}
	if baseUnits < 0 {
		l.SpendCurrency(systemID, -baseUnits)
		return
	}
	reg := l.currencies()
	sys := reg.GetSystem(systemID)
	if sys.ID == reg.DefaultSystemID() {
		_ = l.GetMoney()
	}
	for _, ca := range reg.SplitIntoCoins(sys.ID, baseUnits) {
		l.ForceAddItem(reg.NewCoinItem(l.nextCoinID(), ca.Coin.ID, ca.Qty))
	}
}

func (l *Living) SpendMoney(amount int) bool {
	return l.SpendCurrency(l.currencies().DefaultSystemID(), amount)
}

// SpendCurrency deducts baseUnits of systemID from physical coins, making change from larger denominations if needed.
func (l *Living) SpendCurrency(systemID string, baseUnits int) bool {
	if baseUnits <= 0 {
		return true
	}
	reg := l.currencies()
	sys := reg.GetSystem(systemID)
	totalHeld := l.GetCurrency(sys.ID)
	if totalHeld < baseUnits {
		return false
	}

	if len(sys.CoinsDescOrder) == 1 {
		rem := baseUnits
		kept := l.Inventory[:0]
		for _, it := range l.Inventory {
			if it.IsMoney && it.effectiveCurrencyID(reg) == sys.ID && rem > 0 {
				q := it.UnitQty()
				if q <= rem {
					rem -= q
					continue
				}
				it.Quantity = q - rem
				rem = 0
			}
			kept = append(kept, it)
		}
		l.Inventory = kept
		l.SyncMoney()
		return true
	}

	newTotal := totalHeld - baseUnits
	kept := l.Inventory[:0]
	for _, it := range l.Inventory {
		if it.IsMoney && it.effectiveCurrencyID(reg) == sys.ID {
			continue
		}
		kept = append(kept, it)
	}
	l.Inventory = kept
	if newTotal > 0 {
		for _, ca := range reg.SplitIntoCoins(sys.ID, newTotal) {
			l.ForceAddItem(reg.NewCoinItem(l.nextCoinID(), ca.Coin.ID, ca.Qty))
		}
	}
	l.SyncMoney()
	return true
}

func (l *Living) TakeMoneyStack(newID string, amount int) *Item {
	return l.TakeCoinStack(newID, l.currencies().DefaultCoinID(), amount)
}

// TakeCoinStack removes qty physical coins of coinID from inventory and returns them as a new stack Item.
func (l *Living) TakeCoinStack(newID, coinID string, qty int) *Item {
	reg := l.currencies()
	if qty <= 0 || l.GetCoinCount(coinID) < qty {
		return nil
	}
	rem := qty
	kept := l.Inventory[:0]
	for _, it := range l.Inventory {
		if it.IsMoney && it.effectiveCoinID(reg) == coinID && rem > 0 {
			q := it.UnitQty()
			if q <= rem {
				rem -= q
				continue
			}
			it.Quantity = q - rem
			rem = 0
		}
		kept = append(kept, it)
	}
	l.Inventory = kept
	l.SyncMoney()
	return reg.NewCoinItem(newID, coinID, qty)
}

func (l *Living) FormatAllMoneyDesc(intel int) string {
	_ = l.GetMoney()
	reg := l.currencies()
	maxQuick := pl.MaxQuickCount(intel)
	var parts []string
	for _, cs := range reg.AllCoins() {
		cnt := l.GetCoinCount(cs.ID)
		if cnt > 0 {
			parts = append(parts, pl.FormatCounted(cs.NewDesc(), cnt, pl.MIA, maxQuick, false))
		}
	}
	if len(parts) == 0 {
		return "brak"
	}
	return strings.Join(parts, ", ")
}

func (l *Living) IsWielded(it *Item) bool {
	for _, w := range l.Wielded {
		if w == it {
			return true
		}
	}
	return false
}

func (l *Living) IsWorn(it *Item) bool {
	for _, w := range l.Worn {
		if w == it {
			return true
		}
	}
	return false
}

func (l *Living) HandsUsed() int {
	used := 0
	for _, w := range l.Wielded {
		if w.Hands == HandsBoth {
			used += 2
		} else {
			used += 1
		}
	}
	for _, a := range l.Worn {
		if a.IsShield {
			used += 1
		}
	}
	return used
}

func (l *Living) Wield(it *Item) error {
	if !it.IsWeapon {
		return fmt.Errorf("%s nie jest bronią.", it.Desc.CapShort(pl.MIA))
	}
	if l.IsWielded(it) {
		return fmt.Errorf("Już dzierżysz %s.", it.Desc.ShortForm(pl.BIE, false))
	}
	needed := 1
	if it.Hands == HandsBoth {
		needed = 2
	}
	if l.HandsUsed()+needed > 2 {
		return fmt.Errorf("Nie masz wolnych rąk, żeby dobyć %s.", it.Desc.ShortForm(pl.DOP, false))
	}
	l.Wielded = append(l.Wielded, it)
	return nil
}

func (l *Living) Unwield(it *Item) bool {
	for i, w := range l.Wielded {
		if w == it {
			l.Wielded = append(l.Wielded[:i], l.Wielded[i+1:]...)
			return true
		}
	}
	return false
}

func (l *Living) Wear(it *Item) error {
	if !it.IsArmour && !it.IsShield {
		return fmt.Errorf("%s nie nadaje się do założenia.", it.Desc.CapShort(pl.MIA))
	}
	if l.IsWorn(it) {
		return fmt.Errorf("Już masz na sobie %s.", it.Desc.ShortForm(pl.BIE, false))
	}
	if it.IsShield {
		if l.HandsUsed()+1 > 2 {
			return fmt.Errorf("Nie masz wolnej ręki na tarczę.")
		}
		for _, w := range l.Worn {
			if w.IsShield {
				return fmt.Errorf("Już używasz innej tarczy (%s).", w.Desc.ShortForm(pl.DOP, false))
			}
		}
	} else {
		for loc := range it.AC {
			for _, w := range l.Worn {
				if _, conflict := w.AC[loc]; conflict {
					return fmt.Errorf("Masz już założone %s na tej części ciała.", w.Desc.ShortForm(pl.BIE, false))
				}
			}
		}
	}
	l.Worn = append(l.Worn, it)
	return nil
}

func (l *Living) RemoveArmour(it *Item) bool {
	for i, w := range l.Worn {
		if w == it {
			l.Worn = append(l.Worn[:i], l.Worn[i+1:]...)
			return true
		}
	}
	return false
}

func (l *Living) EffectiveAC(loc HitLoc) [3]int {
	var total [3]int
	for _, a := range l.Worn {
		if ac, ok := a.AC[loc]; ok {
			total[0] += ac[0]
			total[1] += ac[1]
			total[2] += ac[2]
		}
	}
	return total
}

func (l *Living) ShieldBlockBonus() int {
	for _, a := range l.Worn {
		if a.IsShield {
			return a.ShieldBonus
		}
	}
	return 0
}

func (l *Living) ActiveLight() int {
	total := 0
	for _, it := range l.Inventory {
		total += it.ActiveLight()
	}
	return total
}

func (l *Living) Present(query string) bool {
	_, ok := pl.MatchFromList(l.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	return ok
}

func padRightRunes(s string, width int) string {
	n := utf8.RuneCountInString(s)
	if n >= width {
		return s
	}
	return s + strings.Repeat(" ", width-n)
}

func (l *Living) HealthDesc() string {
	if l.MaxHP <= 0 {
		return "w nieznanej kondycji"
	}
	pct := (l.HP * 100) / l.MaxHP
	fem := l.Gender == "female"
	switch {
	case pct >= 98:
		return "w pełni sił"
	case pct >= 85:
		if fem {
			return "lekko draśnięta"
		}
		return "lekko draśnięty"
	case pct >= 70:
		if fem {
			return "lekko ranna"
		}
		return "lekko ranny"
	case pct >= 55:
		if fem {
			return "ranna"
		}
		return "ranny"
	case pct >= 40:
		if fem {
			return "poważnie ranna"
		}
		return "poważnie ranny"
	case pct >= 25:
		if fem {
			return "ciężko ranna"
		}
		return "ciężko ranny"
	case pct >= 10:
		if fem {
			return "bardzo ciężko ranna"
		}
		return "bardzo ciężko ranny"
	default:
		if fem {
			return "ledwo żywa"
		}
		return "ledwo żywy"
	}
}

func (l *Living) EncumbranceDesc() string {
	maxW := l.MaxCarryWeight()
	if maxW <= 0 {
		return "nie czujesz ciężaru"
	}
	pct := (l.CarryingWeight() * 100) / maxW
	fem := l.Gender == "female"
	switch {
	case pct <= 5:
		return "niemal nic nie dźwigasz"
	case pct <= 25:
		if fem {
			return "jesteś lekko obciążona"
		}
		return "jesteś lekko obciążony"
	case pct <= 50:
		if fem {
			return "jesteś umiarkowanie obciążona"
		}
		return "jesteś umiarkowanie obciążony"
	case pct <= 75:
		if fem {
			return "jesteś mocno obciążona"
		}
		return "jesteś mocno obciążony"
	case pct <= 90:
		if fem {
			return "jesteś bardzo ciężko obciążona"
		}
		return "jesteś bardzo ciężko obciążony"
	default:
		return "ledwo dźwigasz swój ekwipunek"
	}
}

func (l *Living) PhysicalFatigueDesc() string {
	pct := l.PhysicalFatiguePct()
	fem := l.Gender == "female"
	switch {
	case pct < 10:
		if fem {
			return "wypoczęta"
		}
		return "wypoczęty"
	case pct < 28:
		if fem {
			return "lekko zmęczona"
		}
		return "lekko zmęczony"
	case pct < 48:
		if fem {
			return "zmęczona"
		}
		return "zmęczony"
	case pct < 68:
		if fem {
			return "bardzo zmęczona"
		}
		return "bardzo zmęczony"
	case pct < 85:
		if fem {
			return "wyczerpana"
		}
		return "wyczerpany"
	default:
		if fem {
			return "skrajnie wyczerpana"
		}
		return "skrajnie wyczerpany"
	}
}

func (l *Living) MentalFatigueDesc() string {
	pct := l.MentalFatiguePct()
	fem := l.Gender == "female"
	switch {
	case pct < 10:
		if fem {
			return "w pełni skupiona"
		}
		return "w pełni skupiony"
	case pct < 28:
		if fem {
			return "lekko znużona"
		}
		return "lekko znużony"
	case pct < 48:
		if fem {
			return "znużona"
		}
		return "znużony"
	case pct < 68:
		if fem {
			return "mocno rozkojarzona"
		}
		return "mocno rozkojarzony"
	case pct < 85:
		if fem {
			return "wyczerpana psychicznie"
		}
		return "wyczerpany psychicznie"
	default:
		return "na skraju załamania"
	}
}

func StatDesc(val int) string {
	switch {
	case val < 12:
		return "bardzo słaba"
	case val < 20:
		return "słaba"
	case val < 28:
		return "poniżej przeciętnej"
	case val < 36:
		return "przeciętna"
	case val < 46:
		return "dobra"
	case val < 58:
		return "bardzo dobra"
	case val < 72:
		return "świetna"
	case val < 88:
		return "wybitna"
	default:
		return "nadludzka"
	}
}

func SkillDisplayName(key string) string {
	return SkillDisplayNameFor(nil, key)
}

func SkillDisplayNameFor(w *World, key string) string {
	switch strings.ToLower(key) {
	case SkillDefence:
		return "Obrona"
	case SkillParry:
		return "Parowanie"
	case SkillUnarmCombat:
		return "Walka wręcz"
	case SkillWepSword:
		return "Miecze i ostrza"
	case SkillWepClub:
		return "Bronie obuchowe"
	case SkillWepWarhammer:
		return "Młoty bojowe"
	case SkillWepKnife:
		return "Noże i sztylety"
	case SkillHaggle:
		return "Targowanie się"
	case SkillMagic:
		if w != nil && w.Config != nil && w.Config.Magic.SkillName != "" {
			return w.Config.Magic.SkillName
		}
		return "Magia"
	case SkillFirearms:
		return "Broń palna"
	default:
		return pl.Capitalize(strings.ReplaceAll(key, "_", " "))
	}
}

func SkillDesc(val int) string {
	switch {
	case val <= 0:
		return "brak wprawy"
	case val < 12:
		return "ledwo opanowane"
	case val < 22:
		return "podstawowe"
	case val < 32:
		return "przeciętne"
	case val < 44:
		return "niezłe"
	case val < 58:
		return "dobre"
	case val < 72:
		return "bardzo dobre"
	case val < 86:
		return "biegłe"
	case val < 96:
		return "mistrzowskie"
	default:
		return "arcymistrzowskie"
	}
}

func (l *Living) FormatInventory() string {
	_ = l.GetMoney() // materialize legacy Money into physical caps stack if present
	maxQuick := pl.MaxQuickCount(l.Stats[StatINT])

	var b strings.Builder
	b.WriteString(fmt.Sprintf("Obciążenie: %s.\n", l.EncumbranceDesc()))
	if len(l.Inventory) == 0 {
		b.WriteString("Nie masz przy sobie żadnych przedmiotów.")
		return b.String()
	}
	b.WriteString("Ekwipunek:\n")
	for _, g := range GroupItems(l.Inventory, l) {
		line := pl.FormatCounted(g.Sample.Desc, g.Count, pl.MIA, maxQuick, true)
		if len(g.Tags) > 0 {
			line += " [" + strings.Join(g.Tags, ", ") + "]"
		}
		b.WriteString("  - " + line + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (l *Living) IsFullFood() bool {
	return l.Hunger >= FullHungerThreshold
}

func (l *Living) IsFullDrink() bool {
	return l.Thirst >= FullThirstThreshold
}

func (l *Living) FullFoodMsg() string {
	if l.Gender == "female" {
		return "Jesteś już w pełni najedzona — nie przełkniesz ani kęsa więcej."
	}
	return "Jesteś już w pełni najedzony — nie przełkniesz ani kęsa więcej."
}

func (l *Living) FullDrinkMsg() string {
	if l.Gender == "female" {
		return "Jesteś już w pełni napojona — nie zmieścisz ani kropli więcej."
	}
	return "Jesteś już w pełni napojony — nie zmieścisz ani kropli więcej."
}

func (l *Living) HungerDesc() string {
	fem := l.Gender == "female"
	switch {
	case l.Hunger < 200:
		if fem {
			return "wygłodniała"
		}
		return "wygłodniały"
	case l.Hunger < 500:
		if fem {
			return "lekko głodna"
		}
		return "lekko głodny"
	case l.Hunger < FullHungerThreshold:
		if fem {
			return "syta"
		}
		return "syty"
	default:
		if fem {
			return "w pełni najedzona"
		}
		return "w pełni najedzony"
	}
}

func (l *Living) ThirstDesc() string {
	fem := l.Gender == "female"
	switch {
	case l.Thirst < 200:
		if fem {
			return "spragniona"
		}
		return "spragniony"
	case l.Thirst < 500:
		return "czuje pragnienie"
	case l.Thirst < FullThirstThreshold:
		return "nie czuje pragnienia"
	default:
		if fem {
			return "w pełni napojona"
		}
		return "w pełni napojony"
	}
}

func (l *Living) IntoxDesc() string {
	fem := l.Gender == "female"
	if l.Intox > 80 {
		if fem {
			return "mocno pijana"
		}
		return "mocno pijany"
	}
	if l.Intox > 20 {
		if fem {
			return "podchmielona"
		}
		return "podchmielony"
	}
	if fem {
		return "trzeźwa"
	}
	return "trzeźwy"
}

func (l *Living) AddSanityLoss(amount int) {
	if amount <= 0 {
		return
	}
	l.SanityLoss += amount
	if l.SanityLoss > MaxSanityLoss {
		l.SanityLoss = MaxSanityLoss
	}
}

func (l *Living) RecoverSanity(amount int) {
	if amount <= 0 {
		return
	}
	l.SanityLoss -= amount
	if l.SanityLoss < 0 {
		l.SanityLoss = 0
	}
}

func (l *Living) SanityDesc() string {
	fem := l.Gender == "female"
	switch {
	case l.SanityLoss < 150:
		if fem {
			return "w pełni zrównoważona"
		}
		return "w pełni zrównoważony"
	case l.SanityLoss < 350:
		if fem {
			return "lekko niespokojna"
		}
		return "lekko niespokojny"
	case l.SanityLoss < 600:
		if fem {
			return "roztrzęsiona"
		}
		return "roztrzęsiony"
	case l.SanityLoss < 850:
		return "na skraju paranoi"
	default:
		if fem {
			return "bliska obłędu"
		}
		return "bliski obłędu"
	}
}

func (l *Living) FormatStatus() string {
	hungerStr := l.HungerDesc()
	thirstStr := l.ThirstDesc()
	intoxStr := l.IntoxDesc()

	var b strings.Builder
	b.WriteString(fmt.Sprintf("=== %s ===\n", l.Desc.CapShort(pl.MIA)))
	b.WriteString(fmt.Sprintf("Kondycja      : %s\n", l.HealthDesc()))
	restSuffix := ""
	if l.Meditating {
		restSuffix = " (medytujesz)"
	} else if l.Resting {
		restSuffix = " (odpoczywasz)"
	}
	b.WriteString(fmt.Sprintf("Zmęczenie     : %s%s\n", l.PhysicalFatigueDesc(), restSuffix))
	b.WriteString(fmt.Sprintf("Psychika      : %s\n", l.MentalFatigueDesc()))
	b.WriteString(fmt.Sprintf("Poczytalność  : %s\n", l.SanityDesc()))
	ml := l.magicLabels()
	b.WriteString(fmt.Sprintf("%s : %s\n", padRightRunes(ml.ResourceName, 13), l.ManaDesc()))
	if l.Paradox > 0 {
		b.WriteString(fmt.Sprintf("%s : %s\n", padRightRunes(ml.TensionName, 13), l.ParadoxDesc()))
	}
	b.WriteString(fmt.Sprintf("Doświadczenie : %s\n", l.ExpDesc()))
	b.WriteString(fmt.Sprintf("Pieniądze     : %s\n", l.FormatAllMoneyDesc(l.Stats[StatINT])))
	b.WriteString(fmt.Sprintf("Stan          : %s, %s, %s\n", hungerStr, thirstStr, intoxStr))
	b.WriteString("Cechy:\n")
	b.WriteString(fmt.Sprintf("  %s : %s\n", padRightRunes("Siła", 14), StatDesc(l.Stats[StatSTR])))
	b.WriteString(fmt.Sprintf("  %s : %s\n", padRightRunes("Zręczność", 14), StatDesc(l.Stats[StatDEX])))
	b.WriteString(fmt.Sprintf("  %s : %s\n", padRightRunes("Wytrzymałość", 14), StatDesc(l.Stats[StatCON])))
	b.WriteString(fmt.Sprintf("  %s : %s\n", padRightRunes("Inteligencja", 14), StatDesc(l.Stats[StatINT])))
	b.WriteString(fmt.Sprintf("  %s : %s\n", padRightRunes("Mądrość", 14), StatDesc(l.Stats[StatWIS])))
	b.WriteString(fmt.Sprintf("  %s : %s\n", padRightRunes("Dyscyplina", 14), StatDesc(l.Stats[StatDIS])))
	if len(l.Skills) > 0 {
		type skillRow struct {
			label string
			desc  string
		}
		rows := make([]skillRow, 0, len(l.Skills))
		for k, v := range l.Skills {
			rows = append(rows, skillRow{label: SkillDisplayNameFor(l.WorldRef, k), desc: SkillDesc(v)})
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].label < rows[j].label })
		b.WriteString("Umiejętności:\n")
		for _, row := range rows {
			b.WriteString(fmt.Sprintf("  %s : %s\n", padRightRunes(row.label, 18), row.desc))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
