package game

import (
	"fmt"
	"goMud/internal/pl"
	"goMud/internal/vm"
	"strings"
)

type Exit struct {
	Direction  string // canonical direction or custom command (e.g. "polnoc", "nexus")
	Display    string // display label (e.g. "północ", "przez wyrwę do Nexusa")
	TargetRoom string
	Aliases    []string
}

type RoomItem struct {
	Keywords    []string
	Description string
}

type CmdItem struct {
	Keywords []string
	Verbs    []string
	Static   string // static response if Callback == ""
	Callback string // GMSL method name on room (without "@@")
}

type ShopConfig struct {
	StoreRoomPath    string
	Currency         string             // currency system ID (defaults to world default currency)
	BuyMult          float64            // player pays item.Value * BuyMult (default 1.0)
	SellMult         float64            // player receives item.Value * SellMult (default 0.5)
	CategorySellMult map[string]float64 // optional per-category sell multiplier
}

type PubDrink struct {
	GenitiveName  string // e.g. "piwa"
	NomName       string // e.g. "piwo"
	ServeDesc     string // e.g. "blaszany kubek mętnego, rdzawego piwa"
	LiquidDesc    string // e.g. "mętnego, gorzkiego piwa z pustynnego browaru"
	Adjectives    []pl.Adjective
	AlcoStrength  int
	DrinkValue    int
	TakeawayLiters int
	TakeawayPrice int
	OnSitePrice   int
	Gender        pl.Gender
	VesselDesc    string
}

type PubFood struct {
	Name        string
	Adjectives  []pl.Adjective
	FoodValue   int
	Price       int
	Gender      pl.Gender
	ServeDesc   string
}

type PubTakeawayFood struct {
	Forms      pl.NounForms
	Adjectives []pl.Adjective
	FoodValue  int
	Price      int
	LongDesc   string
}

type PubConfig struct {
	Currency     string // currency system ID (defaults to world default currency)
	Drinks       []PubDrink
	Foods        []PubFood
	TakeawayFood []PubTakeawayFood
}

type WaterConfig struct {
	Places []string // e.g. ["ze zbiornika", "z pompy"]
}

type Room struct {
	Path       string
	VMObject   *vm.Object
	Short           string
	Long            string
	SanityThreshold int
	SanityLong      string
	Sanctuary       bool
	NodePower       int    // 0 = none, 1..3 = magic node strength
	MagicZone       string // "", "enabled", "mythic", "restricted", "suppressed", "forbidden"
	FirearmZone     string // "", "enabled", "restricted", "disabled"
	LitAtNight      bool   // true for lamp-lit city streets/squares that stay lit at night
	Inside          bool
	BaseLight       int // default 1; 0 means dark unless light source present
	WorldRef        *World
	Exits      []Exit
	RoomItems  []RoomItem
	CmdItems   []CmdItem
	Items            []*Item
	NPCs             []*NPC
	Players          []*Player
	DockedTransports []*Transport
	Vehicle          *Transport // non-nil when this Room is the interior cabin of a Transport
	Shop             *ShopConfig
	Pub              *PubConfig
	Water            *WaterConfig
	Forage           *ForageConfig
	Exchange         *ExchangeConfig
	Trainer          *TrainerConfig
	Vault            *VaultConfig
	PostOffice       bool
	Props            map[string]any
}

func NewRoom(path string, vmObj *vm.Object) *Room {
	return &Room{
		Path:      path,
		VMObject:  vmObj,
		BaseLight: 1,
		Props:     make(map[string]any),
	}
}

func (r *Room) EffectiveLight() int {
	light := r.BaseLight
	if light > 0 && !r.Inside && !r.LitAtNight && r.Vehicle == nil && r.WorldRef != nil && r.WorldRef.IsNight() {
		light = 0
	}
	for _, it := range r.Items {
		light += it.ActiveLight()
	}
	for _, p := range r.Players {
		light += p.ActiveLight()
		if p.ArcaneLightTicks > 0 {
			light += 2
		}
	}
	for _, n := range r.NPCs {
		light += n.ActiveLight()
	}
	return light
}

func (r *Room) IsDark() bool {
	return r.EffectiveLight() <= 0
}

// EffectiveFirearmZone returns "enabled", "restricted", or "disabled" from room override or mudlib domain config.
func (r *Room) EffectiveFirearmZone() string {
	if r == nil {
		return "enabled"
	}
	if r.FirearmZone != "" {
		return r.FirearmZone
	}
	if r.WorldRef != nil && r.WorldRef.Config != nil {
		if dc := r.WorldRef.Config.Domain(domainCodeFromPath(r.Path)); dc != nil && dc.FirearmMode != "" {
			return dc.FirearmMode
		}
	}
	return "enabled"
}

func (r *Room) AddPlayer(p *Player) {
	for _, existing := range r.Players {
		if existing == p {
			return
		}
	}
	r.Players = append(r.Players, p)
	p.Room = r
}

func (r *Room) RemovePlayer(p *Player) {
	for i, existing := range r.Players {
		if existing == p {
			r.Players = append(r.Players[:i], r.Players[i+1:]...)
			if p.Room == r {
				p.Room = nil
			}
			return
		}
	}
}

func (r *Room) AddNPC(n *NPC) {
	for _, existing := range r.NPCs {
		if existing == n {
			return
		}
	}
	r.NPCs = append(r.NPCs, n)
	n.Room = r
}

func (r *Room) RemoveNPC(n *NPC) {
	for i, existing := range r.NPCs {
		if existing == n {
			r.NPCs = append(r.NPCs[:i], r.NPCs[i+1:]...)
			return
		}
	}
}

func (r *Room) AddItem(it *Item) {
	if it.IsMoney {
		reg := activeCurrencies(r.WorldRef)
		cid := it.effectiveCoinID(reg)
		for _, existing := range r.Items {
			if existing.IsMoney && existing.effectiveCoinID(reg) == cid {
				existing.Quantity += it.UnitQty()
				return
			}
		}
	}
	r.Items = append(r.Items, it)
}

func (r *Room) RemoveItem(it *Item) bool {
	for i, existing := range r.Items {
		if existing == it {
			r.Items = append(r.Items[:i], r.Items[i+1:]...)
			return true
		}
	}
	return false
}

func (r *Room) AddDockedTransport(tr *Transport) {
	for _, existing := range r.DockedTransports {
		if existing == tr {
			return
		}
	}
	r.DockedTransports = append(r.DockedTransports, tr)
}

func (r *Room) RemoveDockedTransport(tr *Transport) {
	for i, existing := range r.DockedTransports {
		if existing == tr {
			r.DockedTransports = append(r.DockedTransports[:i], r.DockedTransports[i+1:]...)
			return
		}
	}
}

func (r *Room) Present(query string) bool {
	if _, ok := pl.MatchFromList(r.Items, func(x *Item) *pl.Descriptor { return x.Desc }, query); ok {
		return true
	}
	if _, ok := pl.MatchFromList(r.NPCs, func(x *NPC) *pl.Descriptor { return x.Desc }, query); ok {
		return true
	}
	if _, ok := pl.MatchFromList(r.Players, func(x *Player) *pl.Descriptor { return x.Desc }, query); ok {
		return true
	}
	return false
}

func (r *Room) FindExit(input string) (*Exit, bool) {
	norm := pl.Normalize(input)
	if norm == "" {
		return nil, false
	}
	if dirInfo, ok := LookupDirection(norm); ok {
		norm = dirInfo.Canonical
	}
	for i := range r.Exits {
		ex := &r.Exits[i]
		if pl.Normalize(ex.Direction) == norm {
			return ex, true
		}
		for _, a := range ex.Aliases {
			if pl.Normalize(a) == norm {
				return ex, true
			}
		}
	}
	return nil, false
}

func (r *Room) Broadcast(msg string, exclude ...*Player) {
	if msg == "" {
		return
	}
	skip := make(map[*Player]bool, len(exclude))
	for _, ex := range exclude {
		if ex != nil {
			skip[ex] = true
		}
	}
	for _, p := range r.Players {
		if !skip[p] {
			p.Send(msg)
		}
	}
}

func (r *Room) BroadcastVisible(msg string, exclude ...*Player) {
	if r.IsDark() {
		return
	}
	r.Broadcast(msg, exclude...)
}

func (r *Room) BroadcastFor(msgFn func(viewer *Player) string, exclude ...*Player) {
	if r == nil || msgFn == nil {
		return
	}
	skip := make(map[*Player]bool, len(exclude))
	for _, ex := range exclude {
		if ex != nil {
			skip[ex] = true
		}
	}
	for _, p := range r.Players {
		if !skip[p] {
			if msg := msgFn(p); msg != "" {
				p.Send(msg)
			}
		}
	}
}

func (r *Room) BroadcastVisibleFor(msgFn func(viewer *Player) string, exclude ...*Player) {
	if r == nil || r.IsDark() {
		return
	}
	r.BroadcastFor(msgFn, exclude...)
}

func (r *Room) FormatForPlayer(viewer *Player) string {
	if r.IsDark() {
		return "Jest tu całkowicie ciemno. Bez źródła światła nie widzisz zupełnie nic."
	}

	var b strings.Builder
	b.WriteString(r.Short + "\n\n")
	b.WriteString(strings.TrimRight(r.Long, "\n"))
	b.WriteString("\n")
	if viewer != nil && r.SanityLong != "" && viewer.SanityLoss >= r.SanityThreshold {
		b.WriteString(strings.TrimRight(r.SanityLong, "\n"))
		b.WriteString("\n")
	}

	if r.Vehicle != nil {
		tr := r.Vehicle
		if tr.Docked {
			b.WriteString("Pojazd stoi na przystanku — drzwiczki są otwarte.\n")
		} else {
			b.WriteString("Pojazd kołysze się miarowo w trakcie jazdy.\n")
		}
	} else if len(r.Exits) > 0 {
		exitNames := make([]string, 0, len(r.Exits))
		for _, ex := range r.Exits {
			if ex.Display != "" {
				exitNames = append(exitNames, ex.Display)
			} else {
				exitNames = append(exitNames, ex.Direction)
			}
		}
		b.WriteString("Wyjścia: " + strings.Join(exitNames, ", ") + ".\n")
	} else {
		b.WriteString("Brak widocznych wyjść.\n")
	}

	for _, tr := range r.DockedTransports {
		b.WriteString(fmt.Sprintf("Stoi tu %s.\n", tr.Desc.ShortForm(pl.MIA, false)))
	}

	for _, p := range r.Players {
		if p == viewer {
			continue
		}
		name := viewer.PlayerNameFor(p, pl.MIA, true)
		if p.Resting {
			b.WriteString(fmt.Sprintf("%s siedzi tu i odpoczywa.\n", name))
		} else {
			b.WriteString(fmt.Sprintf("%s stoi tutaj.\n", name))
		}
	}
	for _, n := range r.NPCs {
		if !n.Alive {
			continue
		}
		b.WriteString(fmt.Sprintf("%s znajduje się tutaj.\n", n.Desc.CapShort(pl.MIA)))
	}
	maxQuick := pl.MaxQuickCount(24)
	if viewer != nil {
		maxQuick = pl.MaxQuickCount(viewer.Stats[StatINT])
	}
	for _, g := range GroupItems(r.Items, nil) {
		verb := pl.FormatFloorVerb(g.Count, maxQuick)
		desc := pl.FormatCounted(g.Sample.Desc, g.Count, pl.MIA, maxQuick, false)
		if len(g.Tags) > 0 {
			desc += " (" + strings.Join(g.Tags, ", ") + ")"
		}
		b.WriteString(fmt.Sprintf("%s %s.\n", verb, desc))
	}

	return strings.TrimRight(b.String(), "\n")
}
