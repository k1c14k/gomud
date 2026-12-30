package game

import (
	"encoding/json"
	"goMud/internal/pl"
	"hash/fnv"
	"sort"
	"strings"
)

// GMCPControl marks out-of-band Telnet GMCP negotiation events (cannot be spoofed by client payloads).
type GMCPControl int

const (
	GMCPControlNone GMCPControl = iota
	GMCPControlEnable
	GMCPControlDisable
	GMCPControlEchoOff
	GMCPControlEchoOn
)

// GMCPMessage represents a single GMCP frame payload passed between internal/net and internal/game.
type GMCPMessage struct {
	Control GMCPControl
	Package string
	Data    []byte
}

// GMCPState tracks per-session GMCP negotiation, client info, subscribed packages, and deduplication cache.
type GMCPState struct {
	Enabled          bool
	ClientName       string
	ClientVersion    string
	Supports         map[string]int
	supportsExplicit bool
	lastSent         map[string]string
}

func NewGMCPState() *GMCPState {
	return &GMCPState{
		Supports: make(map[string]int),
		lastSent: make(map[string]string),
	}
}

func (gs *GMCPState) Enable() {
	if gs == nil {
		return
	}
	gs.Enabled = true
}

func (gs *GMCPState) SetSupports(entries []string, replace bool) {
	if gs == nil {
		return
	}
	if replace {
		gs.supportsExplicit = true
		gs.Supports = make(map[string]int)
	} else if gs.Supports == nil {
		gs.Supports = make(map[string]int)
	}
	for _, entry := range entries {
		fields := strings.Fields(strings.TrimSpace(entry))
		if len(fields) == 0 {
			continue
		}
		mod := strings.ToLower(fields[0])
		ver := 1
		if len(fields) >= 2 {
			// Accept "Module 1", "Module 0" (0 disables)
			if fields[1] == "0" {
				delete(gs.Supports, mod)
				gs.clearLastSentPrefix(mod)
				continue
			}
		}
		gs.Supports[mod] = ver
	}
}

func (gs *GMCPState) clearLastSentPrefix(mod string) {
	if gs == nil || gs.lastSent == nil || mod == "" {
		return
	}
	for pkg := range gs.lastSent {
		low := strings.ToLower(pkg)
		if low == mod || strings.HasPrefix(low, mod+".") {
			delete(gs.lastSent, pkg)
		}
	}
}

func (gs *GMCPState) RemoveSupports(entries []string) {
	if gs == nil || gs.Supports == nil {
		return
	}
	for _, entry := range entries {
		fields := strings.Fields(strings.TrimSpace(entry))
		if len(fields) == 0 {
			continue
		}
		mod := strings.ToLower(fields[0])
		delete(gs.Supports, mod)
		gs.clearLastSentPrefix(mod)
	}
}

// Wants reports whether the client subscribed to pkg (or any of its dot-separated prefixes).
// When GMCP is negotiated (IAC DO GMCP) but Core.Supports.Set has not been sent yet,
// Core.* is always allowed and standard Mudlet packages are enabled by default.
func (gs *GMCPState) Wants(pkg string) bool {
	if gs == nil || !gs.Enabled {
		return false
	}
	low := strings.ToLower(pkg)
	if strings.HasPrefix(low, "core.") {
		return true
	}
	if !gs.supportsExplicit && len(gs.Supports) == 0 {
		// Client enabled GMCP without sending Core.Supports.Set yet: allow default core/char/room/transport/comm
		return true
	}
	parts := strings.Split(low, ".")
	for i := len(parts); i >= 1; i-- {
		prefix := strings.Join(parts[:i], ".")
		if ver, ok := gs.Supports[prefix]; ok && ver > 0 {
			return true
		}
	}
	return false
}

// --- Discrete descriptive scale helpers (ZERO raw HP/EXP/stat/skill numbers exposed!) ---

type gmcpScaleValue struct {
	Level int    `json:"level"`
	Max   int    `json:"max"`
	Desc  string `json:"desc"`
}

func healthScaleLevel(l *Living) int {
	if l.MaxHP <= 0 {
		return 0
	}
	pct := (l.HP * 100) / l.MaxHP
	switch {
	case pct >= 98:
		return 7
	case pct >= 85:
		return 6
	case pct >= 70:
		return 5
	case pct >= 55:
		return 4
	case pct >= 40:
		return 3
	case pct >= 25:
		return 2
	case pct >= 10:
		return 1
	default:
		return 0
	}
}

func fatigueScaleLevel(pct int) int {
	switch {
	case pct < 10:
		return 0
	case pct < 28:
		return 1
	case pct < 48:
		return 2
	case pct < 68:
		return 3
	case pct < 85:
		return 4
	default:
		return 5
	}
}

func encumbranceScaleLevel(l *Living) int {
	maxW := l.MaxCarryWeight()
	if maxW <= 0 {
		return 0
	}
	pct := (l.CarryingWeight() * 100) / maxW
	switch {
	case pct <= 5:
		return 0
	case pct <= 25:
		return 1
	case pct <= 50:
		return 2
	case pct <= 75:
		return 3
	case pct <= 90:
		return 4
	default:
		return 5
	}
}

func hungerScale(l *Living) (int, string) {
	desc := l.HungerDesc()
	switch {
	case l.Hunger < 200:
		return 0, desc
	case l.Hunger < 500:
		return 1, desc
	case l.Hunger < FullHungerThreshold:
		return 2, desc
	default:
		return 3, desc
	}
}

func thirstScale(l *Living) (int, string) {
	desc := l.ThirstDesc()
	switch {
	case l.Thirst < 200:
		return 0, desc
	case l.Thirst < 500:
		return 1, desc
	case l.Thirst < FullThirstThreshold:
		return 2, desc
	default:
		return 3, desc
	}
}

func sanityScale(l *Living) (int, string) {
	desc := l.SanityDesc()
	switch {
	case l.SanityLoss < 150:
		return 4, desc
	case l.SanityLoss < 350:
		return 3, desc
	case l.SanityLoss < 600:
		return 2, desc
	case l.SanityLoss < 850:
		return 1, desc
	default:
		return 0, desc
	}
}

func manaScale(l *Living) (int, string) {
	desc := l.ManaDesc()
	pct := l.ManaPct()
	switch {
	case pct >= 90:
		return 5, desc
	case pct >= 70:
		return 4, desc
	case pct >= 45:
		return 3, desc
	case pct >= 20:
		return 2, desc
	case pct > 0:
		return 1, desc
	default:
		return 0, desc
	}
}

func paradoxScale(l *Living) (int, string) {
	desc := l.ParadoxDesc()
	switch {
	case l.Paradox < 120:
		return 0, desc
	case l.Paradox < 320:
		return 1, desc
	case l.Paradox < 600:
		return 2, desc
	case l.Paradox < 850:
		return 3, desc
	default:
		return 4, desc
	}
}

func intoxScale(l *Living) (int, string) {
	desc := l.IntoxDesc()
	if l.Intox > 80 {
		return 2, desc
	}
	if l.Intox > 20 {
		return 1, desc
	}
	return 0, desc
}

func expScaleLevel(exp int) int {
	switch {
	case exp < 40:
		return 0
	case exp < 120:
		return 1
	case exp < 260:
		return 2
	case exp < 480:
		return 3
	case exp < 800:
		return 4
	default:
		return 5
	}
}

func statScaleLevel(val int) int {
	switch {
	case val < 12:
		return 0
	case val < 20:
		return 1
	case val < 28:
		return 2
	case val < 36:
		return 3
	case val < 46:
		return 4
	case val < 58:
		return 5
	case val < 72:
		return 6
	case val < 88:
		return 7
	default:
		return 8
	}
}

func skillScaleLevel(val int) int {
	switch {
	case val <= 0:
		return 0
	case val < 12:
		return 1
	case val < 22:
		return 2
	case val < 32:
		return 3
	case val < 44:
		return 4
	case val < 58:
		return 5
	case val < 72:
		return 6
	case val < 86:
		return 7
	case val < 96:
		return 8
	default:
		return 9
	}
}

// --- Room & Domain helpers for Mudlet Mapper ---

// RoomNum returns a deterministic, positive 31-bit room identifier (1..0x7fffffff)
// compatible with Mudlet's signed 32-bit int TRoomDB::addRoom(int).
func RoomNum(roomPath string) uint32 {
	norm := strings.Trim(strings.TrimSuffix(strings.TrimSpace(roomPath), ".gms"), "/")
	h := fnv.New32a()
	_, _ = h.Write([]byte(norm))
	v := h.Sum32() & 0x7fffffff
	if v == 0 {
		return 1
	}
	return v
}

func gmcpExitKey(canonical string) string {
	switch pl.Normalize(canonical) {
	case "polnoc":
		return "n"
	case "poludnie":
		return "s"
	case "wschod":
		return "e"
	case "zachod":
		return "w"
	case "polnocny-wschod":
		return "ne"
	case "polnocny-zachod":
		return "nw"
	case "poludniowy-wschod":
		return "se"
	case "poludniowy-zachod":
		return "sw"
	case "gora":
		return "u"
	case "dol":
		return "d"
	default:
		return canonical
	}
}

func domainCodeFromPath(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) > 0 && parts[0] != "" {
		return parts[0]
	}
	return "world"
}

func areaNameFromRoom(r *Room) string {
	if r == nil {
		return ""
	}
	if r.Vehicle != nil {
		return "Transport"
	}
	if biome, ok := r.Props["virtual_biome"].(string); ok && biome != "" {
		return biome
	}
	parts := strings.Split(strings.Trim(r.Path, "/"), "/")
	code := domainCodeFromPath(r.Path)
	dom := pl.Capitalize(strings.ReplaceAll(code, "_", " "))
	var dc *DomainConfig
	if r.WorldRef != nil && r.WorldRef.Config != nil {
		dc = r.WorldRef.Config.Domain(code)
		if dc != nil && dc.DisplayName != "" {
			dom = dc.DisplayName
		}
	}
	if len(parts) >= 3 {
		sub := parts[1]
		if len(parts) >= 4 {
			sub = parts[2]
		}
		subLabel := pl.Capitalize(strings.ReplaceAll(sub, "_", " "))
		if dc != nil && dc.AreaLabels != nil {
			if custom, ok := dc.AreaLabels[sub]; ok && custom != "" {
				subLabel = custom
			}
		}
		return dom + " — " + subLabel
	}
	return dom
}

func environmentFromRoom(r *Room) string {
	if r == nil {
		return "unknown"
	}
	if r.Vehicle != nil {
		return "vehicle"
	}
	if r.IsDark() {
		return "dark"
	}
	if r.Inside {
		return "interior"
	}
	if r.Props["virtual_route"] != nil {
		return "trail"
	}
	if r.Props["virtual_grid"] != nil {
		return "wilderness"
	}
	if r.Shop != nil || r.Pub != nil || r.PostOffice || r.Exchange != nil || r.Trainer != nil {
		return "settlement"
	}
	return "outdoors"
}

// --- GMCP Payload DTOs ---

type gmcpCharInfo struct {
	Name   string `json:"name"`
	Gender string `json:"gender"`
	Domain string `json:"domain"`
}

type gmcpCharVitals struct {
	HP              gmcpScaleValue `json:"hp"`
	PhysicalFatigue gmcpScaleValue `json:"physical_fatigue"`
	MentalFatigue   gmcpScaleValue `json:"mental_fatigue"`
	Encumbrance     gmcpScaleValue `json:"encumbrance"`
	Hunger          gmcpScaleValue `json:"hunger"`
	Thirst          gmcpScaleValue `json:"thirst"`
	Intox           gmcpScaleValue `json:"intox"`
	Sanity          gmcpScaleValue `json:"sanity"`
	Mana            gmcpScaleValue `json:"mana"`
	Paradox         gmcpScaleValue `json:"paradox"`
	Exp             gmcpScaleValue `json:"exp"`
}

type gmcpCharStatus struct {
	InCombat     bool   `json:"in_combat"`
	CombatTarget string `json:"combat_target"`
	Resting      bool   `json:"resting"`
	Counting     bool   `json:"counting"`
	InVehicle    bool   `json:"in_vehicle"`
	MailUnread   bool   `json:"mail_unread"`
}

type gmcpNamedScale struct {
	Name  string `json:"name"`
	Level int    `json:"level"`
	Max   int    `json:"max"`
	Desc  string `json:"desc"`
}

type gmcpCharStats struct {
	Stats  []gmcpNamedScale `json:"stats"`
	Skills []gmcpNamedScale `json:"skills"`
}

type gmcpCoinEntry struct {
	Coin   string `json:"coin"`
	Desc   string `json:"desc"`
	IsMany bool   `json:"is_many"`
}

type gmcpCharMoney struct {
	Display string          `json:"display"`
	Coins   []gmcpCoinEntry `json:"coins"`
}

type gmcpRoomInfo struct {
	Num         uint32            `json:"num"`
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Domain      string            `json:"domain"`
	Area        string            `json:"area"`
	Environment string            `json:"environment"`
	Dark        bool              `json:"dark"`
	Exits       map[string]uint32 `json:"exits"`
	Details     []string          `json:"details"`
}

type gmcpRoomPlayer struct {
	Name    string `json:"name"`
	Resting bool   `json:"resting"`
}

type gmcpRoomNPC struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Health   gmcpScaleValue `json:"health"`
	InCombat bool           `json:"in_combat"`
}

type gmcpRoomTransport struct {
	Name     string `json:"name"`
	Docked   bool   `json:"docked"`
	NextStop string `json:"next_stop"`
}

type gmcpRoomEntities struct {
	RoomNum    uint32              `json:"room_num"`
	Players    []gmcpRoomPlayer    `json:"players"`
	NPCs       []gmcpRoomNPC       `json:"npcs"`
	Transports []gmcpRoomTransport `json:"transports"`
}

type gmcpTransportInfo struct {
	Vehicle    string `json:"vehicle"`
	Docked     bool   `json:"docked"`
	Stop       string `json:"stop"`
	NextStop   string `json:"next_stop"`
	StatusDesc string `json:"status_desc"`
}

type gmcpCommText struct {
	Channel string `json:"channel"`
	Talker  string `json:"talker"`
	Text    string `json:"text"`
}

type gmcpWorldTime struct {
	Phase       string `json:"phase"`
	IsNight     bool   `json:"is_night"`
	Weather     string `json:"weather"`
	WeatherDesc string `json:"weather_desc"`
}

// --- Core Send / Emit helpers ---

func (p *Player) emitGMCP(pkg string, payload any, dedupe bool) {
	if p == nil || p.GMCP == nil || !p.GMCP.Wants(pkg) {
		return
	}
	var raw []byte
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return
		}
		raw = b
	}
	if dedupe {
		if prev, ok := p.GMCP.lastSent[pkg]; ok && prev == string(raw) {
			return
		}
	}
	p.GMCP.lastSent[pkg] = string(raw)
	p.SendGMCP(GMCPMessage{Package: pkg, Data: raw})
}

// handleGMCPInput processes incoming client GMCP frames on the VM goroutine.
func (w *World) handleGMCPInput(p *Player, msg GMCPMessage) {
	if p == nil || p.GMCP == nil {
		return
	}
	// Out-of-band Telnet negotiation events (IAC DO/DONT GMCP)
	switch msg.Control {
	case GMCPControlEnable:
		p.GMCP.Enable()
		if p.State >= StatePlaying {
			w.pushGMCPAll(p, true)
		}
		return
	case GMCPControlDisable:
		p.GMCP.Enabled = false
		return
	}

	pkg := strings.TrimSpace(msg.Package)
	if pkg == "" {
		return
	}

	// Any valid GMCP frame implies GMCP is enabled on the client
	p.GMCP.Enable()

	switch strings.ToLower(pkg) {
	case "core.hello":
		var hello struct {
			Client  string `json:"client"`
			Version string `json:"version"`
		}
		if len(msg.Data) > 0 && json.Unmarshal(msg.Data, &hello) == nil {
			p.GMCP.ClientName = hello.Client
			p.GMCP.ClientVersion = hello.Version
		}
	case "core.supports.set":
		var list []string
		if len(msg.Data) > 0 && json.Unmarshal(msg.Data, &list) == nil {
			p.GMCP.SetSupports(list, true)
			if p.State >= StatePlaying {
				w.pushGMCPAll(p, true)
			}
		}
	case "core.supports.add":
		var list []string
		if len(msg.Data) > 0 && json.Unmarshal(msg.Data, &list) == nil {
			p.GMCP.SetSupports(list, false)
			if p.State >= StatePlaying {
				w.pushGMCPAll(p, false)
			}
		}
	case "core.supports.remove":
		var list []string
		if len(msg.Data) > 0 && json.Unmarshal(msg.Data, &list) == nil {
			p.GMCP.RemoveSupports(list)
		}
	case "core.ping":
		p.emitGMCP("Core.Ping", nil, false)
	case "core.keepalive":
		// no-op
	case "room.info":
		if p.State >= StatePlaying {
			w.pushGMCPRoom(p, true)
		}
	case "char.vitals":
		if p.State >= StatePlaying {
			w.pushGMCPCharVitals(p, true)
		}
	case "char.stats":
		if p.State >= StatePlaying {
			w.pushGMCPCharStats(p, true)
		}
	}
}

func (w *World) pushGMCPAll(p *Player, force bool) {
	if p == nil || p.State < StatePlaying || p.GMCP == nil || !p.GMCP.Enabled {
		return
	}
	w.pushGMCPCharInfo(p, force)
	w.pushGMCPCharVitals(p, force)
	w.pushGMCPCharStatus(p, force)
	w.pushGMCPCharStats(p, force)
	w.pushGMCPCharMoney(p, force)
	w.pushGMCPRoom(p, force)
	w.pushGMCPWorldTime(p, force)
	if p.Room != nil && p.Room.Vehicle != nil {
		w.pushGMCPTransport(p, p.Room.Vehicle, force)
	}
}

func (w *World) pushGMCPCharInfo(p *Player, force bool) {
	dom := ""
	if p.Room != nil {
		dom = domainCodeFromPath(p.Room.Path)
	}
	p.emitGMCP("Char.Info", gmcpCharInfo{
		Name:   p.Username,
		Gender: p.Gender,
		Domain: dom,
	}, !force)
}

func (w *World) pushGMCPCharVitals(p *Player, force bool) {
	hLv, hDesc := hungerScale(p.Living)
	tLv, tDesc := thirstScale(p.Living)
	iLv, iDesc := intoxScale(p.Living)
	sLv, sDesc := sanityScale(p.Living)
	mLv, mDesc := manaScale(p.Living)
	pxLv, pxDesc := paradoxScale(p.Living)
	p.emitGMCP("Char.Vitals", gmcpCharVitals{
		HP:              gmcpScaleValue{Level: healthScaleLevel(p.Living), Max: 7, Desc: p.HealthDesc()},
		PhysicalFatigue: gmcpScaleValue{Level: fatigueScaleLevel(p.PhysicalFatiguePct()), Max: 5, Desc: p.PhysicalFatigueDesc()},
		MentalFatigue:   gmcpScaleValue{Level: fatigueScaleLevel(p.MentalFatiguePct()), Max: 5, Desc: p.MentalFatigueDesc()},
		Encumbrance:     gmcpScaleValue{Level: encumbranceScaleLevel(p.Living), Max: 5, Desc: p.EncumbranceDesc()},
		Hunger:          gmcpScaleValue{Level: hLv, Max: 3, Desc: hDesc},
		Thirst:          gmcpScaleValue{Level: tLv, Max: 3, Desc: tDesc},
		Intox:           gmcpScaleValue{Level: iLv, Max: 2, Desc: iDesc},
		Sanity:          gmcpScaleValue{Level: sLv, Max: 4, Desc: sDesc},
		Mana:            gmcpScaleValue{Level: mLv, Max: 5, Desc: mDesc},
		Paradox:         gmcpScaleValue{Level: pxLv, Max: 4, Desc: pxDesc},
		Exp:             gmcpScaleValue{Level: expScaleLevel(p.Exp), Max: 5, Desc: p.ExpDesc()},
	}, !force)
}

func (w *World) pushGMCPCharStatus(p *Player, force bool) {
	target := ""
	if p.InCombat && p.CombatTarget != nil {
		target = p.CombatTarget.Desc.CapShort(pl.MIA)
	}
	unread := false
	if w.Mail != nil && p.Username != "" {
		unread = w.Mail.QueryStatus(p.Username) == MailNew
	}
	p.emitGMCP("Char.Status", gmcpCharStatus{
		InCombat:     p.InCombat,
		CombatTarget: target,
		Resting:      p.Resting,
		Counting:     p.Counting != nil,
		InVehicle:    p.Room != nil && p.Room.Vehicle != nil,
		MailUnread:   unread,
	}, !force)
}

func (w *World) pushGMCPCharStats(p *Player, force bool) {
	stats := make([]gmcpNamedScale, 6)
	for i := 0; i < 6; i++ {
		v := p.Stats[i]
		stats[i] = gmcpNamedScale{
			Name:  statDisplayName(i),
			Level: statScaleLevel(v),
			Max:   8,
			Desc:  StatDesc(v),
		}
	}
	skills := make([]gmcpNamedScale, 0, len(p.Skills))
	for k, v := range p.Skills {
		skills = append(skills, gmcpNamedScale{
			Name:  SkillDisplayNameFor(w, k),
			Level: skillScaleLevel(v),
			Max:   9,
			Desc:  SkillDesc(v),
		})
	}
	sort.Slice(skills, func(i, j int) bool { return skills[i].Name < skills[j].Name })
	p.emitGMCP("Char.Stats", gmcpCharStats{
		Stats:  stats,
		Skills: skills,
	}, !force)
}

func (w *World) pushGMCPCharMoney(p *Player, force bool) {
	_ = p.GetMoney()
	intel := p.Stats[StatINT]
	maxQuick := pl.MaxQuickCount(intel)
	allCoins := activeCurrencies(w).AllCoins()
	coins := make([]gmcpCoinEntry, 0, len(allCoins))
	for _, cs := range allCoins {
		cnt := p.GetCoinCount(cs.ID)
		if cnt > 0 {
			coins = append(coins, gmcpCoinEntry{
				Coin:   cs.ID,
				Desc:   pl.FormatCounted(cs.NewDesc(), cnt, pl.MIA, maxQuick, false),
				IsMany: cnt > maxQuick,
			})
		}
	}
	p.emitGMCP("Char.Money", gmcpCharMoney{
		Display: p.FormatAllMoneyDesc(intel),
		Coins:   coins,
	}, !force)
}

func (w *World) pushGMCPRoom(p *Player, force bool) {
	if p == nil || p.Room == nil {
		return
	}
	r := p.Room
	dark := r.IsDark()

	exits := make(map[string]uint32)
	if !dark && r.Vehicle == nil {
		for _, ex := range r.Exits {
			exits[gmcpExitKey(ex.Direction)] = RoomNum(ex.TargetRoom)
		}
	}

	details := []string{}
	if !dark {
		if r.Shop != nil {
			details = append(details, "shop")
		}
		if r.Pub != nil {
			details = append(details, "pub")
		}
		if r.Water != nil {
			details = append(details, "water")
		}
		if r.NodePower > 0 {
			details = append(details, "node")
		}
		if r.PostOffice {
			details = append(details, "post")
		}
		if r.Vault != nil {
			details = append(details, "vault")
		}
		if r.Forage != nil {
			details = append(details, "forage")
		}
		if r.Exchange != nil {
			details = append(details, "exchange")
		}
		if r.Trainer != nil {
			details = append(details, "trainer")
		}
		if len(r.DockedTransports) > 0 {
			details = append(details, "transport_stop")
		}
	}

	name := r.Short
	if dark {
		name = "Ciemność"
	}

	p.emitGMCP("Room.Info", gmcpRoomInfo{
		Num:         RoomNum(r.Path),
		ID:          r.Path,
		Name:        name,
		Domain:      domainCodeFromPath(r.Path),
		Area:        areaNameFromRoom(r),
		Environment: environmentFromRoom(r),
		Dark:        dark,
		Exits:       exits,
		Details:     details,
	}, !force)

	w.pushGMCPRoomEntities(p, force)
}

func (w *World) pushGMCPRoomEntities(p *Player, force bool) {
	if p == nil || p.Room == nil {
		return
	}
	r := p.Room
	payload := gmcpRoomEntities{
		RoomNum:    RoomNum(r.Path),
		Players:    []gmcpRoomPlayer{},
		NPCs:       []gmcpRoomNPC{},
		Transports: []gmcpRoomTransport{},
	}
	if !r.IsDark() {
		for _, plObj := range r.Players {
			if plObj == p {
				continue
			}
			payload.Players = append(payload.Players, gmcpRoomPlayer{
				Name:    p.PlayerNameFor(plObj, pl.MIA, true),
				Resting: plObj.Resting,
			})
		}
		for _, n := range r.NPCs {
			if !n.Alive {
				continue
			}
			payload.NPCs = append(payload.NPCs, gmcpRoomNPC{
				ID:   n.ID,
				Name: n.Desc.CapShort(pl.MIA),
				Health: gmcpScaleValue{
					Level: healthScaleLevel(n.Living),
					Max:   7,
					Desc:  n.HealthDesc(),
				},
				InCombat: n.InCombat,
			})
		}
		for _, tr := range r.DockedTransports {
			nextStop := ""
			if ns := tr.NextStopLeg(); ns != nil {
				nextStop = ns.StopLabel
			}
			payload.Transports = append(payload.Transports, gmcpRoomTransport{
				Name:     tr.Desc.CapShort(pl.MIA),
				Docked:   tr.Docked,
				NextStop: nextStop,
			})
		}
	}
	p.emitGMCP("Room.Entities", payload, !force)
}

func (w *World) pushGMCPRoomEntitiesToPlayer(p *Player, r *Room) {
	if p == nil || r == nil || p.Room != r {
		return
	}
	w.pushGMCPRoomEntities(p, false)
}

func (w *World) pushGMCPRoomEntitiesToRoom(r *Room) {
	if r == nil {
		return
	}
	for _, plObj := range r.Players {
		w.pushGMCPRoomEntities(plObj, false)
	}
}

func (w *World) pushGMCPTransport(p *Player, tr *Transport, force bool) {
	if p == nil || tr == nil {
		return
	}
	stopLabel := ""
	if cur := tr.CurrentLeg(); cur != nil && tr.Docked {
		stopLabel = cur.StopLabel
	}
	nextLabel := ""
	if next := tr.NextStopLeg(); next != nil {
		nextLabel = next.StopLabel
	}
	statusDesc := ""
	if tr.Docked {
		statusDesc = formatDwellPL(tr.Timer)
	} else {
		statusDesc = formatDurationPL(tr.EstimatedSecondsToNextStop())
	}
	p.emitGMCP("Transport.Info", gmcpTransportInfo{
		Vehicle:    tr.Desc.CapShort(pl.MIA),
		Docked:     tr.Docked,
		Stop:       stopLabel,
		NextStop:   nextLabel,
		StatusDesc: statusDesc,
	}, !force)
}

func (w *World) pushGMCPWorldTime(p *Player, force bool) {
	if p == nil || w.Clock == nil {
		return
	}
	dom := ""
	if p.Room != nil {
		dom = domainCodeFromPath(p.Room.Path)
	}
	ws := w.WeatherFor(dom)
	p.emitGMCP("World.Time", gmcpWorldTime{
		Phase:       w.Clock.Phase(),
		IsNight:     w.Clock.IsNight(),
		Weather:     ws.Code,
		WeatherDesc: ws.Desc,
	}, !force)
}

func (w *World) pushGMCPComm(p *Player, channel, talker, text string) {
	if p == nil {
		return
	}
	p.emitGMCP("Comm.Channel.Text", gmcpCommText{
		Channel: channel,
		Talker:  talker,
		Text:    text,
	}, false)
}
