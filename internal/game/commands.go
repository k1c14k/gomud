package game

import (
	"fmt"
	"goMud/internal/pl"
	"goMud/internal/vm"
	"sort"
	"strings"

	"github.com/sirupsen/logrus"
)

func (w *World) handlePlayerInput(p *Player, rawLine string) {
	if p == nil || p.State == StateDisconnected {
		return
	}
	switch p.State {
	case StateAskName, StateAskPassword, StateCreatePassword, StateCreateGender, StateChooseStart, StateChargen:
		w.handleLoginInput(p, rawLine)
		return
	case StateMailSubject, StateMailBody:
		w.handleMailInput(p, rawLine)
		return
	case StateBugReportBody:
		w.handleReportInput(p, rawLine)
		return
	}

	line := strings.TrimSpace(rawLine)
	if line == "" {
		return
	}

	// Leading apostrophe shorthand for 'powiedz' (e.g. 'Cześć!)
	if strings.HasPrefix(line, "'") {
		w.cmdSay(p, strings.TrimSpace(line[1:]))
		return
	}

	// Check multi-word exit first (e.g. "polnocny wschod")
	if p.Room != nil {
		if ex, ok := p.Room.FindExit(line); ok {
			_ = w.MovePlayerByCommand(p, ex.TargetRoom, ex.Direction)
			return
		}
	}

	parts := strings.Fields(line)
	verb := pl.Normalize(parts[0])
	rest := ""
	if len(parts) > 1 {
		rest = strings.TrimSpace(line[len(parts[0]):])
	}

	// Special mail help command
	if verb == "?poczta" || (verb == "?" && pl.Normalize(rest) == "poczta") {
		p.Send(w.mailHelpText())
		return
	}

	// 1. Check room dynamic cmd_items (e.g. przeczytaj tablice, przeszukaj zlom)
	if w.tryRoomCmdItem(p, verb, rest) {
		return
	}

	// 2. Single-word exit check
	if p.Room != nil && rest == "" {
		if ex, ok := p.Room.FindExit(verb); ok {
			_ = w.MovePlayerByCommand(p, ex.TargetRoom, ex.Direction)
			return
		}
	}

	// 3. Dispatch standard Polish MUD commands
	switch verb {
	case "spojrz", "sp", "rozejrzyj":
		if p.Room != nil {
			p.Send(p.Room.FormatForPlayer(p))
		}
	case "obejrzyj", "ob", "zbadaj":
		w.cmdExamine(p, rest)
	case "ekwipunek", "inwentarz":
		p.Send(p.FormatInventory())
	case "stan", "cechy", "umiejetnosci", "um":
		out := p.FormatStatus()
		header := fmt.Sprintf("Tytuł         : %s", p.DisplayTitle())
		if p.Honor != 0 {
			header += fmt.Sprintf("\nHonor i Sława : %s", p.HonorDesc())
		}
		p.Send(header + "\n" + out)
	case "tytul", "ranga":
		w.cmdTitle(p, rest)
	case "wez", "podnies":
		w.cmdTake(p, rest)
	case "poloz", "upusc", "wyrzuc":
		w.cmdDrop(p, rest)
	case "wloz", "wsadz":
		w.cmdPut(p, rest)
	case "daj", "przekaz", "wrecz":
		w.cmdGive(p, rest)
	case "otworz":
		w.cmdOpenClose(p, rest, true)
	case "zamknij":
		w.cmdOpenClose(p, rest, false)
	case "zapal":
		w.cmdLightExtinguish(p, rest, true)
	case "zgas":
		w.cmdLightExtinguish(p, rest, false)
	case "dobadz", "dobywaj":
		w.cmdWield(p, rest)
	case "schowaj":
		w.cmdUnwield(p, rest)
	case "odloz":
		// If target matches a currently wielded weapon, unwield it; otherwise drop it.
		if rest != "" {
			if _, ok := pl.MatchFromList(p.Wielded, func(x *Item) *pl.Descriptor { return x.Desc }, rest); ok {
				w.cmdUnwield(p, rest)
				return
			}
		}
		w.cmdDrop(p, rest)
	case "zaloz", "ubierz":
		w.cmdWear(p, rest)
	case "zdejmij":
		w.cmdRemoveArmour(p, rest)
	case "zabij", "zaatakuj", "atakuj":
		w.cmdKill(p, rest)
	case "przeladuj":
		w.cmdReload(p, rest)
	case "uzyj", "opatrz":
		w.cmdUseMedkit(p, rest)
	case "skrytka", "magazyn":
		w.cmdVaultList(p)
	case "zdeponuj", "depozyt":
		w.cmdVaultDeposit(p, rest)
	case "odbierz":
		w.cmdVaultWithdraw(p, rest)
	case "skrzynie":
		w.cmdCratesList(p)
	case "wykup":
		w.cmdBuyCrate(p, rest)
	case "zapakuj":
		w.cmdPackCrate(p, rest)
	case "rozpakuj":
		w.cmdUnpackCrate(p, rest)
	case "nadaj", "wyslij":
		w.cmdShipCrate(p, rest)
	case "druzyna":
		w.cmdParty(p)
	case "zapros":
		w.cmdPartyInvite(p, rest)
	case "dolacz":
		w.cmdPartyJoin(p, rest)
	case "opusc":
		w.cmdPartyLeave(p)
	case "podazaj":
		w.cmdFollowToggle(p)
	case "grupa":
		w.cmdPartyChat(p, rest)
	case "szepnij":
		w.cmdWhisper(p, rest)
	case "krzyknij":
		w.cmdShout(p, rest)
	case "uciekaj":
		w.cmdFlee(p)
	case "zapytaj", "spytaj":
		w.cmdAsk(p, rest)
	case "mow", "powiedz":
		w.cmdSay(p, rest)
	case "przedstaw":
		w.cmdIntroduce(p, rest)
	case "zapamietaj":
		w.cmdRemember(p, rest)
	case "zapomnij":
		w.cmdForget(p, rest)
	case "zapamietani":
		w.cmdRemembered(p)
	case "zglos":
		w.cmdReportStart(p, rest)
	case "zgloszenia":
		w.cmdWizardReportsList(p, rest)
	case "zgloszenie":
		w.cmdWizardReportRead(p, rest)
	case "zamknij_zgloszenie":
		w.cmdWizardReportClose(p, rest)
	case "kto":
		w.cmdWho(p)
	case "czas", "pogoda", "pora":
		w.cmdTimeWeather(p)
	case "przejrzyj", "lista":
		w.cmdShopList(p)
	case "pokaz":
		w.cmdShopShow(p, rest)
	case "wycen":
		w.cmdShopValue(p, rest)
	case "kup":
		if p.Room != nil && p.Room.Pub != nil && p.Room.Shop == nil {
			w.cmdPubBuyTakeaway(p, rest)
		} else {
			w.cmdShopBuy(p, rest)
		}
	case "sprzedaj":
		w.cmdShopSell(p, rest)
	case "kurs", "kursy":
		w.cmdExchangeRates(p)
	case "wymien":
		w.cmdExchange(p, rest)
	case "trening", "treningi", "szkolenie":
		w.cmdTrainingList(p)
	case "trenuj", "cwicz":
		w.cmdTrain(p, rest)
	case "zamow":
		w.cmdPubOrder(p, rest)
	case "napij", "pij", "wypij":
		if verb == "wypij" {
			w.cmdDrinkItem(p, rest)
		} else {
			w.cmdDrinkWater(p, rest)
		}
	case "napelnij":
		w.cmdFillVessel(p, rest)
	case "zjedz", "jedz":
		w.cmdEatItem(p, rest)
	case "listy":
		w.cmdMailList(p)
	case "napisz":
		w.cmdMailComposeStart(p, rest)
	case "przeczytaj", "czytaj":
		if !w.cmdMailRead(p, rest) {
			p.Send("Nie ma tu nic takiego do przeczytania.")
		}
	case "usun":
		w.cmdMailDelete(p, rest)
	case "doslij":
		w.cmdMailForward(p, rest)
	case "wsiadz":
		w.cmdBoard(p, rest)
	case "wysiadz":
		w.cmdDisembark(p, rest)
	case "wyjrzyj", "okno":
		w.cmdLookOutside(p)
	case "rozklad":
		w.cmdSchedule(p)
	case "odpocznij", "spocznij", "usiadz":
		w.cmdRest(p)
	case "medytuj":
		w.cmdMeditate(p)
	case "czary", "ksiega":
		w.cmdSpells(p)
	case "rzuc":
		w.cmdCast(p, rest)
	case "wstan":
		w.cmdStand(p)
	case "szukaj", "przeszukaj", "szabruj", "zbierz", "zbieraj":
		w.cmdForage(p, verb, rest)
	case "policz":
		w.cmdCount(p, rest)
	case "przerwij":
		if p.Counting != nil {
			w.cancelCounting(p, true)
		} else {
			p.Send("Nic obecnie nie przerywasz.")
		}
	case "zapisz":
		if err := w.SavePlayer(p); err != nil {
			p.Send("Błąd podczas zapisywania postaci.")
		} else {
			p.Send("Postać została zapisana.")
		}
	case "pomoc", "?":
		p.Send(w.generalHelpText())
	case "zakoncz", "wyjdz":
		_ = w.SavePlayer(p)
		quitMsg := "Zapisano postać. Do zobaczenia!"
		if w.Config != nil && w.Config.QuitMsg != "" {
			quitMsg = w.Config.QuitMsg
		}
		p.Send(quitMsg)
		w.handlePlayerDisconnect(p)
	default:
		p.Send("Nie rozumiem tej komendy. Wpisz 'pomoc', aby zobaczyć dostępne polecenia.")
	}
}

func (w *World) tryRoomCmdItem(p *Player, verb, target string) bool {
	r := p.Room
	if r == nil || len(r.CmdItems) == 0 {
		return false
	}
	if r.IsDark() {
		return false
	}
	normTarget := pl.Normalize(target)
	for _, ci := range r.CmdItems {
		verbMatched := false
		for _, v := range ci.Verbs {
			if pl.Normalize(v) == verb {
				verbMatched = true
				break
			}
		}
		if !verbMatched {
			continue
		}
		kwMatched := false
		for _, kw := range ci.Keywords {
			if pl.Normalize(kw) == normTarget {
				kwMatched = true
				break
			}
		}
		if !kwMatched {
			continue
		}

		if ci.Callback != "" && r.VMObject != nil {
			ctx := w.newContext(p, r, nil, nil)
			res, err := w.VM.Call(r.VMObject, ci.Callback, nil, ctx)
			if err != nil {
				logrus.Errorf("Room %q cmd_item callback %q failed: %v", r.Path, ci.Callback, err)
				p.Send("Nic się nie wydarzyło.")
				return true
			}
			if len(res) > 0 {
				if s, ok := vm.UnwrapString(res[0]); ok && s != "" {
					p.Send(s)
				}
			}
			return true
		}

		if ci.Static != "" {
			p.Send(ci.Static)
			return true
		}
	}
	return false
}

func (w *World) cmdExamine(p *Player, query string) {
	if query == "" {
		if p.Room != nil {
			p.Send(p.Room.FormatForPlayer(p))
		}
		return
	}
	if p.Room != nil && p.Room.IsDark() {
		p.Send("Jest zbyt ciemno, żeby cokolwiek obejrzeć.")
		return
	}

	reg := activeCurrencies(w)
	// 1. Inventory item
	if it, ok := pl.MatchFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query); ok {
		p.Send(it.InspectTextFor(p.Stats[StatINT], reg))
		return
	}
	if p.Room != nil {
		// 2. Room items on ground
		if it, ok := pl.MatchFromList(p.Room.Items, func(x *Item) *pl.Descriptor { return x.Desc }, query); ok {
			p.Send(it.InspectTextFor(p.Stats[StatINT], reg))
			return
		}
		// 3. NPCs in room
		if n, ok := pl.MatchFromList(p.Room.NPCs, func(x *NPC) *pl.Descriptor { return x.Desc }, query); ok {
			p.Send(n.InspectText())
			return
		}
		// 4. Other players in room (unknown players match only by physical description)
		if other, ok := matchPlayerFor(p, p.Room.Players, query); ok {
			p.Send(other.InspectTextFor(p))
			return
		}
		// 4b. Docked vehicles/transports
		if tr, ok := pl.MatchFromList(p.Room.DockedTransports, func(x *Transport) *pl.Descriptor { return x.Desc }, query); ok {
			if tr.ExteriorDesc != "" {
				p.Send(strings.TrimRight(tr.ExteriorDesc, "\n"))
			} else {
				p.Send(tr.Desc.CapShort(pl.MIA) + " czeka na pasażerów.")
			}
			return
		}
		// 5. Room decorative items (add_item)
		for _, ri := range p.Room.RoomItems {
			if pl.MatchSimpleKeyword(query, ri.Keywords) {
				p.Send(strings.TrimRight(ri.Description, "\n"))
				return
			}
		}
	}
	p.Send("Nie widzisz tu nic takiego.")
}

func splitByPreposition(input, prep string) (string, string, bool) {
	fields := strings.Fields(strings.TrimSpace(input))
	for i := 1; i < len(fields)-1; i++ {
		if pl.Normalize(fields[i]) == prep {
			return strings.Join(fields[:i], " "), strings.Join(fields[i+1:], " "), true
		}
	}
	return "", "", false
}

func (w *World) cmdTake(p *Player, args string) {
	if p.Room == nil {
		return
	}
	if p.Room.IsDark() {
		p.Send("Po omacku w kompletnej ciemności niczego nie znajdziesz.")
		return
	}
	if args == "" {
		p.Send("Co chcesz wziąć?")
		return
	}

	reg := activeCurrencies(w)
	maxQuick := pl.MaxQuickCount(p.Stats[StatINT])

	// Check "wez <item> z <container>"
	if itemQuery, contQuery, ok := splitByPreposition(args, "z"); ok {
		cont := w.findContainer(p, contQuery)
		if cont == nil {
			p.Send("Nie widzisz takiego pojemnika.")
			return
		}
		if !cont.Open && !cont.IsCorpse {
			p.Send(fmt.Sprintf("%s jest zamknięta.", cont.Desc.CapShort(pl.MIA)))
			return
		}
		// Migrate any legacy CorpseMoney into a physical coin stack in cont.Items
		if cont.CorpseMoney > 0 {
			for _, ca := range reg.SplitIntoCoins(reg.DefaultSystemID(), cont.CorpseMoney) {
				cont.AddItem(reg.NewCoinItem(w.nextID("coin"), ca.Coin.ID, ca.Qty), reg)
			}
			cont.CorpseMoney = 0
		}

		sel := pl.MatchManyFromList(cont.Items, func(x *Item) *pl.Descriptor { return x.Desc }, itemQuery)
		if len(sel.Items) == 0 {
			p.Send(fmt.Sprintf("Nie ma tam niczego takiego w %s.", cont.Desc.ShortForm(pl.MIE, false)))
			return
		}

		contInInv := p.hasItemInInventory(cont)
		var taken []*Item
		remQty := sel.ExactQty
		for _, it := range sel.Items {
			if it.IsMoney {
				takeAmt := it.UnitQty()
				if remQty > 0 && remQty < takeAmt {
					takeAmt = remQty
				}
				var moving *Item
				if takeAmt < it.UnitQty() {
					moving = it.SplitMoneyStack(reg, w.nextID("coin"), takeAmt)
				} else {
					moving = it
				}
				if moving != nil {
					if contInInv {
						if moving == it {
							cont.RemoveItem(it)
						}
						p.ForceAddItem(moving)
					} else {
						if err := p.AddItem(moving); err != nil {
							if moving != it {
								cont.AddItem(moving, reg)
							}
							p.Send(err.Error())
							break
						}
						if moving == it {
							cont.RemoveItem(it)
						}
					}
					taken = append(taken, moving)
					if remQty > 0 {
						remQty -= takeAmt
						if remQty <= 0 {
							break
						}
					}
				}
				continue
			}

			if contInInv {
				cont.RemoveItem(it)
				p.ForceAddItem(it)
			} else {
				if err := p.AddItem(it); err != nil {
					p.Send(err.Error())
					break
				}
				cont.RemoveItem(it)
			}
			taken = append(taken, it)
			if remQty > 0 {
				remQty--
				if remQty <= 0 {
					break
				}
			}
		}
		if len(taken) == 0 {
			return
		}
		w.cancelCounting(p, false)
		groups := GroupItems(taken, nil)
		parts := make([]string, 0, len(groups))
		for _, g := range groups {
			parts = append(parts, pl.FormatCounted(g.Sample.Desc, g.Count, pl.BIE, maxQuick, false))
		}
		takenStr := strings.Join(parts, ", ")
		p.Send(fmt.Sprintf("Wyjmujesz %s z %s.", takenStr, cont.Desc.ShortForm(pl.DOP, false)))
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s wyjmuje %s z %s.", viewer.PlayerNameFor(p, pl.MIA, true), takenStr, cont.Desc.ShortForm(pl.DOP, false))
		}, p)
		return
	}

	// Take from room floor (supports singular, plural, quantities, "wszystko")
	sel := pl.MatchManyFromList(p.Room.Items, func(x *Item) *pl.Descriptor { return x.Desc }, args)
	if len(sel.Items) == 0 {
		p.Send("Nie ma tu takiego przedmiotu.")
		return
	}

	var taken []*Item
	remQty := sel.ExactQty
	for _, it := range sel.Items {
		if it.NoGet {
			if !sel.IsPlural {
				p.Send(fmt.Sprintf("Nie możesz podnieść %s — jest zbyt ciężkie lub przymocowane na stałe.", it.Desc.ShortForm(pl.DOP, false)))
			}
			continue
		}
		if it.IsMoney {
			takeAmt := it.UnitQty()
			if remQty > 0 && remQty < takeAmt {
				takeAmt = remQty
			}
			var moving *Item
			if takeAmt < it.UnitQty() {
				moving = it.SplitMoneyStack(reg, w.nextID("coin"), takeAmt)
			} else {
				moving = it
			}
			if moving != nil {
				if err := p.AddItem(moving); err != nil {
					if moving != it {
						p.Room.AddItem(moving)
					}
					p.Send(err.Error())
					break
				}
				if moving == it {
					p.Room.RemoveItem(it)
				}
				taken = append(taken, moving)
				if remQty > 0 {
					remQty -= takeAmt
					if remQty <= 0 {
						break
					}
				}
			}
			continue
		}

		if err := p.AddItem(it); err != nil {
			p.Send(err.Error())
			break
		}
		p.Room.RemoveItem(it)
		taken = append(taken, it)
		if remQty > 0 {
			remQty--
			if remQty <= 0 {
				break
			}
		}
	}
	if len(taken) == 0 {
		return
	}
	w.cancelCounting(p, false)
	groups := GroupItems(taken, nil)
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		parts = append(parts, pl.FormatCounted(g.Sample.Desc, g.Count, pl.BIE, maxQuick, false))
	}
	takenStr := strings.Join(parts, ", ")
	p.Send(fmt.Sprintf("Podnosisz %s.", takenStr))
	p.Room.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s podnosi %s.", viewer.PlayerNameFor(p, pl.MIA, true), takenStr)
	}, p)
}

func (w *World) cmdDrop(p *Player, args string) {
	if p.Room == nil || strings.TrimSpace(args) == "" {
		p.Send("Co chcesz położyć?")
		return
	}
	_ = p.GetMoney()
	sel := pl.MatchManyFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, args)
	if len(sel.Items) == 0 {
		p.Send("Nie masz przy sobie takiego przedmiotu.")
		return
	}

	var dropped []*Item
	remQty := sel.ExactQty
	for _, it := range sel.Items {
		if sel.IsAllBare && (p.IsWielded(it) || p.IsWorn(it)) {
			continue
		}
		if it.IsMoney {
			dropAmt := it.UnitQty()
			if remQty > 0 && remQty < dropAmt {
				dropAmt = remQty
			}
			stack := p.TakeCoinStack(w.nextID("coin"), it.effectiveCoinID(activeCurrencies(w)), dropAmt)
			if stack != nil {
				p.Room.AddItem(stack)
				dropped = append(dropped, stack)
				if remQty > 0 {
					remQty -= dropAmt
					if remQty <= 0 {
						break
					}
				}
			}
			continue
		}
		p.RemoveItem(it)
		p.Room.AddItem(it)
		dropped = append(dropped, it)
		if remQty > 0 {
			remQty--
			if remQty <= 0 {
				break
			}
		}
	}
	if len(dropped) == 0 {
		p.Send("Nie ma nic do odłożenia.")
		return
	}
	w.cancelCounting(p, false)
	maxQuick := pl.MaxQuickCount(p.Stats[StatINT])
	groups := GroupItems(dropped, nil)
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		parts = append(parts, pl.FormatCounted(g.Sample.Desc, g.Count, pl.BIE, maxQuick, false))
	}
	dropStr := strings.Join(parts, ", ")
	p.Send(fmt.Sprintf("Kładziesz %s na ziemi.", dropStr))
	p.Room.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s kładzie %s na ziemi.", viewer.PlayerNameFor(p, pl.MIA, true), dropStr)
	}, p)
}

func (w *World) cmdPut(p *Player, args string) {
	itemQuery, contQuery, ok := splitByPreposition(args, "do")
	if !ok {
		p.Send("Użycie: wloz <przedmiot> do <pojemnik>")
		return
	}

	_ = p.GetMoney()
	cont := w.findContainer(p, contQuery)
	if cont == nil {
		p.Send("Nie widzisz takiego pojemnika.")
		return
	}
	sel := pl.MatchManyFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, itemQuery)
	if len(sel.Items) == 0 {
		p.Send("Nie masz przy sobie takiego przedmiotu.")
		return
	}

	var putItems []*Item
	remQty := sel.ExactQty
	for _, it := range sel.Items {
		if it == cont {
			continue
		}
		if sel.IsAllBare && (p.IsWielded(it) || p.IsWorn(it)) {
			continue
		}
		if it.IsMoney {
			putAmt := it.UnitQty()
			if remQty > 0 && remQty < putAmt {
				putAmt = remQty
			}
			reg := activeCurrencies(w)
			cid := it.effectiveCoinID(reg)
			probe := reg.NewCoinItem(w.nextID("coin"), cid, putAmt)
			if err := cont.CanAccept(probe); err != nil {
				p.Send(err.Error())
				break
			}
			stack := p.TakeCoinStack(w.nextID("coin"), cid, putAmt)
			if stack != nil {
				cont.AddItem(stack, reg)
				putItems = append(putItems, stack)
				if remQty > 0 {
					remQty -= putAmt
					if remQty <= 0 {
						break
					}
				}
			}
			continue
		}
		if err := cont.CanAccept(it); err != nil {
			p.Send(err.Error())
			break
		}
		p.RemoveItem(it)
		cont.AddItem(it, activeCurrencies(w))
		putItems = append(putItems, it)
		if remQty > 0 {
			remQty--
			if remQty <= 0 {
				break
			}
		}
	}
	if len(putItems) == 0 {
		return
	}
	w.cancelCounting(p, false)
	maxQuick := pl.MaxQuickCount(p.Stats[StatINT])
	groups := GroupItems(putItems, nil)
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		parts = append(parts, pl.FormatCounted(g.Sample.Desc, g.Count, pl.BIE, maxQuick, false))
	}
	putStr := strings.Join(parts, ", ")
	p.Send(fmt.Sprintf("Wkładasz %s do %s.", putStr, cont.Desc.ShortForm(pl.DOP, false)))
	if p.Room != nil {
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s wkłada %s do %s.", viewer.PlayerNameFor(p, pl.MIA, true), putStr, cont.Desc.ShortForm(pl.DOP, false))
		}, p)
	}
}

func (w *World) findContainer(p *Player, query string) *Item {
	if it, ok := pl.MatchFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query); ok && it.IsContainer {
		return it
	}
	if p.Room != nil {
		if it, ok := pl.MatchFromList(p.Room.Items, func(x *Item) *pl.Descriptor { return x.Desc }, query); ok && it.IsContainer {
			return it
		}
	}
	return nil
}

func (w *World) cmdOpenClose(p *Player, query string, open bool) {
	if query == "" {
		if open {
			p.Send("Co chcesz otworzyć?")
		} else {
			p.Send("Co chcesz zamknąć?")
		}
		return
	}
	cont := w.findContainer(p, query)
	if cont == nil {
		p.Send("Nie widzisz takiego pojemnika.")
		return
	}
	if cont.IsCorpse {
		p.Send("Tego nie da się otworzyć ani zamknąć.")
		return
	}
	if open {
		if cont.Open {
			p.Send(fmt.Sprintf("%s jest już otwarta.", cont.Desc.CapShort(pl.MIA)))
			return
		}
		cont.Open = true
		p.Send(fmt.Sprintf("Otwierasz %s.", cont.Desc.ShortForm(pl.BIE, false)))
		if p.Room != nil {
			p.Room.BroadcastVisibleFor(func(viewer *Player) string {
				return fmt.Sprintf("%s otwiera %s.", viewer.PlayerNameFor(p, pl.MIA, true), cont.Desc.ShortForm(pl.BIE, false))
			}, p)
		}
	} else {
		if !cont.Open {
			p.Send(fmt.Sprintf("%s jest już zamknięta.", cont.Desc.CapShort(pl.MIA)))
			return
		}
		cont.Open = false
		p.Send(fmt.Sprintf("Zamykasz %s.", cont.Desc.ShortForm(pl.BIE, false)))
		if p.Room != nil {
			p.Room.BroadcastVisibleFor(func(viewer *Player) string {
				return fmt.Sprintf("%s zamyka %s.", viewer.PlayerNameFor(p, pl.MIA, true), cont.Desc.ShortForm(pl.BIE, false))
			}, p)
		}
	}
}

func (w *World) cmdLightExtinguish(p *Player, query string, light bool) {
	if query == "" {
		if light {
			p.Send("Co chcesz zapalić?")
		} else {
			p.Send("Co chcesz zgasić?")
		}
		return
	}
	it, ok := pl.MatchFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if !ok && p.Room != nil {
		it, ok = pl.MatchFromList(p.Room.Items, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	}
	if !ok {
		p.Send("Nie masz przy sobie takiego źródła światła.")
		return
	}
	if !it.IsLight {
		p.Send(fmt.Sprintf("Nie możesz tego zapalić (%s).", it.Desc.ShortForm(pl.DOP, false)))
		return
	}
	if light {
		if it.Lit {
			p.Send(fmt.Sprintf("%s już się pali.", it.Desc.CapShort(pl.MIA)))
			return
		}
		if it.BurnSecondsLeft <= 0 {
			p.Send(fmt.Sprintf("%s jest całkowicie wypalona.", it.Desc.CapShort(pl.MIA)))
			return
		}
		wasDark := p.Room != nil && p.Room.IsDark()
		it.Lit = true
		p.Send(fmt.Sprintf("Zapalasz %s. Jaskrawy blask rozprasza mrok.", it.Desc.ShortForm(pl.BIE, false)))
		if p.Room != nil {
			p.Room.BroadcastFor(func(viewer *Player) string {
				return fmt.Sprintf("%s zapala %s.", viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.BIE, false))
			}, p)
			if wasDark && !p.Room.IsDark() {
				p.Send(p.Room.FormatForPlayer(p))
			}
		}
	} else {
		if !it.Lit {
			p.Send(fmt.Sprintf("%s nie pali się.", it.Desc.CapShort(pl.MIA)))
			return
		}
		it.Lit = false
		p.Send(fmt.Sprintf("Gasisz %s.", it.Desc.ShortForm(pl.BIE, false)))
		if p.Room != nil {
			p.Room.BroadcastFor(func(viewer *Player) string {
				return fmt.Sprintf("%s gasi %s.", viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.BIE, false))
			}, p)
		}
	}
}

func (w *World) cmdWield(p *Player, query string) {
	if query == "" {
		p.Send("Czego chcesz dobyć?")
		return
	}
	it, ok := pl.MatchFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if !ok {
		p.Send("Nie masz przy sobie takiej broni.")
		return
	}
	if err := p.Wield(it); err != nil {
		p.Send(err.Error())
		return
	}
	p.Send(fmt.Sprintf("Dobywasz %s.", it.Desc.ShortForm(pl.DOP, false)))
	if p.Room != nil {
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s dobywa %s.", viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.DOP, false))
		}, p)
	}
}

func (w *World) cmdUnwield(p *Player, query string) {
	if query == "" {
		p.Send("Jaką broń chcesz schować?")
		return
	}
	it, ok := pl.MatchFromList(p.Wielded, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if !ok {
		p.Send("Nie dzierżysz takiej broni.")
		return
	}
	p.Unwield(it)
	p.Send(fmt.Sprintf("Chowasz %s.", it.Desc.ShortForm(pl.BIE, false)))
	if p.Room != nil {
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s chowa %s.", viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.BIE, false))
		}, p)
	}
}

func (w *World) cmdWear(p *Player, query string) {
	if query == "" {
		p.Send("Co chcesz założyć?")
		return
	}
	it, ok := pl.MatchFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if !ok {
		p.Send("Nie masz przy sobie takiego opancerzenia.")
		return
	}
	if err := p.Wear(it); err != nil {
		p.Send(err.Error())
		return
	}
	p.Send(fmt.Sprintf("Zakładasz %s.", it.Desc.ShortForm(pl.BIE, false)))
	if p.Room != nil {
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s zakłada %s.", viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.BIE, false))
		}, p)
	}
}

func (w *World) cmdRemoveArmour(p *Player, query string) {
	if query == "" {
		p.Send("Co chcesz zdjąć?")
		return
	}
	it, ok := pl.MatchFromList(p.Worn, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if !ok {
		p.Send("Nie masz na sobie czegoś takiego.")
		return
	}
	p.RemoveArmour(it)
	p.Send(fmt.Sprintf("Zdejmujesz %s.", it.Desc.ShortForm(pl.BIE, false)))
	if p.Room != nil {
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s zdejmuje %s.", viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.BIE, false))
		}, p)
	}
}

func (w *World) cmdEatItem(p *Player, query string) {
	if query == "" {
		p.Send("Co chcesz zjeść?")
		return
	}
	it, ok := pl.MatchFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if !ok {
		p.Send("Nie masz przy sobie takiego jedzenia.")
		return
	}
	if !it.IsFood {
		p.Send(fmt.Sprintf("Nie da się zjeść %s.", it.Desc.ShortForm(pl.DOP, false)))
		return
	}
	if it.Servings <= 0 {
		p.Send("Nic już z tego nie zostało.")
		p.RemoveItem(it)
		return
	}
	if p.IsFullFood() {
		p.Send(p.FullFoodMsg())
		return
	}
	p.Hunger = minInt(MaxHunger, p.Hunger+it.FoodValue)
	p.HP = minInt(p.MaxHP, p.HP+maxInt(5, it.HealValue))
	p.RecoverFatigue(80, 60)
	it.Servings--
	p.Send(fmt.Sprintf("Zjadasz %s. Czujesz przypływ sił.", it.Desc.ShortForm(pl.BIE, false)))
	if p.Room != nil {
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s zjada %s.", viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.BIE, false))
		}, p)
	}
	if it.Servings <= 0 {
		p.RemoveItem(it)
	}
	w.pushGMCPCharVitals(p, false)
}

func (w *World) cmdDrinkItem(p *Player, query string) {
	if query == "" {
		p.Send("Czego chcesz się napić?")
		return
	}
	it, ok := pl.MatchFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if !ok {
		p.Send("Nie masz przy sobie takiego napoju.")
		return
	}
	if !it.IsDrink {
		p.Send(fmt.Sprintf("Nie możesz wypić %s.", it.Desc.ShortForm(pl.DOP, false)))
		return
	}
	if it.Servings <= 0 {
		p.Send(fmt.Sprintf("%s jest już pusta.", it.Desc.CapShort(pl.MIA)))
		return
	}
	if p.IsFullDrink() {
		p.Send(p.FullDrinkMsg())
		return
	}
	it.Servings--
	p.Thirst = minInt(MaxThirst, p.Thirst+it.DrinkValue)
	p.Intox = minInt(200, p.Intox+it.AlcoValue)
	p.HP = minInt(p.MaxHP, p.HP+maxInt(3, it.HealValue))
	p.RecoverFatigue(70, 50)
	p.Send(fmt.Sprintf("Pijesz łyk z %s (%s).", it.Desc.ShortForm(pl.DOP, false), it.DrinkFillDesc()))
	if p.Room != nil {
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s pije z %s.", viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.DOP, false))
		}, p)
	}
	if it.Servings <= 0 && !it.Refillable {
		p.RemoveItem(it)
	}
	w.pushGMCPCharVitals(p, false)
}

func (w *World) cmdKill(p *Player, query string) {
	if !p.Alive {
		p.Send("Nie możesz nikogo zaatakować w tym stanie.")
		return
	}
	if p.Room == nil {
		return
	}
	if p.Room.IsDark() {
		p.Send("W tych ciemnościach nie widzisz nikogo, kogo mógłbyś zaatakować.")
		return
	}
	if query == "" {
		p.Send("Kogo chcesz zaatakować?")
		return
	}
	if npc, ok := pl.MatchFromList(p.Room.NPCs, func(x *NPC) *pl.Descriptor { return x.Desc }, query); ok && npc.Alive {
		if p.InCombat {
			if p.CombatTarget == npc.Living {
				p.Send("Już walczysz z tym przeciwnikiem.")
				return
			}
			p.Send(fmt.Sprintf("Przenosisz swój atak na %s!", npc.Desc.ShortForm(pl.BIE, false)))
			p.Room.BroadcastVisibleFor(func(viewer *Player) string {
				return fmt.Sprintf("%s kieruje swój atak na %s!", viewer.PlayerNameFor(p, pl.MIA, true), npc.Desc.ShortForm(pl.BIE, false))
			}, p)
			w.startCombat(p.Living, npc.Living)
			return
		}
		p.Send(fmt.Sprintf("Rzucasz się na %s!", npc.Desc.ShortForm(pl.BIE, false)))
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s atakuje %s!", viewer.PlayerNameFor(p, pl.MIA, true), npc.Desc.ShortForm(pl.BIE, false))
		}, p)
		w.startCombat(p.Living, npc.Living)
		if w.tickCount-p.LastAttackTick >= 2 {
			p.LastAttackTick = w.tickCount
			w.executeCombatRound(p.Living, npc.Living)
		}
		return
	}
	p.Send("Nie widzisz tu takiego przeciwnika.")
}

func (w *World) cmdAsk(p *Player, args string) {
	if p.Room == nil {
		return
	}
	if p.Room.IsDark() {
		p.Send("W ciemności nie widzisz z kim rozmawiać.")
		return
	}
	npcQuery, topic, ok := splitByPreposition(args, "o")
	if !ok {
		p.Send("Użycie: zapytaj <kogo> o <temat>")
		return
	}

	npc, ok := pl.MatchFromList(p.Room.NPCs, func(x *NPC) *pl.Descriptor { return x.Desc }, npcQuery)
	if !ok {
		p.Send("Nie ma tu nikogo takiego.")
		return
	}
	p.Send(fmt.Sprintf("Pytasz %s o %s.", npc.Desc.ShortForm(pl.BIE, false), topic))
	p.Room.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s rozmawia chwilę z %s.", viewer.PlayerNameFor(p, pl.MIA, true), npc.Desc.ShortForm(pl.NAR, false))
	}, p)

	if t, found := npc.FindAskTopic(topic); found && t.Callback != "" && npc.VMObject != nil && npc.VMObject.HasMethod(t.Callback) {
		ctx := w.newContext(p, p.Room, nil, npc)
		res, err := w.VM.Call(npc.VMObject, t.Callback, []vm.Value{vm.NewStringValue(topic)}, ctx)
		if err != nil {
			logrus.Errorf("NPC %q Ask callback %q failed: %v", npc.ScriptPath, t.Callback, err)
			p.Send(fmt.Sprintf("%s milczy chwilę, jakby nie dosłyszał pytania.", npc.Desc.CapShort(pl.MIA)))
			return
		}
		if len(res) > 0 {
			if s, okStr := vm.UnwrapString(res[0]); okStr && s != "" {
				p.Send(fmt.Sprintf("%s odpowiada: %s", npc.Desc.CapShort(pl.MIA), s))
			}
		}
		return
	}

	answer := npc.Ask(topic)
	p.Send(fmt.Sprintf("%s odpowiada: %s", npc.Desc.CapShort(pl.MIA), answer))
}

func (w *World) cmdGive(p *Player, args string) {
	if p.Room == nil {
		return
	}
	if p.Room.IsDark() {
		p.Send("W ciemności nie widzisz, komu chcesz cokolwiek wręczyć.")
		return
	}
	fields := strings.Fields(strings.TrimSpace(args))
	if len(fields) < 2 {
		p.Send("Użycie: daj <przedmiot(y)> <komu> (np. 'daj paczke straznikowi', 'daj 10 monet anii').")
		return
	}

	// Find recipient by matching trailing phrase (longest recipient suffix first).
	var targetPlayer *Player
	var targetNPC *NPC
	itemQuery := ""

	otherPlayers := make([]*Player, 0, len(p.Room.Players))
	for _, plObj := range p.Room.Players {
		if plObj != p && plObj.Alive {
			otherPlayers = append(otherPlayers, plObj)
		}
	}
	aliveNPCs := make([]*NPC, 0, len(p.Room.NPCs))
	for _, n := range p.Room.NPCs {
		if n.Alive {
			aliveNPCs = append(aliveNPCs, n)
		}
	}

	for split := 1; split < len(fields); split++ {
		recQuery := strings.Join(fields[split:], " ")
		if tp, ok := matchPlayerFor(p, otherPlayers, recQuery); ok {
			targetPlayer = tp
			itemQuery = strings.Join(fields[:split], " ")
			break
		}
		if tn, ok := pl.MatchFromList(aliveNPCs, func(x *NPC) *pl.Descriptor { return x.Desc }, recQuery); ok {
			targetNPC = tn
			itemQuery = strings.Join(fields[:split], " ")
			break
		}
	}

	if targetPlayer == nil && targetNPC == nil {
		p.Send("Nie widzisz tu nikogo takiego, komu mógłbyś to wręczyć.")
		return
	}

	_ = p.GetMoney()
	sel := pl.MatchManyFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, itemQuery)
	if len(sel.Items) == 0 {
		p.Send("Nie masz przy sobie takiego przedmiotu.")
		return
	}

	maxQuick := pl.MaxQuickCount(p.Stats[StatINT])

	// Case 1: Giving to another player
	if targetPlayer != nil {
		var given []*Item
		remQty := sel.ExactQty
		for _, it := range sel.Items {
			if sel.IsAllBare && (p.IsWielded(it) || p.IsWorn(it)) {
				continue
			}
			if it.IsMoney {
				amt := it.UnitQty()
				if remQty > 0 && remQty < amt {
					amt = remQty
				}
				reg := activeCurrencies(w)
				cid := it.effectiveCoinID(reg)
				probe := reg.NewCoinItem(w.nextID("coin"), cid, amt)
				if targetPlayer.CarryingWeight()+probe.TotalWeight() > targetPlayer.MaxCarryWeight() {
					p.Send(fmt.Sprintf("%s nie udźwignie już więcej.", p.PlayerNameFor(targetPlayer, pl.MIA, true)))
					break
				}
				stack := p.TakeCoinStack(w.nextID("coin"), cid, amt)
				if stack != nil {
					targetPlayer.ForceAddItem(stack)
					given = append(given, stack)
					if remQty > 0 {
						remQty -= amt
						if remQty <= 0 {
							break
						}
					}
				}
				continue
			}
			if err := targetPlayer.AddItem(it); err != nil {
				p.Send(fmt.Sprintf("%s nie udźwignie już więcej.", p.PlayerNameFor(targetPlayer, pl.MIA, true)))
				break
			}
			p.RemoveItem(it)
			given = append(given, it)
			if remQty > 0 {
				remQty--
				if remQty <= 0 {
					break
				}
			}
		}
		if len(given) == 0 {
			return
		}
		w.cancelCounting(p, false)
		w.cancelCounting(targetPlayer, false)
		groups := GroupItems(given, nil)
		partsSelf := make([]string, 0, len(groups))
		partsTarget := make([]string, 0, len(groups))
		targetMaxQuick := pl.MaxQuickCount(targetPlayer.Stats[StatINT])
		for _, g := range groups {
			partsSelf = append(partsSelf, pl.FormatCounted(g.Sample.Desc, g.Count, pl.BIE, maxQuick, false))
			partsTarget = append(partsTarget, pl.FormatCounted(g.Sample.Desc, g.Count, pl.BIE, targetMaxQuick, false))
		}
		selfStr := strings.Join(partsSelf, ", ")
		targetStr := strings.Join(partsTarget, ", ")
		p.Send(fmt.Sprintf("Wręczasz %s %s.", selfStr, p.PlayerNameFor(targetPlayer, pl.CEL, false)))
		targetPlayer.Send(fmt.Sprintf("%s wręcza ci %s.", targetPlayer.PlayerNameFor(p, pl.MIA, true), targetStr))
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s przekazuje coś %s.", viewer.PlayerNameFor(p, pl.MIA, true), viewer.PlayerNameFor(targetPlayer, pl.CEL, false))
		}, p, targetPlayer)
		return
	}

	// Case 2: Giving to an NPC (triggers GMSL OnGive hook)
	if targetNPC.VMObject == nil || !targetNPC.VMObject.HasMethod("OnGive") {
		p.Send(fmt.Sprintf("%s uprzejmie kręci głową — nie potrzebuje tego.", targetNPC.Desc.CapShort(pl.MIA)))
		return
	}

	remQty := sel.ExactQty
	acceptedAny := false
	for _, it := range sel.Items {
		if sel.IsAllBare && (p.IsWielded(it) || p.IsWorn(it)) {
			continue
		}
		if it.IsMoney {
			if !acceptedAny {
				p.Send(fmt.Sprintf("%s nie przyjmuje tak po prostu monet — do handlu służą komendy sklepowe lub treningowe.", targetNPC.Desc.CapShort(pl.MIA)))
			}
			continue
		}
		if it.IsContainer && len(it.Items) > 0 {
			if !acceptedAny {
				p.Send("Najpierw opróżnij ten pojemnik, zanim go komuś oddasz.")
			}
			continue
		}
		ctx := w.newContext(p, p.Room, it, targetNPC)
		res, err := w.VM.Call(targetNPC.VMObject, "OnGive", []vm.Value{vm.NewStringValue(it.ScriptPath)}, ctx)
		if err != nil {
			logrus.Errorf("NPC %q OnGive failed: %v", targetNPC.ScriptPath, err)
			break
		}
		accepted := len(res) > 0 && vm.IsTruthy(res[0])
		if accepted {
			p.RemoveItem(it)
			acceptedAny = true
			if remQty > 0 {
				remQty--
				if remQty <= 0 {
					break
				}
			}
		} else {
			if acceptedAny {
				// Already took what was needed; leave surplus items in player's inventory silently.
				break
			}
			p.Send(fmt.Sprintf("%s przygląda się %s, ale kręci głową: „Tego mi nie trzeba.”",
				targetNPC.Desc.CapShort(pl.MIA), it.Desc.ShortForm(pl.CEL, false)))
			return
		}
	}
	if acceptedAny {
		w.cancelCounting(p, false)
	}
}

func (w *World) cmdSay(p *Player, text string) {
	text = SanitizeUserText(text, 400)
	if text == "" {
		p.Send("Co chcesz powiedzieć?")
		return
	}
	p.Send(fmt.Sprintf("Mówisz: %s", text))
	w.pushGMCPComm(p, "say", p.Username, text)
	if p.Room != nil {
		p.Room.BroadcastFor(func(viewer *Player) string {
			return fmt.Sprintf("%s mówi: %s", viewer.PlayerNameFor(p, pl.MIA, true), text)
		}, p)
		for _, other := range p.Room.Players {
			if other != p {
				w.pushGMCPComm(other, "say", other.PlayerNameFor(p, pl.MIA, true), text)
			}
		}
	}
}

func (w *World) cmdWho(p *Player) {
	names := make([]string, 0, len(w.Players))
	for _, plObj := range w.Players {
		loc := ""
		if plObj.Room != nil {
			loc = " — " + plObj.Room.Short
		}
		if plObj == p {
			names = append(names, "  "+plObj.Username+" ("+plObj.DisplayTitle()+")"+loc)
		} else if p.WizardLevel > 0 {
			if plObj.UnknownDesc == nil {
				plObj.RebuildUnknownDesc()
			}
			names = append(names, "  "+plObj.Username+" ["+plObj.UnknownDesc.ShortForm(pl.MIA, false)+"] ("+plObj.DisplayTitle()+")"+loc)
		} else if p.KnowsPlayer(plObj) {
			names = append(names, "  "+plObj.Username+" ("+plObj.DisplayTitle()+")"+loc)
		} else {
			names = append(names, "  "+p.PlayerNameFor(plObj, pl.MIA, true))
		}
	}
	sort.Strings(names)
	worldName := "GoMud"
	if w.Config != nil && w.Config.WorldName != "" {
		worldName = w.Config.WorldName
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("=== Wędrowcy — %s (%d) ===\n", worldName, len(names)))
	for _, n := range names {
		b.WriteString(n + "\n")
	}
	p.Send(strings.TrimRight(b.String(), "\n"))
}

func (w *World) cmdRest(p *Player) {
	if p.InCombat {
		p.Send("Nie możesz odpoczywać w trakcie walki!")
		return
	}
	if p.Resting {
		p.Send("Już odpoczywasz, zbierając siły.")
		return
	}
	p.Resting = true
	p.RestedNotified = false
	p.Send("Siadasz na chwilę, by złapać oddech i zebrać myśli.")
	w.pushGMCPCharStatus(p, false)
	if p.Room != nil {
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s siada na chwilę, by odpocząć.", viewer.PlayerNameFor(p, pl.MIA, true))
		}, p)
		w.pushGMCPRoomEntitiesToRoom(p.Room)
	}
}

func (w *World) cmdStand(p *Player) {
	if !p.Resting && !p.Meditating {
		p.Send("Przecież już stoisz.")
		return
	}
	p.Resting = false
	p.Meditating = false
	p.Send("Podnosisz się na nogi.")
	w.pushGMCPCharStatus(p, false)
	if p.Room != nil {
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s podnosi się na nogi.", viewer.PlayerNameFor(p, pl.MIA, true))
		}, p)
		w.pushGMCPRoomEntitiesToRoom(p.Room)
	}
}

func (w *World) generalHelpText() string {
	worldName := "GoMud"
	if w.Config != nil && w.Config.WorldName != "" {
		worldName = w.Config.WorldName
	}
	return fmt.Sprintf(`=== DOSTĘPNE KOMENDY (%s) ===
  Ruch        : polnoc (n), poludnie (s), wschod (e), zachod (w),
                polnocny-wschod (ne), polnocny-zachod (nw),
                poludniowy-wschod (se), poludniowy-zachod (sw), gora (u), dol (d)
  Odpoczynek  : odpocznij (usiadz), medytuj, wstan
  Magia       : czary (ksiega), rzuc <czar> [cel]
  Eksploracja : spojrz (sp), obejrzyj (ob) <cel>, czytaj/przeczytaj <cel>,
                czas / pogoda, szukaj / przeszukaj / zbierz
  Przedmioty  : ekwipunek, wez <cel> [z <pojemnik>], poloz/odloz <cel>,
                wloz <cel> do <pojemnik>, daj <cel> <komu>, otworz/zamknij <pojemnik>,
                policz <cel>, przerwij, zapal/zgas <zrodlo>, zjedz <cel>, wypij <cel>
  Walka       : dobadz/schowaj <bron>, zaloz/zdejmij <zbroja>, przeladuj,
                uzyj <apteczka/eliksir>, zabij <cel>, uciekaj, stan (um), tytul
  Magazyn     : skrytka, zdeponuj/odbierz <cel>, skrzynie, wykup skrzynie,
                zapakuj/rozpakuj <cel>, nadaj skrzynie <nr> do <miasto>
  Usługi      : sklep (przejrzyj, pokaz, wycen, kup, sprzedaj),
                kantor (kurs, wymien <ile> <waluta> na <waluta>),
                trening (trening, trenuj <cecha/umiejętność>),
                karczma (zamow, kup), woda (napij sie, napelnij),
                poczta (listy, przeczytaj <nr>, napisz <gracz>, doslij, usun, ?poczta)
  Transport   : wsiadz [do <pojazd>], wysiadz, wyjrzyj, rozklad
  Społeczność : mow <tekst> (lub '<tekst>), krzyknij <tekst>, szepnij <gracz> <tekst>,
                przedstaw [sie] [komu], zapamietaj <osoba>, zapomnij <imię>, zapamietani,
                zapytaj <npc> o <temat>, kto
  Drużyna     : druzyna, zapros/dolacz <gracz>, opusc, podazaj, grupa <tekst>
  System      : zglos <błąd w lokacji / obiekcie>, zapisz, zakoncz`, strings.ToUpper(worldName))
}
