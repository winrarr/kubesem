# Backlog

This file is the single place for future work that is intentionally not implemented yet.

The rule is:

- current model docs describe what exists now
- backlog items describe possible future expansions
- do not half-implement backlog items in current semantics docs

## Kernel And Runtime

### Patch Claims

Potential future kernel expansion for multi-analyzer mutation of the same subject without forcing one analyzer to compute the final subject alone.

Likely shape:

- target subject
- patch payload or patch language
- precedence or composition rule
- conflict diagnostics

This should not be faked today by silently merging unrelated analyzer outputs into one subject assertion.

### Cluster Snapshots

Potential future input model for point-in-time cluster state alongside repo state.

Possible uses:

- reasoning over pre-existing cluster objects
- policies or controllers that depend on live cluster inventory
- richer runtime-aware diagnostics

### Cluster-State Simulation

Potential future layer for simulated controller/runtime progression over repo state plus optional cluster snapshots.

This is separate from today’s static requirement graph.
Do not treat the current planner as a hidden simulation engine.

### Condition State And Proper Wait Semantics

Potential future kernel expansion beyond `ConditionClaim`.

Current model can already express:

- a subject exposes condition `C`
- another subject requires condition `C`

Potential future addition:

- explicit condition truth/state such as `True`, `False`, or `Unknown`

This would be the foundation for richer readiness/wait semantics.
It should remain a separate optional layer, not a rewrite of the current static system.

### Operational Projections Beyond Declared Apply Inputs

Current object projection treats declared objects as plan participants and derived objects as explanatory/runtime projections.

If future work needs operational plans that include:

- expected derived outputs
- wait-only checkpoints
- simulated runtime milestones

then add that as a separate projection model instead of weakening the current declared-object apply plan.

### Parameterized Requirement Predicates

Current `ConditionRef` is only:

- subject
- condition name

If many analyzers later need reusable predicates such as:

- `has secret key token`
- `has config key app.mode`
- `has docker pull secret payload`

then the kernel may eventually need a richer way to reference structured requirements.

Do not preemptively generalize this until repeated analyzer demand is clear.

## Analyzer Library And Reuse

### Shared Helper Library

Potential future standard-library area for reusable analyzer helpers where repeated patterns become clear.

Examples already visible:

- repo/source binding helpers for GitOps analyzers
- common Kubernetes reference validation helpers
- controller-style derived object helpers

Bias:

- prefer shared helpers before new kernel facts
- prefer more analyzers before inventing generic frameworks

### Generated Artifact Binding

Potential future generic support for repositories that analyze checked-in or prebuilt generated manifests while preserving provenance back to the source definition.

Possible uses:

- checked-in `rendered/` directories
- build-step outputs analyzed as an input tree
- controller-oriented source objects such as `HelmRelease` that also have separately generated local manifests

If this is implemented later, keep it generic:

- bind generated manifest trees back to source subjects explicitly
- preserve source-to-artifact provenance in the document
- avoid tool-specific special cases for `HelmRelease`, `rendered/`, or one repo layout

Do not special-case generated artifacts until repeated repo pressure shows a stable generic shape.

## Analyzer Coverage

### Broader Kubernetes Static Validation

Likely future analyzer work:

- more reference extraction beyond PodSpec-centric references
- richer object-shape validation for common Kubernetes patterns
- more controller analyzers to pressure-test the kernel

This should continue before any broad kernel expansion.
