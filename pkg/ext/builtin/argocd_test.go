package builtin

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

func TestArgoCDApplicationExtensionBuildResolvedDiscoversTargetsAndManagedObjectGates(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "plain", "namespace.yaml"), `
apiVersion: v1
kind: Namespace
metadata:
  name: demo
`)
	writeTestFile(t, filepath.Join(root, "plain", "deployment.yaml"), `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: app
  namespace: demo
spec:
  selector:
    matchLabels:
      app: app
  template:
    metadata:
      labels:
        app: app
    spec:
      containers:
        - name: app
          image: nginx
`)
	writeTestFile(t, filepath.Join(root, "overlay", "kustomization.yaml"), `
resources:
  - configmap.yaml
`)
	writeTestFile(t, filepath.Join(root, "overlay", "configmap.yaml"), `
apiVersion: v1
kind: ConfigMap
metadata:
  name: app-config
  namespace: demo
`)

	app := argoCDApplicationObject([]map[string]any{
		{"repoURL": "https://example.com/platform.git", "path": "plain"},
		{"repoURL": "https://example.com/platform.git", "path": "overlay"},
	})

	hints := []kernel.Hint{{
		Kind: "argocd.repo-binding",
		Payload: map[string]any{
			"repoURL":      "https://example.com/platform.git",
			"artifactRoot": root,
		},
	}}

	buildFragment, err := ArgoCDApplicationExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage:    kernel.SnapshotStageBuildResolved,
		Hints:    hints,
		Subjects: []kernel.Subject{ext.MustObjectSubject(app)},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	targets := ext.TargetsFromSubjects(buildFragment.Subjects)
	if got, want := len(targets), 3; got != want {
		t.Fatalf("targets len = %d, want %d", got, want)
	}
	if !hasConditionClaim(buildFragment.Conditions, app.Key(), kernel.ConditionReady) {
		t.Fatalf("expected application Ready condition in %#v", buildFragment.Conditions)
	}
	if got := len(buildFragment.GateConstraints); got != 0 {
		t.Fatalf("expected no gates before managed objects exist, got %d", got)
	}

	managed := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     "apps",
			Version:   "v1",
			Kind:      "Deployment",
			Namespace: "demo",
			Name:      "app",
		},
		Source: model.SourceRef{
			Path:          filepath.Join(root, "plain", "deployment.yaml"),
			DocumentIndex: 0,
		},
		Origin: model.Origin{
			Renderer:        "yaml",
			RootPath:        root,
			SourceObjectKey: app.Key(),
		},
	}

	gateFragment, err := ArgoCDApplicationExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageBuildResolved,
		Hints: hints,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(app),
			ext.MustObjectSubject(managed),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !hasGateConstraint(gateFragment.GateConstraints, managed.Key(), app.Key(), kernel.ConditionReady) {
		t.Fatalf("expected managed object gate in %#v", gateFragment.GateConstraints)
	}
}

func TestArgoCDApplicationExtensionObserveResolvedReportsMissingBindingAndEscapedPath(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	app := argoCDApplicationObject([]map[string]any{
		{"repoURL": "https://example.com/platform.git", "path": "../escape"},
		{"repoURL": "https://example.com/remote.git", "path": "plain"},
	})

	fragment, err := ArgoCDApplicationExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageObserveResolved,
		Hints: []kernel.Hint{{
			Kind: "argocd.repo-binding",
			Payload: map[string]any{
				"repoURL":      "https://example.com/platform.git",
				"artifactRoot": root,
			},
		}},
		Subjects: []kernel.Subject{ext.MustObjectSubject(app)},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if got, want := len(fragment.Diagnostics), 2; got != want {
		t.Fatalf("Diagnostics len = %d, want %d", got, want)
	}
}

func TestArgoCDApplicationExtensionBuildResolvedAddsProjectReference(t *testing.T) {
	t.Parallel()

	app := argoCDApplicationObject([]map[string]any{
		{"repoURL": "https://example.com/platform.git", "path": "plain"},
	})
	app.Raw["spec"].(map[string]any)["project"] = "platform"

	project := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     "argoproj.io",
			Version:   "v1alpha1",
			Kind:      "AppProject",
			Namespace: "argocd",
			Name:      "platform",
		},
		Source: model.SourceRef{
			Path:          "/repo/argocd/project.yaml",
			DocumentIndex: 0,
		},
		Origin: model.Origin{
			Renderer: "yaml",
			RootPath: "/repo/argocd",
		},
		Raw: map[string]any{
			"apiVersion": "argoproj.io/v1alpha1",
			"kind":       "AppProject",
			"metadata": map[string]any{
				"name":      "platform",
				"namespace": "argocd",
			},
		},
	}

	fragment, err := ArgoCDApplicationExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageBuildResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(project),
			ext.MustObjectSubject(app),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if !hasReasonedEdge(ext.EdgesFromRelations(fragment.Relations), project.Key(), app.Key(), graph.References, "argocd-project") {
		t.Fatalf("expected AppProject reference relation in %#v", fragment.Relations)
	}
}

func TestArgoCDApplicationExtensionObserveResolvedReportsMissingProject(t *testing.T) {
	t.Parallel()

	app := argoCDApplicationObject([]map[string]any{
		{"repoURL": "https://example.com/platform.git", "path": "plain"},
	})
	app.Raw["spec"].(map[string]any)["project"] = "platform"

	fragment, err := ArgoCDApplicationExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageObserveResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(app),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if got, want := len(fragment.Diagnostics), 2; got != want {
		t.Fatalf("Diagnostics len = %d, want %d", got, want)
	}
	foundProjectDiagnostic := false
	for _, item := range fragment.Diagnostics {
		if item.Code == "UnresolvedReference" && item.Details["fieldPath"] == "spec.project" {
			foundProjectDiagnostic = true
			break
		}
	}
	if !foundProjectDiagnostic {
		t.Fatalf("expected missing project diagnostic in %#v", fragment.Diagnostics)
	}
}

func argoCDApplicationObject(sources []map[string]any) model.Object {
	sourceList := make([]any, 0, len(sources))
	for _, item := range sources {
		sourceList = append(sourceList, item)
	}
	return model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     "argoproj.io",
			Version:   "v1alpha1",
			Kind:      "Application",
			Namespace: "argocd",
			Name:      "platform",
		},
		Source: model.SourceRef{
			Path:          "/repo/argocd/applications.yaml",
			DocumentIndex: 0,
		},
		Origin: model.Origin{
			Renderer: "yaml",
			RootPath: "/repo/argocd",
		},
		Raw: map[string]any{
			"apiVersion": "argoproj.io/v1alpha1",
			"kind":       "Application",
			"metadata": map[string]any{
				"name":      "platform",
				"namespace": "argocd",
			},
			"spec": map[string]any{
				"project": "default",
				"destination": map[string]any{
					"namespace": "demo",
					"server":    "https://kubernetes.default.svc",
				},
				"sources": sourceList,
			},
		},
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}
}
