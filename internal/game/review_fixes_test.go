package game

import (
	"crypto/sha256"
	"encoding/hex"
	"goMud/internal/pl"
	"goMud/internal/vm"
	"strings"
	"testing"
)

func newMinimalTestWorld(t *testing.T) (*World, *vm.VirtualMachine) {
	t.Helper()
	machine := vm.NewVirtualMachine()
	w, err := NewWorld(t.TempDir(), t.TempDir(), "", 900, machine)
	if err != nil {
		t.Fatalf("NewWorld failed: %v", err)
	}
	t.Cleanup(func() {
		w.Stop()
		machine.Stop()
	})
	return w, machine
}

func TestAccountPathTraversalPBKDF2MigrationAndLockout(t *testing.T) {
	w, _ := newMinimalTestWorld(t)

	// Path traversal blocked in AccountStore and MailService
	for _, bad := range []string{"../evil", "a/b", "..", ".", "bad\\name", ""} {
		if w.Accounts.Exists(bad) {
			t.Errorf("Accounts.Exists(%q) must be false", bad)
		}
		if _, err := w.Accounts.Load(bad); err == nil {
			t.Errorf("Accounts.Load(%q) must fail", bad)
		}
		if err := w.Accounts.Save(&SavedAccount{Username: bad}); err == nil {
			t.Errorf("Accounts.Save(%q) must fail", bad)
		}
		if err := w.Mail.Send("alice", bad, "subj", "body"); err == nil {
			t.Errorf("Mail.Send to %q must fail", bad)
		}
		if st := w.Mail.QueryStatus(bad); st != MailNone {
			t.Errorf("Mail.QueryStatus(%q) = %v, want MailNone", bad, st)
		}
	}

	// PBKDF2 hashing format & verification
	salt, err := generateSalt()
	if err != nil {
		t.Fatalf("generateSalt failed: %v", err)
	}
	h := hashPassword("secret123", salt)
	if !strings.HasPrefix(h, pbkdf2Prefix) {
		t.Fatalf("expected pbkdf2 prefix, got %q", h)
	}
	ok, needsUpgrade := verifyPassword("secret123", salt, h)
	if !ok || needsUpgrade {
		t.Fatalf("expected ok=true, needsUpgrade=false, got ok=%v needsUpgrade=%v", ok, needsUpgrade)
	}
	if okBad, _ := verifyPassword("wrong", salt, h); okBad {
		t.Fatalf("expected wrong password to fail verification")
	}

	// Legacy SHA-256 verification triggers transparent upgrade flag
	sum := sha256.Sum256([]byte(salt + ":legacyPass"))
	legacyHash := hex.EncodeToString(sum[:])
	okLeg, upgLeg := verifyPassword("legacyPass", salt, legacyHash)
	if !okLeg || !upgLeg {
		t.Fatalf("expected legacy SHA-256 to verify with needsUpgrade=true, got ok=%v upg=%v", okLeg, upgLeg)
	}

	// Brute-force lockout after 5 wrong attempts
	if err := w.Accounts.Save(&SavedAccount{
		Username:     "BruteTarget",
		PasswordSalt: salt,
		PasswordHash: h,
		Gender:       "male",
	}); err != nil {
		t.Fatalf("save failed: %v", err)
	}
	out := make(chan string, 32)
	p := NewPlayerSession(w, make(chan string, 8), out)
	w.handleLoginInput(p, "BruteTarget")
	if p.State != StateAskPassword {
		t.Fatalf("expected StateAskPassword, got %v", p.State)
	}
	for i := 0; i < maxLoginAttempts; i++ {
		w.handleLoginInput(p, "wrongpass")
	}
	if p.State != StateDisconnected {
		t.Fatalf("expected session disconnected after %d failed password attempts, got state %v", maxLoginAttempts, p.State)
	}
}

func TestConcurrentLoginReservationAndDoubleDisconnect(t *testing.T) {
	w, _ := newMinimalTestWorld(t)

	p1 := NewPlayerSession(w, make(chan string, 8), make(chan string, 16))
	p2 := NewPlayerSession(w, make(chan string, 8), make(chan string, 16))

	w.handleLoginInput(p1, "Racer")
	if p1.State != StateCreatePassword {
		t.Fatalf("expected p1 in StateCreatePassword, got %v", p1.State)
	}
	w.handleLoginInput(p2, "Racer")
	if p2.State != StateAskName {
		t.Fatalf("expected p2 rejected back to StateAskName due to pendingLogin, got %v", p2.State)
	}

	// Double disconnect is idempotent and releases pending login
	w.handlePlayerDisconnect(p1)
	w.handlePlayerDisconnect(p1)
	if len(w.pendingLogins) != 0 {
		t.Fatalf("expected pendingLogins cleared on disconnect, got %v", w.pendingLogins)
	}
}

func TestCombatKillCooldownRetargetAndAggressiveNPC(t *testing.T) {
	w, _ := newMinimalTestWorld(t)

	r := NewRoom("dom/city/square", nil)
	r.WorldRef = w
	r.Short = "Plac"
	w.Rooms[r.Path] = r

	p1 := NewPlayerSession(w, make(chan string, 8), make(chan string, 32))
	p1.SetIdentity("Wojownik", "male")
	p1.State = StatePlaying
	w.Players["wojownik"] = p1
	r.AddPlayer(p1)

	p2 := NewPlayerSession(w, make(chan string, 8), make(chan string, 32))
	p2.SetIdentity("Towarzysz", "male")
	p2.State = StatePlaying
	w.Players["towarzysz"] = p2
	r.AddPlayer(p2)

	npc := NewNPC("npc-1", "dom/mob/bandyta", nil)
	npc.Desc.SetName(pl.NewSimpleNoun("bandyta", pl.MeskiOs))
	npc.MaxHP = 500
	npc.HP = 500
	r.AddNPC(npc)

	// First kill starts combat; repeating cmdKill on same target must NOT deal extra instant damage
	w.cmdKill(p1, "bandyta")
	hpAfterFirst := npc.HP
	w.cmdKill(p1, "bandyta")
	if npc.HP != hpAfterFirst {
		t.Fatalf("expected repeated cmdKill against same target not to deal free damage (before=%d, after=%d)", hpAfterFirst, npc.HP)
	}

	// Multiplayer combat: p2 also attacks npc, then p1 flees/clears combat -> npc must retarget p2
	w.startCombat(p2.Living, npc.Living)
	npc.CombatTarget = p1.Living
	w.clearCombat(p1.Living)
	if !npc.InCombat || npc.CombatTarget != p2.Living {
		t.Fatalf("expected NPC to retarget p2 after p1 left combat, got inCombat=%v target=%v", npc.InCombat, npc.CombatTarget)
	}

	// handleDeath with nil killer must not panic
	w.handleDeath(nil, npc.Living)
	if npc.Alive {
		t.Fatalf("expected NPC to be dead after handleDeath(nil, npc)")
	}

	// Aggressive NPC attacks non-wizard player in non-sanctuary lit room
	aggro := NewNPC("npc-2", "dom/mob/wilk", nil)
	aggro.Desc.SetName(pl.NewSimpleNoun("wilk", pl.MeskiNosZyw))
	aggro.Aggressive = true
	r.AddNPC(aggro)
	w.checkAggressiveNPCs(r, p1)
	if !aggro.InCombat || aggro.CombatTarget != p1.Living {
		t.Fatalf("expected aggressive NPC to attack player p1")
	}

	// Sanctuary suppresses aggression
	w.clearCombat(aggro.Living)
	r.Sanctuary = true
	w.checkAggressiveNPCs(r, p1)
	if aggro.InCombat {
		t.Fatalf("expected Sanctuary room to suppress NPC aggression")
	}
}

func TestMagicDarkRoomBlockedAndEconomyAntiArbitrageAndContainers(t *testing.T) {
	w, _ := newMinimalTestWorld(t)

	// 1. Dark room blocks offensive damage spells without spending mana
	w.Config.Spells = []SpellSpec{
		{Key: "iskra", Name: "Iskra", EffectKind: "damage", ManaCost: 10, MinSkill: 0},
	}
	dark := NewRoom("dom/cave/dark", nil)
	dark.WorldRef = w
	dark.BaseLight = 0
	w.Rooms[dark.Path] = dark

	p := NewPlayerSession(w, make(chan string, 8), make(chan string, 32))
	p.SetIdentity("Mag", "male")
	p.State = StatePlaying
	p.SetSkill(SkillMagic, 40)
	dark.AddPlayer(p)

	npc := NewNPC("npc-dark", "dom/mob/bat", nil)
	npc.Desc.SetName(pl.NewSimpleNoun("nietoperz", pl.MeskiNosZyw))
	dark.AddNPC(npc)

	manaBefore := p.Mana
	w.cmdCast(p, "iskra nietoperz")
	if p.Mana != manaBefore || npc.HP != npc.MaxHP {
		t.Fatalf("expected dark room to block offensive spell without spending mana or dealing damage")
	}

	// 2. ConvertSellPrice prevents 1->2 rounding arbitrage & mult <= 0 returns 0
	reg := activeCurrencies(w)
	if got := reg.ConvertSellPrice(1, reg.DefaultSystemID(), 0.5); got != 0 {
		t.Errorf("ConvertSellPrice(1, default, 0.5) = %d, want 0", got)
	}
	if got := reg.ConvertSellPrice(100, reg.DefaultSystemID(), 0.0); got != 0 {
		t.Errorf("ConvertSellPrice(100, default, 0) = %d, want 0", got)
	}

	// 3. Container cycle prevention + taking from container inside inventory without double weight
	bagA := NewItem("bagA", "bag", nil)
	bagA.IsContainer = true
	bagA.Open = true
	bagA.MaxWeight = 50000
	bagA.MaxVolume = 50000
	bagA.Weight = 500
	bagA.Desc.SetName(pl.NewSimpleNoun("plecak", pl.MeskiNosNzyw))

	bagB := NewItem("bagB", "bag", nil)
	bagB.IsContainer = true
	bagB.Open = true
	bagB.MaxWeight = 50000
	bagB.MaxVolume = 50000
	bagB.Weight = 500
	bagB.Desc.SetName(pl.NewSimpleNoun("torba", pl.Zenski))

	if err := bagA.CanAccept(bagB); err != nil {
		t.Fatalf("bagA should accept bagB: %v", err)
	}
	bagA.AddItem(bagB, reg)
	if err := bagB.CanAccept(bagA); err == nil {
		t.Fatalf("bagB must reject cyclic nesting of bagA")
	}

	// Heavy rock inside bagA at near-max player weight must still be takeable out of bagA
	rock := NewItem("rock1", "rock", nil)
	rock.Desc.SetName(pl.NewSimpleNoun("kamien", pl.MeskiNosNzyw))
	rock.Weight = p.MaxCarryWeight() - 1200
	bagA.AddItem(rock, reg)
	p.ForceAddItem(bagA)

	litRoom := NewRoom("dom/city/lit", nil)
	litRoom.WorldRef = w
	litRoom.BaseLight = 1
	w.Rooms[litRoom.Path] = litRoom
	dark.RemovePlayer(p)
	litRoom.AddPlayer(p)

	w.cmdTake(p, "kamien z plecak")
	if !p.Present("kamien") {
		t.Fatalf("expected taking heavy item from container in inventory to succeed without double-counting weight")
	}

	// 4. SavedItem preserves explicit zero charges across serialize/deserialize
	torch := NewItem("torch1", "torch", nil)
	torch.IsLight = true
	torch.BurnSecondsLeft = 0
	torch.MaxBurnSeconds = 300
	torch.IsFood = true
	torch.Servings = 0
	torch.IsFirearm = true
	torch.AmmoLoaded = 0
	torch.IsMedkit = true
	torch.MedUses = 0
	si := serializeItem(torch, nil, reg)
	if si.BurnSecondsLeft == nil || *si.BurnSecondsLeft != 0 {
		t.Fatalf("expected serialized BurnSecondsLeft == &0, got %v", si.BurnSecondsLeft)
	}
	if si.Servings == nil || *si.Servings != 0 || si.AmmoLoaded == nil || *si.AmmoLoaded != 0 || si.MedUses == nil || *si.MedUses != 0 {
		t.Fatalf("expected explicit 0 pointers in SavedItem, got %+v", si)
	}

	// 5. Light source inside container burns down during tickLightSources
	litTorch := NewItem("torch2", "torch", nil)
	litTorch.Desc.SetName(pl.NewSimpleNoun("pochodnia", pl.Zenski))
	litTorch.IsLight = true
	litTorch.Lit = true
	litTorch.BurnSecondsLeft = 10
	bagA.AddItem(litTorch, reg)
	w.tickLightSources()
	if litTorch.BurnSecondsLeft != 9 {
		t.Fatalf("expected torch inside container to burn down from 10 to 9, got %d", litTorch.BurnSecondsLeft)
	}

	// 6. Multi-denomination GetMoney sums all denominations of default currency
	reg.RegisterCurrency("testcur", "TestCur", 1, nil)
	reg.RegisterCoin("small", "testcur", 1, 1, "small", []string{"s", "s", "s", "s", "s", "s"}, []string{"s", "s", "s", "s", "s", "s"}, "", "", pl.MeskiNosNzyw, nil, nil)
	reg.RegisterCoin("big", "testcur", 10, 1, "big", []string{"b", "b", "b", "b", "b", "b"}, []string{"b", "b", "b", "b", "b", "b"}, "", "", pl.MeskiNosNzyw, nil, nil)
	reg.SetDefaultCurrency("testcur")
	pRich := NewPlayerSession(w, make(chan string, 8), make(chan string, 8))
	pRich.AddCurrency("testcur", 25)
	if got := pRich.GetMoney(); got != 25 {
		t.Fatalf("expected GetMoney() == 25 across multi-denomination coins, got %d", got)
	}
}

func TestVirtualGridCanonicalPortalsEvictionAndGMCPControls(t *testing.T) {
	w, _ := newMinimalTestWorld(t)

	vg := &VirtualGrid{
		Spec: GridSpec{
			ID:     "plains",
			Prefix: "dom/plains/cell_",
			Width:  4,
			Height: 4,
			Portals: []GridPortalSpec{
				{X: 1, Y: 1, Dir: "polnoc", Target: "dom/city/gate"},
			},
		},
	}
	w.Grids[vg.Spec.ID] = vg

	if _, _, ok := vg.ParsePath("dom/plains/cell_1_1"); ok {
		t.Errorf("non-canonical path cell_1_1 must be rejected")
	}
	if x, y, ok := vg.ParsePath("dom/plains/cell_01_01"); !ok || x != 1 || y != 1 {
		t.Errorf("canonical path cell_01_01 must parse as (1,1), got (%d,%d,%v)", x, y, ok)
	}

	cell, err := w.GetOrLoadRoom("dom/plains/cell_01_01")
	if err != nil {
		t.Fatalf("GetOrLoadRoom failed: %v", err)
	}
	ex, ok := cell.FindExit("polnoc")
	if !ok || ex.TargetRoom != "dom/city/gate" {
		t.Fatalf("expected portal to take precedence over default north neighbor, got %+v", ex)
	}

	// Idle virtual room evicted on ResetAllRooms
	w.ResetAllRooms()
	if _, exists := w.Rooms["dom/plains/cell_01_01"]; exists {
		t.Fatalf("expected idle virtual grid room to be evicted on ResetAllRooms")
	}

	// GMCP control spoofing & Core.Supports.Set []
	p := NewPlayerSession(w, make(chan string, 8), make(chan string, 16))
	p.SetIdentity("Tester", "male")
	p.State = StatePlaying
	w.handleGMCPInput(p, GMCPMessage{Control: GMCPControlEnable})
	if !p.GMCP.Enabled {
		t.Fatalf("expected GMCPControlEnable to enable GMCP")
	}
	// Wire spoof "__disable__" must NOT disable GMCP
	w.handleGMCPInput(p, GMCPMessage{Package: "__disable__"})
	if !p.GMCP.Enabled {
		t.Fatalf("wire payload '__disable__' must not disable GMCP")
	}
	// Core.Supports.Set [] disables non-Core packages
	w.handleGMCPInput(p, GMCPMessage{Package: "Core.Supports.Set", Data: []byte(`[]`)})
	if p.GMCP.Wants("Room.Info") {
		t.Fatalf("expected Core.Supports.Set [] to disable Room.Info")
	}
	if !p.GMCP.Wants("Core.Ping") {
		t.Fatalf("expected Core.Ping to stay allowed")
	}
	// Area name for 3-segment path uses parts[1] instead of room filename
	r3 := NewRoom("dom/area/roomname", nil)
	r3.WorldRef = w
	if got := areaNameFromRoom(r3); !strings.Contains(got, "Area") || strings.Contains(got, "Roomname") {
		t.Errorf("3-segment areaNameFromRoom = %q, expected area name not room filename", got)
	}
	// RoomNum normalizes leading/trailing slashes
	if RoomNum("/dom/a/b/") != RoomNum("dom/a/b.gms") {
		t.Errorf("expected RoomNum to normalize leading/trailing slashes and .gms suffix")
	}

	// Party invite does not create 1-person party; join creates it lazily
	pA := NewPlayerSession(w, make(chan string, 8), make(chan string, 16))
	pA.SetIdentity("Alfa", "male")
	pB := NewPlayerSession(w, make(chan string, 8), make(chan string, 16))
	pB.SetIdentity("Beta", "female")
	w.Players["alfa"] = pA
	w.Players["beta"] = pB

	pA.Introduced["beta"] = true
	pB.Introduced["alfa"] = true

	w.cmdPartyInvite(pA, "Beta")
	if pA.Party != nil {
		t.Fatalf("cmdPartyInvite must not create a 1-person party before acceptance")
	}
	w.cmdPartyJoin(pB, "Alfa")
	if pA.Party == nil || pB.Party != pA.Party || len(pA.Party.Members) != 2 {
		t.Fatalf("expected cmdPartyJoin to create 2-member party")
	}

	// Drain earlier party invite/join messages from pB.outCh before testing whisper
	for len(pB.outCh) > 0 {
		<-pB.outCh
	}
	// Whisper with leading spaces & ANSI escape codes is sanitized cleanly
	w.cmdWhisper(pA, "   Beta   \x1b[31mTajne\x1b[0m haslo")
	var gotWhisper string
	select {
	case gotWhisper = <-pB.outCh:
	default:
	}
	if strings.Contains(gotWhisper, "\x1b") || !strings.Contains(gotWhisper, "Tajne haslo") {
		t.Errorf("expected sanitized whisper without ANSI escapes, got %q", gotWhisper)
	}
}
