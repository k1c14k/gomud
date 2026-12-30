package game

import (
	"goMud/internal/pl"
	"strings"
)

// Weapon types (matching wa_types.h).
const (
	WepUnarmed   = "unarmed"
	WepClub      = "club"
	WepSword     = "sword"
	WepWarhammer = "warhammer"
	WepKnife     = "knife"
	WepFirearm   = "firearm"
)

// Damage types bitmask (matching wa_types.h).
const (
	DmgSlash    = 1 // W_SLASH (tnące)
	DmgBludgeon = 2 // W_BLUDGEON (obuchowe)
	DmgImpale   = 4 // W_IMPALE (kłute)
)

// Weapon hands requirement.
const (
	HandsAny  = 1 // W_ANYH
	HandsBoth = 2 // W_BOTH
)

// Armour / Hit locations.
type HitLoc string

const (
	LocHead   HitLoc = "head"
	LocBody   HitLoc = "body"
	LocArms   HitLoc = "arms"
	LocLegs   HitLoc = "legs"
	LocFeet   HitLoc = "feet"
	LocShield HitLoc = "shield"
)

func ParseHitLoc(s string) HitLoc {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "head", "a_head", "glowa":
		return LocHead
	case "body", "a_body", "tulow", "korpus":
		return LocBody
	case "arms", "a_arms", "ramiona", "rece":
		return LocArms
	case "legs", "a_legs", "nogi":
		return LocLegs
	case "feet", "a_feet", "stopy":
		return LocFeet
	case "shield", "a_shield", "tarcza":
		return LocShield
	default:
		return LocBody
	}
}

func HitLocPolishBIE(loc HitLoc) string {
	switch loc {
	case LocHead:
		return "głowę"
	case LocBody:
		return "tułów"
	case LocArms:
		return "ramię"
	case LocLegs:
		return "nogę"
	case LocFeet:
		return "stopę"
	case LocShield:
		return "tarczę"
	default:
		return "ciało"
	}
}

// Skill keys (matching ss_types.h).
const (
	SkillDefence      = "defence"
	SkillParry        = "parry"
	SkillUnarmCombat  = "unarm_combat"
	SkillWepSword     = "wep_sword"
	SkillWepClub      = "wep_club"
	SkillWepWarhammer = "wep_warhammer"
	SkillWepKnife     = "wep_knife"
	SkillHaggle       = "haggle"
	SkillMagic        = "magic"
	SkillFirearms     = "firearms"
)

func WeaponTypeToSkill(wt string) string {
	switch strings.ToLower(wt) {
	case WepSword:
		return SkillWepSword
	case WepClub:
		return SkillWepClub
	case WepWarhammer:
		return SkillWepWarhammer
	case WepKnife:
		return SkillWepKnife
	case WepFirearm:
		return SkillFirearms
	default:
		return SkillUnarmCombat
	}
}

// Stat indices (matching LPmud set_stats({STR, DEX, CON, INT, WIS, DIS})).
const (
	StatSTR = 0
	StatDEX = 1
	StatCON = 2
	StatINT = 3
	StatWIS = 4
	StatDIS = 5
)

// Direction canonicalization & Polish arrival phrases.
type DirectionInfo struct {
	Canonical   string
	Display     string
	LeavePhrase string
	EnterPhrase string
	Aliases     []string
}

var standardDirections = []DirectionInfo{
	{
		Canonical:   "polnoc",
		Display:     "północ",
		LeavePhrase: "na północ",
		EnterPhrase: "z południa",
		Aliases:     []string{"n", "polnoc", "pn"},
	},
	{
		Canonical:   "poludnie",
		Display:     "południe",
		LeavePhrase: "na południe",
		EnterPhrase: "z północy",
		Aliases:     []string{"s", "poludnie", "pd"},
	},
	{
		Canonical:   "wschod",
		Display:     "wschód",
		LeavePhrase: "na wschód",
		EnterPhrase: "z zachodu",
		Aliases:     []string{"e", "wschod", "wsch"},
	},
	{
		Canonical:   "zachod",
		Display:     "zachód",
		LeavePhrase: "na zachód",
		EnterPhrase: "ze wschodu",
		Aliases:     []string{"w", "zachod", "zach"},
	},
	{
		Canonical:   "polnocny-wschod",
		Display:     "północny wschód",
		LeavePhrase: "na północny wschód",
		EnterPhrase: "z południowego zachodu",
		Aliases:     []string{"ne", "polnocny-wschod", "polnocny wschod", "pn-wsch"},
	},
	{
		Canonical:   "polnocny-zachod",
		Display:     "północny zachód",
		LeavePhrase: "na północny zachód",
		EnterPhrase: "z południowego wschodu",
		Aliases:     []string{"nw", "polnocny-zachod", "polnocny zachod", "pn-zach"},
	},
	{
		Canonical:   "poludniowy-wschod",
		Display:     "południowy wschód",
		LeavePhrase: "na południowy wschód",
		EnterPhrase: "z północnego zachodu",
		Aliases:     []string{"se", "poludniowy-wschod", "poludniowy wschod", "pd-wsch"},
	},
	{
		Canonical:   "poludniowy-zachod",
		Display:     "południowy zachód",
		LeavePhrase: "na południowy zachód",
		EnterPhrase: "z północnego wschodu",
		Aliases:     []string{"sw", "poludniowy-zachod", "poludniowy zachod", "pd-zach"},
	},
	{
		Canonical:   "gora",
		Display:     "góra",
		LeavePhrase: "w górę",
		EnterPhrase: "z dołu",
		Aliases:     []string{"u", "gora", "g"},
	},
	{
		Canonical:   "dol",
		Display:     "dół",
		LeavePhrase: "w dół",
		EnterPhrase: "z góry",
		Aliases:     []string{"d", "dol"},
	},
}

func LookupDirection(input string) (DirectionInfo, bool) {
	norm := pl.Normalize(input)
	for _, d := range standardDirections {
		if d.Canonical == norm {
			return d, true
		}
		for _, a := range d.Aliases {
			if a == norm {
				return d, true
			}
		}
	}
	return DirectionInfo{}, false
}

// OppositeDirection returns the canonical reverse direction for standard compass/vertical exits.
func OppositeDirection(input string) string {
	dir := input
	if info, ok := LookupDirection(input); ok {
		dir = info.Canonical
	}
	switch dir {
	case "polnoc":
		return "poludnie"
	case "poludnie":
		return "polnoc"
	case "wschod":
		return "zachod"
	case "zachod":
		return "wschod"
	case "polnocny-wschod":
		return "poludniowy-zachod"
	case "poludniowy-zachod":
		return "polnocny-wschod"
	case "polnocny-zachod":
		return "poludniowy-wschod"
	case "poludniowy-wschod":
		return "polnocny-zachod"
	case "gora":
		return "dol"
	case "dol":
		return "gora"
	default:
		return dir
	}
}
