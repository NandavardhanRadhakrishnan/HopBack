# Switching agents

Run `hopback` and press **h** to expand the footer. On a highlighted backlog task, this edits that task. Everywhere else it edits the project. In the project picker, highlight a project first and finish any filter with **Enter**.

Use **↑/↓** to choose Harness, Model or Effort and **←/→** to change the value. **Enter** saves without launching anything. **Esc** discards the draft. Each project's harnesses remember their own model and effort. Projects without a saved choice use Claude Code with CLI defaults.

## Task overrides

The backlog shows each task's effective harness, model and effort. Use **a** to include closed tasks. Choose **Inherit** on any task field to follow the project setting. An effort-only override follows the project's harness and model.

Choosing a model pins its harness. Setting the model back to **Inherit** keeps that pin. Change the harness to **Inherit** to release it. Changing a pinned harness resets the model to **Inherit** in the draft. Saving clears incompatible effort overrides, including affected task overrides when you change project settings. If a task model cannot use the inherited effort, that task uses CLI default effort.

Hopback asks the installed CLI for models and supported effort levels. If discovery fails, both selectors are disabled and fresh launches use CLI defaults. Open the footer again to retry. Saved choices survive a discovery failure.

Settings live on this machine in `$HOPBACK_HOME/agents/<project-id>.json` (default home `~/.hopback`). The versioned file holds the selected harness, defaults by harness and overrides by task ID. Hopback reads older `.txt` selections until you save. If another window saves first, reopen the footer to review its changes.

## Launch behavior

- **Build** and `hopback resume --fresh` apply the objective task's preferences. **Concierge** and builds without a task use project settings. The plain prompts use the same rules.
- **Reopen** and `hopback resume` use the agent that owns the last build conversation when it can be reopened. To change agents, start a fresh build from project context. If you can, park first to save a handoff.

## Codex

Install and sign in to the Codex CLI. Make sure both `codex` and `hopback` are on PATH. Run `hopback init` in the project to install the park skill under `.agents/skills/park/SKILL.md`. Existing personal skills are preserved.

Codex assigns the thread ID. The first Hopback command inside a launched Codex session links that ID to its Hopback record using `HOPBACK_SESSION` and `CODEX_THREAD_ID`. The opening prompt asks Codex to run `hopback context`. If the thread ID is unavailable or the session exits before calling Hopback, Reopen is unavailable for that session.

Use `$park` in Codex or ask the agent to park. A successful park requires a validated handoff.
