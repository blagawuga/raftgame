# raftgame

**Learn distributed systems by writing Go you can test.**

A terminal game with five hand-written exercises. Each level is a real Go
package with one failing acceptance test. You edit `exercise.go`, press `c`, and
watch the test run. Pass it and the game awards XP, keeps your streak, and moves
you on.

Built for people who bounce off a wall of documentation: one level at a time,
par times so a session has an end, progress always on screen, and immediate
feedback for every key.

```
git clone https://github.com/blagawuga/raftgame
cd raftgame
make build
./bin/raftgame
```

Bare `raftgame` on a terminal launches the game. `raftgame list`,
`raftgame check <n>`, and `raftgame review <n>` work without the TUI.

---

## What the game looks like

### BOOT

An ASCII `RAFTGAME` logo with a short boot sequence (`adhd mode ... ENABLED`,
`autocomplete ... DISABLED`). About one second. **Space** skips it.

### MAP

```
RAFTGAME  distributed systems in Go
⚡ 200 XP   🔥 2 days streak   ◆ 2/5   hand-written only

  ██████████████░░░░░░░░░░░░░░░░░░░░   40%  (2/5 levels)

  ✓  01   Wake Up              5m   done
  ✓  02   The Network         20m   done
▌ ▶  03   Exactly Once        25m   next
  ·  04   Faults             25m   todo
  ·  05   Partition          25m   todo

↑/k ↓/j move   enter open   s stats   q quit
```

XP, streak, and `n/5` are always on the map, plus a progress bar. The selected
row is highlighted; `▶` is the next unfinished level, `✓` is done, and every
level shows its par time.

### LEVEL

```
LEVEL 03/05 · Exactly Once    ⏱ par 25m   in progress
  ⚡ 200 XP   🔥 2 days   ◆ 2/5 levels

  GOAL
    Send returns immediately, and every message arrives exactly once.

  YOU'LL LEARN
    Goroutines, channels, and asynchronous delivery.

  DONE WHEN
    100 messages to 3 nodes each land once, and Send never waits for Receive.

  STARTER RULE
    Send must not block on the receiver. A goroutine per message is enough.

  edit: levels/03-exactly-once/exercise.go   [e] open in your editor

  [h] reveal hint   (costs 25 XP)

  press c to run the acceptance test

c check   e edit   h hint   enter next   esc map   q quit
```

`e` hands your terminal to your own editor: the game suspends, nvim (or whatever
`$VISUAL`/`$EDITOR` says, `vim` if neither) opens on the file, and the level screen
is waiting when you quit. No second window, no restart.

`h` reveals the hint (costs 25 XP and is recorded). `c` starts the check: a
spinner runs, and `go test -race` output streams into the box line by line.
Nothing freezes. On failure you stay in the level with the first error visible.
On success a green celebration box shows `+XP`, your streak, any new badge, and
`ENTER next level`.

### STATS

XP, levels complete, streak, hints used, badges, every level's completion time,
and recent history.

### Keys

| Key | Where | Action |
| --- | --- | --- |
| `↑` / `k`, `↓` / `j` | map | move the cursor |
| `enter` | map | open the selected level |
| `enter` | level | next level, after a pass |
| `c` | level | run the acceptance test (live output) |
| `e` | level | open `exercise.go` in `$VISUAL` / `$EDITOR` (vim fallback), the game resumes when it exits |
| `h` | level | show/hide the hint |
| `s` | map | stats |
| `esc` / `b` | level, stats | back |
| `q` | anywhere | quit |
| `space` | boot | skip the intro |

`q` always quits and `esc` always goes back. Unknown keys print a one-line hint
instead of doing nothing.

---

## The five levels

| # | Level | Par | You build | Package |
| --- | --- | --- | --- | --- |
| 1 | Wake Up | 5m | one function, one passing test | `wakeup` |
| 2 | The Network | 20m | a node registry with a mutex and real errors | `network` |
| 3 | Exactly Once | 25m | asynchronous, exactly-once delivery | `exactlyonce` |
| 4 | Faults | 25m | seeded drop/duplicate/reorder injection | `faults` |
| 5 | Partition | 25m | partition and heal, and validation | `partition` |

Each level directory contains:

```
levels/03-exactly-once/
  exercise.go        ← you edit this
  exercise_test.go   ← acceptance test; do not edit
```

The game runs the acceptance test with `go test -race`. Editing the test to make
it pass is cheating yourself: the point is the code, and CI proves every level
is solvable with the reference solution.

### Level APIs

- **1 / `wakeup`**: `func Awake() string` returns `"I am awake"`.
- **2 / `network`**: `Node`, `Message`, `Net`, `NewNet()`, `Connect(Node) error`,
  `Count() int`. Duplicates error, never panic, concurrency-safe.
- **3 / `exactlyonce`**: same node shape plus `NewNet()`, `Connect`,
  `Send(Message) error`. `Send` returns immediately and delivers once.
- **4 / `faults`**: `Faults{DropPercent, Duplicate, Reorder, Seed}`,
  `NewNet(Faults)`, `Connect`, `Send`. A seed reproduces the same delivery
  pattern; the global `rand` is not allowed.
- **5 / `partition`**: plus `Partition(a, b []string) error` and `Heal()`.
  Unknown names and overlapping sides are errors; across-partition sends drop.

---

## Progress

Progress is one JSON file: `.raftgame-state.json` in the directory you run the
game from. Override with `RAFTGAME_STATE=/path/to/state.json`.

```json
{
  "version": 1,
  "completed": { "1": "2026-12-14T10:00:00Z" },
  "xp": 100,
  "level": 1,
  "streak": 1,
  "last_completed_date": "2026-12-14",
  "badges": ["first_blood", "no_hints"],
  "hints_used": 0,
  "hints": {},
  "history": [
    { "level": 1, "title": "Wake Up", "at": "2026-12-14T10:00:00Z", "xp": 100 }
  ]
}
```

It is written atomically after every completion and hint. Delete it to start
over. Nothing is uploaded.

Badges currently include `first_blood`, `triple`, `all_clear`, `streak_3`, and
`no_hints`.

---

## Optional BYOK review

`raftgame review <n>` sends your `exercise.go` plus the failing test output to an
OpenAI-compatible chat-completions endpoint and prints mentor prose. It is off
by default.

```bash
export RAFTGAME_API_KEY=sk-...
# optional:
export RAFTGAME_API_URL=https://api.openai.com/v1/chat/completions
export RAFTGAME_MODEL=gpt-4o-mini
```

or copy `.raftgame.toml.example` to `.raftgame.toml` (gitignored). Environment
variables win.

**Privacy contract**

- No analytics, telemetry, crash reporting, update checks, or version pings.
- With no key, the review path returns before any HTTP request is attempted;
  `TestNoNetworkWithoutKey` enforces this with a tripwire transport.
- The key is only ever read from `RAFTGAME_API_KEY` or `.raftgame.toml`, and is
  never printed, logged, returned, or written anywhere.
- The only outbound call in the entire program is the review you explicitly ask
  for, to the endpoint you choose.
- The review never writes to your file.

A source-policy test (`internal/policy`) fails the build if `net/http` appears
outside `internal/review` or `os/exec` outside `internal/level`.

---

## Reference solutions are included

`levels/solutions/<same-slug>/exercise.go` contains a correct solution for every
level. They are committed so CI can prove each shipped level is solvable: a
level nobody can solve would be a lie.

**Do not read them before trying.** The repo is the honour system; CI is the
proof.

---

## Development

```bash
make build          # ./bin/raftgame
make test           # go test ./... -race
make vet
make fmt
make install        # go install ./cmd/raftgame
make levels-build   # compile the exercise stubs
make levels-verify  # copy each solution into a temp tree and run its test
```

`-race` needs cgo. If `gcc`/`clang` is missing, `raftgame check` explains that
instead of failing cryptically.

### Why `levels/` has its own `go.mod`

The exercises are packages, not modules: each level directory is just two Go
files. The whole `levels/` tree is one dependency-free module so that

- a player can `cd levels/02-network && go test -race .` with no setup, and
- the game's own `go test ./...` never trips over intentionally failing stubs.

Run the game from a checkout (or an extracted release archive) so `levels/` is
next to the binary, or point `RAFTGAME_HOME` at it.

### Layout

```
cmd/raftgame/          CLI + version resolution
internal/level/        level metadata, root discovery, test runner (os/exec)
internal/tea/          bubbletea/lipgloss TUI and its smoke tests
internal/state/        JSON progress: XP, streak, badges, history
internal/review/       the only network code (BYOK, opt-in)
internal/policy/       source-level privacy guard rails
levels/NN-slug/        exercise.go (yours) + exercise_test.go (the gate)
levels/solutions/      reference solutions, used by CI
```

### CI

- `build, vet, race tests`: `go build ./...`, `go vet ./...`,
  `go test ./... -race` (including the TUI smoke tests), and a compile check of
  the exercise stubs.
- `every shipped level is solvable`: copies the repo to a temp tree, drops each
  reference solution over its stub, and runs `go test -race` for that level. The
  working tree is never mutated.

---

## Distribution

`.goreleaser.yaml` builds linux/darwin/windows for amd64/arm64 and publishes
GitHub release archives (which include `levels/`), a Homebrew cask, a Scoop
manifest, and `.deb`/`.rpm`/`.apk`. Token-gated
uploads are skipped when the corresponding secret is absent.

The `go install` path gives you the binary only; clone the repo (or grab a
release archive) to play.

There is deliberately no container image. Playing a level means running `go test`
against code you are editing, and a distroless image has no Go toolchain, so it
could list levels and nothing else. A container that cannot play the game is not
a distribution channel.

---

## License

MIT. See [LICENSE](LICENSE).
