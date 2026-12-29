package game

import (
	"fmt"
	"goMud/internal/config"
	"goMud/internal/pl"
	"goMud/internal/vm"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"
)

type World struct {
	MudlibPath    string
	DataPath      string
	StartingRoom  string
	ChargenScript string
	ResetInterval int // seconds

	VM            *vm.VirtualMachine
	Rooms         map[string]*Room
	Players       map[string]*Player // keyed by lowercase username
	Transports    []*Transport
	Routes        map[string]*VirtualRoute
	Grids         map[string]*VirtualGrid
	LoadedDomains map[string]bool
	Accounts      *AccountStore
	Mail          *MailService
	Reports       *ReportService
	Clock         *WorldClock
	Config        *WorldConfig
	Currencies    *CurrencyRegistry

	WorldObj      *vm.Object
	pendingLogins map[string]*Player // keyed by lowercase username during login/creation
	idCounter     atomic.Uint64
	tickCount     int
	resetTick     int

	stopOnce sync.Once
	stopCh   chan struct{}
}

var (
	worldInstance *World
	worldMu       sync.Mutex
)

func GetWorld() (*World, error) {
	worldMu.Lock()
	defer worldMu.Unlock()
	if worldInstance != nil {
		return worldInstance, nil
	}
	cfg := config.GetConfig()
	resetSec := cfg.MudlibConfig.ResetIntervalSeconds
	if resetSec <= 0 {
		resetSec = 900
	}
	w, err := NewWorld(cfg.MudlibConfig.MudlibPath, cfg.DataConfig.DataPath, cfg.MudlibConfig.StartingRoom, resetSec, vm.GetVirtualMachine())
	if err != nil {
		return nil, err
	}
	worldInstance = w
	return w, nil
}

func ResetGlobalWorld() {
	worldMu.Lock()
	defer worldMu.Unlock()
	if worldInstance != nil {
		worldInstance.Stop()
		worldInstance = nil
	}
}

// ShutdownGlobalWorld gracefully saves and disconnects all online players before stopping the ticker.
func ShutdownGlobalWorld() {
	worldMu.Lock()
	w := worldInstance
	worldInstance = nil
	worldMu.Unlock()
	if w == nil {
		return
	}
	w.Stop()
	if w.VM != nil {
		_ = w.VM.SubmitSync(func(_ *vm.VirtualMachine) error {
			players := make([]*Player, 0, len(w.Players))
			for _, p := range w.Players {
				players = append(players, p)
			}
			for _, p := range players {
				p.Send("Serwer kończy pracę. Twoja postać została bezpiecznie zapisana.")
				w.handlePlayerDisconnect(p)
			}
			return nil
		})
	}
}

func NewWorld(mudlibPath, dataPath, startingRoom string, resetIntervalSec int, machine *vm.VirtualMachine) (*World, error) {
	if resetIntervalSec <= 0 {
		resetIntervalSec = 900
	}
	w := &World{
		MudlibPath:    mudlibPath,
		DataPath:      dataPath,
		StartingRoom:  startingRoom,
		ResetInterval: resetIntervalSec,
		VM:            machine,
		Rooms:         make(map[string]*Room),
		Players:       make(map[string]*Player),
		pendingLogins: make(map[string]*Player),
		Routes:        make(map[string]*VirtualRoute),
		Grids:         make(map[string]*VirtualGrid),
		LoadedDomains: make(map[string]bool),
		Accounts:      NewAccountStore(filepath.Join(dataPath, "players")),
		Mail:          NewMailService(filepath.Join(dataPath, "mail")),
		Reports:       NewReportService(filepath.Join(dataPath, "reports")),
		Clock:         NewWorldClock(),
		Config:        NewDefaultWorldConfig(),
		Currencies:    NewCurrencyRegistry(),
		stopCh:        make(chan struct{}),
	}

	// Ensure VM is running
	machine.StartOnce()

	// Load and execute world.gms if present
	worldScript := filepath.Join(mudlibPath, "world.gms")
	if _, err := os.Stat(worldScript); err == nil {
		err := machine.SubmitSync(func(m *vm.VirtualMachine) error {
			obj, err := m.NewObjectFromPath(mudlibPath, "world")
			if err != nil {
				return fmt.Errorf("failed to load world.gms: %w", err)
			}
			w.WorldObj = obj
			ctx := w.newContext(nil, nil, nil, nil)
			if obj.HasMethod("Init") {
				if _, err := m.Call(obj, "Init", nil, ctx); err != nil {
					return fmt.Errorf("world.Init failed: %w", err)
				}
			}
			if obj.HasMethod("Preload") {
				if _, err := m.Call(obj, "Preload", nil, ctx); err != nil {
					logrus.Errorf("world.Preload failed: %v", err)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	if w.StartingRoom == "" {
		if w.Config != nil && len(w.Config.StartingLocations) > 0 {
			w.StartingRoom = w.Config.StartingLocations[0].RoomPath
		}
	}

	go w.runTicker()
	return w, nil
}

func (w *World) Stop() {
	w.stopOnce.Do(func() {
		close(w.stopCh)
	})
}

func (w *World) nextID(prefix string) string {
	n := w.idCounter.Add(1)
	return fmt.Sprintf("%s-%d", prefix, n)
}

func (w *World) runTicker() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
			w.VM.Submit(func(_ *vm.VirtualMachine) {
				w.Tick()
			})
		}
	}
}

// LoadDomain loads `<domainDir>/domain.gms` and executes its Init() and Preload() hooks.
// Must be called on the VM goroutine. Broken domains are logged and skipped without crashing.
func (w *World) LoadDomain(domainDir string) error {
	clean := strings.Trim(strings.TrimSpace(domainDir), "/")
	if clean == "" {
		return fmt.Errorf("domain directory name is empty")
	}
	if w.LoadedDomains[clean] {
		return nil
	}

	scriptPath := clean + "/domain"
	obj, err := w.VM.NewObjectFromPath(w.MudlibPath, scriptPath)
	if err != nil {
		return fmt.Errorf("failed to load domain %q (%s.gms): %w", clean, scriptPath, err)
	}

	// Mark loaded before Init/Preload so cyclic calls cannot loop.
	w.LoadedDomains[clean] = true
	ctx := w.newContext(nil, nil, nil, nil)
	if obj.HasMethod("Init") {
		if _, err := w.VM.Call(obj, "Init", nil, ctx); err != nil {
			delete(w.LoadedDomains, clean)
			return fmt.Errorf("domain %q Init failed: %w", clean, err)
		}
	}
	if obj.HasMethod("Preload") {
		if _, err := w.VM.Call(obj, "Preload", nil, ctx); err != nil {
			logrus.Errorf("domain %q Preload error: %v", clean, err)
		}
	}
	return nil
}

// GetOrLoadRoom loads and caches a room script or materializes a virtual room (must be called on the VM goroutine).
// Physical .gms files always take precedence over virtual Route/Grid rooms (File-Overrides-Virtual).
func (w *World) GetOrLoadRoom(path string) (*Room, error) {
	path = strings.TrimSuffix(path, ".gms")
	if existing, ok := w.Rooms[path]; ok {
		return existing, nil
	}

	// File-Overrides-Virtual: check if a hand-crafted .gms file exists on disk first.
	gmsPath := filepath.Join(w.MudlibPath, path+".gms")
	if _, statErr := os.Stat(gmsPath); statErr == nil {
		obj, err := w.VM.NewObjectFromPath(w.MudlibPath, path)
		if err != nil {
			return nil, err
		}

		room := NewRoom(path, obj)
		room.WorldRef = w
		obj.SetNative(room)
		// Cache before Init so recursive references (e.g. magazyn <-> warsztat) don't loop.
		w.Rooms[path] = room

		ctx := w.newContext(nil, room, nil, nil)
		if obj.HasMethod("Init") {
			if _, err := w.VM.Call(obj, "Init", nil, ctx); err != nil {
				delete(w.Rooms, path)
				return nil, fmt.Errorf("room %q Init failed: %w", path, err)
			}
		}
		w.attachVirtualRouteMeta(path, room)
		return room, nil
	}

	// Fallback to registered VirtualRoute / VirtualGrid providers.
	if vRoom, ok := w.materializeVirtualRoom(path); ok {
		vRoom.WorldRef = w
		w.Rooms[path] = vRoom
		return vRoom, nil
	}

	return nil, fmt.Errorf("room %q not found (%s)", path, gmsPath)
}

// CloneItem creates a new Item instance from a GMSL item script (must be called on VM goroutine).
func (w *World) CloneItem(path string) (*Item, error) {
	path = strings.TrimSuffix(path, ".gms")
	obj, err := w.VM.NewObjectFromPath(w.MudlibPath, path)
	if err != nil {
		return nil, err
	}

	it := NewItem(w.nextID("item"), path, obj)
	obj.SetNative(it)

	ctx := w.newContext(nil, nil, it, nil)
	if obj.HasMethod("Init") {
		if _, err := w.VM.Call(obj, "Init", nil, ctx); err != nil {
			return nil, fmt.Errorf("item %q Init failed: %w", path, err)
		}
	}
	return it, nil
}

// SpawnNPC creates a new NPC instance from a GMSL npc script and places it in room (must be called on VM goroutine).
func (w *World) SpawnNPC(path string, room *Room) (*NPC, error) {
	path = strings.TrimSuffix(path, ".gms")
	obj, err := w.VM.NewObjectFromPath(w.MudlibPath, path)
	if err != nil {
		return nil, err
	}

	npc := NewNPC(w.nextID("npc"), path, obj)
	npc.Living.WorldRef = w
	obj.SetNative(npc)

	ctx := w.newContext(nil, room, nil, npc)
	if obj.HasMethod("Init") {
		if _, err := w.VM.Call(obj, "Init", nil, ctx); err != nil {
			return nil, fmt.Errorf("npc %q Init failed: %w", path, err)
		}
	}
	if room != nil {
		room.AddNPC(npc)
	}
	return npc, nil
}

// ResetAllRooms triggers Reset() on every loaded room, respawns virtual encounters,
// and evicts idle procedural virtual rooms (must be called on VM goroutine).
func (w *World) ResetAllRooms() {
	var evict []string
	for path, r := range w.Rooms {
		if r.Forage != nil {
			r.Forage.Charges = r.Forage.MaxCharges
		}
		if r.VMObject != nil && r.VMObject.HasMethod("Reset") {
			ctx := w.newContext(nil, r, nil, nil)
			if _, err := w.VM.Call(r.VMObject, "Reset", nil, ctx); err != nil {
				logrus.Errorf("Room %q Reset error: %v", r.Path, err)
			}
			continue
		}
		isVirtual := r.VMObject == nil && (r.Props["virtual_route"] != nil || r.Props["virtual_grid"] != nil)
		if isVirtual {
			if len(r.Players) == 0 && len(r.Items) == 0 && len(r.DockedTransports) == 0 {
				inCombat := false
				for _, n := range r.NPCs {
					if n.InCombat {
						inCombat = true
						break
					}
				}
				if !inCombat {
					evict = append(evict, path)
					continue
				}
			}
		}
		if routeID, ok := r.Props["virtual_route"].(string); ok {
			if vr, exists := w.Routes[routeID]; exists {
				if idx, ok2 := vr.PathToIdx[r.Path]; ok2 {
					vr.spawnEncounters(w, r, idx)
				}
			}
		}
		if gridID, ok := r.Props["virtual_grid"].(string); ok {
			if vg, exists := w.Grids[gridID]; exists {
				if x, y, ok2 := vg.ParsePath(r.Path); ok2 {
					vg.spawnEncounters(w, r, x, y)
				}
			}
		}
	}
	for _, path := range evict {
		delete(w.Rooms, path)
	}
}

// travelFatigueCost computes physical and mental fatigue cost for walking from oldRoom to dest.
func travelFatigueCost(p *Player, oldRoom, dest *Room) (phys int, ment int, isLongTrail bool) {
	phys = 5
	ment = 2

	kmStep := 0
	if dest != nil {
		if k, ok := dest.Props["km_per_room"].(int); ok && k > 0 {
			kmStep = k
		}
	}
	if kmStep == 0 && oldRoom != nil {
		if k, ok := oldRoom.Props["km_per_room"].(int); ok && k > 0 {
			kmStep = k
		}
	}

	if kmStep > 0 || (dest != nil && dest.Props["virtual_route"] != nil) || (oldRoom != nil && oldRoom.Props["virtual_route"] != nil) {
		if kmStep <= 0 {
			kmStep = 5
		}
		isLongTrail = true
		phys = 6 + kmStep*2 // 16 for 5 km route step (~128 steps unencumbered -> 3 rests for 490-room trail)
		ment = 5 + kmStep   // 10 for 5 km route step
	} else if (dest != nil && dest.Props["virtual_grid"] != nil) || (oldRoom != nil && oldRoom.Props["virtual_grid"] != nil) {
		isLongTrail = true
		phys = 14
		ment = 8
	}

	// Encumbrance penalty above 20% carry capacity
	if maxW := p.MaxCarryWeight(); maxW > 0 {
		loadPct := (p.CarryingWeight() * 100) / maxW
		if loadPct > 20 {
			phys += (phys * loadPct) / 100
		}
	}

	// Dehydration & hunger make marching harder
	if p.Thirst < 200 {
		phys += maxInt(4, phys/2)
		ment += 6
	}
	if p.Hunger < 200 {
		phys += maxInt(4, phys/2)
		ment += 4
	}

	// Navigating in darkness strains the mind
	if (oldRoom != nil && oldRoom.IsDark()) || (dest != nil && dest.IsDark()) {
		ment += 12
	}

	// Regional severe weather makes outdoor travel harder
	if isLongTrail && dest != nil && !dest.Inside && dest.WorldRef != nil {
		ws := dest.WorldRef.WeatherFor(domainCodeFromPath(dest.Path))
		phys += ws.ExtraPhys
		ment += ws.ExtraMent
	}
	return phys, ment, isLongTrail
}

// MovePlayerByCommand handles voluntary player movement with physical and mental fatigue checks.
func (w *World) MovePlayerByCommand(p *Player, targetRoomPath string, exitDir string) error {
	dest, err := w.GetOrLoadRoom(targetRoomPath)
	if err != nil {
		logrus.Errorf("Failed loading destination room %q: %v", targetRoomPath, err)
		p.Send("Nie możesz tam teraz pójść (droga wydaje się nieprzejezdna).")
		return err
	}

	physCost, mentCost, isLongTrail := travelFatigueCost(p, p.Room, dest)
	fem := p.Gender == "female"

	if p.PhysicalFatigue >= p.MaxPhysicalFatigue() || (p.PhysicalFatiguePct() >= 96 && p.PhysicalFatigue+physCost > p.MaxPhysicalFatigue()) {
		if fem {
			p.Send("Jesteś zbyt wyczerpana fizycznie, by zrobić choćby krok dalej. Musisz chwilę odpocząć.")
		} else {
			p.Send("Jesteś zbyt wyczerpany fizycznie, by zrobić choćby krok dalej. Musisz chwilę odpocząć.")
		}
		return nil
	}
	if p.MentalFatigue >= p.MaxMentalFatigue() || (p.MentalFatiguePct() >= 96 && p.MentalFatigue+mentCost > p.MaxMentalFatigue()) {
		if fem {
			p.Send("Jesteś zbyt wyczerpana psychicznie, by ruszyć dalej. Musisz się zatrzymać i zebrać myśli.")
		} else {
			p.Send("Jesteś zbyt wyczerpany psychicznie, by ruszyć dalej. Musisz się zatrzymać i zebrać myśli.")
		}
		return nil
	}

	if p.Resting || p.Meditating {
		p.Resting = false
		p.Meditating = false
		p.Send("Podnosisz się z miejsca i ruszasz w drogę.")
	}

	prevPhysPct := p.PhysicalFatiguePct()
	prevMentPct := p.MentalFatiguePct()

	prevRoom := p.Room
	if err := w.MovePlayer(p, targetRoomPath, exitDir, false); err != nil {
		return err
	}

	// Auto-follow for party members trailing this leader (snapshot slice to guard against mutations)
	if p.Party != nil && p.Party.Leader == p && prevRoom != nil && p.Room != prevRoom {
		members := append([]*Player(nil), p.Party.Members...)
		for _, m := range members {
			if m != p && m.Alive && m.FollowLeader && !m.InCombat && m.Room == prevRoom {
				m.Send(fmt.Sprintf("Podążasz za %s.", m.PlayerNameFor(p, pl.NAR, false)))
				_ = w.MovePlayerByCommand(m, targetRoomPath, exitDir)
			}
		}
	}

	p.AddFatigue(physCost, mentCost)
	if isLongTrail {
		thirstLoss := 1
		if dest != nil && !dest.Inside {
			thirstLoss += w.WeatherFor(domainCodeFromPath(dest.Path)).ExtraThirst
		}
		p.Thirst = maxInt(0, p.Thirst-thirstLoss)
		if p.PhysicalFatigue%2 == 0 {
			p.Hunger = maxInt(0, p.Hunger-1)
		}
	}

	newPhysPct := p.PhysicalFatiguePct()
	newMentPct := p.MentalFatiguePct()
	if prevPhysPct < 85 && newPhysPct >= 85 {
		p.Send("Nogi odmawiają ci już posłuszeństwa — za chwilę nie zrobisz ani kroku dalej bez odpoczynku.")
	} else if prevPhysPct < 68 && newPhysPct >= 68 {
		p.Send("Czujesz coraz cięższe zmęczenie w nogach — przydałaby się krótka przerwa.")
	}
	if prevMentPct < 85 && newMentPct >= 85 {
		p.Send("W głowie huczy ci od wyczerpania i monotonii — musisz złapać oddech i zebrać myśli.")
	} else if prevMentPct < 68 && newMentPct >= 68 {
		p.Send("Długi marsz i napięcie zaczynają wyraźnie ciążyć na twojej psychice.")
	}
	return nil
}

// MovePlayer moves a player to targetRoomPath, running OnLeave / OnEnter hooks and broadcasting movement.
func (w *World) MovePlayer(p *Player, targetRoomPath string, exitDir string, silent bool) error {
	dest, err := w.GetOrLoadRoom(targetRoomPath)
	if err != nil {
		logrus.Errorf("Failed loading destination room %q: %v", targetRoomPath, err)
		p.Send("Nie możesz tam teraz pójść (droga wydaje się nieprzejezdna).")
		return err
	}

	oldRoom := p.Room
	if oldRoom != nil {
		if oldRoom.VMObject != nil && oldRoom.VMObject.HasMethod("OnLeave") {
			ctx := w.newContext(p, oldRoom, nil, nil)
			_, _ = w.VM.Call(oldRoom.VMObject, "OnLeave", []vm.Value{vm.NewStringValue(dest.Path)}, ctx)
			// If OnLeave already moved or disconnected the player, stop here without clobbering state.
			if p.State == StateDisconnected || p.Room != oldRoom {
				w.pushGMCPRoomEntitiesToRoom(oldRoom)
				return nil
			}
		}
		oldRoom.RemovePlayer(p)
		if !silent {
			dirInfo, hasDir := LookupDirection(exitDir)
			oldRoom.BroadcastVisibleFor(func(viewer *Player) string {
				name := viewer.PlayerNameFor(p, pl.MIA, true)
				if hasDir {
					return fmt.Sprintf("%s odchodzi %s.", name, dirInfo.LeavePhrase)
				}
				if exitDir != "" {
					return fmt.Sprintf("%s odchodzi (%s).", name, exitDir)
				}
				return fmt.Sprintf("%s odchodzi.", name)
			}, p)
		}
	}

	// Stop combat and active counting when moving away
	w.clearCombat(p.Living)
	w.cancelCounting(p, true)

	dest.AddPlayer(p)
	if !silent {
		dirInfo, hasDir := LookupDirection(exitDir)
		dest.BroadcastVisibleFor(func(viewer *Player) string {
			name := viewer.PlayerNameFor(p, pl.MIA, true)
			if hasDir {
				return fmt.Sprintf("%s przychodzi %s.", name, dirInfo.EnterPhrase)
			}
			return fmt.Sprintf("%s przychodzi tutaj.", name)
		}, p)
	}

	// Run destination room OnEnter hook (e.g. magazyn ejecting non-wizards, poczta checking mail)
	if dest.VMObject != nil && dest.VMObject.HasMethod("OnEnter") {
		ctx := w.newContext(p, dest, nil, nil)
		if _, err := w.VM.Call(dest.VMObject, "OnEnter", nil, ctx); err != nil {
			logrus.Errorf("Room %q OnEnter error: %v", dest.Path, err)
		}
	}

	if oldRoom != nil && oldRoom != p.Room {
		w.pushGMCPRoomEntitiesToRoom(oldRoom)
	}

	// If OnEnter moved the player elsewhere (like magazyn -> warsztat), don't show magazyn's description.
	if p.Room == dest {
		p.Send(dest.FormatForPlayer(p))
		if dest.PostOffice {
			w.notifyPlayerMail(p)
		}
		w.pushGMCPCharInfo(p, false)
		w.pushGMCPRoom(p, true)
		w.pushGMCPCharStatus(p, false)
		w.pushGMCPCharVitals(p, false)
		w.pushGMCPWorldTime(p, false)
		w.pushGMCPRoomEntitiesToRoom(dest)
		w.checkAggressiveNPCs(dest, p)
	}
	return nil
}

// AttachSession hooks a new TCP/Telnet client connection to the World.
func (w *World) AttachSession(inCh, outCh chan string) {
	w.AttachSessionWithGMCP(inCh, outCh, nil, nil)
}

// AttachSessionWithGMCP hooks a TCP/Telnet client connection with optional GMCP channels to the World.
func (w *World) AttachSessionWithGMCP(inCh, outCh chan string, gmcpIn, gmcpOut chan GMCPMessage) {
	p := NewPlayerSession(w, inCh, outCh)
	p.gmcpOutCh = gmcpOut
	w.VM.Submit(func(_ *vm.VirtualMachine) {
		banner := []string{
			"============================================================",
			"                           GoMud",
			"============================================================",
		}
		if w.Config != nil && len(w.Config.LoginBanner) > 0 {
			banner = w.Config.LoginBanner
		}
		for _, line := range banner {
			p.Send(line)
		}
		p.Send("Podaj imię postaci (nowe lub istniejące):")
	})

	if gmcpIn != nil {
		go func() {
			for msg := range gmcpIn {
				m := msg
				w.VM.Submit(func(_ *vm.VirtualMachine) {
					w.handleGMCPInput(p, m)
				})
			}
		}()
	}

	go func() {
		for line := range inCh {
			l := line
			w.VM.Submit(func(_ *vm.VirtualMachine) {
				w.handlePlayerInput(p, l)
			})
		}
		w.VM.Submit(func(_ *vm.VirtualMachine) {
			w.handlePlayerDisconnect(p)
		})
	}()
}

func (w *World) handlePlayerDisconnect(p *Player) {
	if p == nil || p.State == StateDisconnected {
		return
	}
	p.SetEcho(true)
	p.ChargenObj = nil
	p.ChargenIsMigration = false
	p.PendingLoginRoom = ""
	p.ReportDraft = nil
	w.releasePendingLogin(p)
	wasPlaying := p.State >= StatePlaying && p.Username != ""
	p.State = StateDisconnected
	if wasPlaying {
		w.clearCombat(p.Living)
		if p.Party != nil {
			w.cmdPartyLeave(p)
		}
		_ = w.SavePlayer(p)
		if p.Room != nil {
			oldRoom := p.Room
			discTpl := "%s opuszcza świat gry."
			if w.Config != nil && w.Config.DisconnectMsg != "" {
				discTpl = w.Config.DisconnectMsg
			}
			oldRoom.BroadcastVisibleFor(func(viewer *Player) string {
				return safeFmtString(discTpl, viewer.PlayerNameFor(p, pl.MIA, true))
			}, p)
			oldRoom.RemovePlayer(p)
			w.pushGMCPRoomEntitiesToRoom(oldRoom)
		}
		key := strings.ToLower(p.Username)
		if w.Players[key] == p {
			delete(w.Players, key)
		}
	}
	p.Disconnect()
}

// Tick runs once per second on the VM goroutine: combat rounds, NPC AI, light burn, regen, decay, room resets.
func (w *World) Tick() {
	w.tickCount++
	w.resetTick++

	// 1. Light sources burn down & world clock / weather
	w.tickLightSources()
	w.tickClockAndWeather()

	// 1b. Scheduled transports & merchant shipping crates
	w.tickTransports()
	w.tickShippingCrates()

	// 1c. Timed item counting ('policz')
	w.tickCounting()

	// 2. Combat rounds, fatigue recovery, and live admin CLI queue every 2 seconds
	if w.tickCount%2 == 0 {
		w.tickCombat()
		w.tickFatigue()
		w.tickAdminQueue()
	}

	// 3. NPC ambient chat / combat chat / acts
	w.tickNPCAI()

	// 4. Living hunger/thirst/intoxication decay & natural HP regen every 10 seconds
	if w.tickCount%10 == 0 {
		w.tickNeedsAndRegen()
	}

	// 5. Corpse decay
	w.tickCorpses()

	// 5b. Slow replenishment of forage/scavenge nodes every 90 seconds
	if w.tickCount%90 == 0 {
		w.tickForage()
	}

	// 6. Periodic auto-save every 120 seconds
	if w.tickCount%120 == 0 {
		for _, p := range w.Players {
			_ = w.SavePlayer(p)
		}
	}

	// 7. Room resets
	if w.resetTick >= w.ResetInterval {
		w.resetTick = 0
		w.ResetAllRooms()
	}
}

func (w *World) tickLightSources() {
	var tickItem func(it *Item, notify func(string), seen map[*Item]bool)
	tickItem = func(it *Item, notify func(string), seen map[*Item]bool) {
		if it == nil || seen[it] {
			return
		}
		seen[it] = true
		if it.IsLight && it.Lit && it.BurnSecondsLeft > 0 {
			it.BurnSecondsLeft--
			if it.BurnSecondsLeft == 60 {
				notify(fmt.Sprintf("%s zaczyna migotać — wkrótce się wypali.", it.Desc.CapShort(pl.MIA)))
			} else if it.BurnSecondsLeft <= 0 {
				it.Lit = false
				notify(fmt.Sprintf("%s dopala się i gaśnie.", it.Desc.CapShort(pl.MIA)))
			}
		}
		for _, child := range it.Items {
			tickItem(child, notify, seen)
		}
	}

	seen := make(map[*Item]bool)
	for _, r := range w.Rooms {
		roomNotify := func(msg string) { r.Broadcast(msg) }
		for _, it := range r.Items {
			tickItem(it, roomNotify, seen)
		}
		for _, p := range r.Players {
			playerNotify := func(msg string) {
				p.Send(msg)
				if r.IsDark() {
					r.Broadcast("Wokół zapada nieprzenikniona ciemność.", p)
				}
			}
			for _, it := range p.Inventory {
				tickItem(it, playerNotify, seen)
			}
		}
		for _, n := range r.NPCs {
			for _, it := range n.Inventory {
				tickItem(it, roomNotify, seen)
			}
		}
	}
}

func (w *World) tickFatigue() {
	for _, p := range w.Players {
		if !p.Alive {
			continue
		}

		ml := p.magicLabels()
		// Tick down temporary arcane buffs even during combat
		if p.WardTicks > 0 {
			p.WardTicks--
			if p.WardTicks == 0 {
				p.WardPower = 0
				p.Send(ml.WardFadeMsg)
			}
		}
		if p.ArcaneLightTicks > 0 {
			p.ArcaneLightTicks--
			if p.ArcaneLightTicks == 0 {
				p.Send(ml.LightFadeMsg)
				if p.Room != nil && p.Room.IsDark() {
					p.Room.Broadcast("Wokół zapada nieprzenikniona ciemność.", p)
				}
			}
		}

		if p.InCombat {
			continue
		}
		if p.MaxMana <= 0 {
			p.MaxMana = p.ComputeMaxMana()
		}
		if p.PhysicalFatigue == 0 && p.MentalFatigue == 0 && p.SanityLoss == 0 && p.Mana >= p.MaxMana && p.Paradox == 0 {
			continue
		}

		physRec := 6
		mentRec := 6
		if p.Resting {
			physRec = 22
			mentRec = 22
			if p.Room != nil && (p.Room.Inside || p.Room.Pub != nil || p.Room.Vehicle != nil) {
				physRec += 8
				mentRec += 8
			}
		}
		if p.Hunger > 400 && p.Thirst > 400 {
			physRec += 4
			mentRec += 4
		}
		if p.Hunger < 150 || p.Thirst < 150 {
			physRec = maxInt(2, physRec/2)
			mentRec = maxInt(2, mentRec/2)
		}

		p.RecoverFatigue(physRec, mentRec)
		if p.SanityLoss > 0 && p.Resting && p.Room != nil && (p.Room.Sanctuary || p.Room.Inside || p.Room.Pub != nil) {
			sanRec := 6
			if p.Room.Sanctuary {
				sanRec = 36
			} else if p.Room.Pub != nil {
				sanRec = 14
			}
			p.RecoverSanity(sanRec)
		}

		// Mana recovery & Paradox calming (boosted by Meditating and Ether Nodes)
		nodePow := 0
		if p.Room != nil {
			nodePow = p.Room.NodePower
		}
		manaRec := 3
		paradoxDec := 3
		if p.Meditating {
			manaRec = 14
			paradoxDec = 18
		} else if p.Resting {
			manaRec = 8
			paradoxDec = 10
		}
		if nodePow > 0 {
			manaRec += nodePow * 10
			paradoxDec += nodePow * 10
		}
		if p.Mana < p.MaxMana {
			p.RecoverMana(manaRec)
		}
		if p.Paradox > 0 {
			p.ReduceParadox(paradoxDec)
		}

		w.pushGMCPCharVitals(p, false)
		if p.Resting && p.PhysicalFatigue == 0 && p.MentalFatigue == 0 && (!p.Meditating || (p.Mana >= p.MaxMana && p.Paradox == 0)) && !p.RestedNotified {
			p.RestedNotified = true
			if p.Meditating {
				p.Send(ml.MeditateFullMsg)
			} else if p.Gender == "female" {
				p.Send("Czujesz, że w pełni odzyskałaś siły i jasność umysłu.")
			} else {
				p.Send("Czujesz, że w pełni odzyskałeś siły i jasność umysłu.")
			}
		}
	}
}

func (w *World) tickNeedsAndRegen() {
	for _, p := range w.Players {
		if !p.Alive {
			continue
		}
		if p.Hunger > 0 {
			p.Hunger--
		}
		if p.Thirst > 0 {
			p.Thirst--
		}
		if p.Intox > 0 {
			p.Intox -= 2
			if p.Intox < 0 {
				p.Intox = 0
			}
		}
		if !p.InCombat && p.HP < p.MaxHP {
			heal := 2
			if p.Hunger > 400 && p.Thirst > 400 {
				heal = 5
			}
			p.HP += heal
			if p.HP > p.MaxHP {
				p.HP = p.MaxHP
			}
		}
		if !p.InCombat && p.SanityLoss > 0 && p.Room != nil && (p.Room.Sanctuary || p.Room.Inside || p.Room.Pub != nil) {
			if p.Room.Sanctuary {
				p.RecoverSanity(15)
			} else {
				p.RecoverSanity(4)
			}
		}
		if !p.InCombat && p.SanityLoss >= 350 && p.Room != nil && !p.Room.Sanctuary && p.Room.Pub == nil {
			if msg := w.maybeSanityHallucination(p); msg != "" {
				p.Send(msg)
			}
		}
		if !p.InCombat && p.Resting && w.Config != nil {
			for _, dc := range w.Config.Domains {
				if dc.AlertFlag != "" && dc.AlertDecayOnRest && p.GetFlag(dc.AlertFlag) > 0 {
					p.IncFlag(dc.AlertFlag, -1)
				}
			}
		}
		w.pushGMCPCharVitals(p, false)
	}
	for _, r := range w.Rooms {
		for _, n := range r.NPCs {
			if n.Alive && !n.InCombat && n.HP < n.MaxHP {
				n.HP += 3
				if n.HP > n.MaxHP {
					n.HP = n.MaxHP
				}
			}
		}
	}
}

var defaultMildHallucinations = []string{
	"Kątem oka dostrzegasz ruch w cieniu, lecz gdy odwracasz głowę, niczego tam nie ma.",
	"Przez chwilę wydaje ci się, że ktoś wyszeptał twoje imię tuż za plecami.",
	"Zimny dreszcz przebiega ci po karku — masz nieodparte wrażenie, że ktoś cię obserwuje.",
}

var defaultSevereHallucinations = []string{
	"Krawędzie otoczenia wydają się lekko kołysać, a oddech grzęźnie ci w gardle.",
	"Z głębi cienia dobiega stłumiony szept, aż mimowolnie zaciskasz dłonie na uszach.",
	"Serce bije ci jak szalone — masz wrażenie, że cienie wokół poruszają się własnym życiem.",
}

func (w *World) maybeSanityHallucination(p *Player) string {
	if p == nil || p.SanityLoss < 350 {
		return ""
	}
	chance := 12
	severe := false
	if p.SanityLoss >= 600 {
		chance = 22
		severe = true
	}
	if rand.Intn(100) >= chance {
		return ""
	}
	dom := ""
	if p.Room != nil {
		dom = domainCodeFromPath(p.Room.Path)
	}
	var pool []string
	if w != nil && w.Config != nil {
		pool = w.Config.HallucinationsFor(dom, severe)
	}
	if len(pool) == 0 {
		if severe {
			pool = defaultSevereHallucinations
		} else {
			pool = defaultMildHallucinations
		}
	}
	return pool[rand.Intn(len(pool))]
}

func (w *World) tickCorpses() {
	for _, r := range w.Rooms {
		kept := r.Items[:0]
		for _, it := range r.Items {
			if it.IsCorpse {
				it.DecaySeconds--
				if it.DecaySeconds <= 0 {
					continue
				}
			}
			kept = append(kept, it)
		}
		r.Items = kept
	}
}
