# T-9 Interactive TUI: design

Status: approved for build on 2026-11-28 (scope D-5, behaviour D-6).

## Intent

Running `hopback` with no arguments is the screen every session starts from. Today it is a numbered-prompt loop (`internal/cli/interactive.go`). T-9 replaces it with a keyboard-driven terminal UI. The goal is quick human triage without opening an agent: pick a project, read the brief, browse the backlog, decisions and feedback, fix the backlog order, status and priority, then start the session you want.

## Goals

- A project picker with arrow keys and a filter.
- A brief that scrolls.
- The action menu that exists today: build or continue building, reopen the last build conversation, talk to the concierge.
- Views of the backlog, decisions and feedback, each with a detail view.
- Backlog editing: reorder, status and priority.
- Must work in Windows terminals (Windows Terminal, conhost).

## Non-goals

- Acting on decisions or feedback in the TUI. Those views are read-only (D-6).
- Adding or deleting tasks in the TUI. Agents and the CLI already do this.
- A GUI or web dashboard (owner decision).

## Anti-goals

- TUI-only logic. Every write is a `store.Op` (`TaskUpdate`, `TaskReorder`) applied with `Store.Apply`, the same core the CLI and `batch` use (§7.1).
- Silent overwrites. Edits are applied one at a time through the locked store, and the view reloads from disk after each one.
- Any inactivity framing: no "stale", "overdue" or red ageing.

## Decided behaviour (D-6)

- **Attribution.** A write made from the TUI outside an agent session is attributed as `{"session": "", "agent": "human"}`. The constant is `model.HumanAgent`.
- **Saving.** A status or priority change saves as soon as it is picked. Reordering is grab-and-drop: `space` grabs the selected task, `↑`/`↓` move it, `enter` drops it and saves a single `TaskReorder` with the backlog's new order, and `esc` cancels without writing.
- **Fallback.** The TUI runs only when stdin and stdout are both terminals and `--plain` is not set. Otherwise the existing prompt loop runs unchanged, so tests and pipes keep working.

## Approaches considered

1. **Bubble Tea v1 (`github.com/charmbracelet/bubbletea` v1.3.x) with lipgloss for styles (chosen; the agent's call).** It is mature, the API is well known, it runs on Windows consoles, and it is the library T-9 proposed.
2. Bubble Tea v2 (`charm.land/bubbletea/v2`). It is newer, but the API changed (views, key messages). This screen gains nothing from v2, and v1 is less risk.
3. tview/tcell. Its widgets are heavier, and its retained-mode model makes testing a pure update function harder.

The `bubbles` component library is not used. Scrolling and the filter are a few lines each, so one dependency fewer.

## Structure

- `internal/tui` holds the Bubble Tea model and has no Claude Code knowledge. It talks to a `Source` interface:
  - `Projects() ([]ProjectRow, error)` for the picker rows.
  - `Load(key string) (ProjectView, error)`: the rendered brief text, a store snapshot and the action labels with their default.
  - `Apply(key string, ops ...store.Op) error`, which the cli implementation runs with `model.HumanAgent` attribution.
- `tui.Run` returns a `Result{ProjectKey, Action}`. The TUI exits before an agent session starts, and the cli runs the chosen action through the existing launcher. Bubble Tea never shares the terminal with a child agent.
- When the session ends, the cli reopens the TUI on that project (`Options.Return`) instead of the plain `afterSession` prompts (T-15). The follow-up is the preselected action: the concierge after a parked build, or building the task a concierge picked (added as its own action when the usual build action would continue a different task). The status line shows a short notice, as a warning when a build ended without a handoff. `--plain` and non-terminal runs keep the `[Y/n]` prompts.
- `internal/cli` builds the menu items once (`menuFor`), so the plain loop and the TUI offer the same actions with the same default.
- Project key `""` means the project in the working directory. Otherwise the key is a registry ID.

## Screens and keys

Picker: `↑`/`↓` select, `/` filters by name (type, `enter` or `esc` ends filter entry), `enter` opens, `q` quits. A missing project path is shown and can't be opened.

Project: tabs Brief · Backlog · Decisions · Feedback (`tab`/`shift+tab` or `1`-`4`). `esc` goes back (detail → list → picker). `q` quits. `ctrl+r` reloads.
- Brief: the scrolling brief (`pgup`/`pgdn`, `j`/`k`), with the action menu below it (`↑`/`↓` to choose, `enter` to start).
- Backlog: open tasks in rank order (`a` toggles all). `enter` opens the detail, `s` the status picker, `p` the priority picker, `space` grabs.
- Decisions and Feedback: open items first (`a` toggles all), `enter` opens the detail.

Errors from the store (validation, lock, file errors) appear on the status line. The screen stays up.

## Left to the builder

Colours and layout details. Keep them neutral and readable in light and dark terminals.

## Look (D-7, after feedback F-1)

The developer tried the first build and said: "functional but not beautiful". They chose the following:

- **Icons.** Nerd Font icons by default. `HOPBACK_ICONS=unicode` switches to plain Unicode symbols that every console font has; `HOPBACK_ICONS=ascii` switches to ASCII. All glyphs live in `internal/tui/theme.go`.
- **Logo.** A block-letter HOPBACK wordmark on the project picker (shaded moss to ochre: the one bold element). Other screens get a small mark in the header bar. The wordmark is dropped below 16 rows.
- **Palette, "trail markers".** Colour is kept for state: moss for done, active and the selection; ochre for in progress, open decisions or feedback, and a grabbed task; rust for blocked and errors; slate and blue-grey for idea and planned; signal orange only for needs-review. Each colour has a light and a dark variant (lipgloss `AdaptiveColor`). Ages ("3 weeks ago") are always neutral grey.
- **Tables.** The picker, backlog, decisions and feedback are column tables with a header and a rule. The flexible column (title or text) takes the remaining width. Low-value columns are dropped on narrow terminals, and columns that are empty for every row (depends on, review, about) are hidden.
- The status and priority pickers are a rounded box. The action menu has an icon per session kind (`tui.Action.Kind`).
