package game

import (
	"goMud/internal/pl"
	"strings"
)

// StartingLocationSpec defines an option shown to a player during character creation.
type StartingLocationSpec struct {
	ID            string
	Name          string
	Description   string
	RoomPath      string
	StartCurrency string
	StartAmount   int
}

// DomainConfig holds all mudlib-registered rules, labels, weather, hallucinations, and respawn data for a domain.
type DomainConfig struct {
	Code        string
	DisplayName string
	AreaLabels  map[string]string // sub-area key -> human label for GMCP

	// Respawn on player death inside this domain
	RespawnRoom string
	RespawnMsg  string

	// Firearm rules ("enabled", "restricted", "disabled")
	FirearmMode     string
	FirearmJamMsg   string
	FirearmAlertMsg string

	// Magic rules ("enabled", "mythic", "restricted", "suppressed", "forbidden")
	MagicMode                string
	MagicForbiddenSanityLoss int
	MagicForbiddenMsg        string

	// Security / Alert rule triggered by combat, gunfire, or vulgar magic
	AlertFlag             string
	AlertExcludeSubstr    string // rooms/NPCs matching this substring do not trigger alert
	AlertIncludeSubstr    string // if non-empty, only rooms matching this substring trigger alert
	AlertCombatMsg        string
	AlertFirearmMsg       string
	AlertSpellMsg         string
	AlertDecayOnRest      bool

	// Regional weather states (index 0 = calm default)
	Weather []WeatherState

	// Sanity hallucinations for this domain (or global when registered on "*")
	MildHallucinations   []string
	SevereHallucinations []string
}

// MagicLabels lets the mudlib customize the terminology of the magic resource, tension/paradox, and skill.
type MagicLabels struct {
	ResourceName    string   // e.g. "Moc magiczna"
	SkillName       string   // e.g. "Magia"
	SkillAliases    []string // Polish player aliases for training this skill
	TensionName     string   // e.g. "Napięcie"
	ManaDescs       [6]string
	ManaDescsFemale [6]string
	TensionDescs    [5]string
	WardBlockMsg    string
	WardFadeMsg     string
	LightFadeMsg    string
	MeditateFullMsg string
	MeditateNodeMsg string
	MeditateIdleMsg string
	NoSpellsHint    string
	NodeDetectMsg   string
}

// SpellSpec defines a spell registered by the mudlib.
type SpellSpec struct {
	Key              string
	Aliases          []string
	Name             string
	EffectKind       string // "light", "heal", "ward", "damage"
	Vulgar           bool
	ManaCost         int
	MinSkill         int
	UnlockFlag       string
	UnlockSkillDelta int
	Summary          string
	CastSelfMsg      string
	CastRoomMsg      string // supports %s for caster genitive/nominative where appropriate
	BacklashSelfMsg  string
	BacklashRoomMsg  string
}

// ForageModeSpec defines mudlib-customizable messages for a foraging/scavenging mode.
type ForageModeSpec struct {
	Mode        string
	EmptyMsg    string
	MissSelfMsg string
	MissRoomMsg string
	FindSelfMsg string // format verb: %s = item BIE
	FindDropMsg string // format verb: %s = item BIE
	FindRoomMsg string // format verbs: %s = player MIA, %s = item BIE
}

// VaultCitySpec registers a city depot for local vaults & inter-city shipping crates.
type VaultCitySpec struct {
	ID      string
	Label   string
	Aliases []string
}

// TitleSpec defines an unlockable player rank/title registered by the mudlib.
type TitleSpec struct {
	MaleTitle    string
	FemaleTitle  string
	MinHonor     int
	AnyFlags     []string
	RequireCrate bool
	IsDefault    bool
}

// WorldConfig aggregates all mudlib-configurable world text, rules, and registries.
type WorldConfig struct {
	WorldName        string
	LoginBanner      []string
	WelcomeMsg       string // fmt with %s = username
	QuitMsg          string
	DisconnectMsg    string // fmt with %s = player MIA
	DefaultDeathMsg  string
	MailNotifyMsg    string
	DefaultArriveMsg string // fmt with %s = vehicle MIA

	DefaultStartMoney int // fallback starting units when StartingLocationSpec.StartAmount == 0

	StartingLocations []StartingLocationSpec
	Domains           map[string]*DomainConfig
	Magic             MagicLabels
	Spells            []SpellSpec
	ForageModes       map[string]*ForageModeSpec
	VaultCities       map[string]*VaultCitySpec
	VaultCityOrder    []string
	Titles            []TitleSpec
}

func NewDefaultWorldConfig() *WorldConfig {
	return &WorldConfig{
		WorldName: "GoMud",
		LoginBanner: []string{
			"============================================================",
			"                           GoMud",
			"============================================================",
		},
		WelcomeMsg:        "Witaj w świecie gry, %s! Wpisz 'pomoc', aby poznać komendy.",
		QuitMsg:           "Zapisano postać. Do zobaczenia!",
		DisconnectMsg:     "%s opuszcza świat gry.",
		DefaultDeathMsg:   "Po chwili budzisz się w bezpiecznym miejscu, cudem uchodząc z życiem.",
		MailNotifyMsg:     "Na poczcie czeka na ciebie NOWA wiadomość!",
		DefaultArriveMsg:  "Na przystanek wjeżdża %s i zatrzymuje się.",
		DefaultStartMoney: 200,
		Domains:           make(map[string]*DomainConfig),
		ForageModes:       make(map[string]*ForageModeSpec),
		VaultCities:       make(map[string]*VaultCitySpec),
		Magic: MagicLabels{
			ResourceName: "Moc magiczna",
			SkillName:    "Magia",
			SkillAliases: []string{"magia", "magie", "magii"},
			TensionName:  "Napięcie",
			ManaDescs: [6]string{
				"wyczerpany z mocy",
				"na resztkach mocy",
				"z nikłym zapasem mocy",
				"z umiarkowanym zapasem mocy",
				"z dużym zapasem mocy",
				"przepełniony mocą",
			},
			ManaDescsFemale: [6]string{
				"wyczerpana z mocy",
				"na resztkach mocy",
				"z nikłym zapasem mocy",
				"z umiarkowanym zapasem mocy",
				"z dużym zapasem mocy",
				"przepełniona mocą",
			},
			TensionDescs: [5]string{
				"brak zakłóceń",
				"lekkie zgrzyty rzeczywistości",
				"wyraźne napięcie mocy",
				"groźne drżenie rzeczywistości",
				"na krawędzi gwałtownego wyładowania!",
			},
			WardBlockMsg:    "Twoja magiczna osłona rozbłyska, łagodząc siłę uderzenia!",
			WardFadeMsg:     "Twoja magiczna osłona rozpływa się w powietrzu.",
			LightFadeMsg:    "Magiczne światło wokół twojej dłoni powoli gaśnie.",
			MeditateFullMsg: "Czujesz, że twój umysł jest w pełni wyciszony, a moc wypełnia cię bez reszty.",
			MeditateNodeMsg: "Zamykasz oczy i otwierasz umysł na tutejsze źródło mocy — szybko odzyskujesz siły i spokój.",
			MeditateIdleMsg: "Siadasz w ciszy, wyrównujesz oddech i skupiasz swój umysł.",
			NoSpellsHint:    "Nie znasz jeszcze żadnego zaklęcia — poszukaj nauczyciela magii.",
			NodeDetectMsg:   "wyczuwasz tu wyraźne źródło mocy.",
		},
	}
}

func (wc *WorldConfig) EnsureDomain(code string) *DomainConfig {
	k := strings.ToLower(strings.TrimSpace(code))
	if k == "" {
		k = "default"
	}
	if wc.Domains == nil {
		wc.Domains = make(map[string]*DomainConfig)
	}
	dc, ok := wc.Domains[k]
	if !ok {
		dc = &DomainConfig{
			Code:       k,
			AreaLabels: make(map[string]string),
		}
		wc.Domains[k] = dc
	}
	return dc
}

func (wc *WorldConfig) Domain(code string) *DomainConfig {
	if wc == nil || wc.Domains == nil {
		return nil
	}
	return wc.Domains[strings.ToLower(strings.TrimSpace(code))]
}

func (wc *WorldConfig) RegisterVaultCity(id, label string, aliases []string) {
	k := pl.Normalize(id)
	if k == "" {
		return
	}
	if wc.VaultCities == nil {
		wc.VaultCities = make(map[string]*VaultCitySpec)
	}
	if _, exists := wc.VaultCities[k]; !exists {
		wc.VaultCityOrder = append(wc.VaultCityOrder, k)
	}
	normAliases := make([]string, 0, len(aliases)+2)
	normAliases = append(normAliases, k)
	if nl := pl.Normalize(label); nl != "" {
		normAliases = append(normAliases, nl)
	}
	for _, a := range aliases {
		if na := pl.Normalize(a); na != "" {
			normAliases = append(normAliases, na)
		}
	}
	wc.VaultCities[k] = &VaultCitySpec{
		ID:      k,
		Label:   label,
		Aliases: normAliases,
	}
}

func (wc *WorldConfig) ResolveVaultCity(raw string) (string, bool) {
	n := pl.Normalize(raw)
	if n == "" || wc == nil {
		return "", false
	}
	if vc, ok := wc.VaultCities[n]; ok {
		return vc.ID, true
	}
	for _, id := range wc.VaultCityOrder {
		vc := wc.VaultCities[id]
		for _, a := range vc.Aliases {
			if n == a || (len(a) >= 4 && strings.Contains(n, a)) {
				return vc.ID, true
			}
		}
	}
	return "", false
}

func (wc *WorldConfig) VaultCityLabel(id string) string {
	k := pl.Normalize(id)
	if wc != nil && wc.VaultCities != nil {
		if vc, ok := wc.VaultCities[k]; ok && vc.Label != "" {
			return vc.Label
		}
	}
	return pl.Capitalize(id)
}

func (wc *WorldConfig) VaultCityListString() string {
	if wc == nil || len(wc.VaultCityOrder) == 0 {
		return "(brak zarejestrowanych miast)"
	}
	return strings.Join(wc.VaultCityOrder, ", ")
}

func (wc *WorldConfig) ResolveSpell(query string) (SpellSpec, bool) {
	nq := pl.Normalize(query)
	if nq == "" || wc == nil {
		return SpellSpec{}, false
	}
	for _, sp := range wc.Spells {
		if pl.Normalize(sp.Key) == nq {
			return sp, true
		}
		for _, a := range sp.Aliases {
			if pl.Normalize(a) == nq {
				return sp, true
			}
		}
	}
	return SpellSpec{}, false
}

func (wc *WorldConfig) HallucinationsFor(domain string, severe bool) []string {
	if wc == nil {
		return nil
	}
	if dc := wc.Domain(domain); dc != nil {
		if severe && len(dc.SevereHallucinations) > 0 {
			return dc.SevereHallucinations
		}
		if !severe && len(dc.MildHallucinations) > 0 {
			return dc.MildHallucinations
		}
	}
	if global := wc.Domain("*"); global != nil {
		if severe && len(global.SevereHallucinations) > 0 {
			return global.SevereHallucinations
		}
		if !severe && len(global.MildHallucinations) > 0 {
			return global.MildHallucinations
		}
	}
	return nil
}
