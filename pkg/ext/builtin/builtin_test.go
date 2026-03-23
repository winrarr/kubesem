package builtin

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

func TestFilesystemDiscoveryFindsRenderableTargets(t *testing.T) {
	t.Parallel()

	root := fixturePath(t, "flux")
	fragment, err := FilesystemDiscovery{}.Run(context.Background(), kernel.Snapshot{
		InputPath: root,
		RepoRoot:  root,
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(fragment.Diagnostics) != 0 {
		t.Fatalf("expected no diagnostics, got %#v", fragment.Diagnostics)
	}

	targets := ext.TargetsFromSubjects(fragment.Subjects)
	targetSet := map[string]struct{}{}
	for _, target := range targets {
		targetSet[target.Locator+"|"+target.PreferredMaterializer] = struct{}{}
	}

	for _, want := range []string{
		filepath.Join(root, "flux-system", "kustomizations.yaml") + "|yaml",
		filepath.Join(root, "apps") + "|kustomize",
		filepath.Join(root, "infra") + "|kustomize",
	} {
		if _, ok := targetSet[want]; !ok {
			t.Fatalf("missing target %q in %#v", want, targets)
		}
	}
}

func TestFluxKustomizationExtensionDiscoversTargetsAndEdges(t *testing.T) {
	t.Parallel()

	infra := fluxObject("infra", "./infra", nil)
	apps := fluxObject("apps", "./apps", []map[string]string{{"name": "infra"}})

	fragment, err := FluxKustomizationExtension{}.Run(context.Background(), kernel.Snapshot{
		InputPath: "/repo",
		RepoRoot:  "/repo",
		Hints: []kernel.Hint{{
			Kind: "flux.source-binding",
			Payload: map[string]any{
				"sourceKey":    "source.toolkit.fluxcd.io/v1/GitRepository/flux-system/platform",
				"artifactRoot": "/repo",
			},
		}},
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(infra),
			ext.MustObjectSubject(apps),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(fragment.Diagnostics) != 0 {
		t.Fatalf("expected no diagnostics, got %#v", fragment.Diagnostics)
	}

	targets := ext.TargetsFromSubjects(fragment.Subjects)
	if len(targets) != 2 {
		t.Fatalf("expected 2 targets, got %d", len(targets))
	}

	edges := ext.EdgesFromRelations(fragment.Relations)
	if len(edges) != 1 {
		t.Fatalf("expected 1 edge, got %d", len(edges))
	}
	edge := edges[0]
	if edge.Kind != graph.ApplyBefore || edge.ReasonCode != "flux-depends-on" {
		t.Fatalf("unexpected edge %#v", edge)
	}
	if edge.From != infra.Key() || edge.To != apps.Key() {
		t.Fatalf("unexpected edge endpoints %#v", edge)
	}
	if len(fragment.HintUses) != 2 {
		t.Fatalf("expected 2 hint uses, got %d", len(fragment.HintUses))
	}
}

func TestFluxKustomizationExtensionReportsUnboundSource(t *testing.T) {
	t.Parallel()

	infra := fluxObject("infra", "./infra", nil)
	fragment, err := FluxKustomizationExtension{}.Run(context.Background(), kernel.Snapshot{
		InputPath: "/repo/flux-system/kustomizations.yaml",
		RepoRoot:  "/repo",
		Subjects:  []kernel.Subject{ext.MustObjectSubject(infra)},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(ext.TargetsFromSubjects(fragment.Subjects)) != 0 {
		t.Fatalf("expected no targets without source binding, got %#v", fragment.Subjects)
	}
	if len(fragment.Diagnostics) != 1 || fragment.Diagnostics[0].Code != diag.CodeUnresolvedSource {
		t.Fatalf("expected unresolved source diagnostic, got %#v", fragment.Diagnostics)
	}
}

func TestFluxHintSpecs(t *testing.T) {
	t.Parallel()

	specs := FluxKustomizationExtension{}.Describe().HintSpecs
	if len(specs) != 1 {
		t.Fatalf("HintSpecs len = %d, want 1", len(specs))
	}
	if got, want := specs[0].Kind, "flux.source-binding"; got != want {
		t.Fatalf("HintSpecs[0].Kind = %q, want %q", got, want)
	}
	if len(specs[0].PayloadFields) != 2 {
		t.Fatalf("PayloadFields len = %d, want 2", len(specs[0].PayloadFields))
	}
}

func TestFluxKustomizationExtensionContributesManagedObjectEdges(t *testing.T) {
	t.Parallel()

	infra := fluxObject("infra", "./infra", nil)
	apps := fluxObject("apps", "./apps", []map[string]string{{"name": "infra"}})
	infraObject := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Version:   "v1",
			Kind:      "ConfigMap",
			Namespace: "apps",
			Name:      "infra",
		},
		Origin: model.Origin{
			Renderer:        "kustomize",
			RootPath:        "/repo/infra",
			SourceObjectKey: infra.Key(),
		},
	}
	appObject := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     "apps",
			Version:   "v1",
			Kind:      "Deployment",
			Namespace: "apps",
			Name:      "app",
		},
		Origin: model.Origin{
			Renderer:        "kustomize",
			RootPath:        "/repo/apps",
			SourceObjectKey: apps.Key(),
		},
	}

	fragment, err := FluxKustomizationExtension{}.Run(context.Background(), kernel.Snapshot{
		InputPath: "/repo/flux-system/kustomizations.yaml",
		RepoRoot:  "/repo",
		Hints: []kernel.Hint{{
			Kind: "flux.source-binding",
			Payload: map[string]any{
				"sourceKey":    "source.toolkit.fluxcd.io/v1/GitRepository/flux-system/platform",
				"artifactRoot": "/repo",
			},
		}},
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(infra),
			ext.MustObjectSubject(apps),
			ext.MustObjectSubject(infraObject),
			ext.MustObjectSubject(appObject),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if !hasReasonedEdge(ext.EdgesFromRelations(fragment.Relations), infraObject.Key(), appObject.Key(), graph.ApplyBefore, "flux-managed-dependency") {
		t.Fatalf("expected managed object edge in %#v", fragment.Relations)
	}
}

func TestKubernetesObjectResolutionSupersedesDerivedAssertion(t *testing.T) {
	t.Parallel()

	declared := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Version:   "v1",
			Kind:      "Secret",
			Namespace: "demo",
			Name:      "app-secret",
		},
		Source: model.SourceRef{
			Path:          "/repo/app.yaml",
			DocumentIndex: 0,
		},
		Origin: model.Origin{
			Renderer: "yaml",
		},
	}
	derived := model.Object{
		Presence: model.PresenceDerived,
		ID:       declared.ID,
		Source: model.SourceRef{
			Path:          "/repo/external-secret.yaml",
			DocumentIndex: 0,
		},
		Origin: model.Origin{
			Renderer:        "eso",
			SourceObjectKey: "external-secrets.io/v1beta1/ExternalSecret/demo/app-secret",
		},
	}

	fragment, err := KubernetesObjectResolution{}.Run(context.Background(), kernel.Snapshot{
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(declared),
			ext.MustObjectSubject(derived),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(fragment.Supersessions) != 1 {
		t.Fatalf("Supersessions len = %d, want 1", len(fragment.Supersessions))
	}
	item := fragment.Supersessions[0]
	if got, want := item.SubjectID, declared.Key(); got != want {
		t.Fatalf("SubjectID = %q, want %q", got, want)
	}
	if got, want := item.ReasonCode, "declared-supersedes-derived"; got != want {
		t.Fatalf("ReasonCode = %q, want %q", got, want)
	}
}

func fixturePath(t *testing.T, parts ...string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	all := append([]string{filepath.Dir(file), "..", "..", "..", "fixtures"}, parts...)
	return filepath.Join(all...)
}

func fluxObject(name, path string, dependsOn []map[string]string) model.Object {
	depEntries := make([]any, 0, len(dependsOn))
	for _, dep := range dependsOn {
		entry := map[string]any{
			"name": dep["name"],
		}
		if dep["namespace"] != "" {
			entry["namespace"] = dep["namespace"]
		}
		depEntries = append(depEntries, entry)
	}

	return model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     "kustomize.toolkit.fluxcd.io",
			Version:   "v1",
			Kind:      "Kustomization",
			Namespace: "flux-system",
			Name:      name,
		},
		Source: model.SourceRef{
			Path:          "/repo/flux-system/kustomizations.yaml",
			DocumentIndex: 0,
		},
		Origin: model.Origin{
			Renderer: "yaml",
			RootPath: "/repo/flux-system",
		},
		Raw: map[string]any{
			"apiVersion": "kustomize.toolkit.fluxcd.io/v1",
			"kind":       "Kustomization",
			"metadata": map[string]any{
				"name":      name,
				"namespace": "flux-system",
			},
			"spec": map[string]any{
				"path": path,
				"sourceRef": map[string]any{
					"kind": "GitRepository",
					"name": "platform",
				},
				"dependsOn": depEntries,
			},
		},
	}
}

func hasReasonedEdge(edges []graph.Edge, from, to string, kind graph.EdgeKind, reason string) bool {
	for _, edge := range edges {
		if edge.From == from && edge.To == to && edge.Kind == kind && edge.ReasonCode == reason {
			return true
		}
	}
	return false
}
