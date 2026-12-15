# Mendifold VibeSpec

## Purpose

These documents define intended behavior for desktop and command-line users. Start with the [index](INDEX.md). Use the [acceptance matrix](architecture/acceptance.md) to distinguish a requirement from a measured example or an implementation claim.

## File organization

| Location | Required content in order |
| --- | --- |
| `architecture/*.md` | Context, design or verification sections, Invariants, Anti-Patterns |
| `domains/*.md` | Purpose, Key Files, Core Types, Flow, Invariants, Configuration, Extension Points, Related Specs |
| `contracts/*.md` | Boundary Rule, Interfaces, Initialization, Data Flow Across Boundary, Error Propagation, Breaking Change Checklist |
| `decisions/NNN-kebab-case.md` | Status, Context, Decision, Consequences, Alternatives Considered. Start from the [template](decisions/_template.md). |
| `INDEX.md`, `META.md`, `WORKFLOW.md` | Navigation, document conventions and [change procedure](WORKFLOW.md) |

## Writing and validation

Use lowercase kebab-case filenames within sections. Link documents relative to the referring file and quote repository paths in backticks. Express invariants affirmatively. Give each observable requirement an acceptance ID, a source or design decision, and a way to disprove it. Preserve existing IDs across moves. Use plain text diagrams and tables for interfaces.

Update both sides of changed contracts and the corresponding tests. Check paths, headings, links, IDs and index coverage. Link active requirements to the current specs and tests. Pin historical evidence to the commit that contains it. Record disagreements with the baseline explicitly in the changed spec.
