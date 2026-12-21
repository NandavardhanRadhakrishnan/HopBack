# Switching agents

Run `hopback` and press **h** for harness on any screen. While typing a project filter, press **Enter** to finish filtering first. Use **a** to toggle closed items in the backlog, decisions and feedback tabs. On the project list, highlight the project first. Choose an installed agent with the arrow keys and press **Enter** to save or **Esc** to cancel. Switching keeps the current view and does not start a session.

Hopback remembers the choice on this machine in `$HOPBACK_HOME/agents/<project-id>.txt`. The default home is `~/.hopback`. Projects without a saved choice use Claude Code.

- **Build**, **Concierge** and `hopback resume --fresh` start with the selected agent. The plain prompts also use the saved choice.
- **Reopen** and `hopback resume` use the agent that owns the last build conversation when it can be reopened. To change agents, start a fresh build from project context. If you can, park first to save a handoff.

## Codex

Install and sign in to the Codex CLI. Make sure both `codex` and `hopback` are on PATH. Run `hopback init` in the project to install the park skill under `.agents/skills/park/SKILL.md`. Existing personal skills are preserved.

Codex assigns the thread ID. The first Hopback command inside a launched Codex session links that ID to its Hopback record using `HOPBACK_SESSION` and `CODEX_THREAD_ID`. The opening prompt asks Codex to run `hopback context`. If the thread ID is unavailable or the session exits before calling Hopback, Reopen is unavailable for that session.

Use `$park` in Codex or ask the agent to park. A successful park requires a validated handoff.
