package game

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	MailNone   = 0
	MailRead   = 1
	MailNew    = 2
	MailUnread = 3

	MaxMailboxMessages  = 100
	MaxMailSubjectRunes = 120
	MaxMailBodyRunes    = 4000
	MaxMailBodyLines    = 80
)

type MailMessage struct {
	From    string    `json:"from"`
	Subject string    `json:"subject"`
	Body    string    `json:"body"`
	SentAt  time.Time `json:"sent_at"`
	Read    bool      `json:"read"`
	New     bool      `json:"new"`
}

type Mailbox struct {
	Messages []MailMessage `json:"messages"`
}

type MailService struct {
	dir         string
	mu          sync.RWMutex
	statusCache map[string]int
}

func NewMailService(dir string) *MailService {
	return &MailService{
		dir:         dir,
		statusCache: make(map[string]int),
	}
}

func computeMailboxStatus(mb *Mailbox) int {
	if mb == nil || len(mb.Messages) == 0 {
		return MailNone
	}
	hasUnread := false
	for _, m := range mb.Messages {
		if m.New {
			return MailNew
		}
		if !m.Read {
			hasUnread = true
		}
	}
	if hasUnread {
		return MailUnread
	}
	return MailRead
}

func (ms *MailService) setCachedStatus(username string, status int) {
	key := strings.ToLower(strings.TrimSpace(username))
	if key == "" {
		return
	}
	ms.mu.Lock()
	if ms.statusCache == nil {
		ms.statusCache = make(map[string]int)
	}
	ms.statusCache[key] = status
	ms.mu.Unlock()
}

func (ms *MailService) InvalidateCache(username string) {
	key := strings.ToLower(strings.TrimSpace(username))
	ms.mu.Lock()
	delete(ms.statusCache, key)
	ms.mu.Unlock()
}

func (ms *MailService) Load(username string) (*Mailbox, error) {
	path, err := safeUsernameJSONPath(ms.dir, username)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			ms.setCachedStatus(username, MailNone)
			return &Mailbox{}, nil
		}
		return nil, err
	}
	var mb Mailbox
	if err := json.Unmarshal(b, &mb); err != nil {
		return nil, err
	}
	ms.setCachedStatus(username, computeMailboxStatus(&mb))
	return &mb, nil
}

func (ms *MailService) Save(username string, mb *Mailbox) error {
	path, err := safeUsernameJSONPath(ms.dir, username)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(mb, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomicSync(ms.dir, path, b); err != nil {
		return err
	}
	ms.setCachedStatus(username, computeMailboxStatus(mb))
	return nil
}

func (ms *MailService) Send(from, to, subject, body string) error {
	if !isValidUsername(strings.TrimSpace(to)) {
		return errInvalidUsername
	}
	mb, err := ms.Load(to)
	if err != nil {
		return err
	}
	if len(mb.Messages) >= MaxMailboxMessages {
		return fmt.Errorf("skrzynka pocztowa odbiorcy jest pełna")
	}
	cleanSubj := SanitizeUserText(subject, MaxMailSubjectRunes)
	if cleanSubj == "" {
		cleanSubj = "(bez tematu)"
	}
	cleanLines := strings.Split(body, "\n")
	if len(cleanLines) > MaxMailBodyLines {
		cleanLines = cleanLines[:MaxMailBodyLines]
	}
	for i, l := range cleanLines {
		cleanLines[i] = SanitizeUserText(l, 240)
	}
	cleanBody := strings.Join(cleanLines, "\n")
	if utf8.RuneCountInString(cleanBody) > MaxMailBodyRunes {
		cleanBody = string([]rune(cleanBody)[:MaxMailBodyRunes])
	}
	mb.Messages = append(mb.Messages, MailMessage{
		From:    SanitizeUserText(from, 32),
		Subject: cleanSubj,
		Body:    cleanBody,
		SentAt:  time.Now(),
		Read:    false,
		New:     true,
	})
	return ms.Save(to, mb)
}

func (ms *MailService) QueryStatus(username string) int {
	key := strings.ToLower(strings.TrimSpace(username))
	if !isValidUsername(key) {
		return MailNone
	}
	ms.mu.RLock()
	if st, ok := ms.statusCache[key]; ok {
		ms.mu.RUnlock()
		return st
	}
	ms.mu.RUnlock()

	mb, err := ms.Load(key)
	if err != nil {
		return MailNone
	}
	return computeMailboxStatus(mb)
}

func (w *World) notifyPlayerMail(p *Player) {
	status := w.Mail.QueryStatus(p.Username)
	if status == MailNone || status == MailRead {
		return
	}
	var b strings.Builder
	if status == MailNew {
		b.WriteString("-------------------------------------------------------------\n")
		b.WriteString("Czeka na ciebie NOWA poczta w najbliższej stacji kurierskiej.\n")
		b.WriteString("-------------------------------------------------------------")
	} else {
		b.WriteString("Czeka na ciebie nieprzeczytana poczta w najbliższej stacji kurierskiej.")
	}
	p.Send(b.String())
}

func (w *World) mailHelpText() string {
	return `=== POMOC POCZTY KURIERSKIEJ ===
  listy                      - wyświetl listę odebranych listów
  przeczytaj <nr>            - przeczytaj list o podanym numerze
  napisz <gracz>             - napisz nowy list do innego gracza
  doslij <nr> <gracz>        - prześlij dalej istniejący list
  usun <nr>                  - usuń list ze skrzynki
  ?poczta                    - ta pomoc`
}

func (w *World) cmdMailList(p *Player) {
	if p.Room == nil || !p.Room.PostOffice {
		p.Send("Listy możesz przeglądać tylko na poczcie kurierskiej.")
		return
	}
	mb, err := w.Mail.Load(p.Username)
	if err != nil {
		p.Send("Błąd odczytu skrzynki pocztowej.")
		return
	}
	if len(mb.Messages) == 0 {
		p.Send("Twoja skrzynka pocztowa jest pusta.")
		return
	}
	var b strings.Builder
	b.WriteString("=== Twoje listy ===\n")
	for i, m := range mb.Messages {
		flag := " "
		if m.New {
			flag = "N"
		} else if !m.Read {
			flag = "*"
		}
		b.WriteString(fmt.Sprintf("  %2d. [%s] Od: %-14s | Temat: %s (%s)\n",
			i+1, flag, m.From, m.Subject, m.SentAt.Format("2006-01-02 15:04")))
	}
	p.Send(strings.TrimRight(b.String(), "\n"))
}

func (w *World) cmdMailRead(p *Player, arg string) bool {
	if p.Room == nil || !p.Room.PostOffice {
		return false
	}
	num, err := strconv.Atoi(strings.TrimSpace(arg))
	if err != nil {
		return false
	}
	mb, err := w.Mail.Load(p.Username)
	if err != nil {
		p.Send("Błąd odczytu skrzynki pocztowej.")
		return true
	}
	if num < 1 || num > len(mb.Messages) {
		p.Send(fmt.Sprintf("Nie masz listu o numerze %d.", num))
		return true
	}
	msg := &mb.Messages[num-1]
	msg.Read = true
	msg.New = false
	_ = w.Mail.Save(p.Username, mb)
	w.pushGMCPCharStatus(p, false)

	var b strings.Builder
	b.WriteString("-------------------------------------------------------------\n")
	b.WriteString(fmt.Sprintf("Od    : %s\n", msg.From))
	b.WriteString(fmt.Sprintf("Data  : %s\n", msg.SentAt.Format("2006-01-02 15:04:05")))
	b.WriteString(fmt.Sprintf("Temat : %s\n", msg.Subject))
	b.WriteString("-------------------------------------------------------------\n")
	b.WriteString(msg.Body)
	b.WriteString("\n-------------------------------------------------------------")
	p.Send(b.String())
	return true
}

func (w *World) cmdMailDelete(p *Player, arg string) {
	if p.Room == nil || !p.Room.PostOffice {
		p.Send("Listy możesz usuwać tylko na poczcie kurierskiej.")
		return
	}
	num, err := strconv.Atoi(strings.TrimSpace(arg))
	if err != nil {
		p.Send("Podaj numer listu do usunięcia (np. usun 1).")
		return
	}
	mb, err := w.Mail.Load(p.Username)
	if err != nil {
		p.Send("Błąd odczytu skrzynki.")
		return
	}
	if num < 1 || num > len(mb.Messages) {
		p.Send(fmt.Sprintf("Nie masz listu o numerze %d.", num))
		return
	}
	mb.Messages = append(mb.Messages[:num-1], mb.Messages[num:]...)
	_ = w.Mail.Save(p.Username, mb)
	w.pushGMCPCharStatus(p, false)
	p.Send(fmt.Sprintf("Usunięto list nr %d.", num))
}

func (w *World) cmdMailForward(p *Player, args string) {
	if p.Room == nil || !p.Room.PostOffice {
		p.Send("Listy możesz dosyłać tylko na poczcie kurierskiej.")
		return
	}
	parts := strings.Fields(args)
	if len(parts) < 2 {
		p.Send("Użycie: doslij <numer_listu> <odbiorca>")
		return
	}
	num, err := strconv.Atoi(parts[0])
	if err != nil {
		p.Send("Podaj poprawny numer listu.")
		return
	}
	target := strings.TrimSpace(parts[1])
	if !isValidUsername(target) || !w.Accounts.Exists(target) {
		p.Send(fmt.Sprintf("Kurier nie zna nikogo o imieniu %q.", target))
		return
	}
	mb, err := w.Mail.Load(p.Username)
	if err != nil || num < 1 || num > len(mb.Messages) {
		p.Send(fmt.Sprintf("Nie masz listu o numerze %d.", num))
		return
	}
	orig := mb.Messages[num-1]
	if err := w.Mail.Send(p.Username, target, "Przekazano: "+orig.Subject, orig.Body); err != nil {
		p.Send("Nie udało się przesłać listu: " + err.Error())
		return
	}
	p.Send(fmt.Sprintf("Przekazano list nr %d kurierowi dla %s.", num, target))
	if online, ok := w.Players[strings.ToLower(target)]; ok {
		notifyMsg := "Na poczcie czeka na ciebie NOWA wiadomość!"
		if w.Config != nil && w.Config.MailNotifyMsg != "" {
			notifyMsg = w.Config.MailNotifyMsg
		}
		online.Send(notifyMsg)
		w.pushGMCPCharStatus(online, false)
	}
}

func (w *World) cmdMailComposeStart(p *Player, recipient string) {
	if p.Room == nil || !p.Room.PostOffice {
		p.Send("Listy możesz wysyłać tylko na poczcie kurierskiej.")
		return
	}
	recipient = strings.TrimSpace(recipient)
	if recipient == "" {
		p.Send("Do kogo chcesz napisać? Użycie: napisz <gracz>")
		return
	}
	if !isValidUsername(recipient) || !w.Accounts.Exists(recipient) {
		p.Send(fmt.Sprintf("Kurier nie zna nikogo o imieniu %q.", recipient))
		return
	}
	p.MailDraft = &MailDraft{Recipient: recipient}
	p.State = StateMailSubject
	p.Send("Podaj temat wiadomości (lub ~q aby anulować):")
}

func (w *World) handleMailInput(p *Player, line string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "~q" {
		p.MailDraft = nil
		p.State = StatePlaying
		p.Send("Anulowano redagowanie listu.")
		return
	}
	switch p.State {
	case StateMailSubject:
		cleanSubj := SanitizeUserText(trimmed, MaxMailSubjectRunes)
		if cleanSubj == "" {
			cleanSubj = "(bez tematu)"
		}
		p.MailDraft.Subject = cleanSubj
		p.State = StateMailBody
		p.Send("Wpisz treść wiadomości. Zakończ pojedynczą kropką '.' w nowej linii (lub ~q aby anulować):")
	case StateMailBody:
		if trimmed == "." || trimmed == "**" {
			body := strings.Join(p.MailDraft.Lines, "\n")
			recip := p.MailDraft.Recipient
			subj := p.MailDraft.Subject
			p.MailDraft = nil
			p.State = StatePlaying
			if err := w.Mail.Send(p.Username, recip, subj, body); err != nil {
				p.Send("Błąd podczas wysyłania listu: " + err.Error())
				return
			}
			p.Send(fmt.Sprintf("List do %s (temat: %q) został nadany pocztą kurierską.", recip, subj))
			if online, ok := w.Players[strings.ToLower(recip)]; ok {
				notifyMsg := "Na poczcie czeka na ciebie NOWA wiadomość!"
				if w.Config != nil && w.Config.MailNotifyMsg != "" {
					notifyMsg = w.Config.MailNotifyMsg
				}
				online.Send(notifyMsg)
				w.pushGMCPCharStatus(online, false)
			}
			return
		}
		if len(p.MailDraft.Lines) >= MaxMailBodyLines {
			p.Send("Osiągnięto maksymalną długość listu. Zakończ kropką '.' lub anuluj przez ~q.")
			return
		}
		p.MailDraft.Lines = append(p.MailDraft.Lines, SanitizeUserText(line, 240))
	}
}
