# Locating a refused repair

## Purpose

Explain which operation stopped, why it was unsafe and what the user can check in the original model. [ADR 005](../decisions/005-repair-guidance.md) shares the evidence between file repair and desktop preview. Guidance works independently of a scan and preserves [R4–R6](../architecture/acceptance.md#engine-and-command).

## Key Files

- `internal/mesh/guidance.go` defines refusals. `internal/mesh/repair.go`, `internal/mesh/publish.go` and `internal/mesh/contact.go` supply guard decisions, ancestry and verification evidence.
- `internal/mesh/hole.go` supplies [desktop fill refusals](simple-holes.md#flow) independently of ordinary repair.
- `cmd/mendifold/main.go` and `app.go` deliver the result. `frontend/src/inspector.ts`, `frontend/src/Panel.tsx` and `frontend/src/viewer.ts` validate locations, present guidance and draw the selection.
- [Open-edge regression](../../internal/mesh/guidance_test.go), [source evidence](../../internal/mesh/guidance_refusal_test.go) and [client checks](../architecture/acceptance.md#repair-guidance) exercise attribution and recovery.

## Core Types

`mesh.Preview` and `Publisher.RepairFile` retain their signatures. Use `errors.As` to recover a `*mesh.Refusal` from the preview error or `RepairResult.Unresolved`, respectively. The separate file error carries I/O failures. `mesh.PreviewHole` uses the same typed error for geometric refusals from the [desktop fill request](../contracts/desktop-mesh.md#triangular-fill).

| Go field | JSON key | Meaning |
| --- | --- | --- |
| `Refusal.Operation string` | `operation` | Attempted repair stage |
| `Refusal.Cause string` | `cause` | Stable machine-readable reason |
| `Refusal.Explanation string` | `explanation` | What made this operation unsafe and why any location is unavailable |
| `Refusal.Action string` | `action` | A practical next step that preserves the guards |
| `Refusal.Locations []Location` | `locations` | Ordered source evidence. Always emit an array, including `[]` when attribution fails. JSON `null` is invalid. |
| `Location.Kind string` | `kind` | `point`, `edge`, `face` or `region` |
| `Location.Record int` | `record` | Original zero-based STL facet number, counting flat and duplicate records |
| `Location.Points [][]float64` | `points` | Exact source XYZ triples in model coordinates. One for a point, two endpoints for an edge, three vertices for a face or region. |

A `face` identifies the implicated source triangle. A `region` identifies an **approximate** site on a parent triangle. Its three vertices locate the parent exactly. The location makes no claim about the precise point of contact. Label this distinction in both text and the viewer. The desktop exports the same wire fields as `Refusal` and `RepairLocation`. Each of the four text fields must be nonblank.

## Flow

1. Report the failing guard. Keep measured values, units and limits when established. Follow the [edit ledger](mesh.md#flow) back through filtering, winding changes, splitting and conversion. Include all participants needed to explain a conflict.
2. Render `Error()` as readable text with the existing guard wording, original record numbers, full coordinates when available and the next action. Preserve enough precision to distinguish the decoded points. Text and JSON v1 remain usable without structured data.
3. On the desktop, check job and source identity and [validate the locations](../contracts/desktop-mesh.md#guided-preview). Keep the source inspectable and let the user [focus each location](inspector.md#repair-guidance) on demand.

| Operation | Cause | Evidence and action |
| --- | --- | --- |
| `cleanup` | `no_surface` | All records are flat. Explain why no positive-area face remains to locate. Restore positive-area faces before retrying. |
| `discard` | `patch_ownership`, `patch_attachment`, `patch_limit` | Identify the attachment edge where ownership is ambiguous, opposed uses would be lost or one patch exceeds a limit. Inspect attached sheets and separate independent shells. |
| `discard` | `patch_range`, `discard_limit` | Explain an unreliable sheet measurement or an exceeded aggregate budget. Supply the attachment if traceable. Combined totals have no single site. Review sheets in the source editor. |
| `orient` | `open_boundary` | Explain that one face remains on the edge after cleanup. Identify the edge and its original incident record. Close the opening in a mesh editor only if unintended. |
| `orient` | `winding_conflict` | Identify the shared edge on both conflicting records. Check winding and connectivity. |
| `split` | `edge_incidence`, `unpaired_edge`, `ambiguous_pairing`, `radial_direction`, `descendant` | Identify the edge with the wrong incidence, no opposed pairing, a score tie within tolerance, an unresolved direction or no unique descendant. Inspect and separate incident sheets. |
| `split` | `midpoint`, `split_collapse` | Show the paired source edge when a midpoint collides or exceeds its bounds, or the face at risk of collapse or inversion. Inspect the shared edges. |
| `split` | `split_limit` | Report the exceeded split budget. The combined footprint has no single location. Review shared edges in the source. |
| `convert` | `vertex_merge` | Identify both original positions that round to the same encoded point, even if they share a record. Retry with the original encoding to retain precision. |
| `convert` | `facet_collapse`, `displacement` | Locate the face or parent at risk of inversion or collapse, or the point whose motion exceeds its bound. Retry in the original encoding. |
| `convert` | `numeric_range`, `measure_drift` | Explain why a whole-model measure is unreliable or exceeds the area or oriented-volume limit. Aggregate changes have no single location. Retry in the original encoding. |
| `verify` | `forbidden_contact` | Identify both participants. Include contributing paired parent regions for replacements. Inspect the clearance and separate affected surfaces in the source as appropriate. |
| `verify` | `coordinates` | Map unexpected serialized coordinates to the source face or contributing parent regions. Retry in the original encoding. |
| `verify` | `facet_count`, `invalid_serialization`, `unexpected_format`, `invalid_candidate` | Explain a count mismatch, decode failure, format mismatch or failed edge or normal check. Explain why the failed check cannot isolate a site. Review any reported counts and retry in the original encoding. |

### Triangular fill

A geometric refusal from [the fill preview](../contracts/desktop-mesh.md#triangular-fill) reports `operation: "fill"` independently of any earlier `orient` refusal. Each cause identifies the failed check.

| Cause | Evidence and action |
| --- | --- |
| `selection`, `boundary` | Select the current three-edge opening. An absent or mismatched selection gives no reliable location. |
| `invalid_faces`, `nonmanifold`, `winding`, `existing_face`, `flat_cap`, `topology`, `zero_volume` | Explain the failed surface check. Direct the user to inspect or correct the model before retrying. |
| `cap_contact` | Identify the obstructing source face. The proposed triangle has no source record. Clear the obstruction or leave the opening intact. |
| `source_contact` | Identify both intersecting source faces. Resolve the existing contact before filling. |
| `coordinates`, `facet_count`, `invalid_serialization`, `unexpected_format`, `invalid_candidate` | Explain the failed encoding or verification check and suggest the original encoding. |

## Invariants

- Every location refers to the current original snapshot. Only verified source evidence enables focus. A selected problem, a candidate index and a message string supply no such mapping.
- A geometric refusal preserves the source and leaves the destination absent. On refusal CLI repair returns `unresolved` with exit 3. Only a verified candidate enables Save.

| ID | Scope and check |
| --- | --- |
| RG1 | **Boundary text.** Use flat record 0, triangle 1 and its reversed copy 2. The source has zero boundary edges. Removing the duplicate exposes three. Preview and file repair explain the boundary after cleanup, identify `source face 1`, `[2 3 4]` and `[5 6 7]` and suggest closing an unintended opening. Check exit 3 and absence of output. |
| RG2 | **Focus the actual edge.** Start on an unrelated finding or shell. Refuse an isolated triangle after a flat record. Keep the camera and selection until Focus. Match both highlighted endpoints to the surviving source edge. Dismiss to restore the ordinary selection. |
| RG3 | **Precision.** Convert the [R4](../architecture/acceptance.md#engine-and-command) positions `[1 0 0]` and `[1.0000000001 0 0]` to binary. Read and focus both distinct source points despite rounding. Check the original-encoding suggestion. |
| RG4 | **Contact.** Trigger a forbidden contact involving a split. Step through both contributing parent regions and the obstacle face. Compare every record and its XYZ triples to the input and label the regions approximate. |
| RG5 | **Fallback.** An all-flat input yields an explained empty array and a next step. A mismatched record in a conflict suppresses the entire highlight. A filesystem error gives path guidance. Keep inspection usable and omit mesh actions for all three. |
| RG6 | **Lifetime.** Cancel or supersede preview A, then deliver its refusal late. Load B with reused point IDs and repeat. B retains its selection, camera and actions. A fresh preview clears prior guidance and may succeed. |

## Configuration

Existing [repair limits](mesh.md#configuration) and verification remain in force. [`repair --guidance`](../contracts/cli-mesh.md#repair-guidance) selects structured reporting only with `--json`. It grants no override.

## Extension Points

Preserve existing cause meanings. For each new guard specify the operation, distinguishing explanation, safe action and source mapping or explicit reason for empty locations. Check the geometry separately from the prose. Clients can display the supplied text for an unfamiliar cause.

## Related Specs

[CLI refusals](../contracts/cli-mesh.md#repair-guidance) · [Guided preview](../contracts/desktop-mesh.md#guided-preview) · [Inspector](inspector.md#repair-guidance) · [Acceptance](../architecture/acceptance.md#repair-guidance)
