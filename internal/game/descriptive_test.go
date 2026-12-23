package game

import (
	"goMud/internal/pl"
	"strings"
	"testing"
)

func TestDescriptiveOutputNoRawNumbersOrSkillKeys(t *testing.T) {
	desc := pl.NewDescriptor()
	desc.SetName(pl.NewSimpleNoun("Kowalski", pl.MeskiOs))
	l := NewLiving(desc)
	l.Money = 42
	l.SetStats([6]int{30, 48, 25, 18, 60, 10})
	l.Skills[SkillDefence] = 25
	l.Skills[SkillParry] = 45
	l.Skills[SkillUnarmCombat] = 15
	l.Skills[SkillWepSword] = 75

	// Status must use Polish names and descriptive scales; no raw numbers.
	status := l.FormatStatus()
	for _, want := range []string{
		"Kondycja      : w pełni sił",
		"Zmęczenie     : wypoczęty",
		"Psychika      : w pełni skupiony",
		"Doświadczenie : brak doświadczenia do spożytkowania",
		"Pieniądze     : wiele monet",
		"Siła", "przeciętna",
		"Zręczność", "bardzo dobra",
		"Obrona", "przeciętne",
		"Parowanie", "dobre",
		"Walka wręcz", "podstawowe",
		"Miecze i ostrza", "biegłe",
	} {
		if !strings.Contains(status, want) {
			t.Errorf("FormatStatus missing %q:\n%s", want, status)
		}
	}
	for _, forbidden := range []string{
		"HP", "parry", "unarm_combat", "wep_sword", "defence",
		"42", "30", "48", "25", "18", "60", "45", "15", "75", "/",
	} {
		if strings.Contains(status, forbidden) {
			t.Errorf("FormatStatus leaked forbidden token %q:\n%s", forbidden, status)
		}
	}

	// Low HP description (male & female)
	l.HP = l.MaxHP / 20
	if got := l.HealthDesc(); got != "ledwo żywy" {
		t.Errorf("expected 'ledwo żywy' at 5%% HP, got %q", got)
	}
	l.Gender = "female"
	if got := l.HealthDesc(); got != "ledwo żywa" {
		t.Errorf("expected 'ledwo żywa' for female at 5%% HP, got %q", got)
	}

	// Inventory must show descriptive encumbrance instead of kg numbers
	inv := l.FormatInventory()
	if strings.Contains(inv, "kg") || strings.Contains(inv, "/") {
		t.Errorf("FormatInventory leaked numeric weight:\n%s", inv)
	}
	if !strings.Contains(inv, "niemal nic nie dźwigasz") {
		t.Errorf("FormatInventory missing descriptive encumbrance:\n%s", inv)
	}

	// Light and drink item inspection must be descriptive (no seconds or N/M servings)
	flare := NewItem("flare_1", "test/flara", nil)
	flare.Desc.SetName(pl.NewSimpleNoun("flara", pl.Zenski))
	flare.IsLight = true
	flare.Lit = true
	flare.BurnSecondsLeft = 120
	flare.MaxBurnSeconds = 300
	flareInspect := flare.InspectText()
	if strings.Contains(flareInspect, "120") || strings.Contains(flareInspect, " s)") {
		t.Errorf("light InspectText leaked burn seconds:\n%s", flareInspect)
	}

	canteen := NewItem("canteen_1", "test/manierka", nil)
	canteen.Desc.SetName(pl.NewSimpleNoun("manierka", pl.Zenski))
	canteen.IsDrink = true
	canteen.Servings = 2
	canteen.MaxServings = 4
	canteen.DrinkName = "czysta woda"
	canteenInspect := canteen.InspectText()
	if strings.Contains(canteenInspect, "2/4") || strings.Contains(canteenInspect, "porcji") {
		t.Errorf("drink InspectText leaked numeric servings:\n%s", canteenInspect)
	}
	if !strings.Contains(canteenInspect, "w połowie pełny") {
		t.Errorf("drink InspectText missing descriptive fill level:\n%s", canteenInspect)
	}
}
