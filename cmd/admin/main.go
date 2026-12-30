package main

import (
	"fmt"
	"goMud/internal/game"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func defaultDataDir() string {
	if fi, err := os.Stat("/data/players"); err == nil && fi.IsDir() {
		return "/data"
	}
	if fi, err := os.Stat("/data"); err == nil && fi.IsDir() {
		return "/data"
	}
	return "data"
}

func usage() {
	fmt.Fprintf(os.Stderr, `GoMud Service Admin CLI

Użycie:
  gomud-admin promote <gracz> [--level N] [--data DIR]   Nadaje uprawnienia czarodzieja (domyślnie poziom 1)
  gomud-admin demote  <gracz> [--data DIR]               Cofa uprawnienia czarodzieja (poziom 0)
  gomud-admin wizards [--data DIR]                       Wyświetla listę czarodziejów
  gomud-admin reports [--all] [--data DIR]               Wyświetla zgłoszenia ze skrzynki czarodziejów

Przykłady:
  gomud-admin promote marek
  gomud-admin promote marek --level 2 --data /data
  docker exec gomud gomud-admin promote marek
`)
}

func parseArgs(args []string) (pos []string, flags map[string]string, boolFlags map[string]bool) {
	flags = make(map[string]string)
	boolFlags = make(map[string]bool)
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "--") {
			kv := strings.TrimPrefix(a, "--")
			if eq := strings.IndexByte(kv, '='); eq >= 0 {
				flags[kv[:eq]] = kv[eq+1:]
				continue
			}
			if kv == "all" || kv == "help" {
				boolFlags[kv] = true
				continue
			}
			if i+1 < len(args) {
				flags[kv] = args[i+1]
				i++
			}
			continue
		}
		if a == "-h" {
			boolFlags["help"] = true
			continue
		}
		pos = append(pos, a)
	}
	return pos, flags, boolFlags
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	pos, flags, boolFlags := parseArgs(os.Args[1:])
	if boolFlags["help"] || len(pos) == 0 {
		usage()
		return
	}

	dataDir := flags["data"]
	if dataDir == "" {
		dataDir = defaultDataDir()
	}

	subcmd := strings.ToLower(pos[0])
	switch subcmd {
	case "promote":
		if len(pos) < 2 {
			fmt.Fprintln(os.Stderr, "Błąd: podaj nazwę gracza (np. gomud-admin promote verdin)")
			os.Exit(1)
		}
		level := 1
		if lvStr, ok := flags["level"]; ok {
			n, err := strconv.Atoi(lvStr)
			if err != nil || n < 1 {
				fmt.Fprintf(os.Stderr, "Błąd: nieprawidłowy poziom czarodzieja %q (musi być >= 1)\n", lvStr)
				os.Exit(1)
			}
			level = n
		}
		acc, err := game.SetPlayerWizardLevel(dataDir, pos[1], level)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Błąd:", err)
			os.Exit(1)
		}
		fmt.Printf("OK: Gracz %s otrzymał uprawnienia czarodzieja (poziom %d) [data: %s].\n", acc.Username, acc.WizardLevel, dataDir)

	case "demote":
		if len(pos) < 2 {
			fmt.Fprintln(os.Stderr, "Błąd: podaj nazwę gracza (np. gomud-admin demote verdin)")
			os.Exit(1)
		}
		acc, err := game.SetPlayerWizardLevel(dataDir, pos[1], 0)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Błąd:", err)
			os.Exit(1)
		}
		fmt.Printf("OK: Uprawnienia czarodzieja dla gracza %s zostały cofnięte [data: %s].\n", acc.Username, dataDir)

	case "wizards":
		wizards, err := game.ListWizards(dataDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Błąd:", err)
			os.Exit(1)
		}
		if len(wizards) == 0 {
			fmt.Printf("Brak czarodziejów w %s.\n", dataDir)
			return
		}
		fmt.Printf("=== Czarodzieje (%d) ===\n", len(wizards))
		for _, w := range wizards {
			fmt.Printf("  %-20s poziom %d\n", w.Username, w.WizardLevel)
		}

	case "reports":
		rs := game.NewReportService(filepath.Join(dataDir, "reports"))
		list, err := rs.List(boolFlags["all"])
		if err != nil {
			fmt.Fprintln(os.Stderr, "Błąd:", err)
			os.Exit(1)
		}
		if len(list) == 0 {
			fmt.Println("Brak zgłoszeń w skrzynce czarodziejów.")
			return
		}
		fmt.Printf("=== Skrzynka Czarodziejów (%d) ===\n", len(list))
		for _, r := range list {
			fmt.Printf("  #%d [%s] %s | %s (%s) [%s] | od: %s\n      %s\n",
				r.ID, strings.ToUpper(r.Status), r.CreatedAt.Format("2006-01-02 15:04"),
				r.TargetName, r.TargetKind, r.TargetScript, r.Reporter, strings.ReplaceAll(r.Body, "\n", " / "))
		}

	default:
		fmt.Fprintf(os.Stderr, "Nieznana podkomenda: %q\n\n", subcmd)
		usage()
		os.Exit(1)
	}
}
