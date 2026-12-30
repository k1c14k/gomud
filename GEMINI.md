# GoMud Project Guidelines

## 1. Error Handling in Lexer, Parser & Compiler CLI
- **No panics on invalid GMSL input**: The lexer (`internal/gmsl/lexer`) and parser (`internal/gmsl/parser`) must never call `panic` or `logrus.Panic` on malformed source files. Return structured `*parser.ParseError` values and check AST stack/type assertions safely.
- **Reject incomplete tokens at EOF**: Emit `InvalidToken` (not `EofToken`) when a literal (e.g. an unterminated string) hits EOF so `Parse()` rejects it instead of treating EOF as valid completion.
- **Nonzero CLI exit codes**: `cmd/compiler` must log read/parse failures and exit with a nonzero status (`os.Exit(1)`), never returning exit code `0` on failure.

## 2. Graceful Mudlib Loading & Server Resilience
- **Skip broken mudlib files**: Propagate file read and parse errors through `vm.newClass`, `VirtualMachine.getClass`, `vm.NewObject`, and `game` room/handler loaders without caching failed classes or terminating the server process.
- **Isolate bad connections**: If `player_handler.gms` fails to load, log the error and close only that connection; if a room script fails to load, log and skip the room while keeping the player and server operational.

## 3. VM Execution & Stack Integrity
- **Propagate errors and abort the frame**: `ExecutionFrame.call`, `ExecutionFrame.run`, and `Operation.Execute` must return errors on invalid receivers (`object.value == nil`), missing methods, missing context objects, or stack underflow—never log and `return` normally while leaving stale call arguments on `valueStack` for subsequent caller instructions.
- **Preserve VM liveness**: Log execution errors and keep a `recover()` boundary in `VirtualMachine.execute` so a single failing command aborts cleanly across nested frames without crashing the VM goroutine.

## 4. Verification
- Run `go test -count=1 -race ./...`, `go vet ./...`, and `go build ./...` before committing changes.

## 5. Mudlib Separation, Descriptive UX & Git Hygiene
- **Keep `mudlib/` as an example showcase**: Do not place a playable world in `gomud/mudlib/`; external mudlibs live in separate repositories and are passed via `--mudlib`.
- **Strict driver vs mudlib separation**: Never hardcode world names, currencies, spells, weather tables, domain codes, alert flags, vault cities, titles, or lore messages inside Go driver code (`internal/`, `cmd/`). All world-specific definitions must be registered dynamically by mudlib scripts (`world.gms`, `<domain>/domain.gms`).
- **Mudlib-owned character creation & password privacy**: Keep authentication/crypto (`PBKDF2`, lockout, `pendingLogins`) and RFC 857 Telnet ECHO masking (`IAC WILL ECHO` / `IAC WONT ECHO` so passwords never appear in client or server logs) in the driver, while delegating the entire character creation flow and legacy appearance migration (`Start` / `StartMigration` / `OnInput`) to the mudlib's `chargen.gms` via `StateChargen`.
- **Per-viewer unknown player identity**: Never broadcast raw `p.Desc` or `p.Username` to other players. Always use `Room.BroadcastFor`/`BroadcastVisibleFor`, `viewer.PlayerNameFor(...)`, and `matchPlayerFor(...)` across room text, actions, `kto`, and GMCP (`Room.Entities`, `Comm.Channel.Text`) so unintroduced strangers appear and match only by physical description. In-session introductions (`Introduced`) have no limit; `StatINT`-capped persistent memory (`Remembered`) applies strictly to other players (NPCs cannot be remembered across sessions).
- **Full Polish declension & flexible adjective order**: Player-facing target matching (pubs, shops, items, players) must use `pl.Descriptor` + `pl.InflectNoun` supporting all 6 Polish cases and both pre- and post-nominal adjectives (e.g., `zamów zupę`, `zamów zupę preriową`, `kup latarnię naftową`), never raw nominative equality.
- **Descriptive player-facing output**: Present health, damage, stats, skills, fatigue, encumbrance, durations, and large item stacks descriptively in Polish (never raw HP/stat/skill/km numbers or raw internal skill keys). Numeric values are reserved for shop price lists, menus, and readable signposts/mileposts.
- **Clean room & vehicle presentation**: Render room titles as plain text separated from the description by a blank line (`Short + "\n\n" + Long`), never wrapped in `=== ... ===`. Do not add command hints (`(użyj: ...)`, `Komendy: ...`) or destination "passenger info displays" (`W drodze w stronę: ...`) inside vehicles or `wyjrzyj`; broadcast natural `window_view` sentences and natural driver callouts without colons or parentheticals.
- **Satiety caps on eating & drinking**: Block eating (`IsFullFood`) and drinking (`IsFullDrink`) across items, water sources, and pub on-site orders when already full/quenched — without consuming items/money or restoring HP/fatigue.
- **Allowlist `.gitignore`**: `gomud/.gitignore` ignores `*` by default and uses `!` allowlist entries. Whenever adding a new top-level directory (e.g., `docs/`) or top-level file (e.g., `Dockerfile`, `.dockerignore`), add an explicit `!dir/**` or `!/<file>` entry to `.gitignore`.
