package game

import (
	"fmt"
	"goMud/internal/pl"
	"strings"
)

// TrainingOption describes a single stat or skill that a trainer can teach up to MaxLevel.
type TrainingOption struct {
	Kind     string // "stat" or "skill"
	Key      string // e.g. "str", "parry", "haggle"
	StatIdx  int    // 0..5 for stats
	MaxLevel int
}

// TrainerConfig enables stat/skill training in a Room.
type TrainerConfig struct {
	TrainerTitle string
	Currency     string // currency system ID (defaults to world default currency)
	Options      []TrainingOption
}

func (tc *TrainerConfig) effectiveCurrency(reg *CurrencyRegistry) string {
	if tc == nil || tc.Currency == "" {
		return reg.DefaultSystemID()
	}
	return reg.NormalizeSystemID(tc.Currency)
}

// ExpDesc returns a purely descriptive Polish label for unspent experience points (zero raw numbers).
func ExpDesc(exp int) string {
	switch {
	case exp < 40:
		return "brak doświadczenia do spożytkowania"
	case exp < 120:
		return "niewielkie doświadczenie"
	case exp < 260:
		return "trochę doświadczenia gotowego na trening"
	case exp < 480:
		return "sporo doświadczenia gotowego na trening"
	case exp < 800:
		return "dużo doświadczenia — pora odwiedzić trenera"
	default:
		return "ogrom doświadczenia — koniecznie udaj się na trening!"
	}
}

func statDisplayName(idx int) string {
	switch idx {
	case StatSTR:
		return "Siła"
	case StatDEX:
		return "Zręczność"
	case StatCON:
		return "Wytrzymałość"
	case StatINT:
		return "Inteligencja"
	case StatWIS:
		return "Mądrość"
	case StatDIS:
		return "Dyscyplina"
	default:
		return "Cecha"
	}
}

// ParseStatKey resolves Polish stat names (and internal GMSL keys when called from bindings).
func ParseStatKey(key string) (int, bool) {
	switch pl.Normalize(key) {
	case "str", "sila", "sile", "sily":
		return StatSTR, true
	case "dex", "zrecznosc", "zrecznosci":
		return StatDEX, true
	case "con", "wytrzymalosc", "wytrzymalosci", "kondycja", "kondycje":
		return StatCON, true
	case "int", "inteligencja", "inteligencje", "inteligencji":
		return StatINT, true
	case "wis", "madrosc", "madrosci":
		return StatWIS, true
	case "dis", "dyscyplina", "dyscypline", "dyscypliny":
		return StatDIS, true
	default:
		return -1, false
	}
}

// ParsePlayerStatName resolves strictly Polish stat names typed by a player.
func ParsePlayerStatName(key string) (int, bool) {
	switch pl.Normalize(key) {
	case "sila", "sile", "sily":
		return StatSTR, true
	case "zrecznosc", "zrecznosci":
		return StatDEX, true
	case "wytrzymalosc", "wytrzymalosci", "kondycja", "kondycje":
		return StatCON, true
	case "inteligencja", "inteligencje", "inteligencji":
		return StatINT, true
	case "madrosc", "madrosci":
		return StatWIS, true
	case "dyscyplina", "dyscypline", "dyscypliny":
		return StatDIS, true
	default:
		return -1, false
	}
}

// ParseTrainingTarget resolves strictly Polish stat or skill names typed by a player.
func ParseTrainingTarget(w *World, query string) (kind string, key string, statIdx int, ok bool) {
	nq := pl.Normalize(query)
	if nq == "" {
		return "", "", -1, false
	}
	if idx, isStat := ParsePlayerStatName(nq); isStat {
		return "stat", nq, idx, true
	}
	if w != nil && w.Config != nil {
		if pl.Normalize(w.Config.Magic.SkillName) == nq {
			return "skill", SkillMagic, -1, true
		}
		for _, a := range w.Config.Magic.SkillAliases {
			if pl.Normalize(a) == nq {
				return "skill", SkillMagic, -1, true
			}
		}
	}
	switch {
	case nq == "obrona" || nq == "obrone" || nq == "obrony":
		return "skill", SkillDefence, -1, true
	case nq == "parowanie" || nq == "parowania":
		return "skill", SkillParry, -1, true
	case nq == "walka wrecz" || nq == "walke wrecz" || nq == "wrecz" || nq == "piesci":
		return "skill", SkillUnarmCombat, -1, true
	case nq == "miecze" || nq == "miecz" || nq == "miecze i ostrza" || nq == "ostrza":
		return "skill", SkillWepSword, -1, true
	case nq == "obuchowe" || nq == "bronie obuchowe" || nq == "palki" || nq == "obuchy":
		return "skill", SkillWepClub, -1, true
	case nq == "mloty" || nq == "mlot" || nq == "mloty bojowe":
		return "skill", SkillWepWarhammer, -1, true
	case nq == "noze" || nq == "noz" || nq == "sztylety" || nq == "noze i sztylety":
		return "skill", SkillWepKnife, -1, true
	case nq == "targowanie" || nq == "targowanie sie" || nq == "handel":
		return "skill", SkillHaggle, -1, true
	case nq == "magia" || nq == "magie" || nq == "magii":
		return "skill", SkillMagic, -1, true
	case nq == "bron palna" || nq == "broni palnej" || nq == "palna" || nq == "strzelanie" || nq == "strzelectwo":
		return "skill", SkillFirearms, -1, true
	}
	return "", "", -1, false
}

// TrainingCosts computes EXP cost, monetary fee (in trainer's currency), and fatigue cost for one lesson.
func TrainingCosts(reg *CurrencyRegistry, opt TrainingOption, currentVal int, currencyID string) (expCost, moneyCost, physFatigue, mentFatigue int) {
	if reg == nil {
		reg = sharedFallbackCurrencies
	}
	if opt.Kind == "stat" {
		expCost = 140 + currentVal*8
		baseFee := 20 + currentVal
		moneyCost = reg.ConvertValueToCurrency(baseFee, currencyID, 1.0)
		if opt.StatIdx == StatINT || opt.StatIdx == StatWIS || opt.StatIdx == StatDIS {
			physFatigue = 80
			mentFatigue = 350
		} else {
			physFatigue = 350
			mentFatigue = 120
		}
		return
	}
	expCost = 90 + currentVal*5
	baseFee := 15 + currentVal
	moneyCost = reg.ConvertValueToCurrency(baseFee, currencyID, 1.0)
	if opt.Key == SkillHaggle || opt.Key == SkillMagic {
		physFatigue = 60
		mentFatigue = 320
	} else {
		physFatigue = 300
		mentFatigue = 140
	}
	return
}

func (tc *TrainerConfig) optionLabel(w *World, opt TrainingOption) string {
	if opt.Kind == "stat" {
		return statDisplayName(opt.StatIdx)
	}
	return SkillDisplayNameFor(w, opt.Key)
}

func (w *World) cmdTrainingList(p *Player) {
	r := p.Room
	if r == nil || r.Trainer == nil || len(r.Trainer.Options) == 0 {
		p.Send("Nie ma tu nikogo, kto prowadziłby treningi.")
		return
	}
	reg := activeCurrencies(w)
	tc := r.Trainer
	cur := tc.effectiveCurrency(reg)
	sys := reg.GetSystem(cur)
	title := tc.TrainerTitle
	if title == "" {
		title = "Mistrz"
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("=== Szkolenie u: %s (waluta: %s) ===\n", title, sys.DisplayName))
	for _, opt := range tc.Options {
		label := tc.optionLabel(w, opt)
		var curVal int
		if opt.Kind == "stat" {
			curVal = p.Stats[opt.StatIdx]
		} else {
			curVal = p.Skill(opt.Key)
		}
		expCost, fee, _, _ := TrainingCosts(reg, opt, curVal, cur)
		status := "za mało doświadczenia"
		if curVal >= opt.MaxLevel {
			status = "osiągnięto limit mistrza"
		} else if p.Exp >= expCost {
			status = "gotowe do treningu"
		}
		priceStr := reg.FormatExactCurrency(cur, fee, pl.MIA)
		b.WriteString(fmt.Sprintf("  %s : %s [%s]\n",
			padRightRunes(label, 18), padRightRunes(priceStr, 26), status))
	}
	b.WriteString("Użycie: trenuj <cecha lub umiejętność> (np. 'trenuj parowanie', 'trenuj sile').")
	p.Send(b.String())
}

func (w *World) cmdTrain(p *Player, args string) {
	r := p.Room
	if r == nil || r.Trainer == nil || len(r.Trainer.Options) == 0 {
		p.Send("Nie ma tu nikogo, kto mógłby cię szkolić.")
		return
	}
	if p.InCombat {
		p.Send("Nie możesz trenować w środku walki!")
		return
	}
	clean := strings.TrimSpace(args)
	if clean == "" {
		w.cmdTrainingList(p)
		return
	}

	kind, key, statIdx, ok := ParseTrainingTarget(w, clean)
	if !ok {
		p.Send("Nie rozpoznaję takiej cechy ani umiejętności. Wpisz 'trening', aby zobaczyć ofertę tutejszego mistrza.")
		return
	}

	tc := r.Trainer
	var matched *TrainingOption
	for i := range tc.Options {
		opt := &tc.Options[i]
		if opt.Kind == kind {
			if (kind == "stat" && opt.StatIdx == statIdx) || (kind == "skill" && opt.Key == key) {
				matched = opt
				break
			}
		}
	}
	if matched == nil {
		p.Send(fmt.Sprintf("%s kręci głową: „Tego tutaj nie uczę. Wpisz 'trening', żeby sprawdzić, w czym mogę ci pomóc.”", tc.TrainerTitle))
		return
	}

	var curVal int
	if matched.Kind == "stat" {
		curVal = p.Stats[matched.StatIdx]
	} else {
		curVal = p.Skill(matched.Key)
	}
	if curVal >= matched.MaxLevel {
		p.Send(fmt.Sprintf("%s uśmiecha się z uznaniem: „Niczego więcej już cię w tej dziedzinie nie nauczę — poszukaj lepszego mistrza.”", tc.TrainerTitle))
		return
	}

	reg := activeCurrencies(w)
	cur := tc.effectiveCurrency(reg)
	expCost, fee, physF, mentF := TrainingCosts(reg, *matched, curVal, cur)

	if p.Exp < expCost {
		p.Send(fmt.Sprintf("%s przygląda ci się uważnie: „Masz jeszcze za mało praktycznego doświadczenia, żeby ten trening miał sens. Zdobądź więcej ogłady na szlaku lub w boju i wróć później.”", tc.TrainerTitle))
		return
	}

	fem := p.Gender == "female"
	if p.PhysicalFatiguePct() >= 85 && physF >= 150 {
		if fem {
			p.Send("Jesteś zbyt wyczerpana fizycznie na taki wysiłek — odpocznij najpierw chwilę.")
		} else {
			p.Send("Jesteś zbyt wyczerpany fizycznie na taki wysiłek — odpocznij najpierw chwilę.")
		}
		return
	}
	if p.MentalFatiguePct() >= 85 && mentF >= 150 {
		if fem {
			p.Send("Jesteś zbyt wyczerpana psychicznie, by skupić się na nauce — odpocznij chwilę.")
		} else {
			p.Send("Jesteś zbyt wyczerpany psychicznie, by skupić się na nauce — odpocznij chwilę.")
		}
		return
	}

	if p.GetCurrency(cur) < fee {
		p.Send(fmt.Sprintf("%s wyciąga dłoń: „Lekcja kosztuje %s (przyjmuję: %s) — nie masz tyle przy sobie.”",
			tc.TrainerTitle, reg.FormatExactCurrency(cur, fee, pl.BIE), reg.GetSystem(cur).DisplayName))
		return
	}

	// Execute training!
	p.Resting = false
	w.cancelCounting(p, false)
	p.Exp -= expCost
	p.SpendCurrency(cur, fee)
	p.AddFatigue(physF, mentF)

	label := tc.optionLabel(w, *matched)
	if matched.Kind == "stat" {
		oldDesc := StatDesc(curVal)
		newVal := curVal + 2
		if newVal > matched.MaxLevel {
			newVal = matched.MaxLevel
		}
		p.Stats[matched.StatIdx] = newVal
		if matched.StatIdx == StatCON || matched.StatIdx == StatSTR {
			newMax := p.ComputeMaxHP()
			if newMax > p.MaxHP {
				p.HP += newMax - p.MaxHP
				p.MaxHP = newMax
			}
		}
		if matched.StatIdx == StatINT || matched.StatIdx == StatWIS || matched.StatIdx == StatDIS {
			newMaxMana := p.ComputeMaxMana()
			if newMaxMana > p.MaxMana {
				p.Mana += newMaxMana - p.MaxMana
				p.MaxMana = newMaxMana
			}
		}
		newDesc := StatDesc(newVal)
		msg := fmt.Sprintf("Płacisz %s i odbywasz intensywny trening pod okiem: %s. Twoja %s wyraźnie wzrasta!",
			reg.FormatExactCurrency(cur, fee, pl.BIE), tc.TrainerTitle, label)
		if newDesc != oldDesc {
			msg += fmt.Sprintf(" Czujesz prawdziwy przełom — twoja %s jest teraz %s!", label, newDesc)
		}
		p.Send(msg)
	} else {
		oldDesc := SkillDesc(curVal)
		newVal := curVal + 4
		if newVal > matched.MaxLevel {
			newVal = matched.MaxLevel
		}
		p.SetSkill(matched.Key, newVal)
		newDesc := SkillDesc(newVal)
		msg := fmt.Sprintf("Płacisz %s i ćwiczysz zawzięcie pod okiem: %s. Twoja biegłość w „%s” rośnie!",
			reg.FormatExactCurrency(cur, fee, pl.BIE), tc.TrainerTitle, label)
		if newDesc != oldDesc {
			msg += fmt.Sprintf(" Czujesz wyraźny postęp — twoje umiejętności (%s) są teraz %s!", label, newDesc)
		}
		p.Send(msg)
	}

	r.BroadcastVisibleFor(func(viewer *Player) string {
		return fmt.Sprintf("%s odbywa wyczerpujące szkolenie pod okiem: %s.", viewer.PlayerNameFor(p, pl.MIA, true), tc.TrainerTitle)
	}, p)
	w.pushGMCPCharStats(p, false)
	w.pushGMCPCharVitals(p, false)
	w.pushGMCPCharMoney(p, false)
	w.pushGMCPCharStatus(p, false)
}
