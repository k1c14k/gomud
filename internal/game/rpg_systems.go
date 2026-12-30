package game

import (
	"fmt"
	"goMud/internal/pl"
	"strconv"
	"strings"
	"time"
)

const (
	MaxVaultItems      = 25
	MaxCrateItems      = 8
	MaxCratesPerPlayer = 6
	CrateBuyUnits      = 60
	CrateShipUnits     = 45
	CrateTransitSecs   = 90
)

func splitLastByPreposition(input, prep string) (string, string, bool) {
	fields := strings.Fields(strings.TrimSpace(input))
	for i := len(fields) - 2; i >= 1; i-- {
		if pl.Normalize(fields[i]) == prep {
			return strings.Join(fields[:i], " "), strings.Join(fields[i+1:], " "), true
		}
	}
	return "", "", false
}

func savedItemLabel(si SavedItem) string {
	if si.DisplayName != "" {
		return si.DisplayName
	}
	if si.CustomShort != "" {
		return si.CustomShort
	}
	return si.ScriptPath
}

func (w *World) savedItemMatchesQuery(si SavedItem, query string) bool {
	nq := pl.Normalize(query)
	if nq == "" {
		return false
	}
	if label := si.DisplayName; label != "" {
		nl := pl.Normalize(label)
		if nl == nq || strings.Contains(nl, nq) {
			return true
		}
	}
	if si.CustomShort != "" {
		ns := pl.Normalize(si.CustomShort)
		if ns == nq || strings.Contains(ns, nq) {
			return true
		}
	}
	// Legacy save fallback when DisplayName/CustomShort were not persisted
	if si.DisplayName == "" && si.CustomShort == "" {
		if tmp := w.deserializeItem(si); tmp != nil && tmp.Desc.Matches(query) {
			return true
		}
	}
	return false
}

// VaultConfig configures a local city deposit warehouse & merchant crate desk in a Room.
type VaultConfig struct {
	VaultID  string
	Title    string
	Currency string
	FeeUnits int
}

// ShippingCrate is a smaller, purchasable merchant crate that can be packed and shipped between city vaults.
type ShippingCrate struct {
	ID           int         `json:"id"`
	Location     string      `json:"location"`
	DestVault    string      `json:"dest_vault,omitempty"`
	ArriveAtUnix int64       `json:"arrive_at_unix,omitempty"`
	Items        []SavedItem `json:"items,omitempty"`
}

// Party groups players for shared exploration (auto-follow), chat, and shared combat EXP.
type Party struct {
	Leader  *Player
	Members []*Player
}

func (w *World) vaultCityLabel(id string) string {
	if w != nil && w.Config != nil {
		return w.Config.VaultCityLabel(id)
	}
	return pl.Capitalize(id)
}

// --- Reloading Firearms ---

func (w *World) cmdReload(p *Player, args string) {
	if p.Room == nil {
		return
	}
	var gun *Item
	query := strings.TrimSpace(args)
	if query != "" {
		if it, ok := pl.MatchFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query); ok && it.IsFirearm {
			gun = it
		}
	} else {
		for _, wItem := range p.Wielded {
			if wItem.IsFirearm {
				gun = wItem
				break
			}
		}
		if gun == nil {
			for _, it := range p.Inventory {
				if it.IsFirearm {
					gun = it
					break
				}
			}
		}
	}
	if gun == nil {
		p.Send("Nie masz przy sobie żadnej broni palnej do przeładowania.")
		return
	}
	if gun.AmmoLoaded >= gun.AmmoCapacity {
		p.Send(fmt.Sprintf("%s jest już w pełni załadowany.", gun.Desc.CapShort(pl.MIA)))
		return
	}
	need := gun.AmmoCapacity - gun.AmmoLoaded
	loaded := 0
	for i := 0; i < len(p.Inventory) && need > 0; {
		it := p.Inventory[i]
		if it.IsAmmo && it.AmmoType == gun.AmmoType && it.AmmoQty > 0 {
			take := need
			if take > it.AmmoQty {
				take = it.AmmoQty
			}
			it.AmmoQty -= take
			gun.AmmoLoaded += take
			loaded += take
			need -= take
			if it.AmmoQty <= 0 {
				p.RemoveItem(it)
				continue
			}
		}
		i++
	}
	if loaded == 0 {
		p.Send(fmt.Sprintf("Nie masz przy sobie pasującej amunicji do %s.", gun.Desc.ShortForm(pl.DOP, false)))
		return
	}
	if gun.AmmoLoaded >= gun.AmmoCapacity {
		p.Send(fmt.Sprintf("Sprawnie przeładowujesz %s do pełna.", gun.Desc.ShortForm(pl.BIE, false)))
	} else {
		p.Send(fmt.Sprintf("Doładowujesz ostatnie posiadane naboje do %s.", gun.Desc.ShortForm(pl.DOP, false)))
	}
	p.Room.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s przeładowuje %s.", viewer.PlayerNameFor(p, pl.MIA, true), gun.Desc.ShortForm(pl.BIE, false))
	}, p)
}

// --- Medkits / Bandages / Elixirs ---

func (w *World) cmdUseMedkit(p *Player, args string) {
	query := strings.TrimSpace(args)
	if query == "" {
		p.Send("Czego chcesz użyć? (np. 'uzyj bandaz' lub 'uzyj eliksir').")
		return
	}
	it, ok := pl.MatchFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if !ok {
		p.Send("Nie masz przy sobie niczego takiego.")
		return
	}
	if !it.IsMedkit {
		p.Send(fmt.Sprintf("Nie możesz w ten sposób użyć %s.", it.Desc.ShortForm(pl.DOP, false)))
		return
	}
	if it.MedUses <= 0 {
		p.Send("Ten zapas został już całkowicie zużyty.")
		p.RemoveItem(it)
		return
	}
	if it.MedHealHP > 0 && p.HP < p.MaxHP {
		p.HP += it.MedHealHP
		if p.HP > p.MaxHP {
			p.HP = p.MaxHP
		}
	}
	if it.MedHealPhys > 0 || it.MedHealMent > 0 {
		p.RecoverFatigue(it.MedHealPhys, it.MedHealMent)
	}
	if it.MedHealSanity > 0 {
		p.RecoverSanity(it.MedHealSanity)
	}
	if it.MedHealMana > 0 {
		p.RecoverMana(it.MedHealMana)
	}
	it.MedUses--
	consumed := it.MedUses <= 0
	p.Send(fmt.Sprintf("Używasz %s i czujesz wyraźną ulgę (%s).", it.Desc.ShortForm(pl.DOP, false), p.HealthDesc()))
	if p.Room != nil {
		p.Room.BroadcastVisibleFor(func(viewer *Player) string {
			return fmt.Sprintf("%s korzysta z %s, opatrując się w pośpiechu.", viewer.PlayerNameFor(p, pl.MIA, true), it.Desc.ShortForm(pl.DOP, false))
		}, p)
	}
	if consumed {
		p.RemoveItem(it)
		p.Send("Zużyłeś ostatnią porcję tego środka.")
	}
	w.pushGMCPCharVitals(p, false)
}

// --- Local City Vaults & Shippable Merchant Crates ---

func (p *Player) ensureVaultMaps() {
	if p.Vaults == nil {
		p.Vaults = make(map[string][]SavedItem)
	}
}

func (p *Player) findCrate(id int) *ShippingCrate {
	for i := range p.Crates {
		if p.Crates[i].ID == id {
			return &p.Crates[i]
		}
	}
	return nil
}

func (p *Player) cratesAtVault(vaultID string) []*ShippingCrate {
	var out []*ShippingCrate
	for i := range p.Crates {
		if p.Crates[i].DestVault == "" && p.Crates[i].Location == vaultID {
			out = append(out, &p.Crates[i])
		}
	}
	return out
}

func (w *World) tickShippingCrates() {
	now := time.Now().Unix()
	for _, p := range w.Players {
		changed := false
		for i := range p.Crates {
			c := &p.Crates[i]
			if c.DestVault != "" && c.ArriveAtUnix > 0 && now >= c.ArriveAtUnix {
				dest := c.DestVault
				c.Location = dest
				c.DestVault = ""
				c.ArriveAtUnix = 0
				changed = true
				p.Send(fmt.Sprintf("Goniec przekazuje wiadomość: twoja skrzynia kupiecka #%d dotarła bezpiecznie do składu w %s!", c.ID, w.vaultCityLabel(dest)))
			}
		}
		if changed {
			_ = w.SavePlayer(p)
		}
	}
}

func (w *World) resolveArrivedCratesOnLogin(p *Player) {
	now := time.Now().Unix()
	for i := range p.Crates {
		c := &p.Crates[i]
		if c.DestVault != "" && c.ArriveAtUnix > 0 && now >= c.ArriveAtUnix {
			c.Location = c.DestVault
			c.DestVault = ""
			c.ArriveAtUnix = 0
		}
	}
}

func (w *World) cmdVaultList(p *Player) {
	r := p.Room
	if r == nil || r.Vault == nil {
		p.Send("Nie ma tu żadnej skrytki depozytowej ani magazynu kupieckiego.")
		return
	}
	p.ensureVaultMaps()
	reg := activeCurrencies(w)
	vc := r.Vault
	cur := reg.NormalizeSystemID(vc.Currency)
	depFee := reg.ConvertValueToCurrency(maxInt(1, vc.FeeUnits), cur, 1.0)
	crateBuyFee := reg.ConvertValueToCurrency(CrateBuyUnits, cur, 1.0)
	crateShipFee := reg.ConvertValueToCurrency(CrateShipUnits, cur, 1.0)

	items := p.Vaults[vc.VaultID]
	var b strings.Builder
	b.WriteString(fmt.Sprintf("=== %s (%s) ===\n", vc.Title, w.vaultCityLabel(vc.VaultID)))
	if len(items) == 0 {
		b.WriteString("Twoja tutejsza skrytka jest pusta.\n")
	} else {
		b.WriteString("Zawartość tutejszej skrytki:\n")
		for idx, si := range items {
			b.WriteString(fmt.Sprintf("  %2d. %s\n", idx+1, savedItemLabel(si)))
		}
	}
	localCrates := p.cratesAtVault(vc.VaultID)
	if len(localCrates) > 0 {
		b.WriteString("Twoje skrzynie kupieckie w tym magazynie:\n")
		for _, c := range localCrates {
			b.WriteString(fmt.Sprintf("  - Skrzynia #%d (%d / %d przedmiotów)\n", c.ID, len(c.Items), MaxCrateItems))
		}
	}
	b.WriteString(fmt.Sprintf("\nOpłaty (%s):\n", reg.GetSystem(cur).DisplayName))
	b.WriteString(fmt.Sprintf("  Depozyt przedmiotu : %s (zdeponuj / odbierz)\n", reg.FormatExactCurrency(cur, depFee, pl.MIA)))
	b.WriteString(fmt.Sprintf("  Wykup skrzyni (%d poz.) : %s (wykup skrzynie)\n", MaxCrateItems, reg.FormatExactCurrency(cur, crateBuyFee, pl.MIA)))
	b.WriteString(fmt.Sprintf("  Nadanie skrzyni do innego miasta : ok. %s (nadaj skrzynie <nr> do <miasto>)", reg.FormatExactCurrency(cur, crateShipFee, pl.MIA)))
	p.Send(b.String())
}

func (w *World) cmdVaultDeposit(p *Player, args string) {
	r := p.Room
	if r == nil || r.Vault == nil {
		p.Send("Tutaj nie możesz niczego zdeponować — odwiedź skład depozytowy w jednym z głównych miast.")
		return
	}
	query := strings.TrimSpace(args)
	if query == "" {
		p.Send("Co chcesz zdeponować w skrytce?")
		return
	}
	p.ensureVaultMaps()
	vc := r.Vault
	if len(p.Vaults[vc.VaultID]) >= MaxVaultItems {
		p.Send("Twoja tutejsza skrytka jest już pełna. Odbierz coś albo wykup dodatkową skrzynię kupiecką.")
		return
	}
	it, ok := pl.MatchFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, query)
	if !ok {
		p.Send("Nie masz przy sobie takiego przedmiotu.")
		return
	}
	if it.IsMoney {
		p.Send("Pieniądze trzymaj przy sobie albo wymień u handlarzy — skrytki przechowują wyłącznie sprzęt i towary.")
		return
	}
	if it.IsContainer && len(it.Items) > 0 {
		p.Send("Najpierw opróżnij ten pojemnik, zanim oddasz go do magazynu.")
		return
	}
	reg := activeCurrencies(w)
	cur := reg.NormalizeSystemID(vc.Currency)
	fee := reg.ConvertValueToCurrency(maxInt(1, vc.FeeUnits), cur, 1.0)
	if p.GetCurrency(cur) < fee {
		p.Send(fmt.Sprintf("Opłata magazynowa wynosi %s — nie masz tyle przy sobie.", reg.FormatExactCurrency(cur, fee, pl.BIE)))
		return
	}
	p.SpendCurrency(cur, fee)
	p.RemoveItem(it)
	p.Vaults[vc.VaultID] = append(p.Vaults[vc.VaultID], serializeItem(it, nil, reg))
	_ = w.SavePlayer(p)
	p.Send(fmt.Sprintf("Płacisz %s i deponujesz %s w %s.", reg.FormatExactCurrency(cur, fee, pl.BIE), it.Desc.ShortForm(pl.BIE, false), vc.Title))
	w.pushGMCPCharMoney(p, false)
}

func (w *World) cmdVaultWithdraw(p *Player, args string) {
	r := p.Room
	if r == nil || r.Vault == nil {
		p.Send("Tutaj nie ma żadnej skrytki depozytowej.")
		return
	}
	query := strings.TrimSpace(args)
	if query == "" {
		w.cmdVaultList(p)
		return
	}
	p.ensureVaultMaps()
	vc := r.Vault
	list := p.Vaults[vc.VaultID]
	if len(list) == 0 {
		p.Send("Twoja tutejsza skrytka jest pusta.")
		return
	}
	pickIdx := -1
	if n, err := strconv.Atoi(query); err == nil && n >= 1 && n <= len(list) {
		pickIdx = n - 1
	} else {
		for i, si := range list {
			if w.savedItemMatchesQuery(si, query) {
				pickIdx = i
				break
			}
		}
	}
	if pickIdx < 0 {
		p.Send("Nie ma takiego przedmiotu w tutejszej skrytce.")
		return
	}
	it := w.deserializeItem(list[pickIdx])
	if it == nil {
		p.Send("Nie udało się odtworzyć tego przedmiotu ze skrytki.")
		return
	}
	if err := p.AddItem(it); err != nil {
		p.Send(err.Error())
		return
	}
	p.Vaults[vc.VaultID] = append(list[:pickIdx], list[pickIdx+1:]...)
	_ = w.SavePlayer(p)
	p.Send(fmt.Sprintf("Odbierasz %s z tutejszej skrytki.", it.Desc.ShortForm(pl.BIE, false)))
}

func (w *World) cmdCratesList(p *Player) {
	if len(p.Crates) == 0 {
		p.Send("Nie masz jeszcze żadnych skrzyń kupieckich. Możesz wykupić skrzynię w magazynie dowolnego z głównych miast ('wykup skrzynie').")
		return
	}
	now := time.Now().Unix()
	var b strings.Builder
	b.WriteString("=== Twoje skrzynie kupieckie ===\n")
	for _, c := range p.Crates {
		if c.DestVault != "" {
			rem := c.ArriveAtUnix - now
			if rem < 0 {
				rem = 0
			}
			b.WriteString(fmt.Sprintf("  Skrzynia #%d : w drodze do %s (%s) — towarów: %d/%d\n",
				c.ID, w.vaultCityLabel(c.DestVault), formatDurationPL(int(rem)), len(c.Items), MaxCrateItems))
		} else {
			b.WriteString(fmt.Sprintf("  Skrzynia #%d : w magazynie %s — towarów: %d/%d\n",
				c.ID, w.vaultCityLabel(c.Location), len(c.Items), MaxCrateItems))
			for i, si := range c.Items {
				b.WriteString(fmt.Sprintf("     %d. %s\n", i+1, savedItemLabel(si)))
			}
		}
	}
	p.Send(strings.TrimRight(b.String(), "\n"))
}

func (w *World) cmdBuyCrate(p *Player, args string) {
	r := p.Room
	if r == nil || r.Vault == nil {
		p.Send("Skrzynię kupiecką możesz wykupić wyłącznie w magazynie depozytowym jednego z głównych miast.")
		return
	}
	if norm := pl.Normalize(args); norm != "" && !strings.Contains(norm, "skrzyni") {
		p.Send("Możesz tu wykupić jedynie skrzynię kupiecką ('wykup skrzynie').")
		return
	}
	if len(p.Crates) >= MaxCratesPerPlayer {
		p.Send(fmt.Sprintf("Osiągnąłeś limit posiadanych skrzyń kupieckich (%d).", MaxCratesPerPlayer))
		return
	}
	reg := activeCurrencies(w)
	vc := r.Vault
	cur := reg.NormalizeSystemID(vc.Currency)
	price := reg.ConvertValueToCurrency(CrateBuyUnits, cur, 1.0)
	if p.GetCurrency(cur) < price {
		p.Send(fmt.Sprintf("Wykupienie okutej skrzyni kupieckiej kosztuje %s — nie masz tyle przy sobie.", reg.FormatExactCurrency(cur, price, pl.BIE)))
		return
	}
	p.SpendCurrency(cur, price)
	p.NextCrateID++
	if p.NextCrateID <= 0 {
		p.NextCrateID = len(p.Crates) + 1
	}
	c := ShippingCrate{
		ID:       p.NextCrateID,
		Location: vc.VaultID,
	}
	p.Crates = append(p.Crates, c)
	_ = w.SavePlayer(p)
	p.Send(fmt.Sprintf("Płacisz %s i wykupujesz własną, okutą skrzynię kupiecką #%d w %s (pojemność: %d przedmiotów). Możesz do niej pakować towary ('zapakuj <przedmiot>') i nadawać ją do innych miast ('nadaj skrzynie %d do <miasto>').",
		reg.FormatExactCurrency(cur, price, pl.BIE), c.ID, w.vaultCityLabel(vc.VaultID), MaxCrateItems, c.ID))
	w.pushGMCPCharMoney(p, false)
}

func (w *World) cmdPackCrate(p *Player, args string) {
	r := p.Room
	if r == nil || r.Vault == nil {
		p.Send("Do skrzyni kupieckiej możesz pakować towary wyłącznie w magazynie, gdzie stoi twoja skrzynia.")
		return
	}
	local := p.cratesAtVault(r.Vault.VaultID)
	if len(local) == 0 {
		p.Send("Nie masz żadnej skrzyni kupieckiej w tym magazynie. Wykup skrzynię komendą 'wykup skrzynie'.")
		return
	}
	clean := strings.TrimSpace(args)
	if clean == "" {
		p.Send("Co chcesz zapakować? Użycie: zapakuj <przedmiot> [do <nr>]")
		return
	}
	crate := local[0]
	itemQuery := clean
	if left, right, ok := splitLastByPreposition(clean, "do"); ok {
		itemQuery = left
		numStr := strings.TrimPrefix(strings.TrimSpace(right), "#")
		numStr = strings.TrimPrefix(pl.Normalize(numStr), "skrzyni ")
		if n, err := strconv.Atoi(strings.TrimSpace(numStr)); err == nil {
			if found := p.findCrate(n); found != nil && found.DestVault == "" && found.Location == r.Vault.VaultID {
				crate = found
			} else {
				p.Send("Nie masz takiej skrzyni w tutejszym magazynie.")
				return
			}
		}
	}
	if len(crate.Items) >= MaxCrateItems {
		p.Send(fmt.Sprintf("Skrzynia kupiecka #%d jest już pełna.", crate.ID))
		return
	}
	it, ok := pl.MatchFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, itemQuery)
	if !ok {
		p.Send("Nie masz przy sobie takiego przedmiotu.")
		return
	}
	if it.IsMoney {
		p.Send("Skrzynie kupieckie służą do przewozu towarów i sprzętu, nie gotówki.")
		return
	}
	if it.IsContainer && len(it.Items) > 0 {
		p.Send("Najpierw opróżnij ten pojemnik, zanim zapakujesz go do skrzyni.")
		return
	}
	p.RemoveItem(it)
	crate.Items = append(crate.Items, serializeItem(it, nil, activeCurrencies(w)))
	_ = w.SavePlayer(p)
	p.Send(fmt.Sprintf("Pakujesz %s do skrzyni kupieckiej #%d.", it.Desc.ShortForm(pl.BIE, false), crate.ID))
}

func (w *World) cmdUnpackCrate(p *Player, args string) {
	r := p.Room
	if r == nil || r.Vault == nil {
		p.Send("Skrzynię kupiecką możesz rozpakować wyłącznie w magazynie, gdzie obecnie stoi.")
		return
	}
	local := p.cratesAtVault(r.Vault.VaultID)
	if len(local) == 0 {
		p.Send("Nie masz tu żadnej skrzyni kupieckiej do rozpakowania.")
		return
	}
	clean := strings.TrimSpace(args)
	if clean == "" {
		w.cmdCratesList(p)
		return
	}
	crate := local[0]
	itemQuery := clean
	if left, right, ok := splitLastByPreposition(clean, "z"); ok {
		itemQuery = left
		numStr := strings.TrimPrefix(strings.TrimSpace(right), "#")
		if n, err := strconv.Atoi(strings.TrimSpace(numStr)); err == nil {
			if found := p.findCrate(n); found != nil && found.DestVault == "" && found.Location == r.Vault.VaultID {
				crate = found
			} else {
				p.Send("Nie masz takiej skrzyni w tutejszym magazynie.")
				return
			}
		}
	}
	if len(crate.Items) == 0 {
		p.Send(fmt.Sprintf("Skrzynia #%d jest pusta.", crate.ID))
		return
	}
	pickIdx := -1
	if n, err := strconv.Atoi(itemQuery); err == nil && n >= 1 && n <= len(crate.Items) {
		pickIdx = n - 1
	} else {
		for i, si := range crate.Items {
			if w.savedItemMatchesQuery(si, itemQuery) {
				pickIdx = i
				break
			}
		}
	}
	if pickIdx < 0 {
		p.Send(fmt.Sprintf("W skrzyni #%d nie ma takiego przedmiotu.", crate.ID))
		return
	}
	it := w.deserializeItem(crate.Items[pickIdx])
	if it == nil {
		return
	}
	if err := p.AddItem(it); err != nil {
		p.Send(err.Error())
		return
	}
	crate.Items = append(crate.Items[:pickIdx], crate.Items[pickIdx+1:]...)
	_ = w.SavePlayer(p)
	p.Send(fmt.Sprintf("Wyjmujesz %s ze skrzyni kupieckiej #%d.", it.Desc.ShortForm(pl.BIE, false), crate.ID))
}

func (w *World) cmdShipCrate(p *Player, args string) {
	r := p.Room
	if r == nil || r.Vault == nil {
		p.Send("Skrzynię kupiecką możesz nadać wyłącznie z magazynu depozytowego, w którym stoi.")
		return
	}
	clean := strings.TrimSpace(args)
	cities := ""
	if w.Config != nil {
		cities = w.Config.VaultCityListString()
	}
	left, destRaw, hasDo := splitByPreposition(clean, "do")
	if !hasDo {
		p.Send(fmt.Sprintf("Użycie: nadaj skrzynie <nr> do <miasto> (miasta: %s).", cities))
		return
	}
	destID, ok := "", false
	if w.Config != nil {
		destID, ok = w.Config.ResolveVaultCity(destRaw)
	}
	if !ok {
		p.Send(fmt.Sprintf("Nie rozpoznaję takiego miasta docelowego. Obsługujemy: %s.", cities))
		return
	}
	if destID == r.Vault.VaultID {
		p.Send("Twoja skrzynia już znajduje się w tym mieście.")
		return
	}

	// Extract crate number from left (e.g. "skrzynie 1" or "1")
	fields := strings.Fields(left)
	crateID := 0
	for _, f := range fields {
		fClean := strings.TrimPrefix(f, "#")
		if n, err := strconv.Atoi(fClean); err == nil && n > 0 {
			crateID = n
			break
		}
	}
	var crate *ShippingCrate
	if crateID > 0 {
		crate = p.findCrate(crateID)
	} else if local := p.cratesAtVault(r.Vault.VaultID); len(local) == 1 {
		crate = local[0]
	}
	if crate == nil || crate.DestVault != "" || crate.Location != r.Vault.VaultID {
		p.Send("Nie masz takiej gotowej skrzyni kupieckiej w tutejszym magazynie.")
		return
	}

	reg := activeCurrencies(w)
	vc := r.Vault
	cur := reg.NormalizeSystemID(vc.Currency)
	// Haggle reduces shipping cost up to 25%
	mult := 1.0 - float64(minInt(p.Skill(SkillHaggle), 100))*0.0025
	fee := reg.ConvertValueToCurrency(CrateShipUnits, cur, mult)
	if p.GetCurrency(cur) < fee {
		p.Send(fmt.Sprintf("Przewóz skrzyni do %s kosztuje %s — nie masz tyle przy sobie.", w.vaultCityLabel(destID), reg.FormatExactCurrency(cur, fee, pl.BIE)))
		return
	}
	p.SpendCurrency(cur, fee)
	crate.DestVault = destID
	crate.ArriveAtUnix = time.Now().Unix() + CrateTransitSecs
	_ = w.SavePlayer(p)
	p.Send(fmt.Sprintf("Płacisz %s i nadajesz skrzynię kupiecką #%d konwojem do %s. Dotrze na miejsce za około półtorej minuty.",
		reg.FormatExactCurrency(cur, fee, pl.BIE), crate.ID, w.vaultCityLabel(destID)))
	w.pushGMCPCharMoney(p, false)
}

// --- Factions, Titles & Honor ---

func (p *Player) UnlockedTitles() []string {
	fem := p.Gender == "female"
	var specs []TitleSpec
	if p.WorldRef != nil && p.WorldRef.Config != nil {
		specs = p.WorldRef.Config.Titles
	}
	titles := make([]string, 0, len(specs)+1)
	for _, ts := range specs {
		unlocked := ts.IsDefault
		if !unlocked && ts.MinHonor > 0 && p.Honor >= ts.MinHonor {
			unlocked = true
		}
		if !unlocked && len(ts.AnyFlags) > 0 {
			for _, f := range ts.AnyFlags {
				if p.GetFlag(f) > 0 {
					unlocked = true
					break
				}
			}
		}
		if !unlocked && ts.RequireCrate && len(p.Crates) > 0 {
			unlocked = true
		}
		if unlocked {
			if fem && ts.FemaleTitle != "" {
				titles = append(titles, ts.FemaleTitle)
			} else if ts.MaleTitle != "" {
				titles = append(titles, ts.MaleTitle)
			}
		}
	}
	if len(titles) == 0 {
		if fem {
			titles = append(titles, "Wędrowniczka")
		} else {
			titles = append(titles, "Wędrowiec")
		}
	}
	return titles
}

func (p *Player) DisplayTitle() string {
	unlocked := p.UnlockedTitles()
	if p.ActiveTitle != "" {
		for _, t := range unlocked {
			if t == p.ActiveTitle {
				return t
			}
		}
	}
	if len(unlocked) > 0 {
		return unlocked[len(unlocked)-1]
	}
	return "Wędrowiec"
}

func (p *Player) HonorDesc() string {
	switch {
	case p.Honor <= -30:
		return "okryty niesławą"
	case p.Honor < 0:
		return "o wątpliwej reputacji"
	case p.Honor < 25:
		return "nieznany w kronikach"
	case p.Honor < 60:
		return "szanowany"
	case p.Honor < 120:
		return "sławny i honorowy"
	default:
		return "otoczony legendarną chwałą"
	}
}

func (w *World) cmdTitle(p *Player, args string) {
	unlocked := p.UnlockedTitles()
	clean := strings.TrimSpace(args)
	if clean == "" {
		var b strings.Builder
		b.WriteString(fmt.Sprintf("Twój aktywny tytuł: %s\n", p.DisplayTitle()))
		if p.Honor != 0 {
			b.WriteString(fmt.Sprintf("Honor i Sława     : %s\n", p.HonorDesc()))
		}
		b.WriteString("Odblokowane tytuły:\n")
		for i, t := range unlocked {
			b.WriteString(fmt.Sprintf("  %d. %s\n", i+1, t))
		}
		b.WriteString("Aby zmienić tytuł, wpisz: tytul <numer lub nazwa>.")
		p.Send(b.String())
		return
	}
	if n, err := strconv.Atoi(clean); err == nil && n >= 1 && n <= len(unlocked) {
		p.ActiveTitle = unlocked[n-1]
		p.Send(fmt.Sprintf("Od tej chwili przedstawiasz się jako: %s.", p.ActiveTitle))
		return
	}
	nq := pl.Normalize(clean)
	for _, t := range unlocked {
		if strings.Contains(pl.Normalize(t), nq) {
			p.ActiveTitle = t
			p.Send(fmt.Sprintf("Od tej chwili przedstawiasz się jako: %s.", p.ActiveTitle))
			return
		}
	}
	p.Send("Nie masz odblokowanego takiego tytułu. Wpisz 'tytul', aby zobaczyć dostępne rangi.")
}

// --- Parties & Multiplayer Communication ---

func (w *World) cmdParty(p *Player) {
	if p.Party == nil {
		p.Send("Nie należysz obecnie do żadnej drużyny. Możesz zaprosić towarzysza komendą 'zapros <imię>'.")
		return
	}
	var b strings.Builder
	b.WriteString("=== Twoja drużyna ===\n")
	for _, m := range p.Party.Members {
		role := "członek"
		if m == p.Party.Leader {
			role = "lider"
		}
		follow := ""
		if m != p.Party.Leader && m.FollowLeader {
			follow = ", podąża"
		}
		loc := ""
		if m.Room != nil {
			loc = " — " + m.Room.Short
		}
		b.WriteString(fmt.Sprintf("  - %s (%s%s, %s)%s\n", p.PlayerNameFor(m, pl.MIA, true), role, follow, m.HealthDesc(), loc))
	}
	p.Send(strings.TrimRight(b.String(), "\n"))
}

func (w *World) cmdPartyInvite(p *Player, args string) {
	targetName := strings.TrimSpace(args)
	if targetName == "" {
		p.Send("Kogo chcesz zaprosić do drużyny?")
		return
	}
	var target *Player
	if p.Room != nil {
		others := make([]*Player, 0, len(p.Room.Players))
		for _, plObj := range p.Room.Players {
			if plObj != p {
				others = append(others, plObj)
			}
		}
		if found, ok := matchPlayerFor(p, others, targetName); ok {
			target = found
		}
	}
	if target == nil {
		if cand, ok := w.Players[strings.ToLower(targetName)]; ok && cand != p && p.KnowsPlayer(cand) {
			target = cand
		}
	}
	if target == nil || target == p {
		p.Send("Nie ma teraz takiego wędrowca w grze.")
		return
	}
	if p.Party != nil && p.Party.Leader != p {
		p.Send("Tylko lider drużyny może zapraszać nowych towarzyszy.")
		return
	}
	if target.Party != nil {
		p.Send(fmt.Sprintf("%s należy już do innej drużyny.", p.PlayerNameFor(target, pl.MIA, true)))
		return
	}
	target.PendingInvite = strings.ToLower(p.Username)
	p.Send(fmt.Sprintf("Zapraszasz %s do swojej drużyny.", p.PlayerNameFor(target, pl.BIE, false)))
	if target.KnowsPlayer(p) {
		target.Send(fmt.Sprintf("%s zaprasza cię do drużyny! Wpisz 'dolacz %s', aby przyjąć zaproszenie.", p.Username, p.Username))
	} else {
		target.Send(fmt.Sprintf("%s zaprasza cię do drużyny! Wpisz 'dolacz', aby przyjąć zaproszenie.", target.PlayerNameFor(p, pl.MIA, true)))
	}
}

func (w *World) cmdPartyJoin(p *Player, args string) {
	if p.Party != nil {
		p.Send("Należysz już do drużyny — najpierw ją opuść komendą 'opusc'.")
		return
	}
	rawArg := strings.TrimSpace(args)
	leaderKey := strings.ToLower(rawArg)
	if leaderKey == "" {
		leaderKey = p.PendingInvite
	}
	if leaderKey == "" {
		p.Send("Nie masz aktywnego zaproszenia od takiego lidera.")
		return
	}
	leader, ok := w.Players[p.PendingInvite]
	if !ok {
		p.PendingInvite = ""
		p.Send("To zaproszenie wygasło.")
		return
	}
	if rawArg != "" && leaderKey != p.PendingInvite {
		// Allow accepting by unknown physical description when leader is in the same room
		matchedDesc := p.Room != nil && leader.Room == p.Room && leader.UnknownDesc != nil && leader.UnknownDesc.Matches(rawArg)
		if !matchedDesc {
			p.Send("Nie masz aktywnego zaproszenia od takiego lidera.")
			return
		}
	}
	if leader.Party != nil && leader.Party.Leader != leader {
		p.PendingInvite = ""
		p.Send("To zaproszenie wygasło.")
		return
	}
	if leader.Party == nil {
		leader.Party = &Party{Leader: leader, Members: []*Player{leader}}
	}
	p.PendingInvite = ""
	p.Party = leader.Party
	p.FollowLeader = true
	leader.Party.Members = append(leader.Party.Members, p)
	for _, m := range leader.Party.Members {
		if m == p {
			m.Send(fmt.Sprintf("Dołączasz do drużyny (%s; automatyczne podążanie włączone).", p.PlayerNameFor(leader, pl.DOP, false)))
		} else {
			m.Send(fmt.Sprintf("%s dołącza do drużyny!", m.PlayerNameFor(p, pl.MIA, true)))
		}
	}
}

func (w *World) cmdPartyLeave(p *Player) {
	if p.Party == nil {
		p.Send("Nie należysz do żadnej drużyny.")
		return
	}
	party := p.Party
	kept := make([]*Player, 0, len(party.Members))
	for _, m := range party.Members {
		if m != p {
			kept = append(kept, m)
		}
	}
	party.Members = kept
	p.Party = nil
	p.FollowLeader = false
	p.Send("Opuszczasz drużynę.")
	if len(kept) <= 1 {
		for _, m := range kept {
			m.Party = nil
			m.FollowLeader = false
			m.Send(fmt.Sprintf("%s opuszcza drużynę — drużyna zostaje rozwiązana.", m.PlayerNameFor(p, pl.MIA, true)))
		}
		return
	}
	if party.Leader == p {
		party.Leader = kept[0]
		party.Leader.FollowLeader = false
	}
	for _, m := range kept {
		m.Send(fmt.Sprintf("%s opuszcza drużynę (nowy lider: %s).", m.PlayerNameFor(p, pl.MIA, true), m.PlayerNameFor(party.Leader, pl.MIA, true)))
	}
}

func (w *World) cmdFollowToggle(p *Player) {
	if p.Party == nil || p.Party.Leader == p {
		p.Send("Podążać możesz jako członek drużyny prowadzonej przez innego lidera.")
		return
	}
	p.FollowLeader = !p.FollowLeader
	if p.FollowLeader {
		p.Send(fmt.Sprintf("Będziesz teraz automatycznie podążać za %s.", p.PlayerNameFor(p.Party.Leader, pl.NAR, false)))
	} else {
		p.Send("Wyłączasz automatyczne podążanie za liderem drużyny.")
	}
}

func (w *World) cmdPartyChat(p *Player, text string) {
	if p.Party == nil {
		p.Send("Nie należysz do żadnej drużyny.")
		return
	}
	clean := SanitizeUserText(text, 400)
	if clean == "" {
		p.Send("Co chcesz powiedzieć drużynie?")
		return
	}
	for _, m := range p.Party.Members {
		senderLabel := m.PlayerNameFor(p, pl.MIA, true)
		m.Send(fmt.Sprintf("[Drużyna] %s mówi: %s", senderLabel, clean))
		w.pushGMCPComm(m, "party", senderLabel, clean)
	}
}

func (w *World) cmdWhisper(p *Player, args string) {
	clean := strings.TrimSpace(args)
	fields := strings.Fields(clean)
	if len(fields) < 2 {
		p.Send("Użycie: szepnij <gracz> <wiadomość>")
		return
	}
	var target *Player
	var msg string

	// 1. Try matching an online player in the same room by longest prefix (supports multi-word physical descriptions)
	if p.Room != nil {
		others := make([]*Player, 0, len(p.Room.Players))
		for _, plObj := range p.Room.Players {
			if plObj != p {
				others = append(others, plObj)
			}
		}
		for split := len(fields) - 1; split >= 1; split-- {
			candQuery := strings.Join(fields[:split], " ")
			if found, ok := matchPlayerFor(p, others, candQuery); ok {
				target = found
				msg = SanitizeUserText(strings.Join(fields[split:], " "), 400)
				break
			}
		}
	}

	// 2. Fallback: global known player by single-word username
	if target == nil {
		targetName := strings.ToLower(fields[0])
		if cand, ok := w.Players[targetName]; ok && (cand == p || p.KnowsPlayer(cand)) {
			target = cand
			msg = SanitizeUserText(clean[len(fields[0]):], 400)
		}
	}

	if msg == "" && target != nil {
		p.Send("Użycie: szepnij <gracz> <wiadomość>")
		return
	}
	if target == nil {
		p.Send("Nie ma teraz takiego gracza w grze.")
		return
	}
	if target == p {
		p.Send("Szepczesz coś cicho sam do siebie.")
		return
	}
	p.Send(fmt.Sprintf("Szepczesz do %s: %s", p.PlayerNameFor(target, pl.DOP, false), msg))
	target.Send(fmt.Sprintf("%s szepcze do ciebie: %s", target.PlayerNameFor(p, pl.MIA, true), msg))
	w.pushGMCPComm(p, "whisper", p.Username, msg)
	w.pushGMCPComm(target, "whisper", target.PlayerNameFor(p, pl.MIA, true), msg)
}

func (w *World) cmdShout(p *Player, text string) {
	clean := SanitizeUserText(text, 400)
	if clean == "" {
		p.Send("Co chcesz krzyknąć?")
		return
	}
	if p.Room == nil {
		return
	}
	p.Send(fmt.Sprintf("Krzyczysz donośnie: %s", clean))
	p.Room.BroadcastFor(func(viewer *Player) string {
		return fmt.Sprintf("%s krzyczy donośnie: %s", viewer.PlayerNameFor(p, pl.MIA, true), clean)
	}, p)
	w.pushGMCPComm(p, "shout", p.Username, clean)
	for _, other := range p.Room.Players {
		if other != p {
			w.pushGMCPComm(other, "shout", other.PlayerNameFor(p, pl.MIA, true), clean)
		}
	}
	// Echo to directly adjacent loaded rooms
	seen := map[*Room]bool{p.Room: true}
	for _, ex := range p.Room.Exits {
		adj, ok := w.Rooms[ex.TargetRoom]
		if !ok || seen[adj] {
			continue
		}
		seen[adj] = true
		adj.BroadcastFor(func(viewer *Player) string {
			return fmt.Sprintf("Z pobliska niesie się donośny okrzyk %s: %s", viewer.PlayerNameFor(p, pl.DOP, false), clean)
		})
		for _, other := range adj.Players {
			w.pushGMCPComm(other, "shout", other.PlayerNameFor(p, pl.MIA, true), clean)
		}
	}
}
