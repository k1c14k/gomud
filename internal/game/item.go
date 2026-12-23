package game

import (
	"fmt"
	"goMud/internal/pl"
	"goMud/internal/vm"
	"strings"
)

// Item represents any in-game object: generic item, container/receptacle, torch/light,
// weapon, armour/shield, consumable food/drink, or corpse.
type Item struct {
	ID         string
	ScriptPath string
	VMObject   *vm.Object
	Desc       *pl.Descriptor
	Long       string
	Value      int
	Weight     int
	Volume     int
	NoGet      bool
	IsMoney    bool
	CoinID     string
	CurrencyID string
	Quantity   int
	Props      map[string]any

	// Container / Receptacle
	IsContainer bool
	Rigid       bool
	MaxWeight   int
	MaxVolume   int
	Open        bool
	Items       []*Item

	// Light source (Torch / Flara)
	IsLight         bool
	Lit             bool
	LightStrength   int
	BurnSecondsLeft int
	MaxBurnSeconds  int

	// Weapon
	IsWeapon     bool
	Hit          int
	Pen          int
	WeaponType   string
	DamageTypes  int
	Hands        int
	IsFirearm    bool
	AmmoType     string
	AmmoLoaded   int
	AmmoCapacity int

	// Ammunition pack
	IsAmmo     bool
	AmmoQty    int
	MaxAmmoQty int

	// Medkit / Bandage / Elixir
	IsMedkit      bool
	MedHealHP     int
	MedHealPhys   int
	MedHealMent   int
	MedHealSanity int
	MedHealMana   int
	MedUses       int
	MaxMedUses    int

	// Armour / Shield
	IsArmour    bool
	AC          map[HitLoc][3]int // [0]=slash, [1]=bludgeon, [2]=impale
	IsShield    bool
	ShieldBonus int

	// Consumable (Food / Drink / Refillable vessel)
	IsFood      bool
	IsDrink     bool
	Servings    int
	MaxServings int
	FoodValue   int
	DrinkValue  int
	AlcoValue   int
	HealValue   int
	Refillable  bool
	DrinkName   string

	// Corpse
	IsCorpse     bool
	DecaySeconds int
	CorpseMoney  int
}

func NewItem(id, scriptPath string, vmObj *vm.Object) *Item {
	return &Item{
		ID:         id,
		ScriptPath: scriptPath,
		VMObject:   vmObj,
		Desc:       pl.NewDescriptor(),
		Quantity:   1,
		Props:      make(map[string]any),
		AC:         make(map[HitLoc][3]int),
	}
}

func (it *Item) UnitQty() int {
	if it.Quantity <= 0 {
		return 1
	}
	return it.Quantity
}

func (it *Item) effectiveCoinID(reg *CurrencyRegistry) string {
	if it.CoinID != "" {
		return it.CoinID
	}
	if reg != nil {
		return reg.DefaultCoinID()
	}
	return sharedFallbackCurrencies.DefaultCoinID()
}

func (it *Item) effectiveCurrencyID(reg *CurrencyRegistry) string {
	if it.CurrencyID != "" {
		return it.CurrencyID
	}
	if reg != nil {
		if cs, ok := reg.CoinByID(it.effectiveCoinID(reg)); ok {
			return cs.SystemID
		}
		return reg.DefaultSystemID()
	}
	return sharedFallbackCurrencies.DefaultSystemID()
}

func (it *Item) SplitMoneyStack(reg *CurrencyRegistry, newID string, qty int) *Item {
	if !it.IsMoney || qty <= 0 || qty >= it.UnitQty() {
		return nil
	}
	if reg == nil {
		reg = sharedFallbackCurrencies
	}
	it.Quantity -= qty
	return reg.NewCoinItem(newID, it.effectiveCoinID(reg), qty)
}

// ItemGroup represents identical items grouped together for clean Polish numeral display.
type ItemGroup struct {
	Sample *Item
	Items  []*Item
	Count  int
	Tags   []string
}

func itemGroupKey(it *Item, owner *Living) string {
	var b strings.Builder
	b.WriteString(it.ScriptPath)
	b.WriteByte('|')
	b.WriteString(it.Desc.ShortForm(pl.MIA, false))
	if it.IsMoney {
		var reg *CurrencyRegistry
		if owner != nil {
			reg = owner.currencies()
		}
		b.WriteString("|money|")
		b.WriteString(it.effectiveCoinID(reg))
	}
	if it.IsLight && it.Lit {
		b.WriteString("|lit")
	}
	if owner != nil {
		if owner.IsWielded(it) {
			b.WriteString("|wielded")
		}
		if owner.IsWorn(it) {
			b.WriteString("|worn")
		}
	}
	return b.String()
}

// GroupItems aggregates identical items (and sums money stacks) while preserving encounter order.
func GroupItems(items []*Item, owner *Living) []ItemGroup {
	groups := make([]ItemGroup, 0, len(items))
	idxByKey := make(map[string]int, len(items))
	for _, it := range items {
		key := itemGroupKey(it, owner)
		if idx, ok := idxByKey[key]; ok {
			groups[idx].Items = append(groups[idx].Items, it)
			groups[idx].Count += it.UnitQty()
		} else {
			var tags []string
			if it.IsLight && it.Lit {
				tags = append(tags, "paląca się")
			}
			if owner != nil {
				if owner.IsWielded(it) {
					tags = append(tags, "dobyta")
				}
				if owner.IsWorn(it) {
					tags = append(tags, "założona")
				}
			}
			idxByKey[key] = len(groups)
			groups = append(groups, ItemGroup{
				Sample: it,
				Items:  []*Item{it},
				Count:  it.UnitQty(),
				Tags:   tags,
			})
		}
	}
	return groups
}

func (it *Item) Short(c pl.Case) string {
	s := it.Desc.ShortForm(c, false)
	if s == "" {
		return it.ScriptPath
	}
	if it.IsLight && it.Lit {
		return s + " (paląca się)"
	}
	return s
}

func (it *Item) TotalWeight() int {
	total := it.Weight * it.UnitQty()
	if it.IsContainer {
		for _, child := range it.Items {
			total += child.TotalWeight()
		}
	}
	return total
}

func (it *Item) TotalVolume() int {
	if it.IsMoney {
		v := it.UnitQty() / 10
		if v < 1 {
			v = 1
		}
		return v
	}
	return it.Volume * it.UnitQty()
}

func (it *Item) ContentsWeight() int {
	total := 0
	for _, child := range it.Items {
		total += child.TotalWeight()
	}
	return total
}

func (it *Item) ContentsVolume() int {
	total := 0
	for _, child := range it.Items {
		total += child.TotalVolume()
	}
	return total
}

// Contains reports whether target is equal to it or nested anywhere inside it.Items (cycle-safe).
func (it *Item) Contains(target *Item) bool {
	if it == nil || target == nil {
		return false
	}
	return it.containsVisited(target, make(map[*Item]bool))
}

func (it *Item) containsVisited(target *Item, seen map[*Item]bool) bool {
	if it == target {
		return true
	}
	if seen[it] {
		return false
	}
	seen[it] = true
	for _, child := range it.Items {
		if child.containsVisited(target, seen) {
			return true
		}
	}
	return false
}

func (it *Item) CanAccept(child *Item) error {
	if !it.IsContainer {
		return fmt.Errorf("%s nie jest pojemnikiem.", it.Desc.CapShort(pl.MIA))
	}
	if !it.Open && !it.IsCorpse {
		return fmt.Errorf("%s jest zamknięta.", it.Desc.CapShort(pl.MIA))
	}
	if child == it || child.Contains(it) {
		return fmt.Errorf("Nie możesz włożyć pojemnika do samego siebie ani do jego zawartości.")
	}
	if it.MaxWeight > 0 && it.ContentsWeight()+child.TotalWeight() > it.MaxWeight {
		return fmt.Errorf("W %s nie ma już miejsca (zbyt ciężkie).", it.Desc.ShortForm(pl.MIE, false))
	}
	if it.MaxVolume > 0 && it.ContentsVolume()+child.TotalVolume() > it.MaxVolume {
		return fmt.Errorf("W %s nie ma już miejsca (zbyt duże).", it.Desc.ShortForm(pl.MIE, false))
	}
	return nil
}

func (it *Item) AddItem(child *Item, regs ...*CurrencyRegistry) {
	if child == nil || child == it || child.Contains(it) {
		return
	}
	var reg *CurrencyRegistry
	if len(regs) > 0 {
		reg = regs[0]
	}
	if child.IsMoney {
		cid := child.effectiveCoinID(reg)
		for _, existing := range it.Items {
			if existing.IsMoney && existing.effectiveCoinID(reg) == cid {
				existing.Quantity += child.UnitQty()
				return
			}
		}
	}
	it.Items = append(it.Items, child)
}

func (it *Item) RemoveItem(child *Item) bool {
	for i, c := range it.Items {
		if c == child {
			it.Items = append(it.Items[:i], it.Items[i+1:]...)
			return true
		}
	}
	return false
}

func (it *Item) Present(query string) bool {
	_, ok := pl.MatchFromList(it.Items, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	return ok
}

func (it *Item) ActiveLight() int {
	light := 0
	if it.IsLight && it.Lit && it.BurnSecondsLeft > 0 {
		light += it.LightStrength
	}
	if it.IsContainer && it.Open {
		for _, c := range it.Items {
			light += c.ActiveLight()
		}
	}
	return light
}

func (it *Item) LightBurnDesc() string {
	if it.MaxBurnSeconds <= 0 {
		return "Pali się jasnym światłem."
	}
	pct := (it.BurnSecondsLeft * 100) / it.MaxBurnSeconds
	switch {
	case pct > 65:
		return "Pali się jasnym, równym światłem."
	case pct > 30:
		return "Pali się spokojnym światłem."
	case pct > 10:
		return "Płomień wyraźnie słabnie — niedługo się wypali."
	default:
		return "Dogasa i lada chwila zgaśnie."
	}
}

func (it *Item) DrinkFillDesc() string {
	if it.Servings <= 0 || it.MaxServings <= 0 {
		return "jest już pusty"
	}
	pct := (it.Servings * 100) / it.MaxServings
	switch {
	case pct >= 95:
		return "jest pełny po brzegi"
	case pct >= 70:
		return "jest prawie pełny"
	case pct >= 45:
		return "jest w połowie pełny"
	case pct >= 20:
		return "jest już prawie pusty"
	default:
		return "ma na dnie ledwie kilka łyków"
	}
}

func (it *Item) InspectText() string {
	return it.InspectTextFor(24)
}

func (it *Item) InspectTextFor(intel int, regs ...*CurrencyRegistry) string {
	maxQuick := pl.MaxQuickCount(intel)
	var b strings.Builder
	b.WriteString(strings.TrimRight(it.Long, "\n"))
	b.WriteString("\n")
	if it.IsMoney {
		qty := it.UnitQty()
		b.WriteString(fmt.Sprintf("Oceniasz na oko, że jest tego: %s.\n", pl.FormatCounted(it.Desc, qty, pl.MIA, maxQuick, false)))
		if qty > maxQuick {
			b.WriteString("Jest tego zbyt wiele, by ocenić dokładną liczbę na pierwszy rzut oka.\n")
		}
	}
	if it.IsLight {
		if it.Lit {
			b.WriteString(it.LightBurnDesc() + "\n")
		} else if it.BurnSecondsLeft <= 0 {
			b.WriteString("Jest całkowicie wypalona.\n")
		} else {
			b.WriteString("Jest obecnie zgaszona.\n")
		}
	}
	if it.IsDrink && it.MaxServings > 0 {
		if it.Servings <= 0 {
			b.WriteString("Pojemnik jest pusty.\n")
		} else if it.DrinkName != "" {
			b.WriteString(fmt.Sprintf("Pojemnik %s (%s).\n", it.DrinkFillDesc(), it.DrinkName))
		} else {
			b.WriteString(fmt.Sprintf("Pojemnik %s.\n", it.DrinkFillDesc()))
		}
	}
	if it.IsFirearm {
		switch {
		case it.AmmoLoaded <= 0:
			b.WriteString("Magazynek jest całkowicie pusty.\n")
		case it.AmmoLoaded >= it.AmmoCapacity:
			b.WriteString("Broń jest w pełni załadowana.\n")
		case it.AmmoLoaded*2 >= it.AmmoCapacity:
			b.WriteString("Magazynek jest częściowo załadowany.\n")
		default:
			b.WriteString("W magazynku zostało już tylko kilka nabojów.\n")
		}
	}
	if it.IsAmmo {
		switch {
		case it.AmmoQty <= 0:
			b.WriteString("Opakowanie po amunicji jest puste.\n")
		case it.MaxAmmoQty > 0 && it.AmmoQty >= it.MaxAmmoQty:
			b.WriteString("Opakowanie jest pełne amunicji.\n")
		case it.MaxAmmoQty > 0 && it.AmmoQty*2 >= it.MaxAmmoQty:
			b.WriteString("W środku została mniej więcej połowa nabojów.\n")
		default:
			b.WriteString("W środku zostało już tylko kilka nabojów.\n")
		}
	}
	if it.IsMedkit {
		switch {
		case it.MedUses <= 0:
			b.WriteString("Zapas opatrunków został zużyty.\n")
		case it.MaxMedUses > 0 && it.MedUses >= it.MaxMedUses:
			b.WriteString("Zapas jest nietknięty i gotowy do użycia.\n")
		case it.MedUses == 1:
			b.WriteString("Starczy już tylko na jedno użycie.\n")
		default:
			b.WriteString("Część zapasu została już wykorzystana.\n")
		}
	}
	if it.IsContainer {
		if !it.Open && !it.IsCorpse {
			b.WriteString("Jest zamknięta.\n")
		} else {
			if !it.IsCorpse {
				b.WriteString("Jest otwarta.\n")
			}
			if len(it.Items) == 0 && it.CorpseMoney == 0 {
				b.WriteString("W środku nic nie ma.\n")
			} else {
				b.WriteString("W środku widzisz:\n")
				for _, g := range GroupItems(it.Items, nil) {
					line := pl.FormatCounted(g.Sample.Desc, g.Count, pl.BIE, maxQuick, false)
					if len(g.Tags) > 0 {
						line += " [" + strings.Join(g.Tags, ", ") + "]"
					}
					b.WriteString("  - " + line + "\n")
				}
				if it.CorpseMoney > 0 {
					var reg *CurrencyRegistry
					if len(regs) > 0 && regs[0] != nil {
						reg = regs[0]
					} else {
						reg = sharedFallbackCurrencies
					}
					desc := newFallbackMoneyDescriptor()
					if cs, ok := reg.CoinByID(reg.DefaultCoinID()); ok && cs.NewDesc != nil {
						desc = cs.NewDesc()
					}
					b.WriteString("  - " + pl.FormatCounted(desc, it.CorpseMoney, pl.BIE, maxQuick, false) + "\n")
				}
			}
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// DefaultWeightForArmour computes a sensible default weight from armour slots (mirrors query_default_weight in LPmud).
func (it *Item) DefaultWeightForArmour() int {
	if it.Weight > 0 {
		return it.Weight
	}
	w := 0
	for loc := range it.AC {
		switch loc {
		case LocHead:
			w += 1400
		case LocBody:
			w += 4200
		case LocArms:
			w += 1800
		case LocLegs:
			w += 2200
		case LocFeet:
			w += 1600
		case LocShield:
			w += 3200
		}
	}
	if w == 0 {
		w = 1500
	}
	return w
}
