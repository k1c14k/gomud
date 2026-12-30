package game

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// AdminQueueCommand represents an out-of-band administrative action dropped by gomud-admin CLI
// so a live running server applies changes immediately without overwriting them on auto-save.
type AdminQueueCommand struct {
	Action    string    `json:"action"` // "set_wizard"
	Username  string    `json:"username"`
	Level     int       `json:"level"`
	CreatedAt time.Time `json:"created_at"`
}

func adminQueueDir(dataPath string) string {
	return filepath.Join(dataPath, "admin_queue")
}

// SetPlayerWizardLevel updates a player's WizardLevel atomically on disk AND enqueues
// a live sync command for a running server (so online players are promoted immediately
// and never overwritten by periodic auto-save).
func SetPlayerWizardLevel(dataPath, username string, level int) (*SavedAccount, error) {
	trimmed := strings.TrimSpace(username)
	if !isValidUsername(trimmed) {
		return nil, fmt.Errorf("nieprawidłowa nazwa gracza: %q", username)
	}
	if level < 0 {
		return nil, fmt.Errorf("poziom czarodzieja nie może być ujemny: %d", level)
	}
	store := NewAccountStore(filepath.Join(dataPath, "players"))
	acc, err := store.Load(trimmed)
	if err != nil {
		return nil, fmt.Errorf("nie znaleziono konta gracza %q w %s: %w", trimmed, store.dir, err)
	}
	acc.WizardLevel = level
	if err := store.Save(acc); err != nil {
		return nil, fmt.Errorf("błąd zapisu konta %q: %w", acc.Username, err)
	}

	// Enqueue live update for running server (best effort, atomic write)
	qDir := adminQueueDir(dataPath)
	cmd := AdminQueueCommand{
		Action:    "set_wizard",
		Username:  acc.Username,
		Level:     level,
		CreatedAt: time.Now(),
	}
	if b, err := json.Marshal(cmd); err == nil {
		fname := fmt.Sprintf("wiz_%d_%s.json", time.Now().UnixNano(), strings.ToLower(acc.Username))
		_ = writeFileAtomicSync(qDir, filepath.Join(qDir, fname), b)
	}
	return acc, nil
}

// ListWizards returns all saved player accounts with WizardLevel > 0 sorted by username.
func ListWizards(dataPath string) ([]SavedAccount, error) {
	playersDir := filepath.Join(dataPath, "players")
	entries, err := os.ReadDir(playersDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var wizards []SavedAccount
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(playersDir, entry.Name()))
		if err != nil {
			continue
		}
		var acc SavedAccount
		if err := json.Unmarshal(b, &acc); err != nil {
			continue
		}
		if acc.WizardLevel > 0 {
			wizards = append(wizards, acc)
		}
	}
	sort.Slice(wizards, func(i, j int) bool {
		return strings.ToLower(wizards[i].Username) < strings.ToLower(wizards[j].Username)
	})
	return wizards, nil
}

// tickAdminQueue processes out-of-band commands dropped by gomud-admin CLI on the VM goroutine.
func (w *World) tickAdminQueue() {
	if w.DataPath == "" {
		return
	}
	qDir := adminQueueDir(w.DataPath)
	entries, err := os.ReadDir(qDir)
	if err != nil {
		return
	}
	// Process in filename order (timestamp-prefixed)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		full := filepath.Join(qDir, name)
		b, err := os.ReadFile(full)
		_ = os.Remove(full)
		if err != nil {
			continue
		}
		var cmd AdminQueueCommand
		if err := json.Unmarshal(b, &cmd); err != nil {
			continue
		}
		switch cmd.Action {
		case "set_wizard":
			key := strings.ToLower(strings.TrimSpace(cmd.Username))
			if p, online := w.Players[key]; online && p != nil {
				oldLv := p.WizardLevel
				p.WizardLevel = cmd.Level
				if cmd.Level > 0 && oldLv == 0 {
					p.Send(fmt.Sprintf("Zostałeś mianowany czarodziejem (poziom %d)! Masz teraz dostęp do skrzynki zgłoszeń ('zgloszenia').", cmd.Level))
				} else if cmd.Level == 0 && oldLv > 0 {
					p.Send("Twoje uprawnienia czarodzieja zostały cofnięte.")
				} else if cmd.Level != oldLv {
					p.Send(fmt.Sprintf("Twój poziom czarodzieja został zmieniony na %d.", cmd.Level))
				}
				_ = w.SavePlayer(p)
				if p.Room != nil {
					w.pushGMCPRoomEntitiesToPlayer(p, p.Room)
				}
			}
		}
	}
}
