package builtin

import (
	"context"
	"testing"

	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

func TestESOExtensionBuildResolvedAddsStoreAndReadySemantics(t *testing.T) {
	t.Parallel()

	store := esoStoreObject("SecretStore", "team-store")
	externalSecret := esoExternalSecretObject("app-secret", "team-store")

	fragment, err := ESOExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageBuildResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(store),
			ext.MustObjectSubject(externalSecret),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if !hasConditionClaim(fragment.Conditions, store.Key(), kernel.ConditionReady) {
		t.Fatalf("expected store Ready condition in %#v", fragment.Conditions)
	}
	if !hasConditionClaim(fragment.Conditions, externalSecret.Key(), kernel.ConditionReady) {
		t.Fatalf("expected external secret Ready condition in %#v", fragment.Conditions)
	}

	objects := ext.ObjectsFromSubjects(fragment.Subjects)
	if got, want := len(objects), 1; got != want {
		t.Fatalf("derived objects len = %d, want %d", got, want)
	}
	derivedSecret := objects[0]
	edges := ext.EdgesFromRelations(fragment.Relations)
	if !hasReasonedEdge(edges, store.Key(), externalSecret.Key(), graph.WaitFor, "eso-secret-store") {
		t.Fatalf("expected store wait edge in %#v", fragment.Relations)
	}
	if !hasReasonedEdge(edges, externalSecret.Key(), derivedSecret.Key(), graph.ApplyBefore, "external-secret-target") {
		t.Fatalf("expected external secret target edge in %#v", fragment.Relations)
	}
	if !hasGateConstraint(fragment.GateConstraints, externalSecret.Key(), store.Key(), kernel.ConditionReady) {
		t.Fatalf("expected store ready gate in %#v", fragment.GateConstraints)
	}
	if !hasGateConstraint(fragment.GateConstraints, derivedSecret.Key(), externalSecret.Key(), kernel.ConditionReady) {
		t.Fatalf("expected external secret ready gate in %#v", fragment.GateConstraints)
	}
}

func TestESOExtensionObserveResolvedReportsMissingStoreAndSeedsRuntimeState(t *testing.T) {
	t.Parallel()

	externalSecret := esoExternalSecretObject("app-secret", "missing-store")

	fragment, err := ESOExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageObserveResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(externalSecret),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if got, want := len(fragment.Diagnostics), 1; got != want {
		t.Fatalf("diagnostics len = %d, want %d", got, want)
	}
	if got, want := fragment.Diagnostics[0].Code, "UnresolvedReference"; got != want {
		t.Fatalf("diagnostic code = %q, want %q", got, want)
	}
	if got, want := len(fragment.AssessmentSeeds), 1; got != want {
		t.Fatalf("assessment seeds len = %d, want %d", got, want)
	}
	if got, want := fragment.AssessmentSeeds[0].SubjectID, "core/v1/Secret/demo/app-secret"; got != want {
		t.Fatalf("assessment seed subject = %q, want %q", got, want)
	}
}

func TestESOExtensionAddsTemplateSourceRelationsAndDiagnostics(t *testing.T) {
	t.Parallel()

	configMap := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Version:   "v1",
			Kind:      "ConfigMap",
			Namespace: "demo",
			Name:      "template-vars",
		},
		Raw: map[string]any{
			"apiVersion": "v1",
			"kind":       "ConfigMap",
			"metadata": map[string]any{
				"name":      "template-vars",
				"namespace": "demo",
			},
		},
	}
	externalSecret := esoExternalSecretObject("app-secret", "team-store")
	externalSecret.Raw["spec"].(map[string]any)["target"].(map[string]any)["template"] = map[string]any{
		"templateFrom": []any{
			map[string]any{
				"configMap": map[string]any{
					"name": "template-vars",
				},
			},
			map[string]any{
				"secret": map[string]any{
					"name": "missing-template",
				},
			},
		},
	}

	buildFragment, err := ESOExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageBuildResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(configMap),
			ext.MustObjectSubject(externalSecret),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !hasReasonedEdge(ext.EdgesFromRelations(buildFragment.Relations), configMap.Key(), externalSecret.Key(), graph.References, "eso-template-from") {
		t.Fatalf("expected template source relation in %#v", buildFragment.Relations)
	}

	observeFragment, err := ESOExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageObserveResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(configMap),
			ext.MustObjectSubject(externalSecret),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	foundTemplateDiagnostic := false
	for _, item := range observeFragment.Diagnostics {
		if item.Code == "UnresolvedReference" && item.Details["fieldPath"] == "spec.target.template.templateFrom" {
			foundTemplateDiagnostic = true
			break
		}
	}
	if !foundTemplateDiagnostic {
		t.Fatalf("expected missing template source diagnostic in %#v", observeFragment.Diagnostics)
	}
}

func TestESOExtensionResolvesClusterStoreSecretRefsWithHint(t *testing.T) {
	t.Parallel()

	store := esoStoreObject("ClusterSecretStore", "global-store")
	store.Raw["spec"] = map[string]any{
		"provider": map[string]any{
			"vault": map[string]any{
				"auth": map[string]any{
					"tokenSecretRef": map[string]any{
						"name": "vault-token",
					},
				},
			},
		},
	}
	secret := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Version:   "v1",
			Kind:      "Secret",
			Namespace: "eso-system",
			Name:      "vault-token",
		},
		Raw: map[string]any{
			"apiVersion": "v1",
			"kind":       "Secret",
			"metadata": map[string]any{
				"name":      "vault-token",
				"namespace": "eso-system",
			},
		},
	}

	fragment, err := ESOExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageBuildResolved,
		Hints: []kernel.Hint{{
			Kind: "eso.cluster-resource-namespace",
			Payload: map[string]any{
				"namespace": "eso-system",
			},
		}},
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(store),
			ext.MustObjectSubject(secret),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if !hasReasonedEdge(ext.EdgesFromRelations(fragment.Relations), secret.Key(), store.Key(), graph.References, "eso-store-secret-ref") {
		t.Fatalf("expected cluster store secret relation in %#v", fragment.Relations)
	}
	if got, want := len(fragment.HintUses), 1; got != want {
		t.Fatalf("hint uses len = %d, want %d", got, want)
	}
}

func TestESOExtensionReportsClusterStoreSecretRefsWithoutHint(t *testing.T) {
	t.Parallel()

	store := esoStoreObject("ClusterSecretStore", "global-store")
	store.Raw["spec"] = map[string]any{
		"provider": map[string]any{
			"vault": map[string]any{
				"auth": map[string]any{
					"tokenSecretRef": map[string]any{
						"name": "vault-token",
					},
				},
			},
		},
	}

	fragment, err := ESOExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageObserveResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(store),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	found := false
	for _, item := range fragment.Diagnostics {
		if item.Code == "UnresolvedReference" && item.Details["hintKind"] == "eso.cluster-resource-namespace" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected cluster resource namespace diagnostic in %#v", fragment.Diagnostics)
	}
}

func esoStoreObject(kind, name string) model.Object {
	namespace := "demo"
	if kind == "ClusterSecretStore" {
		namespace = ""
	}
	return model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     "external-secrets.io",
			Version:   "v1beta1",
			Kind:      kind,
			Namespace: namespace,
			Name:      name,
		},
		Source: model.SourceRef{
			Path:          "/repo/eso.yaml",
			DocumentIndex: 0,
		},
		Origin: model.Origin{
			Renderer: "yaml",
			RootPath: "/repo",
		},
		Raw: map[string]any{
			"apiVersion": "external-secrets.io/v1beta1",
			"kind":       kind,
			"metadata": map[string]any{
				"name": name,
			},
		},
	}
}

func esoExternalSecretObject(name, storeName string) model.Object {
	return model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     "external-secrets.io",
			Version:   "v1beta1",
			Kind:      "ExternalSecret",
			Namespace: "demo",
			Name:      name,
		},
		Source: model.SourceRef{
			Path:          "/repo/eso.yaml",
			DocumentIndex: 1,
		},
		Origin: model.Origin{
			Renderer: "yaml",
			RootPath: "/repo",
		},
		Raw: map[string]any{
			"apiVersion": "external-secrets.io/v1beta1",
			"kind":       "ExternalSecret",
			"metadata": map[string]any{
				"name":      name,
				"namespace": "demo",
			},
			"spec": map[string]any{
				"secretStoreRef": map[string]any{
					"name": storeName,
				},
				"target": map[string]any{
					"name": name,
				},
			},
		},
	}
}
