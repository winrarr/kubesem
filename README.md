# kubelens

`kubelens` is a semantic analysis framework and CLI for Kubernetes repositories.

## What It Does

The analyzer produces:

- a normalized rendered object set
- a dependency graph
- an apply plan with phases
- diagnostics

The important output is the structured analysis document.
CLI text is a projection of that document.

## Core Model

The framework is built around a small generic kernel:

- hints
- subjects
- relations
- condition claims
- supersessions
- plan constraints
- gate constraints
- fragments
- snapshots

Analyzers read a `Snapshot` and emit a `Fragment`.
The loader runs an explicit scheduler:

- `build.raw`
- resolution
- `build.resolved`
- `observe.raw`
- `observe.resolved`

and then builds graph, plan, assessment, and diagnostic projections.

There are two world views:

- raw world: every emitted assertion
- resolved world: active assertions used for operational semantics

Both are important.
The raw world is for explanation.
The resolved world is for planning, propagation, and Kubernetes-centric projections.

## CLI

```bash
kubelens analyze <path> --output json|yaml|text [--hints file] [--config file]
kubelens render <path> --output json|yaml [--hints file] [--config file]
kubelens graph <path> --output json|dot|mermaid [--view subject|object] [--hints file] [--config file]
kubelens plan <path> --output json|text [--hints file] [--config file]
kubelens diagnose <path> --output json|text [--hints file] [--config file]
kubelens explain subject <path> <subject-id> --output json|yaml|text [--hints file] [--config file]
kubelens explain object <path> <object-key> --output json|yaml|text [--hints file] [--config file]
kubelens explain relation <path> <from-subject-id> <to-subject-id> --output json|yaml|text [--hints file] [--config file]
kubelens explain edge <path> <from-key> <to-key> --output json|yaml|text [--hints file] [--config file]
kubelens impact <path> <subject-id> --output json|yaml|text [--hints file] [--config file]
kubelens hints --output json|yaml|text [--config file]
```

## Built-In Analyzers

This repository currently includes built-in analyzers for:

- filesystem target discovery
- plain YAML materialization
- Kustomize materialization
- Helm materialization
- native Kubernetes dependency semantics
- Flux `Kustomization` path/ordering semantics
- Argo CD `Application` repo-bound source discovery and managed-object gating
- a narrow ESO `ExternalSecret -> Secret` example
- cert-manager `Certificate -> Secret` issuance semantics
- Kubernetes object supersession resolution

Built-ins are deterministic and local by default.
The framework itself can also compose external analyzers through `--config`.

## Hints And External Analyzers

Hints are generic analyzer-owned documents with:

- `kind`
- optional `targets`
- arbitrary structured `payload`
- optional `metadata`

Hint files must use `payload`.

External analyzers are configured explicitly:

```yaml
includeBuiltins: true
externalAnalyzers:
  - command:
      - /path/to/analyzer-binary
      - --flag
```

External analyzers speak the stdin/stdout contract in `pkg/analyzerprotocol`.

## Package Layout

- `pkg/kernel`: generic world types
- `pkg/ext`: analyzer interfaces, registry, projections, external-analyzer wrapper
- `pkg/ext/analyzertemplate`: copyable analyzer skeleton and tests
- `pkg/ext/builtin`: built-in analyzers
- `pkg/load`: orchestration, resolution, result/document building
- `pkg/model`: normalized objects and assessments
- `pkg/render`: shared render helpers
- `pkg/refs`: native Kubernetes reference extraction
- `pkg/graph`: object-edge projection
- `pkg/plan`: phase planning
- `pkg/diag`: diagnostics
- `pkg/config`: CLI analyzer config loading
- `pkg/analyzerprotocol`: external-analyzer protocol
- `cmd/kubelens`: CLI

## Design Notes

- [docs/backlog.md](docs/backlog.md)
- [docs/analyzer-semantics.md](docs/analyzer-semantics.md)
- [docs/semantic-assessment-model.md](docs/semantic-assessment-model.md)
- [docs/kernel-lemmas.md](docs/kernel-lemmas.md)
- [docs/analyzer-authoring.md](docs/analyzer-authoring.md)
- [docs/ai-analyzer-brief.md](docs/ai-analyzer-brief.md)
