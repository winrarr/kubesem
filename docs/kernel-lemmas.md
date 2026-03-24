# Kernel Lemmas

This document records the kernel invariants that should remain true as the project evolves.

## 1. Build Termination Under Finite-Grounded Analyzers

Assume every analyzer is finite-grounded.

Then the build scheduler:

- `build.raw`
- resolution
- `build.resolved`

reaches a fixpoint after finitely many iterations.

`build.resolved` may itself have a local fixpoint for resolved-only facts such as:

- conditions
- plan constraints
- gate constraints

Finite-grounded means an analyzer emits facts from a bounded space determined by:

- input paths
- supplied hints
- finite local files or fetched artifacts
- already-known facts in the snapshot

## 2. Resolved Uniqueness

For any subject ID, the resolved world contains at most one active assertion.

If multiple assertions remain active for the same subject ID with no explicit supersession:

- the kernel emits a conflict diagnostic
- one active assertion is selected deterministically for operational projections

## 3. Supersession Safety

If a contribution depends on a superseded assertion, that contribution does not survive into the resolved operational world.

This applies to:

- relations
- conditions
- plan constraints
- gate constraints
- diagnostics
- assessment seeds

## 4. Assessment Monotonicity

On a fixed resolved world, assessment propagation is monotone.

Let `Tags(S)` be the effective risk-tag set for subject `S`.

During propagation:

- `Tags(S)` only grows
- no propagated step removes a tag

The assessment fixpoint is therefore well-defined over the finite tag domain.

## 5. Tag-Specific Transfer

Assessment propagation is defined per tag and per transfer rule.

For a tag `T`, relation kind `K`, and active relation `A -K-> B`:

- if the transfer rule for `(T, K)` permits propagation
- and `T ∈ Tags(A)`

then `T ∈ Tags(B)` at fixpoint.

This lemma should be tested one transfer rule at a time.

## 6. Planner Soundness For Hard Constraints

When the resolved plan graph is acyclic, the computed phases satisfy:

- `Before`
- `SamePhase`
- `MinPhase`
- gate-derived ordering
- relation-derived plan ordering

## 7. Projection Faithfulness

The Kubernetes object and edge projections are faithful views of the resolved generic world.

Specifically:

- each projected object comes from an active `k8s.object` subject
- each projected edge comes from a relation whose kind maps into an object-edge kind

## Testing Rule

Each lemma should be backed by focused tests or property-style tests when practical.

Only keep lemmas here that constrain real observable behavior.
