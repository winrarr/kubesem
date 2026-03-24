# Analyzer Authoring

This document describes the repository conventions for writing an analyzer.

## Analyzer Shape

An analyzer implements:

- `Describe()`
- `Run(ctx, snapshot, options) -> kernel.Fragment`

The recommended implementation shape is:

1. `Describe()`
2. `Run()`
3. stage helpers:
   - `buildRaw(...)`
   - `buildResolved(...)`
   - `observeRaw(...)`
   - `observeResolved(...)`

The copyable skeleton is in [`pkg/ext/analyzertemplate`](../pkg/ext/analyzertemplate).

## Scheduler Stages

Every analyzer should handle the kernel stages explicitly:

- `build.raw`
- `build.resolved`
- `observe.raw`
- `observe.resolved`

Use:

- build stages for world facts
- observe stages for diagnostics, hint uses, and assessment seeds

Scheduler note:

- new subjects / relations / supersessions from `build.resolved` restart `build.raw`
- new conditions / plan constraints / gate constraints from `build.resolved` stay inside the resolved-world fixpoint

## Modeling Checklist

Before implementation, define:

- emitted subject kinds
- assertion coexistence rules
- supersession rules
- emitted relations
- emitted conditions
- emitted gates
- emitted plan constraints
- emitted assessment seeds
- consumed hint kinds
- analyzer invariants

## Preferred Kernel Facts

Prefer:

- `Subject`
- `Relation`
- `ConditionClaim`
- `Supersession`
- `PlanConstraint`
- `GateConstraint`
- `AssessmentSeed`

Do not hide kernel semantics only inside `Subject.Body`.

## Condition Names

Condition names are open strings.

Shared constants exist for common names:

- `kernel.ConditionReady`
- `kernel.ConditionHealthy`
- `kernel.ConditionAvailable`
- `kernel.ConditionSucceeded`

Use a new condition name when the shared names do not fit.

## Hints

Hints are analyzer-owned documents with:

- `kind`
- optional `targets`
- arbitrary structured `payload`
- optional `metadata`

An analyzer should:

- advertise consumed hint kinds in `Describe()`
- emit `HintUse` when a hint affects analysis
- target hints precisely when they are not global

## Assertion Dependencies

If a contribution depends on a specific assertion, that dependency must be explicit through one or more of:

- assertion-specific `SubjectRef`
- `Provenance.Parents`
- contribution-specific assertion metadata

This rule applies to:

- relations
- conditions
- plan constraints
- gate constraints
- diagnostics
- assessment seeds

## Tests

Every analyzer should have tests for:

- determinism
- stage behavior
- supersession interaction
- hint consumption
- its semantic invariants

Relevant kernel invariants are listed in [kernel-lemmas.md](kernel-lemmas.md).

For an AI-oriented implementation brief, see [ai-analyzer-brief.md](ai-analyzer-brief.md).
