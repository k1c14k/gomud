package game

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"goMud/internal/pl"
	"goMud/internal/vm"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sirupsen/logrus"
)

const (
	pbkdf2Prefix     = "pbkdf2-sha256"
	pbkdf2Iterations = 120000
	pbkdf2KeyLen     = 32
	maxLoginAttempts = 5
)

type SavedItem struct {
	ScriptPath       string      `json:"script_path"`
	DisplayName      string      `json:"display_name,omitempty"`
	CoinID           string      `json:"coin_id,omitempty"`
	Quantity         int         `json:"quantity,omitempty"`
	Wielded          bool        `json:"wielded,omitempty"`
	Worn             bool        `json:"worn,omitempty"`
	Lit              bool        `json:"lit,omitempty"`
	BurnSecondsLeft  *int        `json:"burn_seconds_left,omitempty"`
	Servings         *int        `json:"servings,omitempty"`
	MaxServings      int         `json:"max_servings,omitempty"`
	DrinkName        string      `json:"drink_name,omitempty"`
	CustomShort      string      `json:"custom_short,omitempty"`
	CustomLong       string      `json:"custom_long,omitempty"`
	CustomGender     string      `json:"custom_gender,omitempty"`
	CustomAdjectives [][2]string `json:"custom_adjectives,omitempty"`
	IsFood           bool        `json:"is_food,omitempty"`
	IsDrink          bool        `json:"is_drink,omitempty"`
	FoodValue        int         `json:"food_value,omitempty"`
	DrinkValue       int         `json:"drink_value,omitempty"`
	AlcoValue        int         `json:"alco_value,omitempty"`
	HealValue        int         `json:"heal_value,omitempty"`
	Refillable       bool        `json:"refillable,omitempty"`
	Value            int         `json:"value,omitempty"`
	Weight           int         `json:"weight,omitempty"`
	Volume           int         `json:"volume,omitempty"`
	AmmoLoaded       *int        `json:"ammo_loaded,omitempty"`
	AmmoQty          *int        `json:"ammo_qty,omitempty"`
	MedUses          *int        `json:"med_uses,omitempty"`
	Open             bool        `json:"open,omitempty"`
	Items            []SavedItem `json:"items,omitempty"`
}

func intPtr(v int) *int {
	return &v
}

type SavedAccount struct {
	Username        string                 `json:"username"`
	PasswordHash    string                 `json:"password_hash"`
	PasswordSalt    string                 `json:"password_salt"`
	Gender          string                 `json:"gender"`
	WizardLevel     int                    `json:"wizard_level"`
	RoomPath        string                 `json:"room_path"`
	HomeRoom        string                 `json:"home_room,omitempty"`
	Stats           [6]int                 `json:"stats"`
	HP              int                    `json:"hp"`
	MaxHP           int                    `json:"max_hp"`
	Skills          map[string]int         `json:"skills"`
	Money           int                    `json:"money"`
	Exp             int                    `json:"exp,omitempty"`
	TotalExp        int                    `json:"total_exp,omitempty"`
	Flags           map[string]int         `json:"flags,omitempty"`
	Hunger          int                    `json:"hunger"`
	Thirst          int                    `json:"thirst"`
	Intox           int                    `json:"intox"`
	PhysicalFatigue int                    `json:"physical_fatigue,omitempty"`
	MentalFatigue   int                    `json:"mental_fatigue,omitempty"`
	SanityLoss      int                    `json:"sanity_loss,omitempty"`
	Mana            int                    `json:"mana,omitempty"`
	MaxMana         int                    `json:"max_mana,omitempty"`
	Paradox         int                    `json:"paradox,omitempty"`
	Honor           int                    `json:"honor,omitempty"`
	ActiveTitle     string                 `json:"active_title,omitempty"`
	AppearanceAdjs  [][2]string            `json:"appearance_adjs,omitempty"`
	Remembered      []string               `json:"remembered,omitempty"`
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

var errInvalidUsername = errors.New("invalid username")

func isValidUsername(name string) bool {
	if name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return false
	}
	rc := utf8.RuneCountInString(name)
	if rc < 2 || rc > 20 {
		return false
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

func safeUsernameJSONPath(dir, username string) (string, error) {
	clean := strings.ToLower(strings.TrimSpace(username))
	if !isValidUsername(clean) {
		return "", errInvalidUsername
	}
	filename := clean + ".json"
	if filepath.Base(filename) != filename {
		return "", errInvalidUsername
	}
	return filepath.Join(dir, filename), nil
}

func writeFileAtomicSync(dir, path string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func (as *AccountStore) Exists(username string) bool {
	path, err := safeUsernameJSONPath(as.dir, username)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

func (as *AccountStore) Load(username string) (*SavedAccount, error) {
	path, err := safeUsernameJSONPath(as.dir, username)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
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
	if acc == nil {
		return errInvalidUsername
	}
	path, err := safeUsernameJSONPath(as.dir, acc.Username)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(acc, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomicSync(as.dir, path, b)
}

// pbkdf2SHA256 implements RFC 2898 PBKDF2 with HMAC-SHA256 using only Go stdlib.
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	hashLen := sha256.Size
	numBlocks := (keyLen + hashLen - 1) / hashLen
	var dk []byte
	var buf [4]byte
	for block := 1; block <= numBlocks; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		binary.BigEndian.PutUint32(buf[:], uint32(block))
		mac.Write(buf[:])
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			mac.Reset()
			mac.Write(u)
			u = mac.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

func hashPassword(password, salt string) string {
	dk := pbkdf2SHA256([]byte(password), []byte(salt), pbkdf2Iterations, pbkdf2KeyLen)
	return fmt.Sprintf("%s$%d$%s", pbkdf2Prefix, pbkdf2Iterations, hex.EncodeToString(dk))
}

func legacyHashPasswordSHA256(password, salt string) string {
	sum := sha256.Sum256([]byte(salt + ":" + password))
	return hex.EncodeToString(sum[:])
}

func generateSalt() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("failed generating password salt: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// verifyPassword validates password against expectedHash.
// Returns (valid, needsUpgrade) so legacy SHA-256 hashes migrate transparently to PBKDF2-HMAC-SHA256 on login.
func verifyPassword(password, salt, expectedHash string) (bool, bool) {
	if strings.HasPrefix(expectedHash, pbkdf2Prefix+"$") {
		parts := strings.Split(expectedHash, "$")
		if len(parts) != 3 {
			return false, false
		}
		iter, err := strconv.Atoi(parts[1])
		if err != nil || iter < 1000 || iter > 10000000 {
			return false, false
		}
		expectedBytes, err := hex.DecodeString(parts[2])
		if err != nil || len(expectedBytes) == 0 {
			return false, false
		}
		got := pbkdf2SHA256([]byte(password), []byte(salt), iter, len(expectedBytes))
		if subtle.ConstantTimeCompare(got, expectedBytes) == 1 {
			return true, iter < pbkdf2Iterations
		}
		return false, false
	}

	// Legacy single-SHA256 fallback with automatic upgrade flag
	gotLegacy := legacyHashPasswordSHA256(password, salt)
	if subtle.ConstantTimeCompare([]byte(gotLegacy), []byte(expectedHash)) == 1 {
		return true, true
	}
	return false, false
}

func genderToString(g pl.Gender) string {
	switch g {
	case pl.MeskiOs:
		return "PL_MESKI_OS"
	case pl.MeskiNosZyw:
		return "PL_MESKI_NOS_ZYW"
	case pl.MeskiNosNzyw:
		return "PL_MESKI_NOS_NZYW"
	case pl.Zenski:
		return "PL_ZENSKI"
	case pl.NijakiOs:
		return "PL_NIJAKI_OS"
	case pl.NijakiNos:
		return "PL_NIJAKI_NOS"
	default:
		return "PL_ZENSKI"
	}
}

func serializeItem(it *Item, l *Living, reg *CurrencyRegistry) SavedItem {
	displayName := ""
	if it.Desc != nil {
		displayName = it.Desc.ShortForm(pl.MIA, false)
	}
	if it.IsMoney && reg != nil {
		if cs, ok := reg.CoinByID(it.effectiveCoinID(reg)); ok {
			displayName = FormatCoinAmounts([]CoinAmount{{Coin: cs, Qty: it.UnitQty()}}, pl.MIA)
		}
	}
	si := SavedItem{
		ScriptPath:  it.ScriptPath,
		DisplayName: displayName,
		Wielded:     l != nil && l.IsWielded(it),
		Worn:        l != nil && l.IsWorn(it),
		Lit:         it.Lit,
		MaxServings: it.MaxServings,
		DrinkName:   it.DrinkName,
		Open:        it.Open,
	}
	if it.IsLight {
		si.BurnSecondsLeft = intPtr(it.BurnSecondsLeft)
	}
	if it.IsDrink || it.IsFood {
		si.Servings = intPtr(it.Servings)
	}
	if it.IsFirearm {
		si.AmmoLoaded = intPtr(it.AmmoLoaded)
	}
	if it.IsAmmo {
		si.AmmoQty = intPtr(it.AmmoQty)
	}
	if it.IsMedkit {
		si.MedUses = intPtr(it.MedUses)
	}
	if it.IsMoney || it.Quantity > 1 {
		si.Quantity = it.UnitQty()
	}
	if it.IsMoney {
		si.CoinID = it.effectiveCoinID(reg)
	}
	if it.ScriptPath == "pub_food" || it.ScriptPath == "pub_drink" {
		if it.Desc != nil {
			if len(it.Desc.Names) > 0 {
				si.CustomShort = it.Desc.Names[0].Form(pl.MIA, false)
			} else {
				si.CustomShort = it.Desc.ShortForm(pl.MIA, false)
			}
			si.CustomGender = genderToString(it.Desc.Gender())
			for _, adj := range it.Desc.Adjectives {
				si.CustomAdjectives = append(si.CustomAdjectives, [2]string{adj.MascSg, adj.MascPl})
			}
		}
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
		g := pl.Zenski
		if si.CustomGender != "" {
			g = pl.ParseGender(si.CustomGender)
		}
		it.Desc.SetName(pl.InflectNoun(si.CustomShort, g))
		for _, adj := range si.CustomAdjectives {
			it.Desc.AddAdjective(adj[0], adj[1])
		}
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
	if si.Quantity > 1 {
		it.Quantity = si.Quantity
	}
	if it.IsLight {
		it.Lit = si.Lit
		if si.BurnSecondsLeft != nil {
			v := *si.BurnSecondsLeft
			if v < 0 {
				v = 0
			}
			it.BurnSecondsLeft = v
			if v == 0 {
				it.Lit = false
			}
		}
	}
	if it.IsDrink || it.IsFood {
		if si.Servings != nil {
			v := *si.Servings
			if v < 0 {
				v = 0
			}
			it.Servings = v
		}
		if si.MaxServings > 0 {
			it.MaxServings = si.MaxServings
		}
		if si.DrinkName != "" {
			it.DrinkName = si.DrinkName
		}
	}
	if it.IsFirearm {
		if si.AmmoLoaded != nil {
			v := *si.AmmoLoaded
			if v < 0 {
				v = 0
			}
			if v > it.AmmoCapacity {
				v = it.AmmoCapacity
			}
			it.AmmoLoaded = v
		}
	}
	if it.IsAmmo && si.AmmoQty != nil {
		v := *si.AmmoQty
		if v < 0 {
			v = 0
		}
		it.AmmoQty = v
	}
	if it.IsMedkit && si.MedUses != nil {
		v := *si.MedUses
		if v < 0 {
			v = 0
		}
		it.MedUses = v
	}
	if it.IsContainer {
		it.Open = si.Open
		for _, childSI := range si.Items {
			if child := w.deserializeItem(childSI); child != nil {
				it.AddItem(child, reg)
			}
		}
	}
	return it
}

func (w *World) SavePlayer(p *Player) error {
	if p == nil || p.Username == "" || p.State < StatePlaying || p.State == StateDisconnected {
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
		AppearanceAdjs:  p.AppearanceAdjs,
		Remembered:      p.Remembered,
		Vaults:          p.Vaults,
		Crates:          p.Crates,
		NextCrateID:     p.NextCrateID,
		Inventory:       inv,
	}
	return w.Accounts.Save(acc)
}

func (w *World) reservePendingLogin(p *Player, key string) bool {
	if w.pendingLogins == nil {
		w.pendingLogins = make(map[string]*Player)
	}
	if existing, ok := w.pendingLogins[key]; ok && existing != p {
		return false
	}
	w.releasePendingLogin(p)
	w.pendingLogins[key] = p
	p.PendingLoginKey = key
	return true
}

func (w *World) releasePendingLogin(p *Player) {
	if p == nil || p.PendingLoginKey == "" || w.pendingLogins == nil {
		return
	}
	if w.pendingLogins[p.PendingLoginKey] == p {
		delete(w.pendingLogins, p.PendingLoginKey)
	}
	p.PendingLoginKey = ""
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
		if !w.reservePendingLogin(p, key) {
			p.Send("Ktoś właśnie loguje się na tę postać. Podaj inne imię:")
			return
		}
		p.Username = pl.Capitalize(key)
		p.LoginAttempts = 0
		if w.Accounts.Exists(p.Username) {
			p.State = StateAskPassword
			p.SetEcho(false)
			p.Send(fmt.Sprintf("Witaj z powrotem, %s! Podaj hasło:", p.Username))
		} else {
			p.State = StateCreatePassword
			p.SetEcho(false)
			p.Send(fmt.Sprintf("Nowa postać %q. Podaj hasło (min. 3 znaki):", p.Username))
		}

	case StateAskPassword:
		acc, err := w.Accounts.Load(p.Username)
		if err != nil {
			p.SetEcho(true)
			w.releasePendingLogin(p)
			p.Send("Błąd odczytu konta. Podaj imię ponownie:")
			p.State = StateAskName
			return
		}
		ok, needsUpgrade := verifyPassword(trimmed, acc.PasswordSalt, acc.PasswordHash)
		if !ok {
			p.LoginAttempts++
			if p.LoginAttempts >= maxLoginAttempts {
				p.SetEcho(true)
				p.Send("Zbyt wiele nieudanych prób logowania. Połączenie zostaje zamknięte.")
				w.handlePlayerDisconnect(p)
				return
			}
			p.Send("Nieprawidłowe hasło. Spróbuj ponownie:")
			return
		}
		p.SetEcho(true)
		key := strings.ToLower(p.Username)
		if _, online := w.Players[key]; online {
			w.releasePendingLogin(p)
			p.Send("Ta postać jest już zalogowana. Podaj inne imię:")
			p.State = StateAskName
			return
		}
		if needsUpgrade {
			if newSalt, err := generateSalt(); err == nil {
				acc.PasswordSalt = newSalt
				acc.PasswordHash = hashPassword(trimmed, newSalt)
			}
		}
		p.PasswordHash = acc.PasswordHash
		p.PasswordSalt = acc.PasswordSalt
		p.WizardLevel = acc.WizardLevel
		p.HomeRoom = acc.HomeRoom
		p.AppearanceAdjs = acc.AppearanceAdjs
		p.Remembered = acc.Remembered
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
		// Force appearance selection on first login for legacy accounts when mudlib defines chargen migration.
		if len(p.AppearanceAdjs) == 0 {
			p.PendingLoginRoom = acc.RoomPath
			if w.startChargen(p, true, "appearance") {
				return
			}
			p.PendingLoginRoom = ""
		}
		w.enterWorld(p, acc.RoomPath)
		if needsUpgrade {
			_ = w.SavePlayer(p)
		}

	case StateCreatePassword:
		if utf8.RuneCountInString(trimmed) < 3 {
			p.Send("Hasło musi mieć co najmniej 3 znaki. Podaj hasło:")
			return
		}
		salt, err := generateSalt()
		if err != nil {
			p.SetEcho(true)
			p.Send("Wewnętrzny błąd generatora losowego. Spróbuj ponownie później.")
			w.handlePlayerDisconnect(p)
			return
		}
		p.SetEcho(true)
		p.PasswordSalt = salt
		p.PasswordHash = hashPassword(trimmed, salt)
		p.SetIdentity(p.Username, "male")
		p.SetStats([6]int{30, 28, 32, 24, 24, 26})
		p.Hunger = 800
		p.Thirst = 800
		if w.startChargen(p, false, "") {
			return
		}
		p.State = StateCreateGender
		p.Send("Wybierz płeć postaci ([m]ężczyzna / [k]obieta):")

	case StateChargen:
		w.handleChargenInput(p, line)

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
		w.finishNewCharacter(p, startRoom)

	case StateChooseStart:
		if w.Config == nil || len(w.Config.StartingLocations) == 0 {
			p.AddMoney(200)
			w.finishNewCharacter(p, w.StartingRoom)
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
		w.grantStartingMoney(p, *chosen)
		w.finishNewCharacter(p, chosen.RoomPath)
	}
}

func (w *World) resolveChargenScript() string {
	if w.ChargenScript != "" {
		return strings.TrimSuffix(strings.Trim(w.ChargenScript, "/"), ".gms")
	}
	if _, err := os.Stat(filepath.Join(w.MudlibPath, "chargen.gms")); err == nil {
		return "chargen"
	}
	return ""
}

func (w *World) startChargen(p *Player, isMigration bool, reason string) bool {
	script := w.resolveChargenScript()
	if script == "" {
		return false
	}
	obj, err := w.VM.NewObjectFromPath(w.MudlibPath, script)
	if err != nil {
		logrus.Errorf("Failed loading chargen script %q: %v", script, err)
		return false
	}
	method := "Start"
	var args []vm.Value
	if isMigration {
		method = "StartMigration"
		args = []vm.Value{vm.NewStringValue(reason)}
	}
	if !obj.HasMethod(method) {
		return false
	}
	p.ChargenObj = obj
	p.ChargenIsMigration = isMigration
	p.State = StateChargen
	ctx := w.newContext(p, nil, nil, nil)
	if _, err := w.VM.Call(obj, method, args, ctx); err != nil {
		logrus.Errorf("Chargen %q.%s failed: %v", script, method, err)
		p.ChargenObj = nil
		p.ChargenIsMigration = false
		return false
	}
	return true
}

func (w *World) handleChargenInput(p *Player, line string) {
	if p.ChargenObj == nil || !p.ChargenObj.HasMethod("OnInput") {
		w.completeChargen(p, w.StartingRoom)
		return
	}
	ctx := w.newContext(p, nil, nil, nil)
	if _, err := w.VM.Call(p.ChargenObj, "OnInput", []vm.Value{vm.NewStringValue(line)}, ctx); err != nil {
		logrus.Errorf("Chargen OnInput failed: %v", err)
		p.Send("Wystąpił błąd kreatora postaci. Spróbuj ponownie.")
	}
}

func (w *World) completeChargen(p *Player, startRoom string) {
	isMig := p.ChargenIsMigration
	migRoom := p.PendingLoginRoom
	p.ChargenObj = nil
	p.ChargenIsMigration = false
	p.PendingLoginRoom = ""
	if isMig {
		target := startRoom
		if target == "" {
			target = migRoom
		}
		w.enterWorld(p, target)
		_ = w.SavePlayer(p)
		return
	}
	if startRoom == "" {
		if p.HomeRoom != "" {
			startRoom = p.HomeRoom
		} else {
			startRoom = w.StartingRoom
		}
	}
	w.finishNewCharacter(p, startRoom)
}

func (w *World) finishNewCharacter(p *Player, startRoom string) {
	key := strings.ToLower(p.Username)
	if _, online := w.Players[key]; online || w.Accounts.Exists(p.Username) {
		w.releasePendingLogin(p)
		p.Send("Ta postać została właśnie zajęta. Podaj inne imię:")
		p.State = StateAskName
		return
	}
	p.HomeRoom = startRoom
	w.enterWorld(p, startRoom)
	_ = w.SavePlayer(p)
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
	w.releasePendingLogin(p)
	p.State = StatePlaying
	w.Players[strings.ToLower(p.Username)] = p
	welcomeTpl := "Witaj w świecie gry, %s! Wpisz 'pomoc', aby poznać komendy."
	if w.Config != nil && w.Config.WelcomeMsg != "" {
		welcomeTpl = w.Config.WelcomeMsg
	}
	p.Send(safeFmtString(welcomeTpl, p.Username))
	if err := w.MovePlayer(p, roomPath, "", false); err != nil {
		_ = w.MovePlayer(p, w.StartingRoom, "", false)
	}
	w.notifyPlayerMail(p)
	if p.WizardLevel > 0 && w.Reports != nil {
		if open := w.Reports.OpenCount(); open > 0 {
			p.Send(fmt.Sprintf("-------------------------------------------------------------\nSkrzynka czarodziejów: otwarte zgłoszenia (%d). Wpisz 'zgloszenia', aby przejrzeć.\n-------------------------------------------------------------", open))
		}
	}
	w.pushGMCPAll(p, false)
}

// safeFmtString formats tpl with args only when tpl contains the matching number of '%s' verbs.
func safeFmtString(tpl string, args ...string) string {
	if len(args) == 0 || !strings.Contains(tpl, "%s") {
		return tpl
	}
	out := tpl
	for _, a := range args {
		idx := strings.Index(out, "%s")
		if idx < 0 {
			break
		}
		out = out[:idx] + a + out[idx+2:]
	}
	return out
}

// SanitizeUserText strips ANSI/OSC escape sequences and control characters and clamps rune length.
func SanitizeUserText(s string, maxRunes int) string {
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		if s[i] == 0x1b {
			i++
			if i >= len(s) {
				break
			}
			switch s[i] {
			case '[': // CSI sequence ESC [ ... final byte 0x40..0x7E
				i++
				for i < len(s) && (s[i] < 0x40 || s[i] > 0x7E) {
					i++
				}
				if i < len(s) {
					i++
				}
			case ']': // OSC sequence ESC ] ... BEL or ST (ESC \)
				i++
				for i < len(s) {
					if s[i] == 0x07 {
						i++
						break
					}
					if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
						i += 2
						break
					}
					i++
				}
			default:
				i++
			}
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			continue
		}
		b.WriteRune(r)
	}
	res := strings.TrimSpace(b.String())
	if maxRunes > 0 && utf8.RuneCountInString(res) > maxRunes {
		runes := []rune(res)
		res = string(runes[:maxRunes])
	}
	return res
}
