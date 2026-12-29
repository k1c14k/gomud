package game

import (
	"fmt"
	"goMud/internal/pl"
	"strings"
)

func StandardShopSignText() string {
	return `
==================================================
              ZASADY HANDLU W SKLEPIE
==================================================
  przejrzyj              - lista dostępnego towaru
  pokaz <przedmiot>      - dokładny opis towaru
  wycen <przedmiot>      - sprawdź cenę skupu
  kup <przedmiot>        - kup przedmiot ze sklepu
  sprzedaj <przedmiot>   - sprzedaj swój przedmiot
==================================================`
}

func (w *World) shopStoreRoom(r *Room) (*Room, error) {
	if r == nil || r.Shop == nil {
		return nil, fmt.Errorf("tu nie ma sklepu")
	}
	return w.GetOrLoadRoom(r.Shop.StoreRoomPath)
}

func (sc *ShopConfig) effectiveCurrency(reg *CurrencyRegistry) string {
	if sc == nil || sc.Currency == "" {
		return reg.DefaultSystemID()
	}
	return reg.NormalizeSystemID(sc.Currency)
}

func (sc *ShopConfig) BuyPrice(reg *CurrencyRegistry, it *Item) int {
	val := it.Value
	if val <= 0 {
		val = 10
	}
	cur := sc.effectiveCurrency(reg)
	buy := reg.ConvertBuyPrice(val, cur, sc.BuyMult)
	// Ensure a shop never sells an item for <= what it pays to buy it back (prevents infinite money loops).
	if sell := sc.SellPrice(reg, it); sell > 0 && buy <= sell {
		buy = sell + 1
	}
	return buy
}

func (sc *ShopConfig) sellMultFor(it *Item) float64 {
	if it != nil && len(sc.CategorySellMult) > 0 {
		if cat, ok := it.Props["category"].(string); ok && cat != "" {
			if m, exists := sc.CategorySellMult[strings.ToLower(cat)]; exists && m > 0 {
				return m
			}
		}
	}
	return sc.SellMult
}

func (sc *ShopConfig) SellPrice(reg *CurrencyRegistry, it *Item) int {
	if it.Value <= 0 {
		return 0
	}
	return reg.ConvertSellPrice(it.Value, sc.effectiveCurrency(reg), sc.sellMultFor(it))
}

func (w *World) cmdShopList(p *Player) {
	r := p.Room
	if r == nil || r.Shop == nil {
		p.Send("Tu nie ma żadnego sklepu.")
		return
	}
	store, err := w.shopStoreRoom(r)
	if err != nil {
		p.Send("Zaplecze sklepu jest chwilowo niedostępne.")
		return
	}
	if len(store.Items) == 0 {
		p.Send("W sklepie chwilowo nie ma żadnego towaru na sprzedaż.")
		return
	}

	// Group identical items by short name for readable listing
	type entry struct {
		item  *Item
		count int
		price int
	}
	reg := activeCurrencies(w)
	var order []string
	grouped := make(map[string]*entry)
	for _, it := range store.Items {
		key := it.Short(pl.MIA)
		if e, ok := grouped[key]; ok {
			e.count++
		} else {
			order = append(order, key)
			grouped[key] = &entry{item: it, count: 1, price: r.Shop.BuyPrice(reg, it)}
		}
	}

	cur := r.Shop.effectiveCurrency(reg)
	sys := reg.GetSystem(cur)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("=== Dostępny towar (waluta: %s) ===\n", sys.DisplayName))
	for _, k := range order {
		e := grouped[k]
		priceStr := reg.FormatExactCurrency(cur, e.price, pl.MIA)
		b.WriteString(fmt.Sprintf("  %s : %s (szt.: %d)\n", padRightRunes(e.item.Desc.CapShort(pl.MIA), 36), priceStr, e.count))
	}
	p.Send(strings.TrimRight(b.String(), "\n"))
}

func (w *World) cmdShopShow(p *Player, query string) {
	r := p.Room
	if r == nil || r.Shop == nil {
		p.Send("Tu nie ma sklepu.")
		return
	}
	store, err := w.shopStoreRoom(r)
	if err != nil {
		p.Send("Zaplecze sklepu jest chwilowo niedostępne.")
		return
	}
	it, ok := pl.MatchFromList(store.Items, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if !ok {
		p.Send("Nie ma takiego towaru na składzie.")
		return
	}
	reg := activeCurrencies(w)
	cur := r.Shop.effectiveCurrency(reg)
	p.Send(fmt.Sprintf("%s (cena: %s):\n%s", it.Desc.CapShort(pl.MIA), reg.FormatExactCurrency(cur, r.Shop.BuyPrice(reg, it), pl.MIA), it.InspectTextFor(p.Stats[StatINT])))
}

func (w *World) cmdShopValue(p *Player, query string) {
	r := p.Room
	if r == nil || r.Shop == nil {
		p.Send("Tu nikt nie wycenia towaru.")
		return
	}
	if strings.TrimSpace(query) == "" {
		p.Send("Co chcesz wycenić?")
		return
	}
	sel := pl.MatchManyFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if len(sel.Items) == 0 {
		p.Send("Nie masz takiego przedmiotu przy sobie.")
		return
	}

	candidates := make([]*Item, 0, len(sel.Items))
	for _, it := range sel.Items {
		if it.IsMoney {
			continue
		}
		if sel.IsAllBare && (p.IsWielded(it) || p.IsWorn(it)) {
			continue
		}
		candidates = append(candidates, it)
		if sel.ExactQty > 0 && len(candidates) >= sel.ExactQty {
			break
		}
	}
	if len(candidates) == 0 {
		p.Send("Handlarz kręci głową: „Pieniędzy ani noszonego sprzętu na sprzedaż nie wyceniam.”")
		return
	}

	reg := activeCurrencies(w)
	total := 0
	hasPremium := false
	for _, it := range candidates {
		pr := r.Shop.SellPrice(reg, it)
		if pr > 0 {
			total += pr
			if r.Shop.sellMultFor(it) >= 1.0 {
				hasPremium = true
			}
		}
	}
	maxQuick := pl.MaxQuickCount(p.Stats[StatINT])
	groups := GroupItems(candidates, nil)
	var label string
	if len(groups) == 1 {
		label = pl.FormatCounted(groups[0].Sample.Desc, groups[0].Count, pl.BIE, maxQuick, false)
	} else {
		label = "ten cały towar"
	}

	cur := r.Shop.effectiveCurrency(reg)
	if total <= 0 {
		p.Send(fmt.Sprintf("Handlarz kręci głową: „Za %s nie dam ci ani jednej monety.”", label))
		return
	}
	if hasPremium {
		p.Send(fmt.Sprintf("Handlarz aż gwizdnął, oglądając %s: „Rzadki towar z daleka! Zapłacę za to %s.”", label, reg.FormatExactCurrency(cur, total, pl.BIE)))
		return
	}
	p.Send(fmt.Sprintf("Handlarz ogląda uważnie %s i mówi: „Mogę za to zapłacić %s.”", label, reg.FormatExactCurrency(cur, total, pl.BIE)))
}

func (w *World) cmdShopBuy(p *Player, query string) {
	r := p.Room
	if r == nil || r.Shop == nil {
		p.Send("Tu nie ma sklepu.")
		return
	}
	store, err := w.shopStoreRoom(r)
	if err != nil {
		p.Send("Zaplecze sklepu jest chwilowo niedostępne.")
		return
	}
	it, ok := pl.MatchFromList(store.Items, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if !ok {
		p.Send("Nie ma takiego przedmiotu w ofercie sklepu.")
		return
	}
	reg := activeCurrencies(w)
	cur := r.Shop.effectiveCurrency(reg)
	price := r.Shop.BuyPrice(reg, it)
	if p.GetCurrency(cur) < price {
		p.Send(fmt.Sprintf("Nie stać cię — potrzebujesz %s (ten kupiec przyjmuje tylko: %s).",
			reg.FormatExactCurrency(cur, price, pl.DOP), reg.GetSystem(cur).DisplayName))
		return
	}
	if err := p.AddItem(it); err != nil {
		p.Send(err.Error())
		return
	}
	store.RemoveItem(it)
	p.SpendCurrency(cur, price)
	w.cancelCounting(p, false)
	p.Send(fmt.Sprintf("Kupujesz %s za %s.", it.Desc.ShortForm(pl.BIE, false), reg.FormatExactCurrency(cur, price, pl.BIE)))
	r.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s kupuje %s.", viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.BIE, false))
	}, p)
	w.pushGMCPCharMoney(p, false)
	w.pushGMCPCharVitals(p, false)
}

func (w *World) cmdShopSell(p *Player, query string) {
	r := p.Room
	if r == nil || r.Shop == nil {
		p.Send("Tu nikt niczego nie skupuje.")
		return
	}
	if strings.TrimSpace(query) == "" {
		p.Send("Co chcesz sprzedać?")
		return
	}
	store, err := w.shopStoreRoom(r)
	if err != nil {
		p.Send("Zaplecze sklepu jest chwilowo niedostępne.")
		return
	}
	sel := pl.MatchManyFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if len(sel.Items) == 0 {
		p.Send("Nie masz przy sobie takiego przedmiotu.")
		return
	}

	toSell := make([]*Item, 0, len(sel.Items))
	sawMoneyOnly := true
	for _, it := range sel.Items {
		if it.IsMoney {
			continue
		}
		sawMoneyOnly = false
		// When selling "wszystko" or plural without targeting worn/wielded gear, protect equipped gear
		if sel.IsAllBare && (p.IsWielded(it) || p.IsWorn(it)) {
			continue
		}
		toSell = append(toSell, it)
		if sel.ExactQty > 0 && len(toSell) >= sel.ExactQty {
			break
		}
	}
	if sawMoneyOnly {
		p.Send("Ten kupiec nie wymienia walut — po wymianę monet udaj się do kantoru.")
		return
	}
	if len(toSell) == 0 {
		p.Send("Nie masz przy sobie nic do sprzedania.")
		return
	}

	reg := activeCurrencies(w)
	cur := r.Shop.effectiveCurrency(reg)
	var sold []*Item
	totalPrice := 0
	premiumCount := 0
	skippedNonEmpty := 0
	for _, it := range toSell {
		if it.IsContainer && len(it.Items) > 0 {
			skippedNonEmpty++
			if !sel.IsPlural {
				p.Send(fmt.Sprintf("Najpierw opróżnij %s zanim spróbujesz to sprzedać.", it.Desc.ShortForm(pl.BIE, false)))
				return
			}
			continue
		}
		price := r.Shop.SellPrice(reg, it)
		if price <= 0 {
			continue
		}
		if r.Shop.sellMultFor(it) >= 1.0 {
			if claimed, _ := it.Props["trade_exp_claimed"].(bool); !claimed {
				it.Props["trade_exp_claimed"] = true
				premiumCount++
			}
		}
		p.RemoveItem(it)
		store.AddItem(it)
		sold = append(sold, it)
		totalPrice += price
	}
	if len(sold) == 0 {
		if skippedNonEmpty > 0 {
			p.Send("Nie możesz sprzedać niepustych pojemników — najpierw wyjmij ich zawartość.")
		} else {
			p.Send("Handlarz nie jest zainteresowany kupnem tego towaru.")
		}
		return
	}

	p.AddCurrency(cur, totalPrice)
	if premiumCount > 0 {
		gain := premiumCount * 12
		if gain > 48 {
			gain = 48
		}
		p.GainExp(gain)
	}
	w.cancelCounting(p, false)

	maxQuick := pl.MaxQuickCount(p.Stats[StatINT])
	groups := GroupItems(sold, nil)
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		parts = append(parts, pl.FormatCounted(g.Sample.Desc, g.Count, pl.BIE, maxQuick, false))
	}
	soldList := strings.Join(parts, ", ")
	p.Send(fmt.Sprintf("Sprzedajesz %s za %s.", soldList, reg.FormatExactCurrency(cur, totalPrice, pl.BIE)))
	r.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s sprzedaje %s.", viewer.PlayerNameFor(p, pl.MIA, true), soldList)
	}, p)
	w.pushGMCPCharMoney(p, false)
	w.pushGMCPCharVitals(p, false)
}
