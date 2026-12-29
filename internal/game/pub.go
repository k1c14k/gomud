package game

import (
	"fmt"
	"goMud/internal/pl"
	"strings"
)

func hasWholeWord(text, word string) bool {
	for _, f := range strings.Fields(pl.Normalize(text)) {
		f = strings.Trim(f, ".,!?:;\"'()")
		if f == word {
			return true
		}
	}
	return false
}

func buildPubDrinkDescriptor(dr PubDrink) *pl.Descriptor {
	d := pl.NewDescriptor()
	nf := pl.InflectNoun(dr.NomName, dr.Gender)
	if dr.GenitiveName != "" {
		nf.Singular[int(pl.DOP)] = dr.GenitiveName
	}
	d.SetName(nf)
	if dr.GenitiveName != "" && pl.Normalize(dr.GenitiveName) != pl.Normalize(dr.NomName) {
		d.AddName(pl.NewSimpleNoun(dr.GenitiveName, dr.Gender))
	}
	for _, adj := range dr.Adjectives {
		d.AddAdjective(adj.MascSg, adj.MascPl)
	}
	return d
}

func buildPubFoodDescriptor(fd PubFood) *pl.Descriptor {
	d := pl.NewDescriptor()
	nf := pl.InflectNoun(fd.Name, fd.Gender)
	d.SetName(nf)
	for _, adj := range fd.Adjectives {
		d.AddAdjective(adj.MascSg, adj.MascPl)
	}
	return d
}

func (pc *PubConfig) effectiveCurrency(reg *CurrencyRegistry) string {
	if pc == nil || pc.Currency == "" {
		return reg.DefaultSystemID()
	}
	return reg.NormalizeSystemID(pc.Currency)
}

func (w *World) cmdPubOrder(p *Player, query string) {
	r := p.Room
	if r == nil || r.Pub == nil {
		p.Send("Tu nie ma żadnej knajpy ani karczmy.")
		return
	}
	nq := pl.Normalize(query)
	if nq == "" {
		p.Send("Co chcesz zamówić? Przeczytaj tabliczkę z menu.")
		return
	}

	reg := activeCurrencies(w)
	cur := r.Pub.effectiveCurrency(reg)
	serveDrink := func(dr PubDrink) {
		if p.IsFullDrink() {
			p.Send(p.FullDrinkMsg())
			return
		}
		if p.GetCurrency(cur) < dr.OnSitePrice {
			p.Send(fmt.Sprintf("Nie stać cię — potrzebujesz %s.", reg.FormatExactCurrency(cur, dr.OnSitePrice, pl.DOP)))
			return
		}
		p.SpendCurrency(cur, dr.OnSitePrice)
		p.Thirst = minInt(MaxThirst, p.Thirst+dr.DrinkValue)
		p.Intox = minInt(200, p.Intox+dr.AlcoStrength)
		heal := dr.DrinkValue / 25
		if heal < 3 {
			heal = 3
		}
		p.HP = minInt(p.MaxHP, p.HP+heal)
		p.Send(fmt.Sprintf("Zamawiasz i wypijasz %s (płacisz %s).", dr.ServeDesc, reg.FormatExactCurrency(cur, dr.OnSitePrice, pl.BIE)))
		r.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s zamawia i wypija %s.", viewer.PlayerNameFor(p, pl.MIA, true), dr.ServeDesc)
		}, p)
		w.pushGMCPCharVitals(p, false)
		w.pushGMCPCharMoney(p, false)
	}

	serveFood := func(fd PubFood) {
		if p.IsFullFood() {
			p.Send(p.FullFoodMsg())
			return
		}
		if p.GetCurrency(cur) < fd.Price {
			p.Send(fmt.Sprintf("Nie stać cię — potrzebujesz %s.", reg.FormatExactCurrency(cur, fd.Price, pl.DOP)))
			return
		}
		p.SpendCurrency(cur, fd.Price)
		p.Hunger = minInt(MaxHunger, p.Hunger+fd.FoodValue)
		heal := fd.FoodValue / 20
		if heal < 5 {
			heal = 5
		}
		p.HP = minInt(p.MaxHP, p.HP+heal)
		p.Send(fmt.Sprintf("Zamawiasz i zjadasz %s (płacisz %s).", fd.ServeDesc, reg.FormatExactCurrency(cur, fd.Price, pl.BIE)))
		r.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s zamawia i zjada %s.", viewer.PlayerNameFor(p, pl.MIA, true), fd.ServeDesc)
		}, p)
		w.pushGMCPCharVitals(p, false)
		w.pushGMCPCharMoney(p, false)
	}

	// Pass 1: full Polish descriptor match (all cases + pre/post adjectives, e.g. "zupe", "goraca zupe", "zupe preriowa", "kawe")
	for _, dr := range r.Pub.Drinks {
		if buildPubDrinkDescriptor(dr).Matches(query) {
			serveDrink(dr)
			return
		}
	}
	for _, fd := range r.Pub.Foods {
		if buildPubFoodDescriptor(fd).Matches(query) {
			serveFood(fd)
			return
		}
	}

	// Pass 2: whole-word / phrase match in ServeDesc
	for _, dr := range r.Pub.Drinks {
		if hasWholeWord(dr.ServeDesc, nq) || strings.Contains(pl.Normalize(dr.ServeDesc), nq) {
			serveDrink(dr)
			return
		}
	}
	for _, fd := range r.Pub.Foods {
		if hasWholeWord(fd.ServeDesc, nq) || strings.Contains(pl.Normalize(fd.ServeDesc), nq) {
			serveFood(fd)
			return
		}
	}

	p.Send("Nie ma takiej pozycji w menu na miejscu. Przeczytaj tabliczkę.")
}

func (w *World) cmdPubBuyTakeaway(p *Player, query string) {
	r := p.Room
	if r == nil || r.Pub == nil {
		p.Send("Tu niczego nie kupisz.")
		return
	}
	nq := pl.Normalize(query)
	if nq == "" {
		p.Send("Co chcesz kupić na wynos?")
		return
	}

	reg := activeCurrencies(w)
	cur := r.Pub.effectiveCurrency(reg)

	// 1. Takeaway food
	for _, tf := range r.Pub.TakeawayFood {
		d := pl.NewDescriptor()
		d.SetName(tf.Forms)
		for _, adj := range tf.Adjectives {
			d.AddAdjective(adj.MascSg, adj.MascPl)
		}
		if d.Matches(query) {
			if p.GetCurrency(cur) < tf.Price {
				p.Send(fmt.Sprintf("Nie stać cię — potrzebujesz %s.", reg.FormatExactCurrency(cur, tf.Price, pl.DOP)))
				return
			}
			it := NewItem(w.nextID("food"), "pub_food", nil)
			it.Desc = d
			it.Long = tf.LongDesc
			it.Value = tf.Price * reg.GetSystem(cur).BaseValuePerUnit
			it.Weight = 400
			it.Volume = 200
			it.IsFood = true
			it.Servings = 1
			it.MaxServings = 1
			it.FoodValue = tf.FoodValue
			it.HealValue = tf.FoodValue / 20

			if err := p.AddItem(it); err != nil {
				p.Send(err.Error())
				return
			}
			p.SpendCurrency(cur, tf.Price)
			p.Send(fmt.Sprintf("Kupujesz na wynos %s za %s.", it.Desc.ShortForm(pl.BIE, false), reg.FormatExactCurrency(cur, tf.Price, pl.BIE)))
			r.BroadcastVisibleFor(func(viewer *Player) string {
				return fmt.Sprintf("%s kupuje na wynos %s.", viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.BIE, false))
			}, p)
			w.pushGMCPCharMoney(p, false)
			w.pushGMCPCharVitals(p, false)
			return
		}
	}

	// 2. Takeaway drink in vessel
	for _, dr := range r.Pub.Drinks {
		if buildPubDrinkDescriptor(dr).Matches(query) || strings.Contains(pl.Normalize(dr.VesselDesc), nq) {
			if dr.TakeawayPrice <= 0 || dr.TakeawayLiters <= 0 {
				p.Send("Tego napoju nie sprzedajemy na wynos.")
				return
			}
			if p.GetCurrency(cur) < dr.TakeawayPrice {
				p.Send(fmt.Sprintf("Nie stać cię — potrzebujesz %s.", reg.FormatExactCurrency(cur, dr.TakeawayPrice, pl.DOP)))
				return
			}
			it := NewItem(w.nextID("drink"), "pub_drink", nil)
			if dr.TakeawayLiters >= 4 {
				it.Desc.SetName(pl.NewNounForms(
					[]string{"gąsiorek", "gąsiorka", "gąsiorkowi", "gąsiorek", "gąsiorkiem", "gąsiorku"},
					[]string{"gąsiorki", "gąsiorków", "gąsiorkom", "gąsiorki", "gąsiorkami", "gąsiorkach"},
					pl.MeskiNosNzyw,
				))
				it.Desc.AddAdjective("podróżny", "podróżni")
			} else {
				it.Desc.SetName(pl.NewNounForms(
					[]string{"bukłak", "bukłaka", "bukłakowi", "bukłak", "bukłakiem", "bukłaku"},
					[]string{"bukłaki", "bukłaków", "bukłakom", "bukłaki", "bukłakami", "bukłakach"},
					pl.MeskiNosNzyw,
				))
				it.Desc.AddAdjective("podróżny", "podróżni")
			}
			drinkNF := pl.InflectNoun(dr.NomName, dr.Gender)
			if dr.GenitiveName != "" {
				drinkNF.Singular[int(pl.DOP)] = dr.GenitiveName
			}
			it.Desc.AddName(drinkNF)
			it.Long = dr.VesselDesc
			it.Value = (dr.TakeawayPrice * reg.GetSystem(cur).BaseValuePerUnit) / 2
			it.Weight = dr.TakeawayLiters * 1000
			it.Volume = dr.TakeawayLiters * 500
			it.IsDrink = true
			it.Refillable = true
			it.Servings = dr.TakeawayLiters * 2
			it.MaxServings = it.Servings
			it.DrinkValue = dr.DrinkValue
			it.AlcoValue = dr.AlcoStrength
			it.HealValue = 4
			it.DrinkName = dr.NomName

			if err := p.AddItem(it); err != nil {
				p.Send(err.Error())
				return
			}
			p.SpendCurrency(cur, dr.TakeawayPrice)
			p.Send(fmt.Sprintf("Kupujesz na wynos %s (%s) za %s.", it.Desc.ShortForm(pl.BIE, false), dr.NomName, reg.FormatExactCurrency(cur, dr.TakeawayPrice, pl.BIE)))
			r.BroadcastVisibleFor(func(viewer *Player) string {
				return fmt.Sprintf("%s kupuje na wynos %s.", viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.BIE, false))
			}, p)
			w.pushGMCPCharMoney(p, false)
			w.pushGMCPCharVitals(p, false)
			return
		}
	}

	p.Send("Nie ma takiego produktu na wynos. Przeczytaj tabliczkę.")
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
