package game

import (
	"math/rand"
	"strings"
)

// WeatherState describes a single regional weather condition registered by the mudlib.
type WeatherState struct {
	Code        string
	Desc        string // Polish atmospheric summary
	StartMsg    string // broadcast when transitioning into this weather
	ExtraPhys   int    // extra physical fatigue on exposed outdoor travel
	ExtraMent   int    // extra mental fatigue on exposed outdoor travel
	ExtraThirst int    // extra thirst loss on exposed outdoor travel
}

var defaultFallbackWeather = WeatherState{
	Code:     "clear",
	Desc:     "nad okolicą rozciąga się spokojne, pogodne niebo",
	StartMsg: "Chmury rozstępują się i nad okolicą znów zapada spokojna pogoda.",
}

// WorldClock tracks descriptive in-game time (1 game day = 24 real minutes; 1 game hour = 60 seconds).
type WorldClock struct {
	Hour        int // 0..23
	SecInHour   int // 0..59
	Weather     map[string]WeatherState
	weatherTick int
}

func NewWorldClock() *WorldClock {
	return &WorldClock{
		Hour:    8, // start in bright morning daylight
		Weather: make(map[string]WeatherState),
	}
}

func (wc *WorldClock) IsNight() bool {
	if wc == nil {
		return false
	}
	return wc.Hour >= 21 || wc.Hour < 5
}

func (wc *WorldClock) Phase() string {
	if wc == nil {
		return "poranek"
	}
	switch {
	case wc.Hour >= 5 && wc.Hour < 7:
		return "świt"
	case wc.Hour >= 7 && wc.Hour < 11:
		return "poranek"
	case wc.Hour >= 11 && wc.Hour < 15:
		return "południe"
	case wc.Hour >= 15 && wc.Hour < 19:
		return "popołudnie"
	case wc.Hour >= 19 && wc.Hour < 21:
		return "zmierzch"
	default:
		return "noc"
	}
}

func (wc *WorldClock) PhaseDesc() string {
	switch wc.Phase() {
	case "świt":
		return "Na wschodzie niebo jaśnieje blaskiem świtu."
	case "poranek":
		return "Trwa jasny, rześki poranek."
	case "południe":
		return "Słońce stoi wysoko, w samym zenicie południa."
	case "popołudnie":
		return "Słońce powoli chyli się ku zachodowi."
	case "zmierzch":
		return "Zapada zmierzch, a cienie wydłużają się coraz szybciej."
	default:
		return "Nad światem panuje ciemna noc."
	}
}

func (w *World) WeatherFor(domain string) WeatherState {
	if w == nil || w.Clock == nil {
		return defaultFallbackWeather
	}
	dom := strings.ToLower(strings.TrimSpace(domain))
	if ws, ok := w.Clock.Weather[dom]; ok && ws.Code != "" {
		return ws
	}
	if w.Config != nil {
		if dc := w.Config.Domain(dom); dc != nil && len(dc.Weather) > 0 {
			w.Clock.Weather[dom] = dc.Weather[0]
			return dc.Weather[0]
		}
	}
	return defaultFallbackWeather
}

func (w *World) IsNight() bool {
	if w == nil || w.Clock == nil {
		return false
	}
	return w.Clock.IsNight()
}

func (w *World) SetGameHour(hour int) {
	if w.Clock == nil {
		w.Clock = NewWorldClock()
	}
	h := hour % 24
	if h < 0 {
		h += 24
	}
	w.Clock.Hour = h
	w.Clock.SecInHour = 0
}

func (w *World) SetDomainWeather(domain, code string) {
	if w.Clock == nil {
		w.Clock = NewWorldClock()
	}
	dom := strings.ToLower(strings.TrimSpace(domain))
	if w.Config != nil {
		if dc := w.Config.Domain(dom); dc != nil {
			for _, ws := range dc.Weather {
				if ws.Code == code {
					w.Clock.Weather[dom] = ws
					return
				}
			}
		}
	}
	if code == "clear" {
		w.Clock.Weather[dom] = defaultFallbackWeather
	}
}

func (w *World) tickClockAndWeather() {
	if w.Clock == nil {
		w.Clock = NewWorldClock()
	}
	w.Clock.SecInHour++
	if w.Clock.SecInHour >= 60 {
		w.Clock.SecInHour = 0
		prevPhase := w.Clock.Phase()
		prevNight := w.Clock.IsNight()
		w.Clock.Hour = (w.Clock.Hour + 1) % 24
		newPhase := w.Clock.Phase()
		newNight := w.Clock.IsNight()

		if newPhase != prevPhase {
			var transitionMsg string
			switch newPhase {
			case "świt":
				transitionMsg = "Na wschodnim horyzoncie pojawia się chłodna łuna świtu — noc powoli ustępuje."
			case "poranek":
				transitionMsg = "Słońce wznosi się ponad horyzont, rozjaśniając okolicę światłem poranka."
			case "południe":
				transitionMsg = "Słońce osiąga pełnię południa."
			case "popołudnie":
				transitionMsg = "Dzień chyli się powoli ku popołudniu."
			case "zmierzch":
				transitionMsg = "Słońce zachodzi za horyzont, a nad okolicą zapada gęstniejący zmierzch."
			case "noc":
				transitionMsg = "Zapada głęboka noc — bez źródła światła na otwartej przestrzeni trudno cokolwiek dostrzec."
			}
			for _, p := range w.Players {
				if p.State < StatePlaying || p.Room == nil {
					continue
				}
				if !p.Room.Inside && transitionMsg != "" {
					p.Send(transitionMsg)
				}
				if newNight != prevNight {
					w.pushGMCPRoom(p, true)
				}
				w.pushGMCPWorldTime(p, false)
			}
		}
	}

	// Shift regional weather gently every 4 minutes (240 seconds) for domains that registered weather tables
	w.Clock.weatherTick++
	if w.Clock.weatherTick >= 240 && w.Config != nil {
		w.Clock.weatherTick = 0
		for dom, dc := range w.Config.Domains {
			table := dc.Weather
			if len(table) <= 1 {
				continue
			}
			if rand.Intn(100) >= 45 {
				continue
			}
			cur := w.WeatherFor(dom)
			roll := rand.Intn(100)
			nextIdx := 0
			if roll >= 85 && len(table) >= 3 {
				nextIdx = 2
			} else if roll >= 50 && len(table) >= 2 {
				nextIdx = 1
			}
			next := table[nextIdx]
			if next.Code == cur.Code {
				continue
			}
			w.Clock.Weather[dom] = next
			for _, p := range w.Players {
				if p.State < StatePlaying || p.Room == nil {
					continue
				}
				if domainCodeFromPath(p.Room.Path) == dom {
					if !p.Room.Inside && next.StartMsg != "" {
						p.Send(next.StartMsg)
					}
					w.pushGMCPWorldTime(p, false)
				}
			}
		}
	}
}

func (w *World) cmdTimeWeather(p *Player) {
	if w.Clock == nil {
		w.Clock = NewWorldClock()
	}
	dom := ""
	inside := false
	if p.Room != nil {
		dom = domainCodeFromPath(p.Room.Path)
		inside = p.Room.Inside
	}
	ws := w.WeatherFor(dom)
	var b strings.Builder
	b.WriteString(w.Clock.PhaseDesc())
	if inside {
		b.WriteString("\nZnajdujesz się pod dachem, ale z zewnątrz wyczuwasz, że " + ws.Desc + ".")
	} else {
		b.WriteString("\nWokół " + ws.Desc + ".")
	}
	p.Send(b.String())
}
