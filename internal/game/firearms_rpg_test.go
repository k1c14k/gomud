package game

import (
	"goMud/internal/pl"
	"strings"
	"testing"
	"time"
)

func TestFirearmsReloadAndRegionalRules(t *testing.T) {
	w := newGenericTestWorld(t)
	dcNoGun := w.Config.EnsureDomain("nogun")
	dcNoGun.FirearmMode = "disabled"
	dcNoGun.FirearmJamMsg = "Proch nie chce się tu zapalić!"
	w.Config.EnsureDomain("gunok").FirearmMode = "enabled"

	p := NewPlayerSession(w, make(chan string, 16), make(chan string, 64))
	p.SetIdentity("Strzelec", "male")
	p.SetSkill(SkillFirearms, 60)
	p.State = StatePlaying
	w.Players["strzelec"] = p

	gun := NewItem("gun_1", "test/rewolwer", nil)
	gun.Desc.SetName(pl.NewSimpleNoun("rewolwer", pl.MeskiNosNzyw))
	gun.IsWeapon = true
	gun.IsFirearm = true
	gun.WeaponType = WepFirearm
	gun.DamageTypes = DmgImpale
	gun.AmmoType = "9mm"
	gun.AmmoCapacity = 6
	gun.AmmoLoaded = 1
	gun.Hit = 30
	gun.Pen = 24
	gun.Hands = HandsAny
	p.ForceAddItem(gun)
	_ = p.Wield(gun)

	ammo := NewItem("ammo_1", "test/naboje_9mm", nil)
	ammo.Desc.SetName(pl.NewSimpleNoun("naboje", pl.MeskiNosNzyw))
	ammo.IsAmmo = true
	ammo.AmmoType = "9mm"
	ammo.AmmoQty = 10
	ammo.MaxAmmoQty = 10
	p.ForceAddItem(ammo)

	// 1. In firearm-disabled domain firearm misfires and consumes 0 ammo
	rDisabled := NewRoom("nogun/twierdza/dziedziniec", nil)
	rDisabled.WorldRef = w
	w.Rooms[rDisabled.Path] = rDisabled
	rDisabled.AddPlayer(p)

	npc := NewNPC("npc_1", "nogun/test/cel", nil)
	npc.Desc.SetName(pl.NewSimpleNoun("manekin", pl.MeskiNosZyw))
	npc.MaxHP = 200
	npc.HP = 200
	rDisabled.AddNPC(npc)

	w.executeCombatRound(p.Living, npc.Living)
	if gun.AmmoLoaded != 1 || npc.HP != 200 {
		t.Fatalf("expected firearm to jam in disabled domain without spending ammo or dealing damage (ammo=%d, hp=%d)", gun.AmmoLoaded, npc.HP)
	}

	// 2. In firearm-enabled domain firearm shoots and spends 1 bullet
	rEnabled := NewRoom("gunok/droga/skrzyzowanie", nil)
	rEnabled.WorldRef = w
	w.Rooms[rEnabled.Path] = rEnabled
	rDisabled.RemovePlayer(p)
	rEnabled.AddPlayer(p)
	rDisabled.RemoveNPC(npc)
	rEnabled.AddNPC(npc)

	w.executeCombatRound(p.Living, npc.Living)
	if gun.AmmoLoaded != 0 {
		t.Fatalf("expected 1 bullet spent in enabled domain, got loaded=%d", gun.AmmoLoaded)
	}

	// 3. Reloading fills magazine from ammo box
	w.cmdReload(p, "rewolwer")
	if gun.AmmoLoaded != 6 || ammo.AmmoQty != 4 {
		t.Fatalf("expected reload to fill 6 and leave 4 ammo, got loaded=%d qty=%d", gun.AmmoLoaded, ammo.AmmoQty)
	}
}

func TestMedkitsVaultsAndMerchantShippingCrates(t *testing.T) {
	w := newGenericTestWorld(t)
	w.Config.RegisterVaultCity("port", "Miasto Portowe", []string{"port"})
	w.Config.RegisterVaultCity("stolica", "Stolica", []string{"stolica"})

	p := NewPlayerSession(w, make(chan string, 16), make(chan string, 64))
	p.SetIdentity("Kupiec", "male")
	p.State = StatePlaying
	p.AddMoney(300)
	w.Players["kupiec"] = p

	// 1. Medkit restores HP, sanity, and mana
	med := NewItem("med_1", "test/eliksir", nil)
	med.Desc.SetName(pl.NewSimpleNoun("eliksir", pl.MeskiNosNzyw))
	med.IsMedkit = true
	med.MedHealHP = 30
	med.MedHealSanity = 80
	med.MedHealMana = 50
	med.MedUses = 2
	med.MaxMedUses = 2
	p.ForceAddItem(med)

	p.HP = p.MaxHP - 40
	p.AddSanityLoss(120)
	p.SpendMana(60)
	hpBefore, sanBefore, manaBefore := p.HP, p.SanityLoss, p.Mana
	w.cmdUseMedkit(p, "eliksir")
	if p.HP <= hpBefore || p.SanityLoss >= sanBefore || p.Mana <= manaBefore || med.MedUses != 1 {
		t.Fatalf("medkit failed to restore vitals or decrement uses")
	}

	// 2. Local vault deposit + purchasable merchant crate shipped port -> stolica
	portVault := NewRoom("dom_a/port/sklad", nil)
	portVault.WorldRef = w
	portVault.Vault = &VaultConfig{VaultID: "port", Title: "Skład w Porcie", Currency: "monety", FeeUnits: 5}
	w.Rooms[portVault.Path] = portVault
	portVault.AddPlayer(p)

	capVault := NewRoom("dom_b/stolica/sklad", nil)
	capVault.WorldRef = w
	capVault.Vault = &VaultConfig{VaultID: "stolica", Title: "Skład w Stolicy", Currency: "monety", FeeUnits: 5}
	w.Rooms[capVault.Path] = capVault

	loot := NewItem("loot_1", "pub_food", nil)
	loot.Desc.SetName(pl.NewSimpleNoun("sprężyna", pl.Zenski))
	loot.IsFood = true
	p.ForceAddItem(loot)

	w.cmdBuyCrate(p, "skrzynie")
	if len(p.Crates) != 1 || p.Crates[0].Location != "port" {
		t.Fatalf("expected 1 crate in port, got %+v", p.Crates)
	}
	w.cmdPackCrate(p, "sprezyna")
	if len(p.Crates[0].Items) != 1 {
		t.Fatalf("expected 1 item packed in crate, got %d", len(p.Crates[0].Items))
	}
	w.cmdShipCrate(p, "skrzynie 1 do stolica")
	if p.Crates[0].DestVault != "stolica" {
		t.Fatalf("expected crate in transit to stolica, got %+v", p.Crates[0])
	}

	p.Crates[0].ArriveAtUnix = time.Now().Unix() - 5
	w.tickShippingCrates()
	if p.Crates[0].Location != "stolica" || p.Crates[0].DestVault != "" {
		t.Fatalf("expected crate to arrive in stolica, got %+v", p.Crates[0])
	}
	portVault.RemovePlayer(p)
	capVault.AddPlayer(p)
	w.cmdUnpackCrate(p, "1")
	if len(p.Crates[0].Items) != 0 || !p.Present("sprezyna") {
		t.Fatalf("expected unpacked item in player inventory in stolica")
	}
}

func TestTitlesHonorAndPartyFollow(t *testing.T) {
	w := newGenericTestWorld(t)
	w.Config.Titles = []TitleSpec{
		{MaleTitle: "Wędrowiec", FemaleTitle: "Wędrowniczka", IsDefault: true},
		{MaleTitle: "Rycerz Zakonu", FemaleTitle: "Dama Zakonu", MinHonor: 25},
	}

	r1 := NewRoom("dom/test/r1", nil)
	r2 := NewRoom("dom/test/r2", nil)
	r1.WorldRef = w
	r2.WorldRef = w
	r1.Exits = []Exit{{Direction: "polnoc", Display: "północ", TargetRoom: r2.Path}}
	r2.Exits = []Exit{{Direction: "poludnie", Display: "południe", TargetRoom: r1.Path}}
	w.Rooms[r1.Path] = r1
	w.Rooms[r2.Path] = r2

	p1 := NewPlayerSession(w, make(chan string, 16), make(chan string, 64))
	p1.SetIdentity("Lider", "male")
	p1.State = StatePlaying
	p1.Honor = 35
	w.Players["lider"] = p1
	r1.AddPlayer(p1)

	p2 := NewPlayerSession(w, make(chan string, 16), make(chan string, 64))
	p2.SetIdentity("Towarzysz", "female")
	p2.State = StatePlaying
	w.Players["towarzysz"] = p2
	r1.AddPlayer(p2)

	if !strings.Contains(p1.DisplayTitle(), "Rycerz") {
		t.Fatalf("expected Knight title for Honor=35, got %q", p1.DisplayTitle())
	}

	p1.Introduced["towarzysz"] = true
	p2.Introduced["lider"] = true
	w.cmdPartyInvite(p1, "Towarzysz")
	w.cmdPartyJoin(p2, "Lider")
	if p2.Party == nil || p2.Party.Leader != p1 {
		t.Fatalf("expected Towarzysz to join Lider's party")
	}

	_ = w.MovePlayerByCommand(p1, r2.Path, "polnoc")
	if p1.Room != r2 || p2.Room != r2 {
		t.Fatalf("expected both party members in r2 after leader moved (p1=%v, p2=%v)", p1.Room.Path, p2.Room.Path)
	}
}
