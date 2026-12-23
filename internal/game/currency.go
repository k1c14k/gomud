package game

import (
	"goMud/internal/pl"
	"math"
	"sort"
	"strings"
)

// CoinSpec defines a physical coin/currency stack item registered by the mudlib.
type CoinSpec struct {
	ID            string // unique coin ID (e.g. "monety")
	SystemID      string // currency system ID
	ScriptPath    string // e.g. "money/<id>"
	UnitsInSystem int    // value in base units of its CurrencySystem
	Weight        int    // grams per single unit
	LongDesc      string
	Aliases       []string
	NewDesc       func() *pl.Descriptor
	FormatExact   func(n int, c pl.Case) string
}

// CurrencySystem groups one or more physical CoinSpecs that form a monetary zone.
type CurrencySystem struct {
	ID              string
	DisplayName     string
	BaseValuePerUnit int        // relative parity value of 1 base unit across currency systems
	Aliases         []string
	CoinsDescOrder  []*CoinSpec // largest denomination first for change-making
	BaseCoin        *CoinSpec   // smallest denomination (1 unit)
}

type CoinAmount struct {
	Coin *CoinSpec
	Qty  int
}

// CurrencyRegistry holds all currency systems and physical coin denominations registered by a mudlib.
type CurrencyRegistry struct {
	defaultSystemID string
	customLoaded    bool
	systems         map[string]*CurrencySystem
	systemOrder     []string
	systemAliases   map[string]string
	coins           []*CoinSpec
	coinByID        map[string]*CoinSpec
	coinByScript    map[string]*CoinSpec
	coinAliases     map[string]*CoinSpec
}

func newFallbackMoneyDescriptor() *pl.Descriptor {
	d := pl.NewDescriptor()
	d.SetName(pl.NewNounForms(
		[]string{"moneta", "monety", "monecie", "monetę", "monetą", "monecie"},
		[]string{"monety", "monet", "monetom", "monety", "monetami", "monetach"},
		pl.Zenski,
	))
	d.AddName(pl.NewNounForms(
		[]string{"pieniądz", "pieniądza", "pieniądzowi", "pieniądz", "pieniądzem", "pieniądzu"},
		[]string{"pieniądze", "pieniędzy", "pieniądzom", "pieniądze", "pieniędzmi", "pieniądzach"},
		pl.MeskiNosNzyw,
	))
	return d
}

// NewCurrencyRegistry creates a currency registry initialized with a single neutral fallback coin ("monety").
// Once a mudlib registers its own currency via RegisterCurrency, custom currencies replace the neutral fallback.
func NewCurrencyRegistry() *CurrencyRegistry {
	reg := &CurrencyRegistry{
		systems:       make(map[string]*CurrencySystem),
		systemAliases: make(map[string]string),
		coinByID:      make(map[string]*CoinSpec),
		coinByScript:  make(map[string]*CoinSpec),
		coinAliases:   make(map[string]*CoinSpec),
	}
	reg.installFallback()
	return reg
}

func (reg *CurrencyRegistry) installFallback() {
	sg := [6]string{"moneta", "monety", "monecie", "monetę", "monetą", "monecie"}
	plf := [6]string{"monety", "monet", "monetom", "monety", "monetami", "monetach"}
	cs := &CoinSpec{
		ID:            "monety",
		SystemID:      "monety",
		ScriptPath:    "money/monety",
		UnitsInSystem: 1,
		Weight:        3,
		LongDesc:      "Drobne metalowe monety obiegowe.",
		NewDesc:       newFallbackMoneyDescriptor,
		FormatExact: func(n int, c pl.Case) string {
			return pl.FormatNounExact(n, c, sg, plf)
		},
	}
	sys := &CurrencySystem{
		ID:               "monety",
		DisplayName:      "monety",
		BaseValuePerUnit: 1,
		CoinsDescOrder:   []*CoinSpec{cs},
		BaseCoin:         cs,
	}
	reg.defaultSystemID = "monety"
	reg.systems["monety"] = sys
	reg.systemOrder = []string{"monety"}
	reg.systemAliases["monety"] = "monety"
	reg.systemAliases["moneta"] = "monety"
	reg.systemAliases["monet"] = "monety"
	reg.coins = []*CoinSpec{cs}
	reg.coinByID[cs.ID] = cs
	reg.coinByScript[cs.ScriptPath] = cs
}

func (reg *CurrencyRegistry) clearFallbackOnFirstCustom() {
	if reg.customLoaded {
		return
	}
	reg.customLoaded = true
	reg.defaultSystemID = ""
	reg.systems = make(map[string]*CurrencySystem)
	reg.systemOrder = nil
	reg.systemAliases = make(map[string]string)
	reg.coins = nil
	reg.coinByID = make(map[string]*CoinSpec)
	reg.coinByScript = make(map[string]*CoinSpec)
	reg.coinAliases = make(map[string]*CoinSpec)
}

var sharedFallbackCurrencies = NewCurrencyRegistry()

func activeCurrencies(w *World) *CurrencyRegistry {
	if w != nil && w.Currencies != nil {
		return w.Currencies
	}
	return sharedFallbackCurrencies
}

// RegisterCurrency registers a monetary system from the mudlib.
func (reg *CurrencyRegistry) RegisterCurrency(id, displayName string, baseValuePerUnit int, aliases []string) {
	normID := pl.Normalize(id)
	if normID == "" {
		return
	}
	reg.clearFallbackOnFirstCustom()
	if baseValuePerUnit <= 0 {
		baseValuePerUnit = 1
	}
	sys, exists := reg.systems[normID]
	if !exists {
		sys = &CurrencySystem{ID: normID}
		reg.systems[normID] = sys
		reg.systemOrder = append(reg.systemOrder, normID)
	}
	sys.DisplayName = displayName
	if sys.DisplayName == "" {
		sys.DisplayName = normID
	}
	sys.BaseValuePerUnit = baseValuePerUnit
	sys.Aliases = aliases
	reg.systemAliases[normID] = normID
	for _, a := range aliases {
		if na := pl.Normalize(a); na != "" {
			reg.systemAliases[na] = normID
		}
	}
	if reg.defaultSystemID == "" {
		reg.defaultSystemID = normID
	}
}

// RegisterCoin registers a physical coin/note denomination belonging to systemID.
func (reg *CurrencyRegistry) RegisterCoin(
	coinID, systemID string,
	unitsInSystem, weight int,
	longDesc string,
	sgForms, plForms []string,
	adjSg, adjPl string,
	gender pl.Gender,
	extraNouns []pl.NounForms,
	aliases []string,
) {
	normCoin := pl.Normalize(coinID)
	normSys := pl.Normalize(systemID)
	if normCoin == "" || normSys == "" {
		return
	}
	reg.clearFallbackOnFirstCustom()
	sys, ok := reg.systems[normSys]
	if !ok {
		reg.RegisterCurrency(normSys, normSys, 1, nil)
		sys = reg.systems[normSys]
	}
	if unitsInSystem <= 0 {
		unitsInSystem = 1
	}
	if weight <= 0 {
		weight = 2
	}
	nf := pl.NewNounForms(sgForms, plForms, gender)
	sgArr := nf.Singular
	plArr := nf.Plural
	// Include adjective in exact price formatting when provided (e.g. "1 srebrna moneta")
	formatSg := sgArr
	formatPl := plArr
	if adjSg != "" {
		for ci := 0; ci < 6; ci++ {
			formatSg[ci] = pl.DeclineAdjective(adjSg, adjPl, gender, pl.Case(ci), false) + " " + sgArr[ci]
			formatPl[ci] = pl.DeclineAdjective(adjSg, adjPl, gender, pl.Case(ci), true) + " " + plArr[ci]
		}
	}

	extraCopy := append([]pl.NounForms(nil), extraNouns...)
	descFn := func() *pl.Descriptor {
		d := pl.NewDescriptor()
		d.SetName(nf)
		for _, en := range extraCopy {
			d.AddName(en)
		}
		if adjSg != "" {
			d.AddAdjective(adjSg, adjPl)
		}
		return d
	}

	spec := &CoinSpec{
		ID:            normCoin,
		SystemID:      normSys,
		ScriptPath:    "money/" + normCoin,
		UnitsInSystem: unitsInSystem,
		Weight:        weight,
		LongDesc:      longDesc,
		Aliases:       aliases,
		NewDesc:       descFn,
		FormatExact: func(n int, c pl.Case) string {
			return pl.FormatNounExact(n, c, formatSg, formatPl)
		},
	}

	if prev, exists := reg.coinByID[normCoin]; exists {
		for i, c := range reg.coins {
			if c == prev {
				reg.coins[i] = spec
				break
			}
		}
		for i, c := range sys.CoinsDescOrder {
			if c == prev {
				sys.CoinsDescOrder[i] = spec
				break
			}
		}
	} else {
		reg.coins = append(reg.coins, spec)
		sys.CoinsDescOrder = append(sys.CoinsDescOrder, spec)
	}
	reg.coinByID[normCoin] = spec
	reg.coinByScript[spec.ScriptPath] = spec

	sort.Slice(sys.CoinsDescOrder, func(i, j int) bool {
		return sys.CoinsDescOrder[i].UnitsInSystem > sys.CoinsDescOrder[j].UnitsInSystem
	})
	if len(sys.CoinsDescOrder) > 0 {
		sys.BaseCoin = sys.CoinsDescOrder[len(sys.CoinsDescOrder)-1]
	}

	// Register inflected forms & aliases for system normalization and lookup
	reg.systemAliases[normCoin] = normSys
	for _, f := range sgArr {
		if nfNorm := pl.Normalize(f); nfNorm != "" {
			reg.systemAliases[nfNorm] = normSys
		}
	}
	for _, f := range plArr {
		if nfNorm := pl.Normalize(f); nfNorm != "" {
			reg.systemAliases[nfNorm] = normSys
		}
	}
	for _, a := range aliases {
		if na := pl.Normalize(a); na != "" {
			reg.coinAliases[na] = spec
			reg.systemAliases[na] = normSys
		}
	}
}

func (reg *CurrencyRegistry) SetDefaultCurrency(id string) {
	norm := reg.NormalizeSystemID(id)
	if _, ok := reg.systems[norm]; ok {
		reg.defaultSystemID = norm
	}
}

func (reg *CurrencyRegistry) DefaultSystemID() string {
	if reg == nil {
		return "monety"
	}
	if reg.defaultSystemID != "" {
		return reg.defaultSystemID
	}
	if len(reg.systemOrder) > 0 {
		return reg.systemOrder[0]
	}
	return "monety"
}

func (reg *CurrencyRegistry) SystemIDs() []string {
	if reg == nil {
		return nil
	}
	return append([]string(nil), reg.systemOrder...)
}

func (reg *CurrencyRegistry) DefaultCoinID() string {
	sys := reg.GetSystem(reg.DefaultSystemID())
	if sys != nil && sys.BaseCoin != nil {
		return sys.BaseCoin.ID
	}
	return "monety"
}

func (reg *CurrencyRegistry) NormalizeSystemID(id string) string {
	if reg == nil {
		return "monety"
	}
	n := pl.Normalize(id)
	if n == "" {
		return reg.DefaultSystemID()
	}
	if mapped, ok := reg.systemAliases[n]; ok {
		return mapped
	}
	if _, ok := reg.systems[n]; ok {
		return n
	}
	return reg.DefaultSystemID()
}

func (reg *CurrencyRegistry) GetSystem(id string) *CurrencySystem {
	if reg == nil {
		return sharedFallbackCurrencies.GetSystem("monety")
	}
	if sys, ok := reg.systems[reg.NormalizeSystemID(id)]; ok {
		return sys
	}
	if len(reg.systemOrder) > 0 {
		return reg.systems[reg.systemOrder[0]]
	}
	return sharedFallbackCurrencies.systems["monety"]
}

func (reg *CurrencyRegistry) AllSystems() []*CurrencySystem {
	if reg == nil {
		return sharedFallbackCurrencies.AllSystems()
	}
	out := make([]*CurrencySystem, 0, len(reg.systemOrder))
	for _, id := range reg.systemOrder {
		if sys, ok := reg.systems[id]; ok {
			out = append(out, sys)
		}
	}
	return out
}

func (reg *CurrencyRegistry) AllCoins() []*CoinSpec {
	if reg == nil {
		return sharedFallbackCurrencies.coins
	}
	return reg.coins
}

func (reg *CurrencyRegistry) CoinByID(id string) (*CoinSpec, bool) {
	if reg == nil {
		return sharedFallbackCurrencies.CoinByID(id)
	}
	cs, ok := reg.coinByID[pl.Normalize(id)]
	return cs, ok
}

func (reg *CurrencyRegistry) CoinByScript(path string) (*CoinSpec, bool) {
	if reg == nil {
		return sharedFallbackCurrencies.CoinByScript(path)
	}
	cs, ok := reg.coinByScript[pl.Normalize(path)]
	return cs, ok
}

// LookupCoin resolves a coin spec by ID, script path, alias, or any inflected Polish name.
func (reg *CurrencyRegistry) LookupCoin(query string) (*CoinSpec, bool) {
	if reg == nil {
		return sharedFallbackCurrencies.LookupCoin(query)
	}
	nq := pl.Normalize(query)
	if nq == "" {
		return nil, false
	}
	if cs, ok := reg.coinByID[nq]; ok {
		return cs, true
	}
	if cs, ok := reg.coinByScript[nq]; ok {
		return cs, true
	}
	if cs, ok := reg.coinAliases[nq]; ok {
		return cs, true
	}
	for _, cs := range reg.coins {
		desc := cs.NewDesc()
		if desc.Matches(query) && nq != "moneta" && nq != "monety" && nq != "monet" {
			return cs, true
		}
	}
	if sysID, ok := reg.systemAliases[nq]; ok {
		if sys, ok := reg.systems[sysID]; ok && sys.BaseCoin != nil {
			return sys.BaseCoin, true
		}
	}
	// Last resort: generic "moneta" if it matches the fallback coin
	for _, cs := range reg.coins {
		if cs.NewDesc().Matches(query) {
			return cs, true
		}
	}
	return nil, false
}

// NewCoinItem creates a physical stack item of the given coin denomination.
func (reg *CurrencyRegistry) NewCoinItem(id, coinID string, qty int) *Item {
	if qty < 1 {
		qty = 1
	}
	cs, ok := reg.CoinByID(coinID)
	if !ok {
		sys := reg.GetSystem(reg.DefaultSystemID())
		cs = sys.BaseCoin
	}
	sys := reg.GetSystem(cs.SystemID)
	it := NewItem(id, cs.ScriptPath, nil)
	it.Desc = cs.NewDesc()
	it.Long = cs.LongDesc
	it.IsMoney = true
	it.CoinID = cs.ID
	it.CurrencyID = cs.SystemID
	it.Quantity = qty
	it.Value = cs.UnitsInSystem * sys.BaseValuePerUnit
	it.Weight = cs.Weight
	it.Volume = 1
	return it
}

// SplitIntoCoins decomposes baseUnits of systemID into physical denominations (largest first).
func (reg *CurrencyRegistry) SplitIntoCoins(systemID string, baseUnits int) []CoinAmount {
	if baseUnits <= 0 {
		return nil
	}
	sys := reg.GetSystem(systemID)
	rem := baseUnits
	var out []CoinAmount
	for _, cs := range sys.CoinsDescOrder {
		if rem >= cs.UnitsInSystem {
			cnt := rem / cs.UnitsInSystem
			rem -= cnt * cs.UnitsInSystem
			out = append(out, CoinAmount{Coin: cs, Qty: cnt})
		}
	}
	return out
}

// SplitIntoPreferredCoin decomposes baseUnits using preferredCoin first, then smaller coins in the same system.
func (reg *CurrencyRegistry) SplitIntoPreferredCoin(preferred *CoinSpec, baseUnits int) []CoinAmount {
	if baseUnits <= 0 || preferred == nil {
		return nil
	}
	sys := reg.GetSystem(preferred.SystemID)
	rem := baseUnits
	var out []CoinAmount
	if rem >= preferred.UnitsInSystem {
		cnt := rem / preferred.UnitsInSystem
		rem -= cnt * preferred.UnitsInSystem
		out = append(out, CoinAmount{Coin: preferred, Qty: cnt})
	}
	if rem > 0 {
		for _, cs := range sys.CoinsDescOrder {
			if cs.UnitsInSystem >= preferred.UnitsInSystem {
				continue
			}
			if rem >= cs.UnitsInSystem {
				cnt := rem / cs.UnitsInSystem
				rem -= cnt * cs.UnitsInSystem
				out = append(out, CoinAmount{Coin: cs, Qty: cnt})
			}
		}
	}
	return out
}

// FormatExactCurrency renders an exact numeric price in the given currency system.
func (reg *CurrencyRegistry) FormatExactCurrency(systemID string, baseUnits int, c pl.Case) string {
	sys := reg.GetSystem(systemID)
	if baseUnits <= 0 {
		return sys.BaseCoin.FormatExact(0, c)
	}
	parts := reg.SplitIntoCoins(sys.ID, baseUnits)
	if len(parts) == 0 {
		return sys.BaseCoin.FormatExact(0, c)
	}
	strs := make([]string, 0, len(parts))
	for _, ca := range parts {
		strs = append(strs, ca.Coin.FormatExact(ca.Qty, c))
	}
	return strings.Join(strs, ", ")
}

// FormatCoinAmounts renders an explicit slice of CoinAmounts in exact numeric form.
func FormatCoinAmounts(parts []CoinAmount, c pl.Case) string {
	if len(parts) == 0 {
		return "nic"
	}
	strs := make([]string, 0, len(parts))
	for _, ca := range parts {
		if ca.Qty > 0 {
			strs = append(strs, ca.Coin.FormatExact(ca.Qty, c))
		}
	}
	return strings.Join(strs, ", ")
}

// ConvertValueToCurrency converts a base item value into base units of systemID (minimum 1 when positive).
func (reg *CurrencyRegistry) ConvertValueToCurrency(baseValue int, systemID string, mult float64) int {
	return reg.ConvertBuyPrice(baseValue, systemID, mult)
}

// ConvertBuyPrice converts a base value into a buy/fee price in systemID (0 when baseValue<=0 or mult<=0; otherwise min 1).
func (reg *CurrencyRegistry) ConvertBuyPrice(baseValue int, systemID string, mult float64) int {
	if baseValue <= 0 || mult <= 0 {
		return 0
	}
	sys := reg.GetSystem(systemID)
	raw := (float64(baseValue) * mult) / float64(sys.BaseValuePerUnit)
	p := int(math.Round(raw))
	if p < 1 {
		p = 1
	}
	return p
}

// ConvertSellPrice converts a base value into a shop sell payout in systemID.
// Uses floor rounding (and returns 0 when < 1 unit) to prevent cross-currency rounding arbitrage.
func (reg *CurrencyRegistry) ConvertSellPrice(baseValue int, systemID string, mult float64) int {
	if baseValue <= 0 || mult <= 0 {
		return 0
	}
	sys := reg.GetSystem(systemID)
	raw := (float64(baseValue) * mult) / float64(sys.BaseValuePerUnit)
	p := int(math.Floor(raw))
	if p < 0 {
		return 0
	}
	return p
}
