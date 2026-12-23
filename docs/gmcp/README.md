# Protokół GMCP w GoMud (kompatybilny z Mudletem)

GoMud obsługuje **GMCP (Generic Mud Communication Protocol, opcja Telnet `201` / `0xC9`)** z pełną kompatybilnością z klientem **Mudlet** (w tym automapperem oraz panelami Geyser), zachowując jednocześnie arkadiową zasadę świata gry: **brak wycieku surowych liczb** (HP, EXP, wartości cech i umiejętności, zmęczenia, kilometrów ani ilości monet powyżej progu inteligencji).

Formalna, maszynowa definicja wszystkich pakietów znajduje się w [`schema.json`](./schema.json) (JSON Schema Draft 2020-12).

---

## 1. Negocjacja i format ramek Telnet

1. Po nawiązaniu połączenia TCP serwer wysyła:
   - `IAC WILL MCCP2 (255, 251, 86)`
   - `IAC WILL GMCP  (255, 251, 201)`
2. Klient włącza GMCP, odpowiadając:
   - `IAC DO GMCP    (255, 253, 201)`
3. Ramki GMCP mają standardowy format:
   ```
   IAC SB 201 <Package.Name>[ <JSON payload>] IAC SE
   ```
   - Każdy bajt `0xFF` wewnątrz ładunku jest escapowany jako `0xFF 0xFF`.
   - Gdy aktywna jest kompresja `MCCP2`, ramki GMCP są transparentnie kompresowane razem ze strumieniem wyjściowym.
   - Zwykli klienci (`telnet`, `nc`), którzy nie odpowiedzą `IAC DO GMCP`, nie otrzymują żadnych ramek GMCP.

---

## 2. Pakiety Klient → Serwer (`Core.*` i żądania)

| Pakiet | Przykładowy payload | Opis |
|---|---|---|
| `Core.Hello` | `{"client":"Mudlet","version":"4.17.2"}` | Identyfikacja klienta |
| `Core.Supports.Set` | `["Core 1","Char 1","Room 1","Transport 1","Comm 1","World 1"]` | Zastępuje listę subskrybowanych modułów i wymusza pełny zrzut stanu (jeśli gracz jest zalogowany) |
| `Core.Supports.Add` | `["Transport 1"]` | Dopisuje dodatkowe moduły do subskrypcji |
| `Core.Supports.Remove` | `["Comm"]` | Wyłącza subskrypcję modułu |
| `Core.Ping` | *(brak)* | Serwer natychmiast odsyła pusty pakiet `Core.Ping` |
| `Core.KeepAlive` | *(brak)* | Podtrzymanie połączenia (ignorowane bez błędu) |
| `Room.Info` | *(brak)* | Wymusza ponowne wysłanie `Room.Info` i `Room.Entities` |
| `Char.Vitals` / `Char.Stats` | *(brak)* | Wymusza ponowne wysłanie `Char.Vitals` lub `Char.Stats` |

---

## 3. Pakiety Serwer → Klient

### `Char.Info`
Podstawowa tożsamość postaci i kod bieżącej domeny (`pz`, `wr`, `na`, ...).
```json
{
  "name": "Marek",
  "gender": "male",
  "domain": "pz"
}
```

### `Char.Vitals`
Deduplikowane wskaźniki życiowe w postaci obiektów `ScaleValue` (`level`, `max`, `desc`) — gotowe pod paski Geyser w Mudlecie bez zdradzania surowych liczb.
```json
{
  "hp":               { "level": 7, "max": 7, "desc": "w pełni sił" },
  "physical_fatigue": { "level": 1, "max": 5, "desc": "lekko zmęczony" },
  "mental_fatigue":   { "level": 0, "max": 5, "desc": "w pełni skupiony" },
  "encumbrance":      { "level": 1, "max": 5, "desc": "jesteś lekko obciążony" },
  "hunger":           { "level": 2, "max": 3, "desc": "syty" },
  "thirst":           { "level": 2, "max": 3, "desc": "nie czuje pragnienia" },
  "intox":            { "level": 0, "max": 2, "desc": "trzeźwy" },
  "sanity":           { "level": 4, "max": 4, "desc": "w pełni zrównoważony" },
  "mana":             { "level": 5, "max": 5, "desc": "przepełniony mocą Eteru" },
  "paradox":          { "level": 0, "max": 4, "desc": "brak napięcia rzeczywistości" },
  "exp":              { "level": 3, "max": 5, "desc": "sporo doświadczenia gotowego na trening" }
}
```

**Skale dyskretne:**
- `hp`: `0` (`ledwo żywy/a`) … `7` (`w pełni sił`)
- `physical_fatigue`: `0` (`wypoczęty/a`) … `5` (`skrajnie wyczerpany/a`)
- `mental_fatigue`: `0` (`w pełni skupiony/a`) … `5` (`na skraju załamania`)
- `encumbrance`: `0` (`niemal nic nie dźwigasz`) … `5` (`ledwo dźwigasz swój ekwipunek`)
- `hunger` / `thirst`: `0` … `3` (poziom `3` oznacza pełne nasycenie — postać nie może już zjeść ani wypić więcej)
- `intox`: `0` … `2`
- `sanity`: `0` (`bliski/a obłędu`) … `4` (`w pełni zrównoważony/a`)
- `mana`: `0` (`wyczerpany/a z Eteru`) … `5` (`przepełniony/a mocą Eteru`)
- `paradox`: `0` (`brak napięcia rzeczywistości`) … `4` (`na krawędzi pęknięcia Paradoksu!`)
- `exp`: `0` (`brak doświadczenia do spożytkowania`) … `5` (`ogrom doświadczenia — koniecznie udaj się na trening!`)

### `Char.Status`
Flagi bieżącej aktywności postaci.
```json
{
  "in_combat": false,
  "combat_target": "",
  "resting": false,
  "counting": false,
  "in_vehicle": false,
  "mail_unread": true
}
```

### `Char.Stats`
Opisowe poziomy 6 cech (`0..8`) oraz posortowanej alfabetycznie listy umiejętności (`0..9`, wyłącznie polskie nazwy).
```json
{
  "stats": [
    { "name": "Siła", "level": 3, "max": 8, "desc": "przeciętna" },
    { "name": "Zręczność", "level": 3, "max": 8, "desc": "przeciętna" }
  ],
  "skills": [
    { "name": "Miecze i ostrza", "level": 2, "max": 9, "desc": "podstawowe" },
    { "name": "Parowanie", "level": 2, "max": 9, "desc": "podstawowe" },
    { "name": "Targowanie się", "level": 1, "max": 9, "desc": "ledwo opanowane" }
  ]
}
```

### `Char.Money`
Opisowa zawartość sakwy w zależności od inteligencji postaci (`is_many: true` gdy liczba monet przekracza próg szybkiego liczenia i wymaga komendy `policz`).
```json
{
  "display": "wiele monet, dwa srebrne grosze",
  "coins": [
    { "coin": "monety", "desc": "wiele monet", "is_many": true },
    { "coin": "grosze", "desc": "dwa srebrne grosze", "is_many": false }
  ]
}
```

### `Room.Info`
Pakiet projektowany bezpośrednio pod **Mudlet Generic Mapper**.
- `num`: deterministyczny, dodatni 31-bitowy hash `FNV-1a` (`1 .. 2147483647`) ścieżki `id`, bezpieczny dla podpisanego `int` w Mudlet `TRoomDB::addRoom(int)`.
- `exits`: standardowe skróty Mudleta (`n`, `s`, `e`, `w`, `ne`, `nw`, `se`, `sw`, `u`, `d`) lub nazwa wyjścia niestandardowego → docelowy `num`.
- Gdy `dark: true`, serwer nie zdradza nazwy pokoju (`"Ciemność"`), wyjść ani szczegółów.
```json
{
  "num": 2847190421,
  "id": "kraina/miasto/rynek/plac",
  "name": "Plac Centralny",
  "domain": "kraina",
  "area": "Kraina Zachodnia — Rynek",
  "environment": "settlement",
  "dark": false,
  "exits": {
    "n": 1419823110,
    "s": 3918273645,
    "w": 982341211,
    "e": 1122334455
  },
  "details": ["water", "node", "vault"]
}
```

### `World.Time`
Opisowa pora dnia oraz bieżąca pogoda regionalna dla krainy, w której przebywa gracz (bez cyfrowego zegara).
```json
{
  "phase": "poranek",
  "is_night": false,
  "weather": "clear",
  "weather_desc": "pogodne, bezchmurne niebo"
}
```

### `Room.Entities`
Lista widocznych w lokacji graczy, żywych NPC-ów (z opisową kondycją) oraz stojących pojazdów.
```json
{
  "room_num": 3918273645,
  "players": [
    { "name": "Ania", "resting": true }
  ],
  "npcs": [
    {
      "id": "npc_1",
      "name": "Strażnik bramy",
      "health": { "level": 7, "max": 7, "desc": "w pełni sił" },
      "in_combat": false
    }
  ],
  "transports": [
    {
      "name": "Dyliżans pocztowy",
      "docked": true,
      "next_stop": "Wielkie Targowisko"
    }
  ]
}
```

### `Transport.Info`
Wysyłany podczas podróży pojazdem lub statkiem.
```json
{
  "vehicle": "Dyliżans pocztowy",
  "docked": false,
  "stop": "",
  "next_stop": "Wielkie Targowisko",
  "status_desc": "jeszcze długa droga"
}
```

### `Comm.Channel.Text`
Ustrukturyzowane zdarzenie komunikacji (np. do osobnego okna czatu w Mudlecie).
```json
{
  "channel": "say",
  "talker": "Marek",
  "text": "Cześć na szlaku!"
}
```

---

## 4. Przykłady konfiguracji w Mudlecie (Lua)

1. W ustawieniach profilu Mudleta zaznacz **Settings → General → Enable GMCP**.
2. Po połączeniu wpisz w Mudlecie `lua display(gmcp)`, aby zobaczyć bieżące dane.

### Przykład 1: Subskrypcja i paski kondycji/zmęczenia (Geyser)
```lua
-- Wyślij subskrypcje zaraz po połączeniu
registerAnonymousEventHandler("sysProtocolEnabled", function(_, protocol)
  if protocol == "GMCP" then
    sendGMCP('Core.Supports.Set ["Core 1", "Char 1", "Room 1", "Transport 1", "Comm 1"]')
  end
end)

-- Proste paski Geyser na dole ekranu
hpBar = hpBar or Geyser.Gauge:new({ name = "hpBar", x = "2%", y = "-6%", width = "22%", height = "4%" })
hpBar.front:setStyleSheet([[background-color: #16a34a; border-radius: 3px;]])

fatBar = fatBar or Geyser.Gauge:new({ name = "fatBar", x = "26%", y = "-6%", width = "22%", height = "4%" })
fatBar.front:setStyleSheet([[background-color: #d97706; border-radius: 3px;]])

registerAnonymousEventHandler("gmcp.Char.Vitals", function()
  local v = gmcp.Char.Vitals
  if not v then return end
  hpBar:setValue(v.hp.level, v.hp.max, "<b>Kondycja: " .. v.hp.desc .. "</b>")
  fatBar:setValue(v.physical_fatigue.max - v.physical_fatigue.level, v.physical_fatigue.max,
    "<b>Siły: " .. v.physical_fatigue.desc .. "</b>")
end)
```

### Przykład 2: Gotowa paczka automappera dla Mudleta (`gomud-mapper.mpackage`)

Samo włączenie GMCP w Mudlecie odbiera pakiety `gmcp.Room.Info`, ale domyślny `generic_mapper` nie rysuje z nich mapy automatycznie. Zainstaluj gotową paczkę [`gomud-mapper.mpackage`](./gomud-mapper.mpackage) (lub źródłowy [`gomud-mapper.xml`](./gomud-mapper.xml)):

1. W Mudlecie otwórz **Package Manager** (ikona pudełka) → **Install** → wybierz `docs/gmcp/gomud-mapper.mpackage` (albo wpisz w linii poleceń Mudleta: `lua installPackage("/home/marek/herdr-workspace/gomud/docs/gmcp/gomud-mapper.mpackage")`).
2. Paczka automatycznie:
   - subskrybuje moduły GMCP (`Core`, `Char`, `Room`, `Transport`, `Comm`),
   - tworzy krainy/obszary (`r.area`), dodaje odwiedzane lokacje z automatycznymi współrzędnymi `(x, y, z)` i bez nakładania się pokoi,
   - łączy wyjścia (`setExit`) oraz rysuje strzałki nieodwiedzonych wyjść (`setExitStub`),
   - koloruje pokoje wg `environment` i oznacza ikony usług (`$` sklep, `K` karczma, `W` woda, `P` poczta, `T` trening, `X` kantor, `D` przystanek).
3. Jeśli jesteś już zalogowany, wpisz `gomud map sync`, aby natychmiast dodać bieżącą lokację na mapę.
