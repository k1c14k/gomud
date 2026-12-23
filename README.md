# Go Mud
GoMud is a [Multi-user dungeon](https://en.wikipedia.org/wiki/Multi-user_dungeon) server (driver) written in [Go Programming Language](https://go.dev/). Key concepts come from [Arkadia LP MUD](https://arkadia.rpg.pl/) (MUD, world interaction) and [LPC scripting language](https://www.genesismud.org/lpc/lpc.pdf).

## Features
- **GMSL v2 Scripting & VM**: Comments (`//`, `/* */`), instance fields, operator precedence & parentheses, arithmetic/comparison/logical/bitwise/unary ops, short-circuit `&&`/`||`, `if`/`else if`/`else`, `for`/`while`/`break`/`continue`, arrays, maps, indexing, `self`, built-in functions, and resilient error-propagating VM execution.
- **Native Polish Grammar Engine (`internal/pl`)**: 6-case declension, 6 grammatical genders, Polish adjective inflection, diacritic-insensitive and ordinal target matching.
- **Hybrid MUD World Engine (`internal/game`)**: Multi-player rooms, exits, `add_item` / `add_cmd_item` (static and GMSL callbacks), darkness & burn-timer light sources, openable containers with weight/volume limits and `NO_GET`, weapons/armours/shields, round-based combat with hit locations & unarmed creature attacks, corpses & loot, periodic room resets, NPC AI (`chat`/`cchat`/`act`/`ask`), shop + store room, pub (on-site & takeaway), water sources, persistent courier mail, and persistent player accounts.
- **Telnet / TCP Networking (`internal/net`)**: UTF-8 support, MCCP2 compression, **GMCP (Telnet option `201`)** compatible with Mudlet (see [GMCP documentation](docs/gmcp/README.md) and [JSON Schema](docs/gmcp/schema.json)), proper subnegotiation recovery, buffered non-blocking outbound queues, and clean disconnect handling.

## Configuration

The server can be configured via a YAML file (`mud.yaml` by default) or via CLI flags.
When both are provided, CLI flags take precedence over the configuration file.

### CLI Flags

- `--config`: Path to the config file (default: `mud.yaml`)
- `--host`: Server host address (e.g., `0.0.0.0`)
- `--port`: Server port (e.g., `2323`)
- `--mudlib`: Path to the mudlib directory (e.g., `mudlib/` or an external mudlib repository)
- `--data`: Path to the persistent data directory for player accounts and mail (default: `data/`)

**Example:**
```bash
go run ./cmd/server --host 127.0.0.1 --port 2323 --mudlib mudlib/ --data /tmp/gomud-data
```

### Configuration File (`mud.yaml`)

```yaml
server_config:
  host: "0.0.0.0"
  port: 2323
mudlib_config:
  mudlib_path: "mudlib/"
  starting_room: ""
  reset_interval_seconds: 900
data_config:
  data_path: "data/"
```

## Directory Structure

- `cmd/`: Command line applications (`compiler`, `server`)
- `config/`: Example configuration files
- `docs/gmcp/`: GMCP protocol documentation (`README.md`) and JSON Schema (`schema.json`)
- `internal/`: Internal packages (`config`, `game`, `gmsl`, `net`, `pl`, `vm`)
- `mudlib/`: Example GMSL scripts showcasing language syntax
