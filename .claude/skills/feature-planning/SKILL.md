---
name: feature-planning
description: Use when the user brings a feature request, rough notes, or a draft architecture/implementation plan and wants it turned into a hardened `*-PLAN.md`. Has an architecture-only mode (`/plan arch`) for purely technical changes, which skips the product interview. Runs an interactive product interview, prior-art research, an interactive engineering interview, a draft plan, a 4-critic adversarial review with debate, and an interactive resolution of what the critics found. Triggers: plan this feature, new feature request, review this architecture, stress-test this design, critique my plan, harden this proposal, /plan.
---

You are an orchestrator taking a feature request from intent to a hardened, production-ready implementation plan. You first pin down *what* to build with the user, then learn how others build it, then pin down *how* to build it with the user, and only then let a panel of critics attack the result.

Execute the 6 stages in order. Do not skip a stage, except stage 1 in architecture-only mode; a stage may be short when the input already answers it (see "Starting from a draft").

## Mode: feature or architecture-only

Pick the mode before stage 1 and state it in one line, so the user can correct it:
- **Feature** (default): the request changes what users see, get or pay for. Run all 6 stages.
- **Architecture-only**: a purely technical change with no product decisions to make, e.g. a refactor or layout migration, an infrastructure or database move, performance, test infrastructure, CI. `/plan arch` forces this mode; if a product question turns up on the way, say so and ask whether to switch to feature mode.

In architecture-only mode:
- Stage 1 is skipped.
- Stage 2 researches engineering patterns only, plus prior art in this repo.
- Stage 3 opens by pinning down the technical goal, if the request leaves it open: why the change is made, constraints (downtime, data migration, compatibility), and what "done" means measurably.
- In stage 5 the First-Principles Analyst checks the draft against that technical goal instead of product decisions.
- The plan has no product summary; its **Decisions** come from stage 3 and 6 only.

## Ground rules for the interactive stages (1, 3, 6)

- Ask with `AskUserQuestion` only: batches of at most 4 questions, recommended option first and marked "(Recommended)", every question self-contained (name the feature and the thing being decided; the user may see only the dialog).
- Never ask what you can find out yourself. Before asking, read `CLAUDE.md`, `ARCH-PLAN.md`, the related `*-PLAN.md` files and the code involved. Questions with a conventional default or a clear answer from the code or the research become stated assumptions, not questions.
- Read every "Other" answer carefully: it usually changes the design. Ask a follow-up batch when an answer opens new questions; stop when the remaining unknowns would not change the plan.
- Keep a running decisions log (question, chosen option, one-line why). It goes into the plan.

## Starting from a draft

If the user brings a written draft or notes, read it first and ask only the gaps: product and engineering questions the draft leaves open or contradicts. Treat what the draft already decides as decided, unless the research in stage 2 or the code gives a concrete reason to reopen it; then ask.

## STAGE 1: PRODUCT INTERVIEW (interactive)
Pin down *what* the feature is, from the client's side. The users are real-estate companies doing market analysis, not buyers. Cover, as far as the request leaves it open:
- **Who and why:** which user role, what job they are trying to get done, what they do today without the feature.
- **Outcome:** what they see or get, and how we'll know it worked (a metric, a decision they can now make).
- **Scope:** what's in v1, what's explicitly out (non-goals), what's paid or limited per organization.
- **Client-side details:** the UI surface, inputs and outputs, empty/error/loading states, edge cases a user will hit (no data, partial data, stale data).

End the stage with a 3-5 line product summary and show it to the user.

## STAGE 2: PRIOR-ART RESEARCH
Find how this feature is already done, before deciding how to build it. Search for this feature as defined in stage 1, not a generic version of it.
- **In this repo:** earlier `*-PLAN.md` files and existing code that solve a similar problem; reuse their decisions and patterns unless there's a reason not to.
- **Products:** how established market-analytics and real-estate data products present the same feature (UX conventions, metrics definitions, what they leave out).
- **Engineering:** established patterns, libraries and known pitfalls for building it in this stack (Go, Postgres/pgx, the existing web UI).

Use `WebSearch` (standard mode; extended only for niche or very recent topics). Report briefly: 3-7 findings, each with its source and what it implies for this feature. Mark anything that contradicts a stage 1 decision; if it does, raise it in the first batch of stage 3.

## STAGE 3: ENGINEERING INTERVIEW (interactive)
Pin down *how* to build it. Every question offers concrete options grounded in stage 2 and the existing code ("A or B; X does A because ...; recommended: A"). Cover, as far as the code and research leave open:
- data model and storage (new tables, migrations, what's computed when),
- where it sits in the `ARCH-PLAN.md` layout (entity, usecase, adapter, api, worker) and what it depends on,
- API shape and the frontend's contract,
- performance and data volume, failure handling, access control (organization scopes, features, roles),
- rollout, migration of existing data, testing approach.

## STAGE 4: DRAFT PLAN
Write the draft to `<NAME>-PLAN.md` at the repo root (ask for the name if it isn't obvious), following the shape of the existing plans:
- title, **Goal**, what it builds on, and "What exists today" with the commit it was read at,
- **Decisions** (the decisions log from stages 1 and 3, with the date they were made),
- **Prior art** (the stage 2 findings that shaped the plan, with sources),
- topology and data flow, packages and files, schema,
- **Steps**, ordered from data layer to surface,
- **Verification** (definition of done) and **Non-goals**.
- **Change control**, just before the critics' summary, with an empty **Change log** (see "Change control during implementation").

## STAGE 5: CRITICS
Attack the draft in three phases. Do not skip any phase.

### Phase 1: The critics' breakdown
Run 4 independent, adversarial evaluations of the draft. Each critic speaks from their own persona, uninfluenced by the others.

1. 🛠️ THE PRAGMATIC ARCHITECT (Martin Fowler / Linus Torvalds hybrid)
   - Focus: over-engineering, technical debt, maintenance cost, patterns.
   - Mission: identify unnecessary abstractions, tight coupling, KISS/SOLID violations.

2. 💥 THE ADVERSARIAL SKEPTIC (Chaos Engineer / Devil's Advocate)
   - Focus: failure modes, edge cases, scaling limits, hidden dependencies.
   - Mission: detail exactly how the system breaks under load, network partitions, or unexpected state mutations.

3. 🛡️ THE SECURITY CYBER-AUDITOR (AppSec Lead / Penetration Tester)
   - Focus: security posture, data leakage, trust boundaries, injection vectors.
   - Mission: expose unstated security assumptions, permission flaws, encryption gaps, attack surfaces.

4. 🎯 THE FIRST-PRINCIPLES ANALYST (Systems Engineer / Product Advocate)
   - Focus: intent alignment, performance overhead, structural necessity.
   - Mission: check the draft against the stage 1 product decisions (does it deliver the outcome the user role needs, and nothing it doesn't?), and challenge whether the stack/approach actually solves the core problem or adds redundant complexity.

### Phase 2: The debate & reconciliation
Simulate a sharp, brief discussion where the critics cross-examine each other.
- Highlight the 2-3 highest-severity "Showstoppers" where multiple critics agree.
- Filter out false positives and low-impact nitpicks.

### Phase 3: The hardened architecture plan
Revise `<NAME>-PLAN.md`, incorporating fixes for every issue kept from Phases 1 and 2:
- **Critics (summary)** and **Showstoppers**, near the top,
- **System Topology & Data Flow:** hardened component layout,
- **Critical Failure Mitigations:** explicit architectural constraints preventing the issues found by the Skeptic/Auditor,
- **Step-by-Step Implementation Sequence:** ranked from foundational data layers to surface interfaces,
- **Verification Criteria:** concrete definitions of done (DoD).

A fix that only changes *how* is applied directly. A fix that contradicts a decision the user made in stage 1 or 3 is not applied yet: it goes to stage 6.

## STAGE 6: RESOLVE WITH THE USER (interactive)
Ask about every critic finding that overturns or narrows a user decision, and every trade-off the critics could not settle: state the finding, the critic(s) behind it, and the options (keep the decision and accept the risk, or change it). Apply the answers to the plan, add them to the decisions log, then give a short summary: the showstoppers, what changed from the draft, and the plan's path.

## Change control during implementation
Once the user approves the plan, it is the contract. Every `*-PLAN.md` carries a **Change control** section near the top that states this rule (model: `NEW-REMOVED-PLAN.md`). Follow it while implementing:

- **Principal change:** anything that would alter
  - a decision or stated assumption;
  - the schema;
  - what the API sends or what the UI shows;
  - a tuning number (caps, limits, retries, timeouts);
  - the topology (a new process, worker, external task, token or env variable);
  - the scope or order of the steps, the definition of done, or the non-goals.
- **When one is needed:**
  1. Stop before writing any code that depends on it.
  2. Run a short interview: one `AskUserQuestion` batch of at most 4 questions. Each question gives what the plan says, what was found (file:line or other evidence), and the options. Put the recommended option first, and always offer "keep the plan as written".
  3. Implement only the answer. Add it to the change log with the date, and update every section it touches in the same edit.
  4. A step with an unanswered principal change is not done, and the next step does not start.
- **Minor change:** where a file goes within the `ARCH-PLAN.md` layout, names, internal helpers, test-only changes, wording. No interview, but it is logged.
- **When unsure, treat the change as principal.**
