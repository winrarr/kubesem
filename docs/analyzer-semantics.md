# Analyzer Semantics

This document defines the semantic contract that analyzers speak in `kubelens`.

An analyzer is a deterministic function:

- `Run(ctx, snapshot, options) -> fragment`

The kernel owns:

- the shared fact language
- the scheduler
- merge rules
- supersession resolution
- assessment propagation
- planning and projections

Analyzers may compute however they want internally.
At the boundary, they publish facts into the shared kernel.

## Scheduler

Analyzer execution is explicit and stage-based.

The stages are:

1. `build.raw`
2. `build.resolved`
3. `observe.raw`
4. `observe.resolved`

### `build.raw`

Input:

- the current raw world

Allowed purpose:

- add world-building facts

The kernel keeps rerunning `build.raw` until no analyzer adds any new:

- `Subject`
- `Relation`
- `ConditionClaim`
- `Supersession`
- `PlanConstraint`
- `GateConstraint`

### Resolution

After `build.raw` reaches a fixpoint, the kernel resolves the raw world into the resolved world by applying explicit `Supersession` facts.

Resolution:

- keeps all raw assertions for explanation
- chooses the active assertions used by operational semantics
- removes contributions that depend on superseded assertions

### `build.resolved`

Input:

- the current resolved world

Allowed purpose:

- add more world-building facts that only make sense after resolution

If any analyzer adds new world-building facts during `build.resolved`, those facts are merged back into the raw world and the kernel returns to `build.raw`.

So the full build scheduler is:

1. raw fixpoint
2. resolution
3. resolved build pass
4. if anything changed, repeat from step 1

This continues until both the raw build and resolved build stages are stable.

### `observe.raw`

Input:

- the final raw world

Allowed purpose:

- emit observation facts:
  - `Diagnostic`
  - `HintUse`
  - `AssessmentSeed`

This stage is for explanation over all assertions, including superseded ones.

### `observe.resolved`

Input:

- the final resolved world

Allowed purpose:

- emit observation facts:
  - `Diagnostic`
  - `HintUse`
  - `AssessmentSeed`

This stage is for operational conclusions over active assertions only.

## Termination Contract

The scheduler is only guaranteed to terminate if analyzers are finite-grounded.

That means an analyzer must emit facts from a bounded space determined by:

- the input path
- supplied hints
- finite local files or fetched artifacts
- already-known facts in the snapshot

An analyzer must not generate an unbounded stream of fresh IDs from repeated runs.

## Kernel Facts

The shared kernel facts are:

- `Subject`
- `Relation`
- `ConditionClaim`
- `Supersession`
- `PlanConstraint`
- `GateConstraint`

Everything else is either:

- observation output
- a projection
- or analyzer-local implementation detail

## Subject

A `Subject` is an analyzable entity.

Examples:

- `analysis.target.path`
- `k8s.object`
- any future analyzer-defined kind

A subject has:

- `id`: entity identity
- `assertionId`: identity of one specific claim about that entity

Multiple assertions may exist for the same subject ID.

That is useful.
It can mean:

- intentional overlap
- competing models
- derived vs declared forms
- duplicated or suspicious assertions

## Relation

A `Relation` connects two subjects:

- `from`
- `to`
- `kind`

Relations are analyzer-defined semantic facts.
Their body is an analyzer-defined declarative payload.

The kernel only interprets body fields that are explicitly standardized.

Well-known standardized relation-body fields are:

- `reasonCode`
- `explanation`
- `certainty`
- `sourceFieldPath`
- `contributor`
- `planDependency`

Everything else in `Relation.Body` is analyzer-defined data.

## ConditionClaim

A `ConditionClaim` says:

- subject `S` exposes condition `C`

Condition names are arbitrary strings.

The kernel does not restrict the set of legal condition names.
Analyzers may define their own condition vocabulary when needed.

The shared library provides a few well-known constants only for convenience:

- `kernel.ConditionReady`
- `kernel.ConditionHealthy`
- `kernel.ConditionAvailable`
- `kernel.ConditionSucceeded`

Those are not a closed enum.
They are just common names that analyzers can reuse.

Use a new condition name whenever the semantics need it.

## Supersession

A `Supersession` says:

- for subject ID `S`
- winner assertion `A`
- loser assertion `B`

The loser is not deleted from analysis.
It remains visible in the raw world.

The loser is removed only from the resolved operational view.

That matters because:

- users should be able to see that the subject was asserted for multiple reasons
- planners and propagators should not double-count incompatible assertions

Built-in resolution rule:

- declared `k8s.object` assertions supersede derived `k8s.object` assertions with the same subject ID

## PlanConstraint

A `PlanConstraint` is a generic planning fact.

Current built-in kinds:

- `Before`
- `MinPhase`
- `Exclude`
- `SamePhase`

These are generic kernel facts, not Kubernetes-only concepts.

## GateConstraint

A `GateConstraint` says:

- subject `S` is blocked on one or more `ConditionRef`s

Each required condition points at:

- a subject
- a condition name on that subject

This is intentionally separate from relations.

Relations say:

- subjects are connected

Gates say:

- one subject cannot proceed until another subject satisfies a named condition

Today the planner uses gates conservatively:

- each required condition subject is treated as an ordering prerequisite for the gated subject

That is a phase approximation.
It does not yet model full readiness or wait semantics.

## Raw World And Resolved World

The raw world keeps all assertions and all raw contributions.

Use the raw world when you need to answer:

- why does this subject exist
- which analyzers asserted it
- how many competing assertions exist
- what was superseded

The resolved world keeps only the active operational facts.

Use the resolved world when you need to answer:

- what participates in planning
- what participates in assessment propagation
- what the object and edge projections should contain

Both views are first-class.

## Assertion-Scoped Invalidation

If an assertion is superseded, contributions that depended on it must not survive into the resolved operational semantics.

That rule applies to:

- `Relation`
- `ConditionClaim`
- `PlanConstraint`
- `GateConstraint`
- `Diagnostic`
- `AssessmentSeed`

The dependency can be expressed through:

- assertion-specific `SubjectRef`s
- `Provenance.Parents`
- contribution-specific assertion metadata

This is necessary to avoid stale facts such as:

- a runtime-derived Secret tainting a declared Secret after supersession
- a gate surviving after its prerequisite assertion was superseded

## What The Current Model Can Already Express

The current kernel can already model a large amount of controller behavior without new kernel types.

It can express:

- possible targets of a controller rule
- mutation or generation intent as relations
- uncertainty and diagnostics
- hypothetical derived assertions when the target set and result are statically knowable

That means a controller analyzer can already:

- identify possible mutation targets
- emit "may affect" relations
- emit uncertainty diagnostics
- emit derived hypothetical assertions when the target selection and patch result are fully static

This is enough for many static approximations of systems like:

- Flux
- ESO
- cert-manager
- Argo CD
- some Kyverno rules
- some Crossplane compositions

## Where The Current Model Stops Being Enough

Two future kernel expansions are likely.

### Patch Claims

Patch claims are not implemented yet.

They are the future answer when multiple analyzers need to independently contribute changes to the same subject without one analyzer computing the final subject alone.

The likely shape is:

- target subject
- patch language or patch payload
- precedence or composition rule
- conflict diagnostics

Do not fake this by silently merging unrelated analyzer outputs into one subject claim.

### Cluster Snapshots And Simulation

A cluster snapshot model is not implemented yet.

The idea is:

- model a point-in-time cluster state as additional kernel subjects or a parallel world input
- let analyzers reason over repo state plus cluster state together

That would help with runtime-driven controllers and policies such as:

- Kyverno `mutateExisting`
- KEDA scale targets
- Karpenter node claims
- other controllers whose semantics depend on pre-existing cluster objects

A full cluster-state simulation is a larger future investigation.

It should be treated as an expansion of the current kernel, not a separate replacement architecture.

## Built-In Analyzers

The default registry currently includes:

- `builtin.filesystem`
- `yaml`
- `kustomize`
- `helm`
- `builtin.corek8s`
- `builtin.flux-kustomization`
- `builtin.eso`
- `builtin.k8s-resolution`

These analyzers are examples of what the kernel can express.
They are not the full ontology of the framework.

## Authoring Rule

When writing a new analyzer:

- use the smallest kernel facts that accurately express the semantics
- prefer explicit relations, conditions, gates, and supersessions over opaque subject metadata
- keep condition names open
- make assertion dependencies explicit
- do not rely on hidden merge behavior

For authoring guidance and templates, see:

- [analyzer-authoring.md](analyzer-authoring.md)
- [kernel-lemmas.md](kernel-lemmas.md)
