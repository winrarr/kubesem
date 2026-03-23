# Semantic Assessment Model

## Purpose

This document defines the semantic model used for propagated analysis state in `kubelens`.

The core separation is:

- facts
- assessments

Facts describe what exists.
Assessments describe what can be concluded after analysis.

## Facts

Facts are intrinsic and non-propagating.

Examples:

- subject identity
- assertion identity
- object identity
- object presence
- source path
- renderer origin
- provenance links
- raw manifest data
- relation kind

Facts belong on kernel subjects, relations, and normalized object projections.

Condition claims and gate constraints are facts too.
They may influence planning and diagnostics, but they are not themselves assessment state.

## Assessments

Assessments are propagated semantic conclusions attached to subject IDs.

Examples:

- runtime dependence
- ambiguity
- missing prerequisites
- cycle membership
- tentative ordering

Assessments do not change what a subject is.
They describe the state of knowledge about that subject in the analyzed world.

## Domain

The semantic core is a finite set of risk tags plus derived presentation flags.

Recommended shape:

- risk tags are the primary domain
- certainty is a projection from risk tags
- evidence records explain why tags are present

Current risk-tag style includes concerns such as:

- `conditional-input`
- `runtime-state`
- `ambiguous-reference`
- `missing-namespace`
- `missing-crd`
- `cycle-member`
- `unsatisfied-prerequisite`

The domain is intentionally simple:

- finite
- monotone
- easy to extend

## Lattice And Propagation

The analysis uses a powerset lattice of risk tags.

That means:

- order: subset
- join: set union

Propagation is monotone:

- start from local facts, diagnostics, and analyzer seeds
- propagate tags across relations according to typed transfer rules
- union incoming tags into the destination
- iterate until no subject changes

This gives a clean fixpoint model.

## Evidence

Assessments should remain explainable.

Evidence should be structured rather than collapsed into opaque strings.
Useful evidence can answer:

- why a tag was seeded locally
- which relation propagated it
- which upstream subject contributed it
- which diagnostic or analyzer rule introduced it

For kernel-level invariants around propagation and resolution, see [kernel-lemmas.md](kernel-lemmas.md).

The implementation does not need symbolic proof algebra.
A compact evidence DAG or similarly structured explanation format is enough.

## Certainty

`Certainty` is not the semantic core.
It is a user-facing summary derived from assessments.

Typical projection shape:

- no relevant risk tags -> `Certain`
- conditional-only tags -> `Conditional`
- runtime-state tags -> `RuntimeDependent`
- unresolved structural ambiguity -> `Unknown`

The exact mapping can evolve, but the direction should remain:

- assessments first
- certainty second

## Supersession Interaction

Assessments are computed from the resolved world, not from every raw assertion blindly.

If an assertion is superseded, assertion-specific contributions tied to that assertion must not survive into the resolved assessment state.

That rule applies to:

- relation-driven propagation
- diagnostics
- analyzer assessment seeds

Raw assertions still remain visible for explanation.

## Design Bias

Prefer:

- explicit facts
- explicit joins
- explicit transfer rules
- explicit evidence

Avoid:

- storing semantic conclusions directly on facts-only object types
- ad hoc certainty propagation
- hidden mutation inside renderers
- parallel semantic models for the same concept
