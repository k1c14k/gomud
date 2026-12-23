package game

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"goMud/internal/pl"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

type SavedItem struct {
	ScriptPath      string      `json:"script_path"`
	CoinID          string      `json:"coin_id,omitempty"`
	Quantity        int         `json:"quantity,omitempty"`
	Wielded         bool        `json:"wielded,omitempty"`
	Worn            bool        `json:"worn,omitempty"`
	Lit             bool        `json:"lit,omitempty"`
	BurnSecondsLeft int         `json:"burn_seconds_left,omitempty"`
	Servings        int         `json:"servings,omitempty"`
	MaxServings     int         `json:"max_servings,omitempty"`
	DrinkName       string      `json:"drink_name,omitempty"`
	CustomShort     string      `json:"custom_short,omitempty"`
	CustomLong      string      `json:"custom_long,omitempty"`
	IsFood          bool        `json:"is_food,omitempty"`
	IsDrink         bool        `json:"is_drink,omitempty"`
	FoodValue       int         `json:"food_value,omitempty"`
	DrinkValue      int         `json:"drink_value,omitempty"`
	AlcoValue       int         `json:"alco_value,omitempty"`
	HealValue       int         `json:"heal_value,omitempty"`
	Refillable      bool        `json:"refillable,omitempty"`
	Value           int         `json:"value,omitempty"`
	Weight          int         `json:"weight,omitempty"`
	Volume          int         `json:"volume,omitempty"`
	AmmoLoaded      int         `json:"ammo_loaded,omitempty"`
	AmmoQty         int         `json:"ammo_qty,omitempty"`
	MedUses         int         `json:"med_uses,omitempty"`
	Open            bool        `json:"open,omitempty"`
	Items           []SavedItem `json:"items,omitempty"`
}

type SavedAccount struct {
	Username     string         `json:"username"`
	PasswordHash string         `json:"password_hash"`
	PasswordSalt string         `json:"password_salt"`
	Gender       string         `json:"gender"`
	WizardLevel  int            `json:"wizard_level"`
	RoomPath     string         `json:"room_path"`
	HomeRoom     string         `json:"home_room,omitempty"`
	Stats        [6]int         `json:"stats"`
	HP           int            `json:"hp"`
	MaxHP        int            `json:"max_hp"`
	Skills          map[string]int `json:"skills"`
	Money           int            `json:"money"`
	Exp             int            `json:"exp,omitempty"`
	TotalExp        int            `json:"total_exp,omitempty"`
	Flags           map[string]int `json:"flags,omitempty"`
	Hunger          int            `json:"hunger"`
	Thirst          int            `json:"thirst"`
	Intox           int            `json:"intox"`
	PhysicalFatigue int            `json:"physical_fatigue,omitempty"`
	MentalFatigue   int            `json:"mental_fatigue,omitempty"`
	SanityLoss      int            `json:"sanity_loss,omitempty"`
	Mana            int                    `json:"mana,omitempty"`
	MaxMana         int                    `json:"max_mana,omitempty"`
	Paradox         int                    `json:"paradox,omitempty"`
	Honor           int                    `json:"honor,omitempty"`
	ActiveTitle     string                 `json:"active_title,omitempty"`
	Vaults          map[string][]SavedItem `json:"vaults,omitempty"`
	Crates          []ShippingCrate        `json:"crates,omitempty"`
	NextCrateID     int                    `json:"next_crate_id,omitempty"`
	Inventory       []SavedItem            `json:"inventory"`
}

type AccountStore struct {
	dir string
}

func NewAccountStore(dir string) *AccountStore {
	return &AccountStore{dir: dir}
}

func (as *AccountStore) pathFor(username string) string {
	return filepath.Join(as.dir, strings.ToLower(strings.TrimSpace(username))+".json")
}

func (as *AccountStore) Exists(username string) bool {
	_, err := os.Stat(as.pathFor(username))
	return err == nil
}

func (as *AccountStore) Load(username string) (*SavedAccount, error) {
	b, err := os.ReadFile(as.pathFor(username))
	if err != nil {
		return nil, err
	}
	var acc SavedAccount
	if err := json.Unmarshal(b, &acc); err != nil {
		return nil, err
	}
	return &acc, nil
}

func (as *AccountStore) Save(acc *SavedAccount) error {
	if err := os.MkdirAll(as.dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(acc, "", "  ")
	if err != nil {
		return err
	}
	path := as.pathFor(acc.Username)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func hashPassword(password, salt string) string {
	sum := sha256.Sum256([]byte(salt + ":" + password))
	return hex.EncodeToString(sum[:])
}

func generateSalt() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func verifyPassword(password, salt, expectedHash string) bool {
	got := hashPassword(password, salt)
	return subtle.ConstantTimeCompare([]byte(got), []byte(expectedHash)) == 1
}

func isValidUsername(name string) bool {
	if len(name) < 2 || len(name) > 20 {
		return false
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

func serializeItem(it *Item, l *Living, reg *CurrencyRegistry) SavedItem {
	si := SavedItem{
		ScriptPath:      it.ScriptPath,
		Wielded:         l != nil && l.IsWielded(it),
		Worn:            l != nil && l.IsWorn(it),
		Lit:             it.Lit,
		BurnSecondsLeft: it.BurnSecondsLeft,
		Servings:        it.Servings,
		MaxServings:     it.MaxServings,
		DrinkName:       it.DrinkName,
		AmmoLoaded:      it.AmmoLoaded,
		AmmoQty:         it.AmmoQty,
		MedUses:         it.MedUses,
		Open:            it.Open,
	}
	if it.IsMoney || it.Quantity > 1 {
		si.Quantity = it.UnitQty()
	}
	if it.IsMoney {
		si.CoinID = it.effectiveCoinID(reg)
	}
	if it.ScriptPath == "pub_food" || it.ScriptPath == "pub_drink" {
		si.CustomShort = it.Desc.ShortForm(pl.MIA, false)
		si.CustomLong = it.Long
		si.IsFood = it.IsFood
		si.IsDrink = it.IsDrink
		si.FoodValue = it.FoodValue
		si.DrinkValue = it.DrinkValue
		si.AlcoValue = it.AlcoValue
		si.HealValue = it.HealValue
		si.Refillable = it.Refillable
		si.Value = it.Value
		si.Weight = it.Weight
		si.Volume = it.Volume
	}
	for _, child := range it.Items {
		si.Items = append(si.Items, serializeItem(child, nil, reg))
	}
	return si
}

func (w *World) deserializeItem(si SavedItem) *Item {
	reg := activeCurrencies(w)
	var it *Item
	if si.CoinID != "" {
		qty := si.Quantity
		if qty <= 0 {
			qty = 1
		}
		return reg.NewCoinItem(w.nextID("coin"), si.CoinID, qty)
	}
	if cs, ok := reg.CoinByScript(si.ScriptPath); ok {
		qty := si.Quantity
		if qty <= 0 {
			qty = 1
		}
		return reg.NewCoinItem(w.nextID("coin"), cs.ID, qty)
	}
	if si.ScriptPath != "" && si.ScriptPath != "pub_food" && si.ScriptPath != "pub_drink" {
		cloned, err := w.CloneItem(si.ScriptPath)
		if err == nil {
			it = cloned
		}
	}
	if it == nil && si.CustomShort != "" {
		it = NewItem(w.nextID("item"), si.ScriptPath, nil)
		it.Desc.SetName(pl.NewSimpleNoun(si.CustomShort, pl.Zenski))
		it.Long = si.CustomLong
		it.IsFood = si.IsFood
		it.IsDrink = si.IsDrink
		it.FoodValue = si.FoodValue
		it.DrinkValue = si.DrinkValue
		it.AlcoValue = si.AlcoValue
		it.HealValue = si.HealValue
		it.Refillable = si.Refillable
		it.Value = si.Value
		it.Weight = si.Weight
		it.Volume = si.Volume
	}
	if it == nil {
		return nil
	}
	if it.IsLight {
		it.Lit = si.Lit
		if si.BurnSecondsLeft > 0 {
			it.BurnSecondsLeft = si.BurnSecondsLeft
		}
	}
	if it.IsDrink || it.IsFood {
		if si.Servings > 0 {
			it.Servings = si.Servings
		}
		if si.MaxServings > 0 {
			it.MaxServings = si.MaxServings
		}
		if si.DrinkName != "" {
			it.DrinkName = si.DrinkName
		}
	}
	if it.IsFirearm {
		if si.AmmoLoaded >= 0 && si.AmmoLoaded <= it.AmmoCapacity {
			it.AmmoLoaded = si.AmmoLoaded
		}
	}
	if it.IsAmmo && si.AmmoQty > 0 {
		it.AmmoQty = si.AmmoQty
	}
	if it.IsMedkit && si.MedUses > 0 {
		it.MedUses = si.MedUses
	}
	if it.IsContainer {
		it.Open = si.Open
		for _, childSI := range si.Items {
			if child := w.deserializeItem(childSI); child != nil {
				it.AddItem(child)
			}
		}
	}
	return it
}

func (w *World) SavePlayer(p *Player) error {
	if p == nil || p.Username == "" || p.State < StatePlaying {
		return nil
	}
	roomPath := w.StartingRoom
	if p.Room != nil {
		if p.Room.Vehicle != nil {
			if safe := p.Room.Vehicle.NearestStopRoomPath(); safe != "" {
				roomPath = safe
			}
		} else {
			roomPath = p.Room.Path
		}
	}
	_ = p.GetMoney()
	reg := activeCurrencies(w)
	inv := make([]SavedItem, 0, len(p.Inventory))
	for _, it := range p.Inventory {
		inv = append(inv, serializeItem(it, p.Living, reg))
	}
	acc := &SavedAccount{
		Username:        p.Username,
		PasswordHash:    p.PasswordHash,
		PasswordSalt:    p.PasswordSalt,
		Gender:          p.Gender,
		WizardLevel:     p.WizardLevel,
		RoomPath:        roomPath,
		HomeRoom:        p.HomeRoom,
		Stats:           p.Stats,
		HP:              p.HP,
		MaxHP:           p.MaxHP,
		Skills:          p.Skills,
		Money:           p.GetMoney(),
		Exp:             p.Exp,
		TotalExp:        p.TotalExp,
		Flags:           p.Flags,
		Hunger:          p.Hunger,
		Thirst:          p.Thirst,
		Intox:           p.Intox,
		PhysicalFatigue: p.PhysicalFatigue,
		MentalFatigue:   p.MentalFatigue,
		SanityLoss:      p.SanityLoss,
		Mana:            p.Mana,
		MaxMana:         p.MaxMana,
		Paradox:         p.Paradox,
		Honor:           p.Honor,
		ActiveTitle:     p.ActiveTitle,
		Vaults:          p.Vaults,
		Crates:          p.Crates,
		NextCrateID:     p.NextCrateID,
		Inventory:       inv,
	}
	return w.Accounts.Save(acc)
}

func (w *World) handleLoginInput(p *Player, line string) {
	trimmed := strings.TrimSpace(line)
	switch p.State {
	case StateAskName:
		if !isValidUsername(trimmed) {
			p.Send("Imię musi mieć od 2 do 20 znaków (litery, cyfry lub _). Spróbuj ponownie:")
			return
		}
		key := strings.ToLower(trimmed)
		if _, online := w.Players[key]; online {
			p.Send("Ta postać jest już zalogowana. Podaj inne imię:")
			return
		}
		p.Username = pl.Capitalize(strings.ToLower(trimmed))
		if w.Accounts.Exists(p.Username) {
			p.State = StateAskPassword
			p.Send(fmt.Sprintf("Witaj z powrotem, %s! Podaj hasło:", p.Username))
		} else {
			p.State = StateCreatePassword
			p.Send(fmt.Sprintf("Nowa postać %q. Podaj hasło (min. 3 znaki):", p.Username))
		}

	case StateAskPassword:
		acc, err := w.Accounts.Load(p.Username)
		if err != nil {
			p.Send("Błąd odczytu konta. Podaj imię ponownie:")
			p.State = StateAskName
			return
		}
		if !verifyPassword(trimmed, acc.PasswordSalt, acc.PasswordHash) {
			p.Send("Nieprawidłowe hasło. Spróbuj ponownie:")
			return
		}
		p.PasswordHash = acc.PasswordHash
		p.PasswordSalt = acc.PasswordSalt
		p.WizardLevel = acc.WizardLevel
		p.HomeRoom = acc.HomeRoom
		p.SetIdentity(acc.Username, acc.Gender)
		p.Stats = acc.Stats
		p.MaxHP = acc.MaxHP
		if p.MaxHP <= 0 {
			p.MaxHP = p.ComputeMaxHP()
		}
		p.HP = acc.HP
		if p.HP <= 0 {
			p.HP = p.MaxHP
		}
		if acc.Skills != nil {
			p.Skills = acc.Skills
		}
		p.Hunger = acc.Hunger
		p.Thirst = acc.Thirst
		p.Intox = acc.Intox
		p.Exp = acc.Exp
		p.TotalExp = acc.TotalExp
		if acc.Flags != nil {
			p.Flags = acc.Flags
		} else {
			p.Flags = make(map[string]int)
		}
		p.PhysicalFatigue = acc.PhysicalFatigue
		p.MentalFatigue = acc.MentalFatigue
		p.SanityLoss = acc.SanityLoss
		p.MaxMana = acc.MaxMana
		if p.MaxMana <= 0 {
			p.MaxMana = p.ComputeMaxMana()
			p.Mana = p.MaxMana
		} else {
			p.Mana = acc.Mana
			if p.Mana > p.MaxMana {
				p.Mana = p.MaxMana
			}
		}
		p.Paradox = acc.Paradox
		p.Honor = acc.Honor
		p.ActiveTitle = acc.ActiveTitle
		if acc.Vaults != nil {
			p.Vaults = acc.Vaults
		} else {
			p.Vaults = make(map[string][]SavedItem)
		}
		p.Crates = acc.Crates
		p.NextCrateID = acc.NextCrateID
		w.resolveArrivedCratesOnLogin(p)
		for _, si := range acc.Inventory {
			if it := w.deserializeItem(si); it != nil {
				p.ForceAddItem(it)
				if si.Wielded {
					_ = p.Wield(it)
				}
				if si.Worn {
					_ = p.Wear(it)
				}
			}
		}
		if p.GetMoney() == 0 && acc.Money > 0 {
			p.AddMoney(acc.Money)
		}
		w.enterWorld(p, acc.RoomPath)

	case StateCreatePassword:
		if len(trimmed) < 3 {
			p.Send("Hasło musi mieć co najmniej 3 znaki. Podaj hasło:")
			return
		}
		salt := generateSalt()
		p.PasswordSalt = salt
		p.PasswordHash = hashPassword(trimmed, salt)
		p.State = StateCreateGender
		p.Send("Wybierz płeć postaci ([m]ężczyzna / [k]obieta):")

	case StateCreateGender:
		norm := pl.Normalize(trimmed)
		gender := "male"
		if strings.HasPrefix(norm, "k") || strings.HasPrefix(norm, "f") {
			gender = "female"
		}
		p.SetIdentity(p.Username, gender)
		p.SetStats([6]int{30, 28, 32, 24, 24, 26})
		p.Hunger = 800
		p.Thirst = 800

		if w.Config != nil && len(w.Config.StartingLocations) > 1 {
			p.State = StateChooseStart
			var b strings.Builder
			b.WriteString("Wybierz miejsce, w którym rozpoczniesz swoją podróż:\n")
			for i, loc := range w.Config.StartingLocations {
				b.WriteString(fmt.Sprintf("  %d. %s", i+1, loc.Name))
				if loc.Description != "" {
					b.WriteString(" — " + loc.Description)
				}
				b.WriteString("\n")
			}
			b.WriteString(fmt.Sprintf("Podaj numer (1-%d) lub nazwę lokacji startowej:", len(w.Config.StartingLocations)))
			p.Send(b.String())
			return
		}

		startRoom := w.StartingRoom
		if w.Config != nil && len(w.Config.StartingLocations) == 1 {
			loc := w.Config.StartingLocations[0]
			startRoom = loc.RoomPath
			w.grantStartingMoney(p, loc)
		} else {
			amt := 200
			if w.Config != nil && w.Config.DefaultStartMoney > 0 {
				amt = w.Config.DefaultStartMoney
			}
			p.AddMoney(amt)
		}
		p.HomeRoom = startRoom
		w.enterWorld(p, startRoom)
		_ = w.SavePlayer(p)

	case StateChooseStart:
		if w.Config == nil || len(w.Config.StartingLocations) == 0 {
			p.HomeRoom = w.StartingRoom
			p.AddMoney(200)
			w.enterWorld(p, w.StartingRoom)
			_ = w.SavePlayer(p)
			return
		}
		var chosen *StartingLocationSpec
		if n, err := strconv.Atoi(trimmed); err == nil && n >= 1 && n <= len(w.Config.StartingLocations) {
			chosen = &w.Config.StartingLocations[n-1]
		} else {
			nq := pl.Normalize(trimmed)
			if nq != "" {
				for i := range w.Config.StartingLocations {
					loc := &w.Config.StartingLocations[i]
					if pl.Normalize(loc.ID) == nq || strings.Contains(pl.Normalize(loc.Name), nq) {
						chosen = loc
						break
					}
				}
			}
		}
		if chosen == nil {
			p.Send(fmt.Sprintf("Nie rozpoznaję wyboru. Podaj numer od 1 do %d lub nazwę miejsca startowego:", len(w.Config.StartingLocations)))
			return
		}
		p.HomeRoom = chosen.RoomPath
		w.grantStartingMoney(p, *chosen)
		w.enterWorld(p, chosen.RoomPath)
		_ = w.SavePlayer(p)
	}
}

func (w *World) grantStartingMoney(p *Player, loc StartingLocationSpec) {
	amt := loc.StartAmount
	if amt <= 0 && w.Config != nil {
		amt = w.Config.DefaultStartMoney
	}
	if amt <= 0 {
		amt = 200
	}
	if loc.StartCurrency != "" {
		p.AddCurrency(loc.StartCurrency, amt)
	} else {
		p.AddMoney(amt)
	}
}

func (w *World) enterWorld(p *Player, roomPath string) {
	if roomPath == "" {
		roomPath = w.StartingRoom
	}
	p.State = StatePlaying
	w.Players[strings.ToLower(p.Username)] = p
	welcomeTpl := "Witaj w świecie gry, %s! Wpisz 'pomoc', aby poznać komendy."
	if w.Config != nil && w.Config.WelcomeMsg != "" {
		welcomeTpl = w.Config.WelcomeMsg
	}
	if strings.Contains(welcomeTpl, "%s") {
		p.Send(fmt.Sprintf(welcomeTpl, p.Username))
	} else {
		p.Send(welcomeTpl)
	}
	if err := w.MovePlayer(p, roomPath, "", false); err != nil {
		_ = w.MovePlayer(p, w.StartingRoom, "", false)
	}
	w.notifyPlayerMail(p)
	w.pushGMCPAll(p, false)
}
