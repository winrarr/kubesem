# AGENTS

This file is for future AI agent runs working in this repository.

## Operating Rule

Keep the project subtractive.

If you add a new abstraction, helper, or document section, also look for the thing it replaces and delete it.
Do not preserve old formats, deprecated paths, compatibility shims, or parallel models.

When a concept changes materially, prefer rewriting the relevant code and documentation to match the new model instead of layering new structure on top of the old structure.
Do not keep historical architecture in place and add another layer around it.
Replace it cleanly.

This repository has no users yet.
Prefer a clean break over carrying stale structure.

After meaningful work, update this file if the work established durable project knowledge.
Do not add turn-by-turn notes or temporary context.

## Project Shape

`kubelens` is a semantic analysis kernel plus CLI for Kubernetes repository analysis.

The core outputs are:

- a normalized rendered object set
- a dependency graph
- an apply plan with phases
- diagnostics

The important product artifact is the structured analysis document, not the terminal formatting.

Built-in analyzers in this repository are deterministic and local by default.
The framework itself is not restricted to offline-only analysis: external analyzers may resolve or fetch additional artifacts if explicitly configured.

The project is not:

- a controller
- an apply engine
- a live-cluster reconciliation loop
- an SSA/kstatus runtime

Do not drift into controller behavior unless explicitly asked.

## Core Kernel

The shared kernel should stay small.

The main types are:

- `kernel.Hint`
- `kernel.Subject`
- `kernel.Relation`
- `kernel.ConditionClaim`
- `kernel.Supersession`
- `kernel.PlanConstraint`
- `kernel.GateConstraint`
- `kernel.Fragment`
- `kernel.Snapshot`

The analyzer boundary is:

- `ext.Analyzer`
- `Run(ctx, snapshot, options) -> kernel.Fragment`

Internally, analyzers may do whatever they need.
At the boundary, they should publish deterministic fragments into the shared world.

Analyzer-specific object identity helpers do not belong in shared model/kernel packages.
If a predicate only exists to recognize objects for a particular analyzer or family of analyzers, keep it next to those analyzers or in an analyzer-scoped helper package.

Do not reintroduce fixed extension buckets such as discovery/materialization/derivation/semantics as core interfaces.

## Scheduler

The loader scheduler is explicit:

1. `build.raw` fixpoint
2. resolution
3. `build.resolved`
4. if step 3 adds subjects, relations, or supersessions, restart from step 1
5. if step 3 adds only conditions, plan constraints, or gate constraints, keep iterating `build.resolved`
6. `observe.raw`
7. `observe.resolved`

Build stages are for world facts:

- subjects
- relations
- conditions
- supersessions
- plan constraints
- gate constraints

Not all build facts have the same scheduler impact:

- subjects / relations / supersessions can reopen raw discovery and resolution
- conditions / plan constraints / gate constraints stay in the resolved-world build fixpoint

Observe stages are for:

- diagnostics
- hint uses
- assessment seeds

Do not collapse these stages back into one implicit pass.

## World Semantics

There are two views of the world:

- raw world: all emitted assertions
- resolved world: active assertions after explicit supersession

Both matter.

The raw world is for explanation.
The resolved world is for operational projections such as planning, graphing, and assessment propagation.

Do not hide superseded assertions from the raw analysis view.
User-facing subject explanations should show:

- all assertions for a subject ID
- which assertions are active
- which assertions supersede or are superseded
- the supersession reason

Condition claims and gate constraints follow the same raw-vs-resolved rule.
If they depend on a superseded assertion, they must not survive into the resolved operational world.

## Facts And Assessments

Keep facts separate from propagated semantics.

Facts are intrinsic and non-propagating, for example:

- subject identity
- assertion identity
- object presence
- source path
- renderer origin
- provenance links
- raw manifest fields

Static validation should only treat manifest content as authoritative when that content is actually declared in the repo.
For example, missing `Secret` or `ConfigMap` keys may be diagnosed against declared objects, but controller-derived objects should remain unknown unless an analyzer can materialize their content concretely.

Assessments are propagated conclusions, for example:

- runtime dependence
- ambiguity
- missing prerequisites
- cycle membership
- tentative ordering

`model.Object` should remain a facts-only normalized manifest shape.
Assessment state belongs in `model.Assessment`, not on objects.

## Propagation Model

Use monotone propagation over a finite domain.

Current direction:

- powerset lattice of risk tags
- union as join
- worklist/fixpoint propagation
- structured evidence for explanation

Do not use monads as the semantic core.
They may structure implementation code, but they are not the right abstraction for joins and fixpoints.

## Hints

Hints are generic documents with:

- `kind`
- optional `targets`
- arbitrary structured `payload`
- optional `metadata`

Hint semantics belong to analyzers.
The framework owns:

- loading
- path normalization
- deterministic ordering
- hint advertisement
- hint-usage tracking
- diagnostics for unused hints

Do not reintroduce legacy hint shapes such as `values`.

## Outputs And Projections

The generic world is the source of truth.
Kubernetes-object views are projections.

Keep these distinctions clear:

- `subjects` / `relations` / `supersessions` / `planConstraints` are generic kernel data
- `objects` / `edges` / object-centric CLI views are projections
- assessments are subject-based
- plans are subject-based, with Kubernetes object views as projections

Machine-readable output should preserve the full generic world.
Human-readable output may default to Kubernetes-centric projections where that reduces noise, but the generic subject-first view must always remain available.

Condition names are open.
The shared constants like `Ready` and `Healthy` are conveniences, not a closed enum.

Do not invent missing reference identity fields in analyzers.
If a source field omits version or namespace, prefer an honest partial reference match over fabricating an exact object ID.
If effective namespace depends on external controller configuration, prefer analyzer hints over guessing.

## Configuration And External Analyzers

CLI composition is explicit through `--config`.
Do not add implicit analyzer discovery unless explicitly requested.

External analyzers should share the same semantic contract as built-in analyzers.
Change that contract directly when needed; do not layer version-negotiation machinery on top.

Keeping analyzers in `pkg/ext/builtin` is still the intended way to prototype analyzer interactions locally.
External analyzers are for packaging and independent execution, not a requirement for analyzer independence.

Kustomize materialization should mirror controller-friendly repo layouts.
Use `LoadRestrictionsNone` in the renderer instead of assuming all patch and resource files stay below the overlay root.

## Documentation Policy

Keep docs current and concise.

If a document mostly describes an old design, rewrite it or delete it.
Do not keep historical architecture notes unless they still help explain the current model.

The main documents to keep aligned are:

- `README.md`
- `docs/backlog.md`
- `docs/analyzer-semantics.md`
- `docs/semantic-assessment-model.md`
- `docs/kernel-lemmas.md`
- `docs/analyzer-authoring.md`
- `docs/ai-analyzer-brief.md`
- `AGENTS.md`

## Testing

When semantics change:

- update focused unit tests
- update fixture-backed golden tests when output contracts change
- run `go test ./...`

Prefer tests that lock down semantic behavior, not just implementation details.

## Package Map

- `pkg/kernel`: generic semantic world types
- `pkg/ext`: analyzer interfaces, registry, generic/Kubernetes projections, external-analyzer wrapper
- `pkg/ext/analyzertemplate`: copyable analyzer skeleton and tests
- `pkg/ext/builtin`: built-in analyzers and controller-owned materializers; controller-specific post-render semantics such as Flux `postBuild` substitution belong here
- `pkg/load`: analyzer orchestration, world resolution, result/document building
- `pkg/model`: normalized object types and assessment domain
- `pkg/render`: shared generic rendering helpers; do not move controller-specific post-render behavior here
- `pkg/refs`: native Kubernetes reference extraction
- `pkg/graph`: object-edge projection and finalization
- `pkg/plan`: phase planning over the resolved world
- `pkg/diag`: diagnostics
- `pkg/config`: CLI analyzer config loading
- `pkg/analyzerprotocol`: stdin/stdout contract for external analyzers
- `cmd/kubelens`: CLI

## Immediate Design Bias

If you have to choose, prefer:

- one current model over compatibility layers
- generic kernel concepts over controller-specific core concepts
- explicit supersession over silent merging
- explanation-preserving raw views over overly simplified operational views
- deletion over accumulation

Future work belongs in `docs/backlog.md`.
Do not keep separate future-work lists in current-model documents.
