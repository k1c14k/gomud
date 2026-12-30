package game

import (
	"encoding/json"
	"fmt"
	"goMud/internal/pl"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	MaxWizardReports    = 1000
	MaxReportBodyRunes  = 4000
	MaxReportBodyLines  = 60
	wizardInboxFilename = "wizard_inbox.json"
)

type BugReport struct {
	ID           int       `json:"id"`
	CreatedAt    time.Time `json:"created_at"`
	Reporter     string    `json:"reporter"`
	RoomPath     string    `json:"room_path"`
	RoomShort    string    `json:"room_short"`
	TargetKind   string    `json:"target_kind"` // "room", "item", "npc", "room_item", "transport", "general"
	TargetName   string    `json:"target_name"`
	TargetScript string    `json:"target_script,omitempty"`
	Heading      string    `json:"heading"`
	Body         string    `json:"body"`
	Status       string    `json:"status"` // "open", "resolved"
	ResolvedBy   string    `json:"resolved_by,omitempty"`
	ResolvedAt   time.Time `json:"resolved_at,omitempty"`
}

type BugReportDraft struct {
	RoomPath     string
	RoomShort    string
	TargetKind   string
	TargetName   string
	TargetScript string
	Heading      string
	Lines        []string
}

type wizardInboxFile struct {
	NextID  int         `json:"next_id"`
	Reports []BugReport `json:"reports"`
}

// ReportService stores player bug reports in a shared persistent wizards' inbox.
type ReportService struct {
	dir string
	mu  sync.Mutex
}

func NewReportService(dir string) *ReportService {
	return &ReportService{dir: dir}
}

func (rs *ReportService) inboxPath() string {
	return filepath.Join(rs.dir, wizardInboxFilename)
}

func (rs *ReportService) loadLocked() (*wizardInboxFile, error) {
	b, err := os.ReadFile(rs.inboxPath())
	if err != nil {
		if os.IsNotExist(err) {
			return &wizardInboxFile{NextID: 1}, nil
		}
		return nil, err
	}
	var box wizardInboxFile
	if err := json.Unmarshal(b, &box); err != nil {
		return nil, err
	}
	if box.NextID <= 0 {
		maxID := 0
		for _, r := range box.Reports {
			if r.ID > maxID {
				maxID = r.ID
			}
		}
		box.NextID = maxID + 1
	}
	return &box, nil
}

func (rs *ReportService) saveLocked(box *wizardInboxFile) error {
	b, err := json.MarshalIndent(box, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomicSync(rs.dir, rs.inboxPath(), b)
}

func (rs *ReportService) Add(rep BugReport) (BugReport, error) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	box, err := rs.loadLocked()
	if err != nil {
		return BugReport{}, err
	}
	if len(box.Reports) >= MaxWizardReports {
		// Trim oldest resolved reports first if full; otherwise oldest entry
		trimmed := false
		for i, r := range box.Reports {
			if r.Status == "resolved" {
				box.Reports = append(box.Reports[:i], box.Reports[i+1:]...)
				trimmed = true
				break
			}
		}
		if !trimmed {
			box.Reports = box.Reports[1:]
		}
	}

	cleanLines := strings.Split(rep.Body, "\n")
	if len(cleanLines) > MaxReportBodyLines {
		cleanLines = cleanLines[:MaxReportBodyLines]
	}
	for i, l := range cleanLines {
		cleanLines[i] = SanitizeUserText(l, 240)
	}
	cleanBody := strings.Join(cleanLines, "\n")
	if utf8.RuneCountInString(cleanBody) > MaxReportBodyRunes {
		cleanBody = string([]rune(cleanBody)[:MaxReportBodyRunes])
	}

	rep.ID = box.NextID
	box.NextID++
	rep.CreatedAt = time.Now()
	rep.Reporter = SanitizeUserText(rep.Reporter, 32)
	rep.RoomPath = SanitizeUserText(rep.RoomPath, 180)
	rep.RoomShort = SanitizeUserText(rep.RoomShort, 120)
	rep.TargetName = SanitizeUserText(rep.TargetName, 120)
	rep.TargetScript = SanitizeUserText(rep.TargetScript, 180)
	rep.Heading = SanitizeUserText(rep.Heading, 160)
	rep.Body = cleanBody
	rep.Status = "open"

	box.Reports = append(box.Reports, rep)
	if err := rs.saveLocked(box); err != nil {
		return BugReport{}, err
	}
	return rep, nil
}

func (rs *ReportService) List(includeClosed bool) ([]BugReport, error) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	box, err := rs.loadLocked()
	if err != nil {
		return nil, err
	}
	out := make([]BugReport, 0, len(box.Reports))
	for _, r := range box.Reports {
		if !includeClosed && r.Status != "open" {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func (rs *ReportService) Get(id int) (*BugReport, error) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	box, err := rs.loadLocked()
	if err != nil {
		return nil, err
	}
	for i := range box.Reports {
		if box.Reports[i].ID == id {
			cp := box.Reports[i]
			return &cp, nil
		}
	}
	return nil, nil
}

func (rs *ReportService) Close(id int, wizardName string) (*BugReport, error) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	box, err := rs.loadLocked()
	if err != nil {
		return nil, err
	}
	for i := range box.Reports {
		if box.Reports[i].ID == id {
			box.Reports[i].Status = "resolved"
			box.Reports[i].ResolvedBy = SanitizeUserText(wizardName, 32)
			box.Reports[i].ResolvedAt = time.Now()
			if err := rs.saveLocked(box); err != nil {
				return nil, err
			}
			cp := box.Reports[i]
			return &cp, nil
		}
	}
	return nil, nil
}

func (rs *ReportService) OpenCount() int {
	list, err := rs.List(false)
	if err != nil {
		return 0
	}
	return len(list)
}

func stripReportPrefix(raw string) string {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return ""
	}
	if len(fields) >= 2 && pl.Normalize(fields[0]) == "blad" && pl.Normalize(fields[1]) == "w" {
		fields = fields[2:]
	} else if pl.Normalize(fields[0]) == "blad" {
		fields = fields[1:]
	} else if pl.Normalize(fields[0]) == "w" {
		fields = fields[1:]
	}
	return strings.Join(fields, " ")
}

func isRoomReportPhrase(targetQuery string) bool {
	nq := pl.Normalize(targetQuery)
	if nq == "" {
		return true
	}
	switch {
	case strings.HasPrefix(nq, "lokacj"),
		strings.HasPrefix(nq, "poko"),
		strings.HasPrefix(nq, "pomieszczeni"),
		strings.HasPrefix(nq, "miejsc"),
		nq == "tu",
		nq == "tutaj":
		return true
	}
	return false
}

func (w *World) resolveReportTarget(p *Player, targetRaw string) BugReportDraft {
	roomPath := ""
	roomShort := ""
	if p.Room != nil {
		roomPath = p.Room.Path
		roomShort = p.Room.Short
	}
	draft := BugReportDraft{
		RoomPath:  roomPath,
		RoomShort: roomShort,
		Heading:   strings.TrimSpace(targetRaw),
	}

	targetQuery := stripReportPrefix(targetRaw)
	if isRoomReportPhrase(targetQuery) {
		draft.TargetKind = "room"
		draft.TargetName = roomShort
		draft.TargetScript = roomPath
		if draft.TargetName == "" {
			draft.TargetName = "bieżąca lokacja"
		}
		return draft
	}

	// 1. Inventory item
	if it, ok := pl.MatchFromList(p.Inventory, func(x *Item) *pl.Descriptor { return x.Desc }, targetQuery); ok {
		draft.TargetKind = "item"
		draft.TargetName = it.Desc.ShortForm(pl.MIA, false)
		draft.TargetScript = it.ScriptPath
		return draft
	}
	if p.Room != nil {
		// 2. Floor item
		if it, ok := pl.MatchFromList(p.Room.Items, func(x *Item) *pl.Descriptor { return x.Desc }, targetQuery); ok {
			draft.TargetKind = "item"
			draft.TargetName = it.Desc.ShortForm(pl.MIA, false)
			draft.TargetScript = it.ScriptPath
			return draft
		}
		// 3. NPC in room
		if npc, ok := pl.MatchFromList(p.Room.NPCs, func(x *NPC) *pl.Descriptor { return x.Desc }, targetQuery); ok {
			draft.TargetKind = "npc"
			draft.TargetName = npc.Desc.ShortForm(pl.MIA, false)
			draft.TargetScript = npc.ScriptPath
			return draft
		}
		// 4. Decorative room item
		for _, ri := range p.Room.RoomItems {
			if pl.MatchSimpleKeyword(targetQuery, ri.Keywords) {
				draft.TargetKind = "room_item"
				draft.TargetName = targetQuery
				draft.TargetScript = p.Room.Path
				return draft
			}
		}
		// 5. Docked transport
		if tr, ok := pl.MatchFromList(p.Room.DockedTransports, func(x *Transport) *pl.Descriptor { return x.Desc }, targetQuery); ok {
			draft.TargetKind = "transport"
			draft.TargetName = tr.Desc.ShortForm(pl.MIA, false)
			draft.TargetScript = tr.ScriptPath
			return draft
		}
	}

	draft.TargetKind = "general"
	draft.TargetName = targetQuery
	draft.TargetScript = roomPath
	return draft
}

func (w *World) submitBugReport(p *Player, draft BugReportDraft, body string) {
	if w.Reports == nil {
		p.Send("Skrzynka zgłoszeń jest chwilowo niedostępna.")
		return
	}
	saved, err := w.Reports.Add(BugReport{
		Reporter:     p.Username,
		RoomPath:     draft.RoomPath,
		RoomShort:    draft.RoomShort,
		TargetKind:   draft.TargetKind,
		TargetName:   draft.TargetName,
		TargetScript: draft.TargetScript,
		Heading:      draft.Heading,
		Body:         body,
	})
	if err != nil {
		p.Send("Nie udało się zapisać zgłoszenia: " + err.Error())
		return
	}
	p.Send(fmt.Sprintf("Dziękujemy! Zgłoszenie #%d (%s) zostało wysłane do skrzynki czarodziejów.", saved.ID, saved.TargetName))

	// Notify all currently online wizards immediately
	for _, wiz := range w.Players {
		if wiz.WizardLevel > 0 && wiz != p {
			wiz.Send(fmt.Sprintf("[Skrzynka Czarodziejów] Nowe zgłoszenie #%d od %s (%s: %s). Wpisz 'zgloszenie %d'.",
				saved.ID, saved.Reporter, saved.TargetKind, saved.TargetName, saved.ID))
		}
	}
}

func (w *World) cmdReportStart(p *Player, args string) {
	clean := strings.TrimSpace(args)
	if clean == "" {
		p.Send("Użycie: zglos błąd w lokacji | zglos błąd w <przedmiot/obiekt> [: krótki opis]")
		return
	}

	targetRaw := clean
	inlineBody := ""
	if idx := strings.Index(clean, ":"); idx > 0 {
		targetRaw = strings.TrimSpace(clean[:idx])
		inlineBody = strings.TrimSpace(clean[idx+1:])
	}

	draft := w.resolveReportTarget(p, targetRaw)
	if inlineBody != "" {
		w.submitBugReport(p, draft, inlineBody)
		return
	}

	p.ReportDraft = &draft
	p.State = StateBugReportBody
	targetInfo := draft.TargetName
	if draft.TargetKind == "room" {
		targetInfo = "lokacja: " + draft.TargetName
	}
	p.Send(fmt.Sprintf("Zgłoszenie dotyczy: %s.\nOpisz krótko zauważony błąd. Zakończ pojedynczą kropką '.' w nowej linii (lub ~q aby anulować):", targetInfo))
}

func (w *World) handleReportInput(p *Player, line string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "~q" {
		p.ReportDraft = nil
		p.State = StatePlaying
		p.Send("Anulowano wysyłanie zgłoszenia.")
		return
	}
	if p.ReportDraft == nil {
		p.State = StatePlaying
		return
	}
	if trimmed == "." || trimmed == "**" {
		body := strings.TrimSpace(strings.Join(p.ReportDraft.Lines, "\n"))
		draft := *p.ReportDraft
		p.ReportDraft = nil
		p.State = StatePlaying
		if body == "" {
			body = draft.Heading
		}
		w.submitBugReport(p, draft, body)
		return
	}
	if len(p.ReportDraft.Lines) >= MaxReportBodyLines {
		p.Send("Osiągnięto maksymalną długość zgłoszenia. Zakończ kropką '.' lub anuluj przez ~q.")
		return
	}
	p.ReportDraft.Lines = append(p.ReportDraft.Lines, SanitizeUserText(line, 240))
}

// --- Wizard commands for inspecting and closing bug reports ---

func (w *World) cmdWizardReportsList(p *Player, args string) {
	if p.WizardLevel <= 0 {
		p.Send("Dostęp do skrzynki czarodziejów mają wyłącznie czarodzieje.")
		return
	}
	clean := strings.TrimSpace(args)
	fields := strings.Fields(clean)
	if len(fields) >= 2 && pl.Normalize(fields[0]) == "zamknij" {
		w.cmdWizardReportClose(p, strings.Join(fields[1:], " "))
		return
	}
	includeClosed := len(fields) > 0 && (pl.Normalize(fields[0]) == "wszystkie" || pl.Normalize(fields[0]) == "all")
	list, err := w.Reports.List(includeClosed)
	if err != nil {
		p.Send("Błąd odczytu skrzynki czarodziejów.")
		return
	}
	if len(list) == 0 {
		if includeClosed {
			p.Send("Skrzynka czarodziejów jest pusta.")
		} else {
			p.Send("Brak otwartych zgłoszeń w skrzynce czarodziejów.")
		}
		return
	}
	var b strings.Builder
	b.WriteString("=== Skrzynka Czarodziejów — Zgłoszenia ===\n")
	for _, r := range list {
		mark := "OPEN"
		if r.Status != "open" {
			mark = "DONE"
		}
		b.WriteString(fmt.Sprintf("  #%d [%s] %s | %s (%s) | od: %s (%s)\n",
			r.ID, mark, r.CreatedAt.Format("2006-01-02 15:04"), r.TargetName, r.TargetKind, r.Reporter, r.RoomPath))
	}
	b.WriteString("Użycie: zgloszenie <nr> | zamknij_zgloszenie <nr> | zgloszenia wszystkie")
	p.Send(b.String())
}

func (w *World) cmdWizardReportRead(p *Player, args string) {
	if p.WizardLevel <= 0 {
		p.Send("Dostęp do skrzynki czarodziejów mają wyłącznie czarodzieje.")
		return
	}
	id, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(args), "#"))
	if err != nil || id <= 0 {
		p.Send("Użycie: zgloszenie <numer>")
		return
	}
	rep, err := w.Reports.Get(id)
	if err != nil {
		p.Send("Błąd odczytu zgłoszenia.")
		return
	}
	if rep == nil {
		p.Send(fmt.Sprintf("Nie znaleziono zgłoszenia #%d.", id))
		return
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("-------------------------------------------------------------\n"))
	b.WriteString(fmt.Sprintf("Zgłoszenie #%d [%s]\n", rep.ID, strings.ToUpper(rep.Status)))
	b.WriteString(fmt.Sprintf("Zgłaszający : %s (%s)\n", rep.Reporter, rep.CreatedAt.Format("2006-01-02 15:04:05")))
	b.WriteString(fmt.Sprintf("Lokacja     : %s [%s]\n", rep.RoomShort, rep.RoomPath))
	b.WriteString(fmt.Sprintf("Cel         : %s (%s)", rep.TargetName, rep.TargetKind))
	if rep.TargetScript != "" {
		b.WriteString(fmt.Sprintf(" [%s]", rep.TargetScript))
	}
	b.WriteString("\n")
	if rep.Heading != "" {
		b.WriteString(fmt.Sprintf("Nagłówek    : %s\n", rep.Heading))
	}
	if rep.Status == "resolved" && rep.ResolvedBy != "" {
		b.WriteString(fmt.Sprintf("Zamknął     : %s (%s)\n", rep.ResolvedBy, rep.ResolvedAt.Format("2006-01-02 15:04:05")))
	}
	b.WriteString("-------------------------------------------------------------\n")
	b.WriteString(rep.Body)
	b.WriteString("\n-------------------------------------------------------------")
	p.Send(b.String())
}

func (w *World) cmdWizardReportClose(p *Player, args string) {
	if p.WizardLevel <= 0 {
		p.Send("Dostęp do skrzynki czarodziejów mają wyłącznie czarodzieje.")
		return
	}
	id, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(args), "#"))
	if err != nil || id <= 0 {
		p.Send("Użycie: zamknij_zgloszenie <numer>")
		return
	}
	rep, err := w.Reports.Close(id, p.Username)
	if err != nil {
		p.Send("Błąd zamykania zgłoszenia.")
		return
	}
	if rep == nil {
		p.Send(fmt.Sprintf("Nie znaleziono zgłoszenia #%d.", id))
		return
	}
	p.Send(fmt.Sprintf("Zgłoszenie #%d zostało oznaczone jako rozwiązane.", id))
}
