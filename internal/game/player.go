package game

import (
	"goMud/internal/pl"
	"goMud/internal/vm"
	"strings"
	"sync"
)

type SessionState int

const (
	StateAskName SessionState = iota
	StateAskPassword
	StateCreatePassword
	StateCreateGender
	StateChooseStart
	StateChargen
	StatePlaying
	StateMailSubject
	StateMailBody
	StateBugReportBody
	StateDisconnected
)

type MailDraft struct {
	Recipient string
	Subject   string
	Lines     []string
}

type Player struct {
	*Living
	Username     string
	PasswordHash string
	PasswordSalt string
	WizardLevel  int

	State              SessionState
	PendingPwd         string
	PendingLoginKey    string
	LoginAttempts      int
	LastCastTick       int
	LastAttackTick     int
	AppearanceAdjs     [][2]string
	UnknownDesc        *pl.Descriptor
	Introduced         map[string]bool
	Remembered         []string
	ChargenObj         *vm.Object
	ChargenIsMigration bool
	PendingLoginRoom   string
	MailDraft          *MailDraft
	ReportDraft        *BugReportDraft
	Counting           *CountTask
	Flags         map[string]int
	Honor         int
	ActiveTitle   string
	HomeRoom      string
	Vaults        map[string][]SavedItem
	Crates        []ShippingCrate
	NextCrateID   int
	Party         *Party
	PendingInvite string
	FollowLeader  bool
	GMCP          *GMCPState

	inCh       chan string
	outCh      chan string
	gmcpOutCh  chan GMCPMessage
	closeOnce  sync.Once
	closed     bool
	outMu      sync.Mutex
	vmObject   *vm.Object
	world      *World
}

func NewPlayerSession(w *World, inCh, outCh chan string) *Player {
	desc := pl.NewDescriptor()
	liv := NewLiving(desc)
	liv.IsPlayer = true
	liv.WorldRef = w
	p := &Player{
		Living:         liv,
		State:          StateAskName,
		LastCastTick:   -10,
		LastAttackTick: -10,
		Introduced:     make(map[string]bool),
		Flags:          make(map[string]int),
		Vaults:         make(map[string][]SavedItem),
		GMCP:           NewGMCPState(),
		inCh:           inCh,
		outCh:          outCh,
		world:          w,
	}
	liv.PlayerRef = p
	p.SetSkill(SkillDefence, 20)
	p.SetSkill(SkillParry, 15)
	p.SetSkill(SkillUnarmCombat, 20)
	p.SetSkill(SkillWepSword, 20)
	p.SetSkill(SkillWepClub, 20)
	p.SetSkill(SkillWepWarhammer, 20)
	p.SetSkill(SkillWepKnife, 20)
	p.SetSkill(SkillHaggle, 10)
	return p
}

func (p *Player) GetFlag(key string) int {
	if p.Flags == nil {
		return 0
	}
	return p.Flags[key]
}

func (p *Player) SetFlag(key string, val int) {
	if p.Flags == nil {
		p.Flags = make(map[string]int)
	}
	p.Flags[key] = val
}

func (p *Player) IncFlag(key string, delta int) int {
	if p.Flags == nil {
		p.Flags = make(map[string]int)
	}
	p.Flags[key] += delta
	return p.Flags[key]
}

func (p *Player) SetIdentity(name string, gender string) {
	p.Username = name
	p.Gender = gender
	g := pl.MeskiOs
	if gender == "female" {
		g = pl.Zenski
	}
	capName := pl.Capitalize(strings.ToLower(name))
	p.Desc = pl.NewDescriptor()
	p.Desc.SetName(pl.NewSimpleNoun(capName, g))
	p.RebuildUnknownDesc()
}

// SetEcho requests the Telnet client to disable (false) or restore (true) local echo (RFC 857).
func (p *Player) SetEcho(enabled bool) {
	if enabled {
		p.SendGMCP(GMCPMessage{Control: GMCPControlEchoOn})
	} else {
		p.SendGMCP(GMCPMessage{Control: GMCPControlEchoOff})
	}
}

func (p *Player) Send(msg string) {
	p.outMu.Lock()
	defer p.outMu.Unlock()
	if p.closed || p.outCh == nil {
		return
	}
	select {
	case p.outCh <- msg:
	default:
		// Drop if slow client queue is full to protect single-threaded VM loop.
	}
}

func (p *Player) SendGMCP(msg GMCPMessage) {
	p.outMu.Lock()
	defer p.outMu.Unlock()
	if p.closed || p.gmcpOutCh == nil {
		return
	}
	select {
	case p.gmcpOutCh <- msg:
	default:
		// Drop if outbound GMCP queue is full to protect single-threaded VM loop.
	}
}

func (p *Player) Disconnect() {
	p.closeOnce.Do(func() {
		p.outMu.Lock()
		p.closed = true
		if p.outCh != nil {
			close(p.outCh)
		}
		if p.gmcpOutCh != nil {
			close(p.gmcpOutCh)
		}
		p.outMu.Unlock()
	})
}

func (p *Player) hasItemInInventory(target *Item) bool {
	if target == nil {
		return false
	}
	for _, it := range p.Inventory {
		if it == target || it.Contains(target) {
			return true
		}
	}
	return false
}

func (p *Player) InspectText() string {
	return p.InspectTextFor(nil)
}
