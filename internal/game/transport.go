package game

import (
	"fmt"
	"goMud/internal/pl"
	"goMud/internal/vm"
	"strings"

	"github.com/sirupsen/logrus"
)

type TransportLeg struct {
	RoomPath      string
	IsStop        bool
	StopLabel     string
	DwellSeconds  int
	TravelSeconds int
	RoomsPerStep  int    // how many legs to advance per travel tick (default 1)
	Biome         string // optional biome label (populated from VirtualRoute)
	WindowView    string // optional natural Polish view-out-the-window sentence for this biome
	Km            int    // optional kilometer marker (populated from VirtualRoute)
	IsLandmark    bool   // true for hand-crafted landmark rooms along a VirtualRoute
}

// Transport represents a scheduled moving vehicle (e.g. stagecoach, riverboat)
// with an interior CabinRoom and a route of stops and intermediate waypoints.
type Transport struct {
	ScriptPath   string
	VMObject     *vm.Object
	Desc         *pl.Descriptor
	ExteriorDesc string
	DriverTitle       string
	ArriveMsg         string // optional arrival broadcast with %s for vehicle MIA
	DepartRoomMsg     string // optional stop-room departure broadcast (%s driver, %s vehicle MIA)
	DepartCabinMsg    string // optional cabin departure broadcast (%s driver, %s vehicle MIA)
	PassByMsg         string // optional waypoint pass-by broadcast (%s vehicle MIA)
	TravelAmbientMsg  string // optional periodic cabin travel line
	StopCabinMsg      string // optional cabin stop announcement (%s cap vehicle, %s driver, %s stop label)
	WindowFallbackMsg string // optional fallback when exterior room fails to load
	CabinRoom         *Room
	Fare         int
	Currency     string // primary currency system ID (defaults to world default currency)
	AltCurrency  string // optional alternative accepted currency system ID
	AltFare      int    // fare in AltCurrency
	Mode         string // "pingpong" (default) or "loop"

	Route              []TransportLeg
	CurrentIdx         int
	Direction          int // +1 forward, -1 backward (pingpong)
	Docked             bool
	Timer              int
	Warned             bool
	lastAnnouncedBiome string
	lastAnnouncedKm    int
}

func NewTransport(scriptPath string, vmObj *vm.Object) *Transport {
	cabin := NewRoom(scriptPath, vmObj)
	cabin.Inside = true
	cabin.BaseLight = 1
	tr := &Transport{
		ScriptPath:  scriptPath,
		VMObject:    vmObj,
		Desc:        pl.NewDescriptor(),
		DriverTitle: "Woźnica",
		CabinRoom:   cabin,
		Mode:        "pingpong",
		Direction:   1,
	}
	cabin.Vehicle = tr
	return tr
}

func (tr *Transport) CurrentLeg() *TransportLeg {
	if len(tr.Route) == 0 || tr.CurrentIdx < 0 || tr.CurrentIdx >= len(tr.Route) {
		return nil
	}
	return &tr.Route[tr.CurrentIdx]
}

func (tr *Transport) CurrentRoomPath() string {
	if leg := tr.CurrentLeg(); leg != nil {
		return leg.RoomPath
	}
	return ""
}

func (tr *Transport) ServesRoom(roomPath string) bool {
	for _, leg := range tr.Route {
		if leg.IsStop && leg.RoomPath == roomPath {
			return true
		}
	}
	return false
}

func (tr *Transport) NearestStopRoomPath() string {
	if len(tr.Route) == 0 {
		return ""
	}
	if tr.Route[tr.CurrentIdx].IsStop {
		return tr.Route[tr.CurrentIdx].RoomPath
	}
	if next := tr.NextStopLeg(); next != nil {
		return next.RoomPath
	}
	for _, leg := range tr.Route {
		if leg.IsStop {
			return leg.RoomPath
		}
	}
	return tr.Route[0].RoomPath
}

func (tr *Transport) nextIndexAndDir(idx, dir int) (int, int) {
	n := len(tr.Route)
	if n <= 1 {
		return 0, 1
	}
	if tr.Mode == "loop" {
		return (idx + 1) % n, 1
	}
	next := idx + dir
	if next >= n {
		return n - 2, -1
	}
	if next < 0 {
		return 1, 1
	}
	return next, dir
}

func (tr *Transport) NextStopLeg() *TransportLeg {
	if len(tr.Route) <= 1 {
		return tr.CurrentLeg()
	}
	idx, dir := tr.CurrentIdx, tr.Direction
	for step := 0; step < len(tr.Route)*2; step++ {
		idx, dir = tr.nextIndexAndDir(idx, dir)
		if tr.Route[idx].IsStop {
			return &tr.Route[idx]
		}
	}
	return tr.CurrentLeg()
}

// EstimatedSecondsToNextStop estimates remaining travel seconds from the current leg to the next stop.
func (tr *Transport) EstimatedSecondsToNextStop() int {
	if len(tr.Route) <= 1 {
		return 0
	}
	total := 0
	if !tr.Docked && tr.Timer > 0 {
		total += tr.Timer
	}
	idx, dir := tr.CurrentIdx, tr.Direction
	// Simulate stepping to the next stop
	for guard := 0; guard < len(tr.Route)*2; guard++ {
		leg := tr.Route[idx]
		stepSize := leg.RoomsPerStep
		if stepSize <= 0 {
			stepSize = 1
		}
		reachedStop := false
		for s := 0; s < stepSize; s++ {
			idx, dir = tr.nextIndexAndDir(idx, dir)
			if tr.Route[idx].IsStop {
				reachedStop = true
				break
			}
		}
		if reachedStop {
			break
		}
		t := tr.Route[idx].TravelSeconds
		if t <= 0 {
			t = 1
		}
		total += t
	}
	return total
}

func formatDurationPL(sec int) string {
	switch {
	case sec <= 6:
		return "lada chwila"
	case sec <= 20:
		return "już niedługo"
	case sec <= 60:
		return "niebawem"
	case sec <= 150:
		return "jeszcze spory kawał drogi"
	default:
		return "jeszcze długa droga"
	}
}

func formatDwellPL(sec int) string {
	switch {
	case sec <= 6:
		return "odjazd lada chwila"
	case sec <= 15:
		return "odjazd niebawem"
	default:
		return "trwa postój"
	}
}

func (tr *Transport) effectiveCurrency(reg *CurrencyRegistry) string {
	if tr.Currency == "" {
		return reg.DefaultSystemID()
	}
	return reg.NormalizeSystemID(tr.Currency)
}

func (tr *Transport) FormatSchedule(w *World) string {
	reg := activeCurrencies(w)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("=== Rozkład jazdy: %s ===\n", tr.Desc.CapShort(pl.MIA)))
	if tr.Fare > 0 {
		fareStr := reg.FormatExactCurrency(tr.effectiveCurrency(reg), tr.Fare, pl.MIA)
		if tr.AltCurrency != "" && tr.AltFare > 0 {
			fareStr += " lub " + reg.FormatExactCurrency(tr.AltCurrency, tr.AltFare, pl.MIA)
		}
		b.WriteString(fmt.Sprintf("Cena przejazdu: %s (płatne przy wsiadaniu)\n", fareStr))
	} else {
		b.WriteString("Cena przejazdu: bezpłatny\n")
	}
	b.WriteString("Przystanki:\n")
	stopNum := 0
	for i, leg := range tr.Route {
		if !leg.IsStop {
			continue
		}
		stopNum++
		marker := "  "
		if tr.Docked && i == tr.CurrentIdx {
			marker = "->"
		}
		label := leg.StopLabel
		if label == "" {
			label = leg.RoomPath
		}
		b.WriteString(fmt.Sprintf(" %s %d. %s\n", marker, stopNum, label))
	}

	cur := tr.CurrentLeg()
	next := tr.NextStopLeg()
	if cur != nil {
		nextLabel := ""
		if next != nil {
			nextLabel = next.StopLabel
		}
		if tr.Docked {
			b.WriteString(fmt.Sprintf("Status: stoi na przystanku %s (%s, kierunek: %s).",
				cur.StopLabel, formatDwellPL(tr.Timer), nextLabel))
		} else {
			locName := cur.RoomPath
			if cur.Biome != "" {
				locName = cur.Biome
			} else if r, ok := w.Rooms[cur.RoomPath]; ok && r.Short != "" {
				locName = r.Short
			}
			eta := tr.EstimatedSecondsToNextStop()
			b.WriteString(fmt.Sprintf("Status: w trasie (%s) -> kierunek: %s (%s).",
				locName, nextLabel, formatDurationPL(eta)))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// RegisterTransport loads a transport GMSL script, runs Init(), docks it at its first stop, and registers it with World.
func (w *World) RegisterTransport(scriptPath string) (*Transport, error) {
	clean := strings.TrimSuffix(strings.Trim(strings.TrimSpace(scriptPath), "/"), ".gms")
	for _, existing := range w.Transports {
		if existing.ScriptPath == clean {
			return existing, nil
		}
	}

	obj, err := w.VM.NewObjectFromPath(w.MudlibPath, clean)
	if err != nil {
		return nil, fmt.Errorf("failed to load transport %q: %w", clean, err)
	}

	tr := NewTransport(clean, obj)
	obj.SetNative(tr)

	ctx := w.newContextWithTransport(nil, tr.CabinRoom, nil, nil, tr)
	if obj.HasMethod("Init") {
		if _, err := w.VM.Call(obj, "Init", nil, ctx); err != nil {
			return nil, fmt.Errorf("transport %q Init failed: %w", clean, err)
		}
	}
	if len(tr.Route) == 0 {
		return nil, fmt.Errorf("transport %q has an empty route", clean)
	}

	tr.CurrentIdx = 0
	tr.Direction = 1
	tr.Docked = tr.Route[0].IsStop
	if tr.Docked {
		tr.Timer = tr.Route[0].DwellSeconds
		if tr.Timer <= 0 {
			tr.Timer = 15
		}
		if r, err := w.GetOrLoadRoom(tr.Route[0].RoomPath); err == nil {
			r.AddDockedTransport(tr)
		}
	} else {
		tr.Timer = tr.Route[0].TravelSeconds
		if tr.Timer <= 0 {
			tr.Timer = 1
		}
	}

	w.Transports = append(w.Transports, tr)
	return tr, nil
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func (w *World) tickTransports() {
	for _, tr := range w.Transports {
		if len(tr.Route) < 2 {
			continue
		}
		tr.Timer--

		if tr.Docked {
			if tr.Timer == 5 && !tr.Warned {
				tr.Warned = true
				next := tr.NextStopLeg()
				destName := "dalszą drogę"
				if next != nil && next.StopLabel != "" {
					destName = next.StopLabel
				}
				warn := fmt.Sprintf("%s krzyczy: „Za chwilę ruszamy — kierunek %s! Wsiadać, kto jedzie!”", tr.DriverTitle, destName)
				tr.CabinRoom.Broadcast(warn)
				if r, ok := w.Rooms[tr.CurrentRoomPath()]; ok {
					r.Broadcast(warn)
				}
			}
			if tr.Timer > 0 {
				continue
			}

			// Depart from stop
			curLeg := tr.CurrentLeg()
			departRoomTpl := tr.DepartRoomMsg
			if departRoomTpl == "" {
				departRoomTpl = "%s daje znak do odjazdu i %s rusza w dalszą drogę."
			}
			departCabinTpl := tr.DepartCabinMsg
			if departCabinTpl == "" {
				departCabinTpl = "%s daje sygnał i %s rusza w drogę."
			}
			if r, ok := w.Rooms[curLeg.RoomPath]; ok {
				r.RemoveDockedTransport(tr)
				r.Broadcast(safeFmtString(departRoomTpl,
					tr.DriverTitle, tr.Desc.ShortForm(pl.MIA, false)))
			}
			tr.CabinRoom.Broadcast(safeFmtString(departCabinTpl,
				tr.DriverTitle, tr.Desc.ShortForm(pl.MIA, false)))

			tr.Docked = false
			tr.Warned = false
			tr.lastAnnouncedBiome = ""
			tr.lastAnnouncedKm = curLeg.Km
			travel := curLeg.TravelSeconds
			if travel <= 0 {
				travel = 1
			}
			tr.Timer = travel
			continue
		}

		// Currently moving between legs
		if tr.Timer > 0 {
			continue
		}

		curLeg := tr.CurrentLeg()
		stepSize := curLeg.RoomsPerStep
		if stepSize <= 0 {
			stepSize = 1
		}

		var finalLeg *TransportLeg
		var landmarkLeg *TransportLeg
		reachedStop := false

		for s := 0; s < stepSize; s++ {
			nextIdx, nextDir := tr.nextIndexAndDir(tr.CurrentIdx, tr.Direction)
			tr.CurrentIdx = nextIdx
			tr.Direction = nextDir
			leg := tr.CurrentLeg()
			finalLeg = leg

			if leg.IsStop {
				reachedStop = true
				break
			}
			if leg.IsLandmark {
				landmarkLeg = leg
			}
			// Notify pedestrians currently standing in any loaded waypoint room the vehicle passes through.
			if loadedRoom, ok := w.Rooms[leg.RoomPath]; ok && len(loadedRoom.Players) > 0 {
				passTpl := tr.PassByMsg
				if passTpl == "" {
					passTpl = "Przejeżdża tędy %s."
				}
				loadedRoom.Broadcast(safeFmtString(passTpl,
					tr.Desc.ShortForm(pl.MIA, false)))
			}
		}

		if finalLeg == nil {
			tr.Timer = 1
			continue
		}

		if reachedStop {
			roomObj, err := w.GetOrLoadRoom(finalLeg.RoomPath)
			if err != nil {
				logrus.Errorf("Transport %q failed loading stop room %q: %v", tr.ScriptPath, finalLeg.RoomPath, err)
				tr.Timer = 2
				continue
			}
			tr.Docked = true
			tr.Warned = false
			tr.lastAnnouncedBiome = ""
			tr.lastAnnouncedKm = finalLeg.Km
			dwell := finalLeg.DwellSeconds
			if dwell <= 0 {
				dwell = 15
			}
			tr.Timer = dwell
			if tr.Mode != "loop" {
				if tr.CurrentIdx == len(tr.Route)-1 {
					tr.Direction = -1
				} else if tr.CurrentIdx == 0 {
					tr.Direction = 1
				}
			}
			roomObj.AddDockedTransport(tr)
			arriveTpl := tr.ArriveMsg
			if arriveTpl == "" && w.Config != nil {
				arriveTpl = w.Config.DefaultArriveMsg
			}
			if arriveTpl == "" {
				arriveTpl = "Na przystanek wjeżdża %s i zatrzymuje się."
			}
			roomObj.Broadcast(safeFmtString(arriveTpl, tr.Desc.ShortForm(pl.MIA, false)))
			stopCabinTpl := tr.StopCabinMsg
			if stopCabinTpl == "" {
				stopCabinTpl = "%s zatrzymuje się. %s woła: „%s! Można wysiadać!”"
			}
			tr.CabinRoom.Broadcast(safeFmtString(stopCabinTpl,
				tr.Desc.CapShort(pl.MIA), tr.DriverTitle, finalLeg.StopLabel))
			continue
		}

		// Cabin scenic announcements (smart throttling for long virtual routes, immediate for short manual routes)
		if len(tr.CabinRoom.Players) > 0 {
			if finalLeg.Km == 0 {
				// Short manual waypoint
				if roomObj, err := w.GetOrLoadRoom(finalLeg.RoomPath); err == nil {
					tr.CabinRoom.Broadcast(fmt.Sprintf("Za oknem przesuwa się %s.", roomObj.Short))
				}
			} else if landmarkLeg != nil {
				if roomObj, err := w.GetOrLoadRoom(landmarkLeg.RoomPath); err == nil {
					tr.CabinRoom.Broadcast(fmt.Sprintf("Za oknem mija powoli %s.", roomObj.Short))
				}
				tr.lastAnnouncedBiome = landmarkLeg.Biome
				tr.lastAnnouncedKm = landmarkLeg.Km
			} else if finalLeg.Biome != "" && finalLeg.Biome != tr.lastAnnouncedBiome {
				if finalLeg.WindowView != "" {
					tr.CabinRoom.Broadcast(finalLeg.WindowView)
				} else {
					tr.CabinRoom.Broadcast(fmt.Sprintf("Za oknem widać %s.", finalLeg.Biome))
				}
				tr.lastAnnouncedBiome = finalLeg.Biome
				tr.lastAnnouncedKm = finalLeg.Km
			} else if absInt(finalLeg.Km-tr.lastAnnouncedKm) >= 250 {
				ambMsg := tr.TravelAmbientMsg
				if ambMsg == "" {
					ambMsg = "Podróż mija spokojnie, a za oknem wciąż ciągnie się ten sam krajobraz."
				}
				tr.CabinRoom.Broadcast(ambMsg)
				tr.lastAnnouncedKm = finalLeg.Km
			}
		}

		travel := finalLeg.TravelSeconds
		if travel <= 0 {
			travel = 1
		}
		tr.Timer = travel
	}
}

func (w *World) cmdBoard(p *Player, args string) {
	if p.Room == nil {
		return
	}
	if p.Room.Vehicle != nil {
		p.Send("Już znajdujesz się w pojeździe.")
		return
	}
	if p.InCombat {
		p.Send("Nie możesz wsiąść do pojazdu podczas walki!")
		return
	}
	if len(p.Room.DockedTransports) == 0 {
		p.Send("Nie stoi tu obecnie żaden pojazd, do którego mógłbyś wsiąść.")
		return
	}

	clean := strings.TrimSpace(args)
	fields := strings.Fields(clean)
	if len(fields) > 0 && pl.Normalize(fields[0]) == "do" {
		clean = strings.Join(fields[1:], " ")
	}

	var chosen *Transport
	if clean == "" {
		chosen = p.Room.DockedTransports[0]
	} else {
		tr, ok := pl.MatchFromList(p.Room.DockedTransports, func(t *Transport) *pl.Descriptor { return t.Desc }, clean)
		if !ok {
			p.Send("Nie stoi tu taki pojazd.")
			return
		}
		chosen = tr
	}

	if !chosen.Docked {
		p.Send("Pojazd właśnie odjeżdża — nie zdążyłeś wsiąść!")
		return
	}
	if chosen.Fare > 0 {
		reg := activeCurrencies(w)
		cur := chosen.effectiveCurrency(reg)
		paidCur := ""
		paidAmt := 0
		if p.GetCurrency(cur) >= chosen.Fare {
			p.SpendCurrency(cur, chosen.Fare)
			paidCur = cur
			paidAmt = chosen.Fare
		} else if chosen.AltCurrency != "" && chosen.AltFare > 0 && p.GetCurrency(chosen.AltCurrency) >= chosen.AltFare {
			p.SpendCurrency(chosen.AltCurrency, chosen.AltFare)
			paidCur = chosen.AltCurrency
			paidAmt = chosen.AltFare
		}
		if paidCur == "" {
			fareDesc := reg.FormatExactCurrency(cur, chosen.Fare, pl.BIE)
			if chosen.AltCurrency != "" && chosen.AltFare > 0 {
				fareDesc += " lub " + reg.FormatExactCurrency(chosen.AltCurrency, chosen.AltFare, pl.BIE)
			}
			p.Send(fmt.Sprintf("%s kręci głową: „Przejazd kosztuje %s — nie masz tyle przy sobie.”",
				chosen.DriverTitle, fareDesc))
			return
		}
		p.Send(fmt.Sprintf("Płacisz %s za przejazd i wsiadasz do %s.",
			reg.FormatExactCurrency(paidCur, paidAmt, pl.BIE), chosen.Desc.ShortForm(pl.DOP, false)))
	} else {
		p.Send(fmt.Sprintf("Wsiadasz do %s.", chosen.Desc.ShortForm(pl.DOP, false)))
	}

	p.Resting = false
	p.Meditating = false
	w.cancelCounting(p, true)
	oldRoom := p.Room
	oldRoom.RemovePlayer(p)
	oldRoom.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s wsiada do %s.", viewer.PlayerNameFor(p, pl.MIA, true), chosen.Desc.ShortForm(pl.DOP, false))
	}, p)

	chosen.CabinRoom.AddPlayer(p)
	chosen.CabinRoom.BroadcastFor(func(viewer *Player) string {
		return fmt.Sprintf("%s wsiada do wnętrza pojazdu i zajmuje miejsce.", viewer.PlayerNameFor(p, pl.MIA, true))
	}, p)
	p.Send(chosen.CabinRoom.FormatForPlayer(p))
	w.pushGMCPRoom(p, true)
	w.pushGMCPCharMoney(p, false)
	w.pushGMCPCharStatus(p, false)
	w.pushGMCPTransport(p, chosen, true)
	w.pushGMCPRoomEntitiesToRoom(oldRoom)
	w.pushGMCPRoomEntitiesToRoom(chosen.CabinRoom)
}

func (w *World) cmdDisembark(p *Player, _ string) {
	if p.Room == nil || p.Room.Vehicle == nil {
		p.Send("Nie znajdujesz się w żadnym pojeździe.")
		return
	}
	tr := p.Room.Vehicle
	if !tr.Docked {
		p.Send("Nie możesz wysiąść w pełnym pędzie! Poczekaj, aż pojazd zatrzyma się na przystanku.")
		return
	}
	stopPath := tr.CurrentRoomPath()
	dest, err := w.GetOrLoadRoom(stopPath)
	if err != nil {
		p.Send("Drzwiczki się zacięły — spróbuj za chwilę.")
		return
	}

	p.Resting = false
	p.Meditating = false
	w.cancelCounting(p, true)
	tr.CabinRoom.RemovePlayer(p)
	tr.CabinRoom.BroadcastFor(func(viewer *Player) string {
		return fmt.Sprintf("%s wysiada z pojazdu.", viewer.PlayerNameFor(p, pl.MIA, true))
	}, p)

	dest.AddPlayer(p)
	p.Send(fmt.Sprintf("Wysiadasz z %s.", tr.Desc.ShortForm(pl.DOP, false)))
	dest.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s wysiada z %s.", viewer.PlayerNameFor(p, pl.MIA, true), tr.Desc.ShortForm(pl.DOP, false))
	}, p)
	if dest.VMObject != nil && dest.VMObject.HasMethod("OnEnter") {
		ctx := w.newContext(p, dest, nil, nil)
		if _, err := w.VM.Call(dest.VMObject, "OnEnter", nil, ctx); err != nil {
			logrus.Errorf("Room %q OnEnter error: %v", dest.Path, err)
		}
	}
	w.pushGMCPRoomEntitiesToRoom(tr.CabinRoom)
	if p.Room == dest {
		p.Send(dest.FormatForPlayer(p))
		if dest.PostOffice {
			w.notifyPlayerMail(p)
		}
		w.pushGMCPCharInfo(p, false)
		w.pushGMCPRoom(p, true)
		w.pushGMCPCharStatus(p, false)
		w.pushGMCPWorldTime(p, false)
		w.pushGMCPRoomEntitiesToRoom(dest)
		w.checkAggressiveNPCs(dest, p)
	}
}

func (w *World) cmdLookOutside(p *Player) {
	if p.Room == nil || p.Room.Vehicle == nil {
		p.Send("Nie jedziesz żadnym pojazdem.")
		return
	}
	tr := p.Room.Vehicle
	curPath := tr.CurrentRoomPath()
	extRoom, err := w.GetOrLoadRoom(curPath)
	if err != nil {
		fallback := tr.WindowFallbackMsg
		if fallback == "" {
			fallback = "Za oknem widać jedynie rozmyty krajobraz."
		}
		p.Send(fallback)
		return
	}
	var b strings.Builder
	b.WriteString("Wyglądasz na zewnątrz:\n\n")
	b.WriteString(extRoom.Short + "\n\n")
	b.WriteString(strings.TrimRight(extRoom.Long, "\n"))
	p.Send(b.String())
}

func (w *World) cmdSchedule(p *Player) {
	if p.Room == nil {
		return
	}
	if p.Room.Vehicle != nil {
		p.Send(p.Room.Vehicle.FormatSchedule(w))
		return
	}
	var parts []string
	for _, tr := range w.Transports {
		if tr.ServesRoom(p.Room.Path) {
			parts = append(parts, tr.FormatSchedule(w))
		}
	}
	if len(parts) == 0 {
		p.Send("W tym miejscu nie ma żadnego przystanku ani rozkładu jazdy.")
		return
	}
	p.Send(strings.Join(parts, "\n\n"))
}
