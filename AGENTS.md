# Instructions
- Documentation authority order SHALL be: `requests.md` > `design.md` > `architecture.md` > `issues.md` > `vision.md`.
- At the end of a task, you MUST 
  - propose the next few steps and let the user choose the next one.
- MUST keep documentation concise and avoid duplicating requirement text across multiple docs; prefer references to canonical sections.
- MUST list options and ask the user only when a blocking decision exists and cannot be inferred from context.
- When multiple blocking decisions are needed, MUST ask exactly one multiple-choice decision at a time and proceed to the next only after the prior answer.
- Multiple-choice options MUST be numbered in the message text so the user can select one by typing its number; do not rely only on interactive UI controls.
- For major new or changed functionality, MUST first promote the requirement/behavior to docs/design.md before implementation, and MUST record the implemented outcome in docs/architecture.md afterward (same task).


# Folder structure

Folder | Purpose
--- | ---
`docs` | contains the maintained documentation
`app` | contains the developed source code
`previous_work` | contains examples of code that could be reused
`tmp` | temporary work area, not preserved

# Documentation

- Before making code changes, the agent MUST consult applicable project files for guidance and context:
  - `docs/design.md` — canonical design decisions
  - `docs/architecture.md` — implemented architecture and constraints
  - `docs/requests.md` — accepted requirement decisions and clarifications
  - `previous_work/` — prior examples when relevant
  - `tmp/` — temporary workspace; do not persist changes unless instructed
- Details:
  - `issues.md` SHALL contain active queue only (`Active issues` and `Deferred backlog`; no completed-history log).
  - accepted requirement decision SHALL update `requests.md`, normalize in `design.md`, and align `architecture.md` if implementation is impacted.
  - design-only clarification SHALL update `design.md`; update `architecture.md` only when implementation constraints change.
  - implementation behavior change SHALL update `architecture.md`; if behavior/semantics changed, also update `design.md` and possibly `requests.md`.
  - issue lifecycle SHALL fix first open issue, then remove resolved issue after implementation + verification.
  - doc updates SHALL happen in the same task as the code/behavior change.

- The agent MUST read and apply authoritative files that are relevant to the task, and MUST NOT generate code that contradicts them.

# Tools
- when tools are not available:
    - check `docs/tools.md` for guidance
    - install them using `sudo` if they are fedora packages
    - make a note in `docs/tools.md` how they were installed

# Preferences
- MUST prefer simple solutions over theoretically elegant ones.
- MUST keep functions, classes, methods, and variables documented.

# Quick checklist
- Identify whether a blocking decision exists; ask one multiple-choice question at a time only when needed.
