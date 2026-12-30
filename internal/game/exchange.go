package game

import (
	"fmt"
	"goMud/internal/pl"
	"math"
	"strings"
)

// ExchangeConfig enables a generic currency broker/exchange in a Room.
type ExchangeConfig struct {
	BrokerTitle string
	Systems     []string // allowed currency system IDs registered by the mudlib
}

func (ec *ExchangeConfig) allowsSystem(reg *CurrencyRegistry, sysID string) bool {
	norm := reg.NormalizeSystemID(sysID)
	if len(ec.Systems) == 0 {
		return true
	}
	for _, s := range ec.Systems {
		if reg.NormalizeSystemID(s) == norm {
			return true
		}
	}
	return false
}

func (ec *ExchangeConfig) allowedSystems(reg *CurrencyRegistry) []*CurrencySystem {
	var out []*CurrencySystem
	seen := make(map[string]bool)
	for _, sys := range reg.AllSystems() {
		if ec.allowsSystem(reg, sys.ID) && !seen[sys.ID] {
			seen[sys.ID] = true
			out = append(out, sys)
		}
	}
	return out
}

// ExchangeEffectiveRate returns the fraction of parity value the broker pays out,
// scaled by SkillHaggle (0..100). Caps at 0.48 so cross-regional commodity barter remains superior.
func ExchangeEffectiveRate(haggleSkill int) float64 {
	if haggleSkill < 0 {
		haggleSkill = 0
	}
	if haggleSkill > 100 {
		haggleSkill = 100
	}
	return 0.35 + 0.13*(float64(haggleSkill)/100.0)
}

// QuoteExchange calculates how many base units of toCoin's system a player receives
// for handing over amount physical coins of fromCoin.
func QuoteExchange(reg *CurrencyRegistry, fromCoin, toCoin *CoinSpec, amount int, haggleSkill int) (receivedBaseUnits int, rate float64) {
	if reg == nil {
		reg = sharedFallbackCurrencies
	}
	if fromCoin == nil || toCoin == nil || amount <= 0 || fromCoin.SystemID == toCoin.SystemID {
		return 0, 0
	}
	fromSys := reg.GetSystem(fromCoin.SystemID)
	toSys := reg.GetSystem(toCoin.SystemID)
	rate = ExchangeEffectiveRate(haggleSkill)

	baseVal := float64(amount) * float64(fromCoin.UnitsInSystem) * float64(fromSys.BaseValuePerUnit) * rate
	receivedBaseUnits = int(math.Floor(baseVal / float64(toSys.BaseValuePerUnit)))
	if receivedBaseUnits < 0 {
		receivedBaseUnits = 0
	}
	return receivedBaseUnits, rate
}

func (w *World) cmdExchangeRates(p *Player) {
	r := p.Room
	if r == nil || r.Exchange == nil {
		p.Send("Nie ma tu żadnego kantoru ani pośrednika wymiany walut.")
		return
	}
	reg := activeCurrencies(w)
	ec := r.Exchange
	haggle := p.Skill(SkillHaggle)

	title := ec.BrokerTitle
	if title == "" {
		title = "Kantor wymiany"
	}

	systems := ec.allowedSystems(reg)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("=== %s — AKTUALNE KURSY WYMIANY ===\n", title))
	b.WriteString("  (Wymiana gotówki wiąże się z wysoką prowizją — lepsze targowanie zmniejsza marżę,\n")
	b.WriteString("   ale handel towarami między kupcami pozostaje korzystniejszy.)\n\n")

	if len(systems) < 2 {
		b.WriteString("  Obecnie w obiegu dostępna jest tylko jedna waluta.\n")
	} else {
		for i := 0; i < len(systems); i++ {
			for j := i + 1; j < len(systems); j++ {
				a := systems[i]
				c := systems[j]
				if a.BaseCoin == nil || c.BaseCoin == nil {
					continue
				}
				b.WriteString(fmt.Sprintf("  %s <-> %s:\n", a.DisplayName, c.DisplayName))

				// Show representative conversion from A to C
				sampleA := a.BaseCoin
				qtyA := 100
				if len(a.CoinsDescOrder) > 1 {
					sampleA = a.CoinsDescOrder[len(a.CoinsDescOrder)-2]
					qtyA = 1
					if sampleA.UnitsInSystem*a.BaseValuePerUnit < c.BaseValuePerUnit*3 {
						qtyA = 10
					}
				}
				gotC, _ := QuoteExchange(reg, sampleA, c.BaseCoin, qtyA, haggle)
				b.WriteString(fmt.Sprintf("    %-28s -> %s\n",
					sampleA.FormatExact(qtyA, pl.MIA), reg.FormatExactCurrency(c.ID, gotC, pl.MIA)))

				// Show representative conversion from C to A
				sampleC := c.BaseCoin
				qtyC := 100
				if len(c.CoinsDescOrder) > 1 {
					sampleC = c.CoinsDescOrder[len(c.CoinsDescOrder)-2]
					qtyC = 1
					if sampleC.UnitsInSystem*c.BaseValuePerUnit < a.BaseValuePerUnit*3 {
						qtyC = 10
					}
				}
				gotA, _ := QuoteExchange(reg, sampleC, a.BaseCoin, qtyC, haggle)
				b.WriteString(fmt.Sprintf("    %-28s -> %s\n\n",
					sampleC.FormatExact(qtyC, pl.MIA), reg.FormatExactCurrency(a.ID, gotA, pl.MIA)))
			}
		}
	}

	b.WriteString("  Użycie: wymien <ilość|wszystkie> <waluta> na <waluta>")
	p.Send(b.String())
}

func (w *World) cmdExchange(p *Player, args string) {
	r := p.Room
	if r == nil || r.Exchange == nil {
		p.Send("Nie ma tu nikogo, kto wymieniałby walutę.")
		return
	}
	if p.InCombat {
		p.Send("Nie możesz teraz wymieniać pieniędzy — walczysz!")
		return
	}
	if p.MentalFatiguePct() >= 96 {
		p.Send("Jesteś zbyt wyczerpany psychicznie, by prowadzić teraz targi i przeliczać waluty.")
		return
	}
	reg := activeCurrencies(w)
	ec := r.Exchange
	title := ec.BrokerTitle
	if title == "" {
		title = "Kantor"
	}

	left, right, ok := splitByPreposition(args, "na")
	if !ok {
		p.Send("Użycie: wymien <ilość|wszystkie> <monety> na <monety>. Wpisz 'kurs', aby sprawdzić stawki.")
		return
	}

	isAll, exactQty, fromQuery := pl.ParseCardinalPrefix(left)
	if fromQuery == "" {
		p.Send("Jaką walutę chcesz wymienić?")
		return
	}
	fromCoin, okFrom := reg.LookupCoin(fromQuery)
	if !okFrom {
		p.Send(fmt.Sprintf("%s kręci głową: „Nie rozpoznaję takiej waluty (%s).”", title, fromQuery))
		return
	}
	toCoin, okTo := reg.LookupCoin(strings.TrimSpace(right))
	if !okTo {
		p.Send(fmt.Sprintf("%s kręci głową: „Na co chcesz to wymienić? Sprawdź obsługiwane waluty w kursach.”", title))
		return
	}
	if !ec.allowsSystem(reg, fromCoin.SystemID) || !ec.allowsSystem(reg, toCoin.SystemID) {
		p.Send(fmt.Sprintf("%s macha ręką: „Tą walutą tutaj nie obracam.”", title))
		return
	}
	if fromCoin.SystemID == toCoin.SystemID {
		p.Send(fmt.Sprintf("%s prycha: „Nie rozmieniam drobnych w obrębie jednej waluty — przychodzisz wymieniać między różnymi walutami!”", title))
		return
	}

	_ = p.GetMoney()

	owned := p.GetCoinCount(fromCoin.ID)
	if owned <= 0 {
		p.Send(fmt.Sprintf("Nie masz przy sobie żadnych jednostek tej waluty (%s).", fromCoin.NewDesc().ShortForm(pl.DOP, true)))
		return
	}

	qty := exactQty
	if isAll {
		qty = owned
	} else if qty <= 0 {
		if fromCoin.NewDesc().MatchesPluralQuery(fromQuery) {
			qty = owned
		} else {
			qty = 1
		}
	}
	if qty > owned {
		p.Send(fmt.Sprintf("Nie masz przy sobie tylu sztuk (%s).", fromCoin.NewDesc().ShortForm(pl.DOP, true)))
		return
	}

	haggle := p.Skill(SkillHaggle)
	receivedUnits, rate := QuoteExchange(reg, fromCoin, toCoin, qty, haggle)
	if receivedUnits <= 0 {
		denom := float64(fromCoin.UnitsInSystem) * float64(reg.GetSystem(fromCoin.SystemID).BaseValuePerUnit) * rate
		minNeed := 1
		if denom > 0 {
			minNeed = int(math.Ceil(float64(reg.GetSystem(toCoin.SystemID).BaseValuePerUnit) / denom))
		}
		if minNeed < 1 {
			minNeed = 1
		}
		p.Send(fmt.Sprintf("%s kręci głową: „Za %s nic ci nie wypłacę. Przynieś co najmniej %s.”",
			title, fromCoin.FormatExact(qty, pl.BIE), fromCoin.FormatExact(minNeed, pl.BIE)))
		return
	}

	taken := p.TakeCoinStack(w.nextID("exch"), fromCoin.ID, qty)
	if taken == nil {
		p.Send("Nie udało się odliczyć tej kwoty.")
		return
	}

	payout := reg.SplitIntoPreferredCoin(toCoin, receivedUnits)
	for _, ca := range payout {
		p.ForceAddItem(reg.NewCoinItem(w.nextID("coin"), ca.Coin.ID, ca.Qty))
	}

	w.cancelCounting(p, false)
	p.AddFatigue(0, 20)

	p.Send(fmt.Sprintf("Po krótkim targowaniu wymieniasz u %s %s na %s.",
		title, fromCoin.FormatExact(qty, pl.BIE), FormatCoinAmounts(payout, pl.BIE)))
	r.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s dobija cichej wymiany walut.", viewer.PlayerNameFor(p, pl.MIA, true))
	}, p)
	w.pushGMCPCharMoney(p, false)
	w.pushGMCPCharVitals(p, false)
}
