# AI Analyzer Brief

This file is for an AI agent that is asked to implement a new analyzer from:

- controller source code
- controller documentation
- tool documentation
- an existing manifest format

The goal is to implement the analyzer end to end without inventing a new model.

## Objective

Read the controller or tool semantics and compile them into the `kubelens` kernel.

The analyzer should publish:

- `Subject`
- `Relation`
- `ConditionClaim`
- `Supersession`
- `PlanConstraint`
- `GateConstraint`
- `Diagnostic`
- `AssessmentSeed`
- `HintUse`

Use only the kernel facts that are needed.

## Required Inputs

Before implementation, gather:

1. The controller or tool API surface.
2. The controller's ordering and dependency semantics.
3. The controller's readiness or health semantics.
4. Any derived objects or generated objects.
5. Any runtime-dependent or cluster-dependent behavior.
6. Any external inputs that require hints.

## Deliverables

Produce:

1. The analyzer implementation.
2. Analyzer tests.
3. Fixture inputs if needed.
4. Updated documentation:
   - analyzer semantics if new kernel usage is introduced
   - authoring docs only if the authoring contract changes
   - AGENTS.md if durable project knowledge changed

## Implementation Procedure

### Step 1: Define The Semantic Worksheet

Write down:

- subject kinds emitted
- assertion coexistence rules
- supersession rules
- relations emitted
- conditions emitted
- gates emitted
- plan constraints emitted
- diagnostics emitted
- assessment seeds emitted
- consumed hints
- invariants

Do not start coding before this is clear.

### Step 2: Map Semantics To Stages

Decide which facts are emitted in:

- `build.raw`
- `build.resolved`
- `observe.raw`
- `observe.resolved`

General rule:

- build stages create world facts
- observe stages create diagnostics, hint uses, and assessment seeds

Scheduler note:

- if `build.resolved` emits subjects, relations, or supersessions, the loader restarts from `build.raw`
- if `build.resolved` emits only conditions, plan constraints, or gate constraints, the loader keeps iterating `build.resolved` on the resolved world until stable

### Step 3: Model Explicit Assertion Dependencies

For every emitted contribution, decide whether it depends on:

- a subject ID only
- a specific assertion
- one or more parent assertions

Use:

- `SubjectRef.AssertionID`
- `Provenance.Parents`
- contribution-specific assertion metadata

This is mandatory for sound supersession behavior.

### Step 4: Implement The Analyzer

Recommended shape:

1. add a package under `pkg/ext/builtin` or another analyzer package
2. implement `Describe()`
3. implement `Run()` as a stage switch
4. keep each stage helper small and semantic

Start from [`pkg/ext/analyzertemplate`](../pkg/ext/analyzertemplate).

### Step 5: Write Semantic Tests

At minimum, add tests for:

- determinism
- stage behavior
- supersession interaction
- hint consumption
- main semantic invariants

Use [kernel-lemmas.md](kernel-lemmas.md) for kernel-level invariants.

### Step 6: Check For Over-Modeling

Do not add a new kernel concept unless the existing ones cannot express the semantics cleanly.

Prefer:

- arbitrary condition names
- relations plus gates
- supersession
- assessment seeds

before proposing a new kernel type.

## Modeling Heuristics

Use:

- `Relation` for semantic dependency or causality
- `ConditionClaim` for named readiness/health/availability facts
- `GateConstraint` for “cannot proceed until condition C holds”
- `Supersession` for competing assertions about the same subject ID
- `PlanConstraint` for explicit planning facts
- `AssessmentSeed` for local propagated-risk seeds

Do not:

- hide core semantics only in `Body`
- silently merge competing assertions
- encode readiness only as free-text diagnostics when other analyzers or the planner need to consume it

## When Hints Are Needed

If the analyzer depends on information not derivable from the snapshot alone, define a hint kind.

Typical hint cases:

- source bindings
- local artifact bindings
- contracts for unresolved external systems
- explicit assumptions

Advertise the hint in `Describe()` and emit `HintUse` when it affects analysis.

## Future Boundaries

Potential future expansions are tracked in [backlog.md](backlog.md).

Do not implement backlog items unless the task explicitly requires them.
If controller semantics seem to require one, document the need explicitly instead of faking it.

## Completion Checklist

The analyzer is complete when:

- the semantic worksheet is reflected in code
- tests cover the main invariants
- diagnostics are explicit where semantics are incomplete
- hints are documented and consumed explicitly
- no new hidden compatibility or legacy path was introduced
