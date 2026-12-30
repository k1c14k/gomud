package game

import (
	"fmt"
	"goMud/internal/pl"
	"goMud/internal/vm"
	"math/rand"
	"strings"

	"github.com/sirupsen/logrus"
)

type worldContext struct {
	world     *vm.ObjectValue
	player    *vm.ObjectValue
	room      *vm.ObjectValue
	item      *vm.ObjectValue
	npc       *vm.ObjectValue
	transport *vm.ObjectValue
}

func (c *worldContext) GetObjectValueFromContext(name string) *vm.ObjectValue {
	switch name {
	case "world":
		return c.world
	case "player":
		return c.player
	case "room":
		return c.room
	case "item":
		return c.item
	case "npc":
		return c.npc
	case "transport":
		return c.transport
	}
	return nil
}

func (w *World) newContext(p *Player, r *Room, it *Item, n *NPC) vm.ContextProvider {
	return w.newContextWithTransport(p, r, it, n, nil)
}

func (w *World) newContextWithTransport(p *Player, r *Room, it *Item, n *NPC, tr *Transport) vm.ContextProvider {
	ctx := &worldContext{
		world: vm.NewObjectValue(w.newWorldVMObject()),
	}
	if p != nil {
		ctx.player = vm.NewObjectValue(w.newPlayerVMObject(p))
	}
	if r != nil {
		ctx.room = vm.NewObjectValue(w.newRoomVMObject(r))
	}
	if it != nil {
		ctx.item = vm.NewObjectValue(w.newItemVMObject(it))
	}
	if n != nil {
		ctx.npc = vm.NewObjectValue(w.newNPCVMObject(n))
	}
	if tr != nil {
		ctx.transport = vm.NewObjectValue(w.newTransportVMObject(tr))
	}
	return ctx
}

// --- Value conversion helpers ---

func valToString(v vm.Value) string {
	if v == nil || vm.IsNilValue(v) {
		return ""
	}
	if s, ok := vm.UnwrapString(v); ok {
		return s
	}
	return v.String()
}

func valToInt(v vm.Value) int {
	if n, ok := vm.UnwrapNumber(v); ok {
		return n
	}
	return 0
}

func valToBool(v vm.Value) bool {
	return vm.IsTruthy(v)
}

func valToStringSlice(v vm.Value) []string {
	if arr, ok := v.(*vm.ArrayValue); ok {
		res := make([]string, len(arr.Elements))
		for i, el := range arr.Elements {
			res[i] = valToString(el)
		}
		return res
	}
	if s, ok := vm.UnwrapString(v); ok && s != "" {
		return []string{s}
	}
	return nil
}

func valToIntSlice(v vm.Value) []int {
	if arr, ok := v.(*vm.ArrayValue); ok {
		res := make([]int, len(arr.Elements))
		for i, el := range arr.Elements {
			res[i] = valToInt(el)
		}
		return res
	}
	return nil
}

func valToAdjectives(v vm.Value) []pl.Adjective {
	arr, ok := v.(*vm.ArrayValue)
	if !ok {
		return nil
	}
	var res []pl.Adjective
	// Expects pairs [[mascSg, mascPl], ...] (e.g. [["rdzawy", "rdzawi"], ["metny", "metni"]]).
	for _, el := range arr.Elements {
		pair := valToStringSlice(el)
		if len(pair) >= 2 {
			res = append(res, pl.Adjective{MascSg: pair[0], MascPl: pair[1]})
		} else if len(pair) == 1 {
			res = append(res, pl.Adjective{MascSg: pair[0], MascPl: pair[0]})
		}
	}
	return res
}

func valToAny(v vm.Value) any {
	if v == nil || vm.IsNilValue(v) {
		return nil
	}
	if s, ok := vm.UnwrapString(v); ok {
		return s
	}
	if n, ok := vm.UnwrapNumber(v); ok {
		return n
	}
	if b, ok := vm.UnwrapBool(v); ok {
		return b
	}
	return v.String()
}

func anyToVal(a any) vm.Value {
	switch x := a.(type) {
	case nil:
		return vm.NewNilValue()
	case string:
		return vm.NewStringValue(x)
	case int:
		return vm.NewNumberValue(x)
	case bool:
		return vm.NewBooleanValue(x)
	default:
		return vm.NewStringValue(fmt.Sprint(x))
	}
}

// --- Native VM wrappers ---

func (w *World) newWorldVMObject() *vm.Object {
	cls := vm.NewEmptyClass("<world>")
	obj := vm.NewObjectFromClass(*cls)
	obj.SetNative(w)

	cls.RegisterInternalMethod("Preload", 1, 0, func(args []vm.Value) []vm.Value {
		path := valToString(args[0])
		if _, err := w.GetOrLoadRoom(path); err != nil {
			logrus.Errorf("world.Preload(%q) error: %v", path, err)
		}
		return nil
	})
	cls.RegisterInternalMethod("LoadDomain", 1, 1, func(args []vm.Value) []vm.Value {
		dir := valToString(args[0])
		if err := w.LoadDomain(dir); err != nil {
			logrus.Errorf("world.LoadDomain(%q) error: %v", dir, err)
			return []vm.Value{vm.NewBooleanValue(false)}
		}
		return []vm.Value{vm.NewBooleanValue(true)}
	})
	cls.RegisterInternalMethod("RegisterTransport", 1, 1, func(args []vm.Value) []vm.Value {
		path := valToString(args[0])
		if _, err := w.RegisterTransport(path); err != nil {
			logrus.Errorf("world.RegisterTransport(%q) error: %v", path, err)
			return []vm.Value{vm.NewBooleanValue(false)}
		}
		return []vm.Value{vm.NewBooleanValue(true)}
	})
	cls.RegisterInternalMethod("LoadRoute", 1, 1, func(args []vm.Value) []vm.Value {
		path := valToString(args[0])
		if _, err := w.LoadRoute(path); err != nil {
			logrus.Errorf("world.LoadRoute(%q) error: %v", path, err)
			return []vm.Value{vm.NewBooleanValue(false)}
		}
		return []vm.Value{vm.NewBooleanValue(true)}
	})
	cls.RegisterInternalMethod("LoadGrid", 1, 1, func(args []vm.Value) []vm.Value {
		path := valToString(args[0])
		if _, err := w.LoadGrid(path); err != nil {
			logrus.Errorf("world.LoadGrid(%q) error: %v", path, err)
			return []vm.Value{vm.NewBooleanValue(false)}
		}
		return []vm.Value{vm.NewBooleanValue(true)}
	})
	cls.RegisterInternalMethod("SetStartingRoom", 1, 0, func(args []vm.Value) []vm.Value {
		w.StartingRoom = strings.TrimSuffix(valToString(args[0]), ".gms")
		return nil
	})
	cls.RegisterInternalMethod("SetChargenScript", 1, 0, func(args []vm.Value) []vm.Value {
		w.ChargenScript = strings.TrimSuffix(strings.Trim(valToString(args[0]), "/"), ".gms")
		return nil
	})
	cls.RegisterInternalMethod("NormalizePL", 1, 1, func(args []vm.Value) []vm.Value {
		return []vm.Value{vm.NewStringValue(pl.Normalize(valToString(args[0])))}
	})
	cls.RegisterInternalMethod("Fields", 1, 1, func(args []vm.Value) []vm.Value {
		fields := strings.Fields(valToString(args[0]))
		elems := make([]vm.Value, len(fields))
		for i, f := range fields {
			elems[i] = vm.NewStringValue(f)
		}
		return []vm.Value{vm.NewArrayValue(elems)}
	})
	cls.RegisterInternalMethod("DeclineAdj", 3, 1, func(args []vm.Value) []vm.Value {
		g := pl.MeskiOs
		if strings.ToLower(strings.TrimSpace(valToString(args[2]))) == "female" {
			g = pl.Zenski
		}
		return []vm.Value{vm.NewStringValue(pl.DeclineAdjective(valToString(args[0]), valToString(args[1]), g, pl.MIA, false))}
	})
	cls.RegisterInternalMethod("SetWorldName", 1, 0, func(args []vm.Value) []vm.Value {
		w.Config.WorldName = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetLoginBanner", 1, 0, func(args []vm.Value) []vm.Value {
		w.Config.LoginBanner = valToStringSlice(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetWelcomeMsg", 1, 0, func(args []vm.Value) []vm.Value {
		w.Config.WelcomeMsg = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetQuitMsg", 1, 0, func(args []vm.Value) []vm.Value {
		w.Config.QuitMsg = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetDisconnectMsg", 1, 0, func(args []vm.Value) []vm.Value {
		w.Config.DisconnectMsg = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetDefaultDeathMsg", 1, 0, func(args []vm.Value) []vm.Value {
		w.Config.DefaultDeathMsg = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetMailNotifyMsg", 1, 0, func(args []vm.Value) []vm.Value {
		w.Config.MailNotifyMsg = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetDefaultArriveMsg", 1, 0, func(args []vm.Value) []vm.Value {
		w.Config.DefaultArriveMsg = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetDefaultStartMoney", 1, 0, func(args []vm.Value) []vm.Value {
		w.Config.DefaultStartMoney = valToInt(args[0])
		return nil
	})
	// AddStartingLocation(id, name, desc, roomPath, currency, amount)
	cls.RegisterInternalMethod("AddStartingLocation", 6, 0, func(args []vm.Value) []vm.Value {
		rawCur := strings.TrimSpace(valToString(args[4]))
		if rawCur != "" {
			rawCur = activeCurrencies(w).NormalizeSystemID(rawCur)
		}
		loc := StartingLocationSpec{
			ID:            strings.TrimSpace(valToString(args[0])),
			Name:          valToString(args[1]),
			Description:   valToString(args[2]),
			RoomPath:      strings.TrimSuffix(valToString(args[3]), ".gms"),
			StartCurrency: rawCur,
			StartAmount:   valToInt(args[5]),
		}
		w.Config.StartingLocations = append(w.Config.StartingLocations, loc)
		return nil
	})
	// RegisterCurrency(id, displayName, baseValue, aliases)
	cls.RegisterInternalMethod("RegisterCurrency", 4, 0, func(args []vm.Value) []vm.Value {
		w.Currencies.RegisterCurrency(
			valToString(args[0]),
			valToString(args[1]),
			valToInt(args[2]),
			valToStringSlice(args[3]),
		)
		return nil
	})
	// RegisterCoin(coinID, systemID, units, weight, longDesc, sg6, pl6, adjSg, adjPl, gender, aliases)
	cls.RegisterInternalMethod("RegisterCoin", 11, 0, func(args []vm.Value) []vm.Value {
		w.Currencies.RegisterCoin(
			valToString(args[0]),
			valToString(args[1]),
			valToInt(args[2]),
			valToInt(args[3]),
			valToString(args[4]),
			valToStringSlice(args[5]),
			valToStringSlice(args[6]),
			valToString(args[7]),
			valToString(args[8]),
			pl.ParseGender(valToString(args[9])),
			nil,
			valToStringSlice(args[10]),
		)
		return nil
	})
	cls.RegisterInternalMethod("SetDefaultCurrency", 1, 0, func(args []vm.Value) []vm.Value {
		w.Currencies.SetDefaultCurrency(valToString(args[0]))
		return nil
	})
	cls.RegisterInternalMethod("SetDomainDisplayName", 2, 0, func(args []vm.Value) []vm.Value {
		dc := w.Config.EnsureDomain(valToString(args[0]))
		dc.DisplayName = valToString(args[1])
		return nil
	})
	cls.RegisterInternalMethod("SetDomainAreaLabel", 3, 0, func(args []vm.Value) []vm.Value {
		dc := w.Config.EnsureDomain(valToString(args[0]))
		sub := strings.TrimSpace(valToString(args[1]))
		if sub != "" {
			dc.AreaLabels[sub] = valToString(args[2])
		}
		return nil
	})
	cls.RegisterInternalMethod("SetDomainRespawn", 3, 0, func(args []vm.Value) []vm.Value {
		dc := w.Config.EnsureDomain(valToString(args[0]))
		dc.RespawnRoom = strings.TrimSuffix(valToString(args[1]), ".gms")
		dc.RespawnMsg = valToString(args[2])
		return nil
	})
	cls.RegisterInternalMethod("SetDomainFirearmRule", 4, 0, func(args []vm.Value) []vm.Value {
		dc := w.Config.EnsureDomain(valToString(args[0]))
		dc.FirearmMode = strings.ToLower(strings.TrimSpace(valToString(args[1])))
		dc.FirearmJamMsg = valToString(args[2])
		dc.FirearmAlertMsg = valToString(args[3])
		return nil
	})
	cls.RegisterInternalMethod("SetDomainMagicRule", 4, 0, func(args []vm.Value) []vm.Value {
		dc := w.Config.EnsureDomain(valToString(args[0]))
		dc.MagicMode = strings.ToLower(strings.TrimSpace(valToString(args[1])))
		dc.MagicForbiddenSanityLoss = valToInt(args[2])
		dc.MagicForbiddenMsg = valToString(args[3])
		return nil
	})
	// SetDomainAlertRule(code, flag, excludeSubstr, includeSubstr, combatMsg, firearmMsg, spellMsg, decayOnRest)
	cls.RegisterInternalMethod("SetDomainAlertRule", 8, 0, func(args []vm.Value) []vm.Value {
		dc := w.Config.EnsureDomain(valToString(args[0]))
		dc.AlertFlag = strings.TrimSpace(valToString(args[1]))
		dc.AlertExcludeSubstr = valToString(args[2])
		dc.AlertIncludeSubstr = valToString(args[3])
		dc.AlertCombatMsg = valToString(args[4])
		dc.AlertFirearmMsg = valToString(args[5])
		dc.AlertSpellMsg = valToString(args[6])
		dc.AlertDecayOnRest = valToBool(args[7])
		return nil
	})
	// AddDomainWeather(code, weatherCode, desc, startMsg, extraPhys, extraMent, extraThirst)
	cls.RegisterInternalMethod("AddDomainWeather", 7, 0, func(args []vm.Value) []vm.Value {
		dc := w.Config.EnsureDomain(valToString(args[0]))
		dc.Weather = append(dc.Weather, WeatherState{
			Code:        valToString(args[1]),
			Desc:        valToString(args[2]),
			StartMsg:    valToString(args[3]),
			ExtraPhys:   valToInt(args[4]),
			ExtraMent:   valToInt(args[5]),
			ExtraThirst: valToInt(args[6]),
		})
		return nil
	})
	// AddDomainHallucinations(code, severeBool, linesArray)
	cls.RegisterInternalMethod("AddDomainHallucinations", 3, 0, func(args []vm.Value) []vm.Value {
		dc := w.Config.EnsureDomain(valToString(args[0]))
		lines := valToStringSlice(args[2])
		if valToBool(args[1]) {
			dc.SevereHallucinations = append(dc.SevereHallucinations, lines...)
		} else {
			dc.MildHallucinations = append(dc.MildHallucinations, lines...)
		}
		return nil
	})
	// SetMagicLabels(resourceName, skillName, skillAliases, tensionName)
	cls.RegisterInternalMethod("SetMagicLabels", 4, 0, func(args []vm.Value) []vm.Value {
		if s := valToString(args[0]); s != "" {
			w.Config.Magic.ResourceName = s
		}
		if s := valToString(args[1]); s != "" {
			w.Config.Magic.SkillName = s
		}
		if al := valToStringSlice(args[2]); len(al) > 0 {
			w.Config.Magic.SkillAliases = al
		}
		if s := valToString(args[3]); s != "" {
			w.Config.Magic.TensionName = s
		}
		return nil
	})
	// SetMagicDescs(manaDescs6, tensionDescs5)
	cls.RegisterInternalMethod("SetMagicDescs", 2, 0, func(args []vm.Value) []vm.Value {
		md := valToStringSlice(args[0])
		for i := 0; i < 6 && i < len(md); i++ {
			w.Config.Magic.ManaDescs[i] = md[i]
		}
		td := valToStringSlice(args[1])
		for i := 0; i < 5 && i < len(td); i++ {
			w.Config.Magic.TensionDescs[i] = td[i]
		}
		return nil
	})
	// SetMagicDescsFemale(manaDescsFemale6)
	cls.RegisterInternalMethod("SetMagicDescsFemale", 1, 0, func(args []vm.Value) []vm.Value {
		md := valToStringSlice(args[0])
		for i := 0; i < 6 && i < len(md); i++ {
			w.Config.Magic.ManaDescsFemale[i] = md[i]
		}
		return nil
	})
	// SetMagicMessages(wardBlock, wardFade, lightFade, medFull, medNode, medIdle, noSpellsHint, nodeDetect)
	cls.RegisterInternalMethod("SetMagicMessages", 8, 0, func(args []vm.Value) []vm.Value {
		if s := valToString(args[0]); s != "" {
			w.Config.Magic.WardBlockMsg = s
		}
		if s := valToString(args[1]); s != "" {
			w.Config.Magic.WardFadeMsg = s
		}
		if s := valToString(args[2]); s != "" {
			w.Config.Magic.LightFadeMsg = s
		}
		if s := valToString(args[3]); s != "" {
			w.Config.Magic.MeditateFullMsg = s
		}
		if s := valToString(args[4]); s != "" {
			w.Config.Magic.MeditateNodeMsg = s
		}
		if s := valToString(args[5]); s != "" {
			w.Config.Magic.MeditateIdleMsg = s
		}
		if s := valToString(args[6]); s != "" {
			w.Config.Magic.NoSpellsHint = s
		}
		if s := valToString(args[7]); s != "" {
			w.Config.Magic.NodeDetectMsg = s
		}
		return nil
	})
	// RegisterSpell(key, aliases, name, effectKind, vulgar, manaCost, minSkill, unlockFlag, unlockDelta, summary, castSelf, castRoom, backlashSelf, backlashRoom)
	cls.RegisterInternalMethod("RegisterSpell", 14, 0, func(args []vm.Value) []vm.Value {
		sp := SpellSpec{
			Key:              strings.ToLower(strings.TrimSpace(valToString(args[0]))),
			Aliases:          valToStringSlice(args[1]),
			Name:             valToString(args[2]),
			EffectKind:       strings.ToLower(strings.TrimSpace(valToString(args[3]))),
			Vulgar:           valToBool(args[4]),
			ManaCost:         valToInt(args[5]),
			MinSkill:         valToInt(args[6]),
			UnlockFlag:       strings.TrimSpace(valToString(args[7])),
			UnlockSkillDelta: valToInt(args[8]),
			Summary:          valToString(args[9]),
			CastSelfMsg:      valToString(args[10]),
			CastRoomMsg:      valToString(args[11]),
			BacklashSelfMsg:  valToString(args[12]),
			BacklashRoomMsg:  valToString(args[13]),
		}
		w.Config.Spells = append(w.Config.Spells, sp)
		return nil
	})
	// RegisterForageMode(mode, emptyMsg, missSelf, missRoom, findSelf, findDrop, findRoom)
	cls.RegisterInternalMethod("RegisterForageMode", 7, 0, func(args []vm.Value) []vm.Value {
		mode := strings.ToLower(strings.TrimSpace(valToString(args[0])))
		if mode != "" {
			w.Config.ForageModes[mode] = &ForageModeSpec{
				Mode:        mode,
				EmptyMsg:    valToString(args[1]),
				MissSelfMsg: valToString(args[2]),
				MissRoomMsg: valToString(args[3]),
				FindSelfMsg: valToString(args[4]),
				FindDropMsg: valToString(args[5]),
				FindRoomMsg: valToString(args[6]),
			}
		}
		return nil
	})
	// RegisterVaultCity(id, label, aliases)
	cls.RegisterInternalMethod("RegisterVaultCity", 3, 0, func(args []vm.Value) []vm.Value {
		w.Config.RegisterVaultCity(valToString(args[0]), valToString(args[1]), valToStringSlice(args[2]))
		return nil
	})
	// RegisterTitle(maleTitle, femaleTitle, minHonor, anyFlags, requireCrate, isDefault)
	cls.RegisterInternalMethod("RegisterTitle", 6, 0, func(args []vm.Value) []vm.Value {
		w.Config.Titles = append(w.Config.Titles, TitleSpec{
			MaleTitle:    valToString(args[0]),
			FemaleTitle:  valToString(args[1]),
			MinHonor:     valToInt(args[2]),
			AnyFlags:     valToStringSlice(args[3]),
			RequireCrate: valToBool(args[4]),
			IsDefault:    valToBool(args[5]),
		})
		return nil
	})
	cls.RegisterInternalMethod("GetRoom", 1, 1, func(args []vm.Value) []vm.Value {
		r, err := w.GetOrLoadRoom(valToString(args[0]))
		if err != nil || r == nil {
			return []vm.Value{vm.NewNilValue()}
		}
		return []vm.Value{*vm.NewObjectValue(w.newRoomVMObject(r))}
	})
	cls.RegisterInternalMethod("CloneItem", 1, 1, func(args []vm.Value) []vm.Value {
		it, err := w.CloneItem(valToString(args[0]))
		if err != nil || it == nil {
			logrus.Errorf("world.CloneItem error: %v", err)
			return []vm.Value{vm.NewNilValue()}
		}
		return []vm.Value{*vm.NewObjectValue(w.newItemVMObject(it))}
	})
	cls.RegisterInternalMethod("SpawnNPC", 2, 1, func(args []vm.Value) []vm.Value {
		path := valToString(args[0])
		var targetRoom *Room
		if rObj, ok := vm.UnwrapObject(args[1]); ok && rObj != nil {
			if r, ok := rObj.GetNative().(*Room); ok {
				targetRoom = r
			}
		} else if rPath, ok := vm.UnwrapString(args[1]); ok {
			targetRoom, _ = w.GetOrLoadRoom(rPath)
		}
		npc, err := w.SpawnNPC(path, targetRoom)
		if err != nil || npc == nil {
			logrus.Errorf("world.SpawnNPC(%q) error: %v", path, err)
			return []vm.Value{vm.NewNilValue()}
		}
		return []vm.Value{*vm.NewObjectValue(w.newNPCVMObject(npc))}
	})
	cls.RegisterInternalMethod("Random", 1, 1, func(args []vm.Value) []vm.Value {
		n := valToInt(args[0])
		if n <= 0 {
			return []vm.Value{vm.NewNumberValue(0)}
		}
		return []vm.Value{vm.NewNumberValue(rand.Intn(n))}
	})

	return obj
}

func (w *World) newRoomVMObject(r *Room) *vm.Object {
	cls := vm.NewEmptyClass("<room:" + r.Path + ">")
	obj := vm.NewObjectFromClass(*cls)
	obj.SetNative(r)

	cls.RegisterInternalMethod("SetShort", 1, 0, func(args []vm.Value) []vm.Value {
		r.Short = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetLong", 1, 0, func(args []vm.Value) []vm.Value {
		r.Long = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetSanityLong", 2, 0, func(args []vm.Value) []vm.Value {
		r.SanityThreshold = valToInt(args[0])
		r.SanityLong = valToString(args[1])
		return nil
	})
	cls.RegisterInternalMethod("SetSanctuary", 1, 0, func(args []vm.Value) []vm.Value {
		r.Sanctuary = valToBool(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetNode", 1, 0, func(args []vm.Value) []vm.Value {
		r.NodePower = valToInt(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetMagicZone", 1, 0, func(args []vm.Value) []vm.Value {
		r.MagicZone = strings.ToLower(strings.TrimSpace(valToString(args[0])))
		return nil
	})
	cls.RegisterInternalMethod("SetFirearmZone", 1, 0, func(args []vm.Value) []vm.Value {
		r.FirearmZone = strings.ToLower(strings.TrimSpace(valToString(args[0])))
		return nil
	})
	cls.RegisterInternalMethod("SetLitAtNight", 1, 0, func(args []vm.Value) []vm.Value {
		r.LitAtNight = valToBool(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetInside", 1, 0, func(args []vm.Value) []vm.Value {
		r.Inside = valToBool(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetLight", 1, 0, func(args []vm.Value) []vm.Value {
		r.BaseLight = valToInt(args[0])
		return nil
	})
	// AddExit(direction, targetRoom[, displayOrAliases])
	cls.RegisterVariadicMethod("AddExit", 0, func(args []vm.Value) []vm.Value {
		if len(args) < 2 {
			return nil
		}
		dir := valToString(args[0])
		target := strings.TrimSuffix(valToString(args[1]), ".gms")
		ex := Exit{
			Direction:  dir,
			Display:    dir,
			TargetRoom: target,
		}
		if info, ok := LookupDirection(dir); ok {
			ex.Direction = info.Canonical
			ex.Display = info.Display
			ex.Aliases = info.Aliases
		}
		if len(args) >= 3 {
			if aliases := valToStringSlice(args[2]); len(aliases) > 0 {
				ex.Display = aliases[0]
				ex.Aliases = append(ex.Aliases, aliases...)
			}
		}
		r.Exits = append(r.Exits, ex)
		return nil
	})
	cls.RegisterInternalMethod("AddItem", 2, 0, func(args []vm.Value) []vm.Value {
		r.RoomItems = append(r.RoomItems, RoomItem{
			Keywords:    valToStringSlice(args[0]),
			Description: valToString(args[1]),
		})
		return nil
	})
	// AddCmdItem(keywords, verbs, staticTextOrMethod)
	// If 3rd arg starts with "@@" (or matches a method name on room's VMObject), it executes as a GMSL callback.
	cls.RegisterInternalMethod("AddCmdItem", 3, 0, func(args []vm.Value) []vm.Value {
		resp := valToString(args[2])
		ci := CmdItem{
			Keywords: valToStringSlice(args[0]),
			Verbs:    valToStringSlice(args[1]),
		}
		if strings.HasPrefix(resp, "@@") {
			ci.Callback = strings.TrimPrefix(resp, "@@")
		} else if r.VMObject != nil && r.VMObject.HasMethod(resp) {
			ci.Callback = resp
		} else {
			ci.Static = resp
		}
		r.CmdItems = append(r.CmdItems, ci)
		return nil
	})
	cls.RegisterInternalMethod("AddProp", 2, 0, func(args []vm.Value) []vm.Value {
		k := valToString(args[0])
		r.Props[k] = valToAny(args[1])
		switch strings.ToUpper(k) {
		case "ROOM_I_INSIDE":
			r.Inside = valToBool(args[1])
		case "ROOM_I_LIGHT":
			r.BaseLight = valToInt(args[1])
		}
		return nil
	})
	cls.RegisterInternalMethod("GetProp", 1, 1, func(args []vm.Value) []vm.Value {
		return []vm.Value{anyToVal(r.Props[valToString(args[0])])}
	})
	cls.RegisterInternalMethod("Present", 1, 1, func(args []vm.Value) []vm.Value {
		return []vm.Value{vm.NewBooleanValue(r.Present(valToString(args[0])))}
	})
	cls.RegisterInternalMethod("AddObject", 1, 0, func(args []vm.Value) []vm.Value {
		if obj, ok := vm.UnwrapObject(args[0]); ok && obj != nil {
			if it, ok := obj.GetNative().(*Item); ok && it != nil {
				r.AddItem(it)
			}
		}
		return nil
	})
	cls.RegisterInternalMethod("EnsureStock", 2, 0, func(args []vm.Value) []vm.Value {
		itemPath := valToString(args[0])
		minCount := valToInt(args[1])
		curCount := 0
		for _, it := range r.Items {
			if it.ScriptPath == strings.TrimSuffix(itemPath, ".gms") {
				curCount++
			}
		}
		for i := curCount; i < minCount; i++ {
			if it, err := w.CloneItem(itemPath); err == nil {
				r.AddItem(it)
			}
		}
		return nil
	})
	// EnableShop(storeRoomPath[, buyMultPct, sellMultPct])
	cls.RegisterVariadicMethod("EnableShop", 0, func(args []vm.Value) []vm.Value {
		if len(args) < 1 {
			return nil
		}
		buyMult := 1.0
		sellMult := 0.5
		if len(args) >= 2 && valToInt(args[1]) > 0 {
			buyMult = float64(valToInt(args[1])) / 100.0
		}
		if len(args) >= 3 && valToInt(args[2]) > 0 {
			sellMult = float64(valToInt(args[2])) / 100.0
		}
		r.Shop = &ShopConfig{
			StoreRoomPath:    strings.TrimSuffix(valToString(args[0]), ".gms"),
			BuyMult:          buyMult,
			SellMult:         sellMult,
			CategorySellMult: make(map[string]float64),
		}
		return nil
	})
	cls.RegisterInternalMethod("SetShopCategorySellMult", 2, 0, func(args []vm.Value) []vm.Value {
		if r.Shop == nil {
			return nil
		}
		if r.Shop.CategorySellMult == nil {
			r.Shop.CategorySellMult = make(map[string]float64)
		}
		cat := strings.ToLower(strings.TrimSpace(valToString(args[0])))
		multPct := valToInt(args[1])
		if cat != "" && multPct > 0 {
			r.Shop.CategorySellMult[cat] = float64(multPct) / 100.0
		}
		return nil
	})
	cls.RegisterInternalMethod("SetShopCurrency", 1, 0, func(args []vm.Value) []vm.Value {
		if r.Shop == nil {
			return nil
		}
		r.Shop.Currency = activeCurrencies(w).NormalizeSystemID(valToString(args[0]))
		return nil
	})
	cls.RegisterInternalMethod("StandardShopSign", 0, 1, func(_ []vm.Value) []vm.Value {
		return []vm.Value{vm.NewStringValue(StandardShopSignText())}
	})
	cls.RegisterInternalMethod("EnablePub", 0, 0, func(_ []vm.Value) []vm.Value {
		if r.Pub == nil {
			r.Pub = &PubConfig{}
		}
		return nil
	})
	cls.RegisterInternalMethod("SetPubCurrency", 1, 0, func(args []vm.Value) []vm.Value {
		if r.Pub == nil {
			r.Pub = &PubConfig{}
		}
		r.Pub.Currency = activeCurrencies(w).NormalizeSystemID(valToString(args[0]))
		return nil
	})
	cls.RegisterInternalMethod("EnableExchange", 2, 0, func(args []vm.Value) []vm.Value {
		systems := valToStringSlice(args[1])
		if len(systems) == 0 {
			systems = activeCurrencies(w).SystemIDs()
		}
		r.Exchange = &ExchangeConfig{
			BrokerTitle: valToString(args[0]),
			Systems:     systems,
		}
		return nil
	})
	cls.RegisterInternalMethod("EnableTrainer", 2, 0, func(args []vm.Value) []vm.Value {
		r.Trainer = &TrainerConfig{
			TrainerTitle: valToString(args[0]),
			Currency:     activeCurrencies(w).NormalizeSystemID(valToString(args[1])),
		}
		return nil
	})
	cls.RegisterInternalMethod("AddTrainStat", 2, 0, func(args []vm.Value) []vm.Value {
		if r.Trainer == nil {
			r.Trainer = &TrainerConfig{TrainerTitle: "Mistrz", Currency: activeCurrencies(w).DefaultSystemID()}
		}
		if idx, ok := ParseStatKey(valToString(args[0])); ok {
			maxLv := valToInt(args[1])
			if maxLv <= 0 {
				maxLv = 60
			}
			r.Trainer.Options = append(r.Trainer.Options, TrainingOption{
				Kind:     "stat",
				Key:      strings.ToLower(valToString(args[0])),
				StatIdx:  idx,
				MaxLevel: maxLv,
			})
		}
		return nil
	})
	cls.RegisterInternalMethod("AddTrainSkill", 2, 0, func(args []vm.Value) []vm.Value {
		if r.Trainer == nil {
			r.Trainer = &TrainerConfig{TrainerTitle: "Mistrz", Currency: activeCurrencies(w).DefaultSystemID()}
		}
		key := strings.ToLower(strings.TrimSpace(valToString(args[0])))
		maxLv := valToInt(args[1])
		if maxLv <= 0 {
			maxLv = 60
		}
		if key != "" {
			r.Trainer.Options = append(r.Trainer.Options, TrainingOption{
				Kind:     "skill",
				Key:      key,
				StatIdx:  -1,
				MaxLevel: maxLv,
			})
		}
		return nil
	})
	// AddDrink(genitive, nom, serveDesc, liquidDesc, adjs, alco, drinkVal, liters, takeawayPrice, onSitePrice, gender, vesselDesc)
	cls.RegisterVariadicMethod("AddDrink", 0, func(args []vm.Value) []vm.Value {
		if len(args) < 12 {
			return nil
		}
		if r.Pub == nil {
			r.Pub = &PubConfig{}
		}
		r.Pub.Drinks = append(r.Pub.Drinks, PubDrink{
			GenitiveName:   valToString(args[0]),
			NomName:        valToString(args[1]),
			ServeDesc:      valToString(args[2]),
			LiquidDesc:     valToString(args[3]),
			Adjectives:     valToAdjectives(args[4]),
			AlcoStrength:   valToInt(args[5]),
			DrinkValue:     valToInt(args[6]),
			TakeawayLiters: valToInt(args[7]),
			TakeawayPrice:  valToInt(args[8]),
			OnSitePrice:    valToInt(args[9]),
			Gender:         pl.ParseGender(valToString(args[10])),
			VesselDesc:     valToString(args[11]),
		})
		return nil
	})
	// AddFood(name, adjs, foodVal, price, gender, serveDesc)
	cls.RegisterVariadicMethod("AddFood", 0, func(args []vm.Value) []vm.Value {
		if len(args) < 6 {
			return nil
		}
		if r.Pub == nil {
			r.Pub = &PubConfig{}
		}
		r.Pub.Foods = append(r.Pub.Foods, PubFood{
			Name:       valToString(args[0]),
			Adjectives: valToAdjectives(args[1]),
			FoodValue:  valToInt(args[2]),
			Price:      valToInt(args[3]),
			Gender:     pl.ParseGender(valToString(args[4])),
			ServeDesc:  valToString(args[5]),
		})
		return nil
	})
	// AddTakeawayFood(sg6, pl6, adjs, foodVal, price, longDesc, gender)
	cls.RegisterVariadicMethod("AddTakeawayFood", 0, func(args []vm.Value) []vm.Value {
		if len(args) < 7 {
			return nil
		}
		if r.Pub == nil {
			r.Pub = &PubConfig{}
		}
		r.Pub.TakeawayFood = append(r.Pub.TakeawayFood, PubTakeawayFood{
			Forms:      pl.NewNounForms(valToStringSlice(args[0]), valToStringSlice(args[1]), pl.ParseGender(valToString(args[6]))),
			Adjectives: valToAdjectives(args[2]),
			FoodValue:  valToInt(args[3]),
			Price:      valToInt(args[4]),
			LongDesc:   valToString(args[5]),
		})
		return nil
	})
	cls.RegisterInternalMethod("EnableWaterSource", 1, 0, func(args []vm.Value) []vm.Value {
		r.Water = &WaterConfig{Places: valToStringSlice(args[0])}
		return nil
	})
	// EnableForage(mode, maxCharges[, physCost, mentCost])
	cls.RegisterVariadicMethod("EnableForage", 0, func(args []vm.Value) []vm.Value {
		if len(args) < 2 {
			return nil
		}
		mode := strings.ToLower(strings.TrimSpace(valToString(args[0])))
		if mode == "" {
			mode = "scrap"
		}
		maxC := valToInt(args[1])
		if maxC <= 0 {
			maxC = 3
		}
		phys := 110
		ment := 90
		if len(args) >= 3 && valToInt(args[2]) > 0 {
			phys = valToInt(args[2])
		}
		if len(args) >= 4 && valToInt(args[3]) > 0 {
			ment = valToInt(args[3])
		}
		r.Forage = &ForageConfig{
			Mode:       mode,
			MaxCharges: maxC,
			Charges:    maxC,
			PhysCost:   phys,
			MentCost:   ment,
		}
		return nil
	})
	cls.RegisterInternalMethod("AddForageDrop", 2, 0, func(args []vm.Value) []vm.Value {
		if r.Forage == nil {
			r.Forage = &ForageConfig{Mode: "scrap", MaxCharges: 3, Charges: 3, PhysCost: 110, MentCost: 90}
		}
		itemPath := strings.TrimSuffix(valToString(args[0]), ".gms")
		weight := valToInt(args[1])
		if weight <= 0 {
			weight = 10
		}
		r.Forage.Drops = append(r.Forage.Drops, ForageDrop{ItemPath: itemPath, Weight: weight})
		return nil
	})
	cls.RegisterInternalMethod("EnablePostOffice", 0, 0, func(_ []vm.Value) []vm.Value {
		r.PostOffice = true
		return nil
	})
	// EnableVault(vaultID, title, currency, feeUnits)
	cls.RegisterInternalMethod("EnableVault", 4, 0, func(args []vm.Value) []vm.Value {
		fee := valToInt(args[3])
		if fee <= 0 {
			fee = 5
		}
		r.Vault = &VaultConfig{
			VaultID:  strings.ToLower(strings.TrimSpace(valToString(args[0]))),
			Title:    valToString(args[1]),
			Currency: activeCurrencies(w).NormalizeSystemID(valToString(args[2])),
			FeeUnits: fee,
		}
		return nil
	})
	cls.RegisterInternalMethod("Say", 1, 0, func(args []vm.Value) []vm.Value {
		r.BroadcastVisible(valToString(args[0]))
		return nil
	})
	cls.RegisterInternalMethod("SayExcept", 2, 0, func(args []vm.Value) []vm.Value {
		var excl *Player
		if pObj, ok := vm.UnwrapObject(args[0]); ok && pObj != nil {
			if p, ok := pObj.GetNative().(*Player); ok {
				excl = p
			}
		}
		r.BroadcastVisible(valToString(args[1]), excl)
		return nil
	})

	return obj
}

func (w *World) newItemVMObject(it *Item) *vm.Object {
	cls := vm.NewEmptyClass("<item:" + it.ScriptPath + ">")
	obj := vm.NewObjectFromClass(*cls)
	obj.SetNative(it)

	cls.RegisterInternalMethod("SetName", 3, 0, func(args []vm.Value) []vm.Value {
		it.Desc.SetName(pl.NewNounForms(valToStringSlice(args[0]), valToStringSlice(args[1]), pl.ParseGender(valToString(args[2]))))
		return nil
	})
	cls.RegisterInternalMethod("AddName", 3, 0, func(args []vm.Value) []vm.Value {
		it.Desc.AddName(pl.NewNounForms(valToStringSlice(args[0]), valToStringSlice(args[1]), pl.ParseGender(valToString(args[2]))))
		return nil
	})
	cls.RegisterInternalMethod("SetShort", 3, 0, func(args []vm.Value) []vm.Value {
		it.Desc.SetShort(pl.NewNounForms(valToStringSlice(args[0]), valToStringSlice(args[1]), pl.ParseGender(valToString(args[2]))))
		return nil
	})
	cls.RegisterInternalMethod("AddAdjective", 2, 0, func(args []vm.Value) []vm.Value {
		it.Desc.AddAdjective(valToString(args[0]), valToString(args[1]))
		return nil
	})
	cls.RegisterInternalMethod("SetLong", 1, 0, func(args []vm.Value) []vm.Value {
		it.Long = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetValue", 1, 0, func(args []vm.Value) []vm.Value {
		it.Value = valToInt(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetWeight", 1, 0, func(args []vm.Value) []vm.Value {
		it.Weight = valToInt(args[0])
		return nil
	})
	cls.RegisterInternalMethod("GetWeight", 0, 1, func(_ []vm.Value) []vm.Value {
		if it.Weight == 0 && (it.IsArmour || it.IsShield) {
			return []vm.Value{vm.NewNumberValue(it.DefaultWeightForArmour())}
		}
		return []vm.Value{vm.NewNumberValue(it.Weight)}
	})
	cls.RegisterInternalMethod("SetVolume", 1, 0, func(args []vm.Value) []vm.Value {
		it.Volume = valToInt(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetNoGet", 1, 0, func(args []vm.Value) []vm.Value {
		it.NoGet = valToBool(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetCategory", 1, 0, func(args []vm.Value) []vm.Value {
		it.Props["category"] = strings.ToLower(strings.TrimSpace(valToString(args[0])))
		return nil
	})
	cls.RegisterInternalMethod("AddProp", 2, 0, func(args []vm.Value) []vm.Value {
		k := valToString(args[0])
		it.Props[k] = valToAny(args[1])
		switch strings.ToUpper(k) {
		case "OBJ_I_VALUE":
			it.Value = valToInt(args[1])
		case "OBJ_I_WEIGHT", "CONT_I_WEIGHT":
			it.Weight = valToInt(args[1])
		case "OBJ_I_VOLUME", "CONT_I_VOLUME":
			it.Volume = valToInt(args[1])
		case "OBJ_I_NO_GET":
			it.NoGet = valToBool(args[1])
		case "CONT_I_RIGID":
			it.Rigid = valToBool(args[1])
		case "CONT_I_MAX_WEIGHT":
			it.MaxWeight = valToInt(args[1])
		case "CONT_I_MAX_VOLUME":
			it.MaxVolume = valToInt(args[1])
		}
		return nil
	})
	cls.RegisterInternalMethod("GetProp", 1, 1, func(args []vm.Value) []vm.Value {
		return []vm.Value{anyToVal(it.Props[valToString(args[0])])}
	})
	cls.RegisterInternalMethod("ScriptPath", 0, 1, func(_ []vm.Value) []vm.Value {
		return []vm.Value{vm.NewStringValue(it.ScriptPath)}
	})
	cls.RegisterInternalMethod("SetTorch", 2, 0, func(args []vm.Value) []vm.Value {
		it.IsLight = true
		it.BurnSecondsLeft = valToInt(args[0])
		it.MaxBurnSeconds = it.BurnSecondsLeft
		it.LightStrength = valToInt(args[1])
		return nil
	})
	cls.RegisterInternalMethod("SetContainer", 3, 0, func(args []vm.Value) []vm.Value {
		it.IsContainer = true
		it.Rigid = valToBool(args[0])
		it.MaxWeight = valToInt(args[1])
		it.MaxVolume = valToInt(args[2])
		it.Open = false
		return nil
	})
	// SetWeapon(hit, pen, weaponType, damageTypesMask, hands)
	cls.RegisterInternalMethod("SetWeapon", 5, 0, func(args []vm.Value) []vm.Value {
		it.IsWeapon = true
		it.Hit = valToInt(args[0])
		it.Pen = valToInt(args[1])
		it.WeaponType = strings.ToLower(valToString(args[2]))
		it.DamageTypes = valToInt(args[3])
		it.Hands = valToInt(args[4])
		if it.Hands <= 0 {
			it.Hands = HandsAny
		}
		return nil
	})
	// SetArmour(slot, slash, bludgeon, impale [, slot2, s2, b2, i2, ...])
	cls.RegisterVariadicMethod("SetArmour", 0, func(args []vm.Value) []vm.Value {
		it.IsArmour = true
		for i := 0; i+3 < len(args); i += 4 {
			loc := ParseHitLoc(valToString(args[i]))
			it.AC[loc] = [3]int{valToInt(args[i+1]), valToInt(args[i+2]), valToInt(args[i+3])}
		}
		if it.Weight == 0 {
			it.Weight = it.DefaultWeightForArmour()
		}
		if it.Value == 0 {
			totalAC := 0
			for _, ac := range it.AC {
				totalAC += ac[0] + ac[1] + ac[2]
			}
			it.Value = totalAC * 10
		}
		return nil
	})
	cls.RegisterInternalMethod("SetupShield", 1, 0, func(args []vm.Value) []vm.Value {
		it.IsArmour = true
		it.IsShield = true
		it.ShieldBonus = valToInt(args[0])
		it.AC[LocShield] = [3]int{12, 14, 12}
		if len(it.Desc.Names) == 0 {
			it.Desc.SetName(pl.NewNounForms(
				[]string{"tarcza", "tarczy", "tarczy", "tarczę", "tarczą", "tarczy"},
				[]string{"tarcze", "tarcz", "tarczom", "tarcze", "tarczami", "tarczach"},
				pl.Zenski,
			))
		}
		if it.Weight == 0 {
			it.Weight = 3200
		}
		if it.Volume == 0 {
			it.Volume = 800
		}
		if it.Value == 0 {
			it.Value = 320
		}
		return nil
	})
	cls.RegisterInternalMethod("Present", 1, 1, func(args []vm.Value) []vm.Value {
		return []vm.Value{vm.NewBooleanValue(it.Present(valToString(args[0])))}
	})
	cls.RegisterInternalMethod("AddObject", 1, 0, func(args []vm.Value) []vm.Value {
		if childObj, ok := vm.UnwrapObject(args[0]); ok && childObj != nil {
			if child, ok := childObj.GetNative().(*Item); ok && child != nil {
				it.AddItem(child, activeCurrencies(w))
			}
		}
		return nil
	})
	// ConfigureFirearm(ammoType, capacity, hit, pen, hands)
	cls.RegisterInternalMethod("ConfigureFirearm", 5, 0, func(args []vm.Value) []vm.Value {
		it.IsWeapon = true
		it.IsFirearm = true
		it.WeaponType = WepFirearm
		it.DamageTypes = DmgImpale
		it.AmmoType = strings.ToLower(strings.TrimSpace(valToString(args[0])))
		capN := valToInt(args[1])
		if capN <= 0 {
			capN = 6
		}
		it.AmmoCapacity = capN
		it.AmmoLoaded = capN
		it.Hit = valToInt(args[2])
		it.Pen = valToInt(args[3])
		it.Hands = valToInt(args[4])
		if it.Hands <= 0 {
			it.Hands = HandsAny
		}
		return nil
	})
	// ConfigureAmmo(ammoType, qty)
	cls.RegisterInternalMethod("ConfigureAmmo", 2, 0, func(args []vm.Value) []vm.Value {
		it.IsAmmo = true
		it.AmmoType = strings.ToLower(strings.TrimSpace(valToString(args[0])))
		q := valToInt(args[1])
		if q <= 0 {
			q = 6
		}
		it.AmmoQty = q
		it.MaxAmmoQty = q
		return nil
	})
	// ConfigureMedkit(hp, phys, ment, sanity, mana, uses)
	cls.RegisterInternalMethod("ConfigureMedkit", 6, 0, func(args []vm.Value) []vm.Value {
		it.IsMedkit = true
		it.MedHealHP = valToInt(args[0])
		it.MedHealPhys = valToInt(args[1])
		it.MedHealMent = valToInt(args[2])
		it.MedHealSanity = valToInt(args[3])
		it.MedHealMana = valToInt(args[4])
		u := valToInt(args[5])
		if u <= 0 {
			u = 1
		}
		it.MedUses = u
		it.MaxMedUses = u
		return nil
	})
	// ConfigureWeapon(weaponType, dmgTypeName, hit, pen, hands)
	cls.RegisterInternalMethod("ConfigureWeapon", 5, 0, func(args []vm.Value) []vm.Value {
		it.IsWeapon = true
		it.WeaponType = strings.ToLower(strings.TrimSpace(valToString(args[0])))
		switch pl.Normalize(valToString(args[1])) {
		case "slash", "ciecie", "tnacy":
			it.DamageTypes = DmgSlash
		case "impale", "pierce", "klucie", "klujacy":
			it.DamageTypes = DmgImpale
		default:
			it.DamageTypes = DmgBludgeon
		}
		it.Hit = valToInt(args[2])
		it.Pen = valToInt(args[3])
		it.Hands = valToInt(args[4])
		if it.Hands <= 0 {
			it.Hands = HandsAny
		}
		return nil
	})
	// ConfigureArmour(primarySlot, acValue, coveredSlots)
	cls.RegisterInternalMethod("ConfigureArmour", 3, 0, func(args []vm.Value) []vm.Value {
		it.IsArmour = true
		ac := valToInt(args[1])
		slots := append([]string{valToString(args[0])}, valToStringSlice(args[2])...)
		for _, s := range slots {
			if strings.TrimSpace(s) == "" {
				continue
			}
			loc := ParseHitLoc(s)
			it.AC[loc] = [3]int{ac, ac, ac}
		}
		if it.Weight == 0 {
			it.Weight = it.DefaultWeightForArmour()
		}
		return nil
	})
	// ConfigureLight(strength, burnSeconds)
	cls.RegisterInternalMethod("ConfigureLight", 2, 0, func(args []vm.Value) []vm.Value {
		it.IsLight = true
		it.LightStrength = valToInt(args[0])
		it.BurnSecondsLeft = valToInt(args[1])
		it.MaxBurnSeconds = it.BurnSecondsLeft
		return nil
	})

	return obj
}

func (w *World) newNPCVMObject(n *NPC) *vm.Object {
	cls := vm.NewEmptyClass("<npc:" + n.ScriptPath + ">")
	obj := vm.NewObjectFromClass(*cls)
	obj.SetNative(n)

	cls.RegisterInternalMethod("SetShort", 3, 0, func(args []vm.Value) []vm.Value {
		n.Desc.SetShort(pl.NewNounForms(valToStringSlice(args[0]), valToStringSlice(args[1]), pl.ParseGender(valToString(args[2]))))
		return nil
	})
	cls.RegisterInternalMethod("SetName", 3, 0, func(args []vm.Value) []vm.Value {
		n.Desc.SetName(pl.NewNounForms(valToStringSlice(args[0]), valToStringSlice(args[1]), pl.ParseGender(valToString(args[2]))))
		return nil
	})
	cls.RegisterInternalMethod("AddName", 3, 0, func(args []vm.Value) []vm.Value {
		n.Desc.AddName(pl.NewNounForms(valToStringSlice(args[0]), valToStringSlice(args[1]), pl.ParseGender(valToString(args[2]))))
		return nil
	})
	cls.RegisterInternalMethod("AddAdjective", 2, 0, func(args []vm.Value) []vm.Value {
		n.Desc.AddAdjective(valToString(args[0]), valToString(args[1]))
		return nil
	})
	cls.RegisterInternalMethod("SetRace", 3, 0, func(args []vm.Value) []vm.Value {
		nf := pl.NewNounForms(valToStringSlice(args[0]), valToStringSlice(args[1]), pl.ParseGender(valToString(args[2])))
		n.RaceForms = nf
		if len(n.Desc.Names) == 0 {
			n.Desc.SetName(nf)
		} else {
			n.Desc.AddName(nf)
		}
		return nil
	})
	cls.RegisterInternalMethod("SetGender", 1, 0, func(args []vm.Value) []vm.Value {
		n.Gender = strings.ToLower(valToString(args[0]))
		return nil
	})
	cls.RegisterInternalMethod("SetLong", 1, 0, func(args []vm.Value) []vm.Value {
		n.Long = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetWeight", 1, 0, func(args []vm.Value) []vm.Value {
		n.Weight = valToInt(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetHeight", 1, 0, func(args []vm.Value) []vm.Value {
		n.Height = valToInt(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetStats", 1, 0, func(args []vm.Value) []vm.Value {
		vals := valToIntSlice(args[0])
		var st [6]int
		for i := 0; i < 6; i++ {
			if i < len(vals) {
				st[i] = vals[i]
			} else {
				st[i] = 20
			}
		}
		n.SetStats(st)
		return nil
	})
	cls.RegisterInternalMethod("SetSkill", 2, 0, func(args []vm.Value) []vm.Value {
		n.SetSkill(valToString(args[0]), valToInt(args[1]))
		return nil
	})
	cls.RegisterInternalMethod("SetChatTime", 1, 0, func(args []vm.Value) []vm.Value {
		n.ChatInterval = valToInt(args[0])
		return nil
	})
	cls.RegisterInternalMethod("AddChat", 1, 0, func(args []vm.Value) []vm.Value {
		n.Chats = append(n.Chats, valToString(args[0]))
		return nil
	})
	cls.RegisterInternalMethod("SetCombatChatTime", 1, 0, func(args []vm.Value) []vm.Value {
		n.CombatChatInterval = valToInt(args[0])
		return nil
	})
	cls.RegisterInternalMethod("AddCombatChat", 1, 0, func(args []vm.Value) []vm.Value {
		n.CombatChats = append(n.CombatChats, valToString(args[0]))
		return nil
	})
	cls.RegisterInternalMethod("SetActTime", 1, 0, func(args []vm.Value) []vm.Value {
		n.ActInterval = valToInt(args[0])
		return nil
	})
	cls.RegisterInternalMethod("AddAct", 1, 0, func(args []vm.Value) []vm.Value {
		n.Acts = append(n.Acts, valToString(args[0]))
		return nil
	})
	cls.RegisterInternalMethod("AddAsk", 2, 0, func(args []vm.Value) []vm.Value {
		n.AskTopics = append(n.AskTopics, AskTopic{
			Keywords: valToStringSlice(args[0]),
			Answer:   valToString(args[1]),
		})
		return nil
	})
	cls.RegisterInternalMethod("AddAskCallback", 2, 0, func(args []vm.Value) []vm.Value {
		cb := strings.TrimPrefix(valToString(args[1]), "@@")
		n.AskTopics = append(n.AskTopics, AskTopic{
			Keywords: valToStringSlice(args[0]),
			Callback: cb,
		})
		return nil
	})
	cls.RegisterInternalMethod("SetDefaultAnswer", 1, 0, func(args []vm.Value) []vm.Value {
		n.DefaultAnswer = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("AddWeapon", 1, 0, func(args []vm.Value) []vm.Value {
		it, err := w.CloneItem(valToString(args[0]))
		if err != nil {
			logrus.Errorf("npc.AddWeapon(%q) error: %v", valToString(args[0]), err)
			return nil
		}
		n.ForceAddItem(it)
		_ = n.Wield(it)
		return nil
	})
	cls.RegisterInternalMethod("AddArmour", 1, 0, func(args []vm.Value) []vm.Value {
		it, err := w.CloneItem(valToString(args[0]))
		if err != nil {
			logrus.Errorf("npc.AddArmour(%q) error: %v", valToString(args[0]), err)
			return nil
		}
		n.ForceAddItem(it)
		_ = n.Wear(it)
		return nil
	})
	cls.RegisterInternalMethod("AddItem", 1, 0, func(args []vm.Value) []vm.Value {
		it, err := w.CloneItem(valToString(args[0]))
		if err != nil {
			logrus.Errorf("npc.AddItem(%q) error: %v", valToString(args[0]), err)
			return nil
		}
		n.ForceAddItem(it)
		return nil
	})
	cls.RegisterInternalMethod("AddMoney", 1, 0, func(args []vm.Value) []vm.Value {
		n.AddMoney(valToInt(args[0]))
		return nil
	})
	cls.RegisterInternalMethod("AddCurrency", 2, 0, func(args []vm.Value) []vm.Value {
		n.AddCurrency(valToString(args[0]), valToInt(args[1]))
		return nil
	})
	cls.RegisterInternalMethod("SetCreature", 0, 0, func(_ []vm.Value) []vm.Value {
		n.Kind = NPCCreature
		return nil
	})
	cls.RegisterInternalMethod("SetAggressive", 1, 0, func(args []vm.Value) []vm.Value {
		n.Aggressive = valToBool(args[0])
		return nil
	})
	// SetAttackUnarmed(slot, hit, pen, dt, weight, desc)
	cls.RegisterInternalMethod("SetAttackUnarmed", 6, 0, func(args []vm.Value) []vm.Value {
		n.Kind = NPCCreature
		n.UnarmedAttacks = append(n.UnarmedAttacks, NaturalAttack{
			Slot:       valToInt(args[0]),
			Hit:        valToInt(args[1]),
			Pen:        valToInt(args[2]),
			DamageType: valToInt(args[3]),
			Weight:     valToInt(args[4]),
			Desc:       valToString(args[5]),
		})
		return nil
	})
	// SetHitLocUnarmed(slot, [s,b,i], weight, desc)
	cls.RegisterInternalMethod("SetHitLocUnarmed", 4, 0, func(args []vm.Value) []vm.Value {
		n.Kind = NPCCreature
		acSlice := valToIntSlice(args[1])
		var ac [3]int
		for i := 0; i < 3 && i < len(acSlice); i++ {
			ac[i] = acSlice[i]
		}
		n.CustomHitLocs = append(n.CustomHitLocs, HitLocSpec{
			Slot:   valToInt(args[0]),
			AC:     ac,
			Weight: valToInt(args[2]),
			Desc:   valToString(args[3]),
		})
		return nil
	})
	cls.RegisterInternalMethod("IsAlive", 0, 1, func(_ []vm.Value) []vm.Value {
		return []vm.Value{vm.NewBooleanValue(n.Alive)}
	})

	return obj
}

func (w *World) newPlayerVMObject(p *Player) *vm.Object {
	cls := vm.NewEmptyClass("<player:" + p.Username + ">")
	obj := vm.NewObjectFromClass(*cls)
	obj.SetNative(p)

	cls.RegisterInternalMethod("Send", 1, 0, func(args []vm.Value) []vm.Value {
		p.Send(valToString(args[0]))
		return nil
	})
	cls.RegisterInternalMethod("Name", 0, 1, func(_ []vm.Value) []vm.Value {
		return []vm.Value{vm.NewStringValue(p.Desc.CapShort(pl.MIA))}
	})
	cls.RegisterInternalMethod("NameCase", 1, 1, func(args []vm.Value) []vm.Value {
		return []vm.Value{vm.NewStringValue(p.Desc.CapShort(pl.ParseCase(valToString(args[0]))))}
	})
	cls.RegisterInternalMethod("MoveTo", 1, 0, func(args []vm.Value) []vm.Value {
		_ = w.MovePlayer(p, valToString(args[0]), "", false)
		return nil
	})
	cls.RegisterInternalMethod("IsWizard", 0, 1, func(_ []vm.Value) []vm.Value {
		return []vm.Value{vm.NewBooleanValue(p.WizardLevel > 0)}
	})
	cls.RegisterInternalMethod("IsInteractive", 0, 1, func(_ []vm.Value) []vm.Value {
		return []vm.Value{vm.NewBooleanValue(true)}
	})
	cls.RegisterInternalMethod("GiveItem", 1, 1, func(args []vm.Value) []vm.Value {
		if itObj, ok := vm.UnwrapObject(args[0]); ok && itObj != nil {
			if it, ok := itObj.GetNative().(*Item); ok && it != nil {
				if err := p.AddItem(it); err == nil {
					return []vm.Value{vm.NewBooleanValue(true)}
				}
			}
		}
		return []vm.Value{vm.NewBooleanValue(false)}
	})
	cls.RegisterInternalMethod("Present", 1, 1, func(args []vm.Value) []vm.Value {
		return []vm.Value{vm.NewBooleanValue(p.Present(valToString(args[0])))}
	})
	cls.RegisterInternalMethod("AddMoney", 1, 0, func(args []vm.Value) []vm.Value {
		p.AddMoney(valToInt(args[0]))
		return nil
	})
	cls.RegisterInternalMethod("Money", 0, 1, func(_ []vm.Value) []vm.Value {
		return []vm.Value{vm.NewNumberValue(p.GetMoney())}
	})
	cls.RegisterInternalMethod("AddCurrency", 2, 0, func(args []vm.Value) []vm.Value {
		p.AddCurrency(valToString(args[0]), valToInt(args[1]))
		return nil
	})
	cls.RegisterInternalMethod("Currency", 1, 1, func(args []vm.Value) []vm.Value {
		return []vm.Value{vm.NewNumberValue(p.GetCurrency(valToString(args[0])))}
	})
	cls.RegisterInternalMethod("GetFlag", 1, 1, func(args []vm.Value) []vm.Value {
		return []vm.Value{vm.NewNumberValue(p.GetFlag(valToString(args[0])))}
	})
	cls.RegisterInternalMethod("SetFlag", 2, 0, func(args []vm.Value) []vm.Value {
		p.SetFlag(valToString(args[0]), valToInt(args[1]))
		return nil
	})
	cls.RegisterInternalMethod("IncFlag", 2, 1, func(args []vm.Value) []vm.Value {
		v := p.IncFlag(valToString(args[0]), valToInt(args[1]))
		return []vm.Value{vm.NewNumberValue(v)}
	})
	cls.RegisterInternalMethod("GainExp", 1, 0, func(args []vm.Value) []vm.Value {
		amt := valToInt(args[0])
		if amt > 0 {
			p.GainExp(amt)
			if p.Gender == "female" {
				p.Send("Czujesz, że zdobyłaś cenne doświadczenie!")
			} else {
				p.Send("Czujesz, że zdobyłeś cenne doświadczenie!")
			}
		}
		return nil
	})
	cls.RegisterInternalMethod("AddSkill", 2, 0, func(args []vm.Value) []vm.Value {
		k := strings.ToLower(strings.TrimSpace(valToString(args[0])))
		d := valToInt(args[1])
		if k != "" && d != 0 {
			nv := p.Skill(k) + d
			if nv < 0 {
				nv = 0
			}
			if nv > 100 {
				nv = 100
			}
			p.SetSkill(k, nv)
		}
		return nil
	})
	cls.RegisterInternalMethod("Gender", 0, 1, func(_ []vm.Value) []vm.Value {
		return []vm.Value{vm.NewStringValue(p.Gender)}
	})
	cls.RegisterInternalMethod("SetGender", 1, 0, func(args []vm.Value) []vm.Value {
		g := strings.ToLower(strings.TrimSpace(valToString(args[0])))
		if g != "female" {
			g = "male"
		}
		p.SetIdentity(p.Username, g)
		return nil
	})
	cls.RegisterInternalMethod("SetAppearance", 1, 0, func(args []vm.Value) []vm.Value {
		adjs := valToAdjectives(args[0])
		pairs := make([][2]string, 0, len(adjs))
		for _, a := range adjs {
			pairs = append(pairs, [2]string{a.MascSg, a.MascPl})
		}
		p.SetAppearance(pairs)
		return nil
	})
	cls.RegisterInternalMethod("GetAppearanceDesc", 0, 1, func(_ []vm.Value) []vm.Value {
		if p.UnknownDesc == nil {
			p.RebuildUnknownDesc()
		}
		return []vm.Value{vm.NewStringValue(p.UnknownDesc.ShortForm(pl.MIA, false))}
	})
	cls.RegisterInternalMethod("SetStats", 1, 0, func(args []vm.Value) []vm.Value {
		vals := valToIntSlice(args[0])
		var st [6]int
		for i := 0; i < 6; i++ {
			if i < len(vals) {
				st[i] = vals[i]
			} else {
				st[i] = 24
			}
		}
		p.SetStats(st)
		return nil
	})
	cls.RegisterInternalMethod("SetNeeds", 2, 0, func(args []vm.Value) []vm.Value {
		p.Hunger = valToInt(args[0])
		p.Thirst = valToInt(args[1])
		return nil
	})
	cls.RegisterInternalMethod("SetHomeRoom", 1, 0, func(args []vm.Value) []vm.Value {
		p.HomeRoom = strings.TrimSuffix(strings.Trim(valToString(args[0]), "/"), ".gms")
		return nil
	})
	cls.RegisterInternalMethod("FinishChargen", 1, 0, func(args []vm.Value) []vm.Value {
		w.completeChargen(p, strings.TrimSuffix(strings.Trim(valToString(args[0]), "/"), ".gms"))
		return nil
	})
	cls.RegisterInternalMethod("AddSanityLoss", 1, 0, func(args []vm.Value) []vm.Value {
		p.AddSanityLoss(valToInt(args[0]))
		w.pushGMCPCharVitals(p, false)
		return nil
	})
	cls.RegisterInternalMethod("RecoverSanity", 1, 0, func(args []vm.Value) []vm.Value {
		p.RecoverSanity(valToInt(args[0]))
		w.pushGMCPCharVitals(p, false)
		return nil
	})
	cls.RegisterInternalMethod("GetSanityLoss", 0, 1, func(_ []vm.Value) []vm.Value {
		return []vm.Value{vm.NewNumberValue(p.SanityLoss)}
	})
	cls.RegisterInternalMethod("GetMana", 0, 1, func(_ []vm.Value) []vm.Value {
		return []vm.Value{vm.NewNumberValue(p.Mana)}
	})
	cls.RegisterInternalMethod("SpendMana", 1, 1, func(args []vm.Value) []vm.Value {
		ok := p.SpendMana(valToInt(args[0]))
		w.pushGMCPCharVitals(p, false)
		return []vm.Value{vm.NewBooleanValue(ok)}
	})
	cls.RegisterInternalMethod("RecoverMana", 1, 0, func(args []vm.Value) []vm.Value {
		p.RecoverMana(valToInt(args[0]))
		w.pushGMCPCharVitals(p, false)
		return nil
	})
	cls.RegisterInternalMethod("GetParadox", 0, 1, func(_ []vm.Value) []vm.Value {
		return []vm.Value{vm.NewNumberValue(p.Paradox)}
	})
	cls.RegisterInternalMethod("AddParadox", 1, 0, func(args []vm.Value) []vm.Value {
		p.AddParadox(valToInt(args[0]))
		w.pushGMCPCharVitals(p, false)
		return nil
	})
	cls.RegisterInternalMethod("ReduceParadox", 1, 0, func(args []vm.Value) []vm.Value {
		p.ReduceParadox(valToInt(args[0]))
		w.pushGMCPCharVitals(p, false)
		return nil
	})
	cls.RegisterInternalMethod("AddHonor", 1, 0, func(args []vm.Value) []vm.Value {
		p.Honor += valToInt(args[0])
		return nil
	})
	cls.RegisterInternalMethod("GetHonor", 0, 1, func(_ []vm.Value) []vm.Value {
		return []vm.Value{vm.NewNumberValue(p.Honor)}
	})
	cls.RegisterInternalMethod("QueryMail", 1, 1, func(args []vm.Value) []vm.Value {
		silent := valToBool(args[0])
		status := w.Mail.QueryStatus(p.Username)
		if status == MailNone {
			return []vm.Value{vm.NewNumberValue(0)}
		}
		if !silent {
			w.notifyPlayerMail(p)
		}
		return []vm.Value{vm.NewNumberValue(status)}
	})

	return obj
}

func (w *World) newTransportVMObject(tr *Transport) *vm.Object {
	cls := vm.NewEmptyClass("<transport:" + tr.ScriptPath + ">")
	obj := vm.NewObjectFromClass(*cls)
	obj.SetNative(tr)

	cls.RegisterInternalMethod("SetName", 3, 0, func(args []vm.Value) []vm.Value {
		tr.Desc.SetName(pl.NewNounForms(valToStringSlice(args[0]), valToStringSlice(args[1]), pl.ParseGender(valToString(args[2]))))
		return nil
	})
	cls.RegisterInternalMethod("AddName", 3, 0, func(args []vm.Value) []vm.Value {
		tr.Desc.AddName(pl.NewNounForms(valToStringSlice(args[0]), valToStringSlice(args[1]), pl.ParseGender(valToString(args[2]))))
		return nil
	})
	cls.RegisterInternalMethod("SetShort", 3, 0, func(args []vm.Value) []vm.Value {
		tr.Desc.SetShort(pl.NewNounForms(valToStringSlice(args[0]), valToStringSlice(args[1]), pl.ParseGender(valToString(args[2]))))
		return nil
	})
	cls.RegisterInternalMethod("AddAdjective", 2, 0, func(args []vm.Value) []vm.Value {
		tr.Desc.AddAdjective(valToString(args[0]), valToString(args[1]))
		return nil
	})
	cls.RegisterInternalMethod("SetExteriorDesc", 1, 0, func(args []vm.Value) []vm.Value {
		tr.ExteriorDesc = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetDriverTitle", 1, 0, func(args []vm.Value) []vm.Value {
		tr.DriverTitle = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetArriveMsg", 1, 0, func(args []vm.Value) []vm.Value {
		tr.ArriveMsg = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetDepartMsgs", 2, 0, func(args []vm.Value) []vm.Value {
		tr.DepartRoomMsg = valToString(args[0])
		tr.DepartCabinMsg = valToString(args[1])
		return nil
	})
	cls.RegisterInternalMethod("SetPassByMsg", 1, 0, func(args []vm.Value) []vm.Value {
		tr.PassByMsg = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetTravelAmbientMsg", 1, 0, func(args []vm.Value) []vm.Value {
		tr.TravelAmbientMsg = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetStopCabinMsg", 1, 0, func(args []vm.Value) []vm.Value {
		tr.StopCabinMsg = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetWindowFallbackMsg", 1, 0, func(args []vm.Value) []vm.Value {
		tr.WindowFallbackMsg = valToString(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetFare", 1, 0, func(args []vm.Value) []vm.Value {
		tr.Fare = valToInt(args[0])
		return nil
	})
	cls.RegisterInternalMethod("SetCurrency", 1, 0, func(args []vm.Value) []vm.Value {
		tr.Currency = activeCurrencies(w).NormalizeSystemID(valToString(args[0]))
		return nil
	})
	cls.RegisterInternalMethod("SetAltFare", 2, 0, func(args []vm.Value) []vm.Value {
		tr.AltCurrency = activeCurrencies(w).NormalizeSystemID(valToString(args[0]))
		tr.AltFare = valToInt(args[1])
		return nil
	})
	cls.RegisterInternalMethod("SetMode", 1, 0, func(args []vm.Value) []vm.Value {
		tr.Mode = strings.ToLower(valToString(args[0]))
		return nil
	})
	// AddStop(roomPath, stopLabel, dwellSeconds, travelSecondsToNext)
	cls.RegisterInternalMethod("AddStop", 4, 0, func(args []vm.Value) []vm.Value {
		tr.Route = append(tr.Route, TransportLeg{
			RoomPath:      strings.TrimSuffix(valToString(args[0]), ".gms"),
			IsStop:        true,
			StopLabel:     valToString(args[1]),
			DwellSeconds:  valToInt(args[2]),
			TravelSeconds: valToInt(args[3]),
		})
		return nil
	})
	// AddWaypoint(roomPath, travelSecondsToNext)
	cls.RegisterInternalMethod("AddWaypoint", 2, 0, func(args []vm.Value) []vm.Value {
		tr.Route = append(tr.Route, TransportLeg{
			RoomPath:      strings.TrimSuffix(valToString(args[0]), ".gms"),
			IsStop:        false,
			TravelSeconds: valToInt(args[1]),
			RoomsPerStep:  1,
		})
		return nil
	})
	// AddVirtualRoute(routeID, roomsPerStep, secondsPerStep)
	cls.RegisterInternalMethod("AddVirtualRoute", 3, 0, func(args []vm.Value) []vm.Value {
		routeID := valToString(args[0])
		roomsPerStep := valToInt(args[1])
		secPerStep := valToInt(args[2])
		if roomsPerStep <= 0 {
			roomsPerStep = 1
		}
		if secPerStep <= 0 {
			secPerStep = 1
		}
		vr, ok := w.Routes[routeID]
		if !ok {
			logrus.Errorf("transport.AddVirtualRoute: unknown route %q", routeID)
			return nil
		}
		for _, step := range vr.Steps {
			seg := vr.Spec.Segments[step.SegmentIdx]
			tr.Route = append(tr.Route, TransportLeg{
				RoomPath:      step.Path,
				IsStop:        false,
				TravelSeconds: secPerStep,
				RoomsPerStep:  roomsPerStep,
				Biome:         seg.Name,
				WindowView:    seg.WindowView,
				Km:            step.Km,
				IsLandmark:    step.IsLandmark,
			})
		}
		return nil
	})
	// MarkStop(roomPath, stopLabel, dwellSeconds) promotes an existing waypoint/landmark leg (e.g. from AddVirtualRoute) to an intermediate stop.
	cls.RegisterInternalMethod("MarkStop", 3, 0, func(args []vm.Value) []vm.Value {
		target := strings.TrimSuffix(strings.Trim(valToString(args[0]), "/"), ".gms")
		label := valToString(args[1])
		dwell := valToInt(args[2])
		if dwell <= 0 {
			dwell = 12
		}
		for i := range tr.Route {
			if tr.Route[i].RoomPath == target {
				tr.Route[i].IsStop = true
				tr.Route[i].StopLabel = label
				tr.Route[i].DwellSeconds = dwell
				return nil
			}
		}
		return nil
	})

	return obj
}
