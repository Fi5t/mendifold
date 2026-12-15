# Working with the Mendifold specifications

## Find the contract

Start with [navigation by task](INDEX.md#navigation-by-task). Read the affected domain, its boundary contract and the corresponding [acceptance rows](architecture/acceptance.md). See [META](META.md) for document structure and linking rules.

## Change a behavior

1. Identify the observable difference and the source that justifies it. For an intentional change, document the new expectation and affected clients. Preserve the old case as regression evidence where relevant.
2. Write the discriminating test first. Record the failing assertion, input, command and revision. A missing fixture or failed setup does not demonstrate the behavior.
3. Implement, repeat the same test and run the relevant suites from the [verification procedure](architecture/acceptance.md#verification-procedure). After refactoring, rerun unchanged checks and record any changed measurements. Keep release evidence separate from normative specs.
4. Check that each linked file and test exists. Update [the index](INDEX.md) when the document set changes.

## Typical changes

| Task | Update together |
| --- | --- |
| Add a diagnostic | Mesh predicate, assessment schema, desktop IDs and units, grouping, labels, positive and empty examples |
| Change a guard | Mesh limits, counterexample and control, CLI refusal, preview refusal and independent B1 measurements. A fixture budget change needs independent QA approval and a spec revision. |
| Change import or cancellation | Method and event contract, both sides of the bridge, delayed-response tests and native checks |
| Change rendering | Inspector behavior, keyboard and marker routes, screenshots and camera comparison |

## Decisions

Use the [ADR template](decisions/_template.md) for a lasting cross-domain choice with real alternatives, or to supersede an existing decision or invariant. Record local choices in their domain. Allocate the next unused number above all existing records, including superseded ones. Resolve a branch collision by renumbering the later record and its links. Preserve a committed accepted decision. When superseding, link its status to the replacement.
