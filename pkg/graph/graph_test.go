package graph_test

import (
	"context"
	"testing"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/ext/builtin"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

func TestBuildNamespaceAndReferenceEdges(t *testing.T) {
	t.Parallel()

	namespace := testObject("", "v1", "Namespace", "", "demo", nil)
	serviceAccount := testObject("", "v1", "ServiceAccount", "demo", "app", nil)
	secret := testObject("", "v1", "Secret", "demo", "app-secret", nil)
	deployment := testObject("apps", "v1", "Deployment", "demo", "app", map[string]any{
		"spec": map[string]any{
			"template": map[string]any{
				"spec": map[string]any{
					"serviceAccountName": "app",
					"containers": []any{
						map[string]any{
							"envFrom": []any{
								map[string]any{"configMapRef": map[string]any{"name": "missing-config"}},
							},
							"env": []any{
								map[string]any{"valueFrom": map[string]any{"secretKeyRef": map[string]any{"name": "app-secret"}}},
							},
						},
					},
				},
			},
		},
	})

	fragment, err := builtin.CoreKubernetesSemantics{}.Run(context.Background(), kernel.Snapshot{
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(deployment),
			ext.MustObjectSubject(secret),
			ext.MustObjectSubject(serviceAccount),
			ext.MustObjectSubject(namespace),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	g, diagnostics := graph.Build([]model.Object{deployment, secret, serviceAccount, namespace}, ext.EdgesFromRelations(fragment.Relations), fragment.Diagnostics)

	if !hasEdge(g, namespace.Key(), deployment.Key(), graph.ApplyBefore) {
		t.Fatalf("expected namespace apply-before edge")
	}
	if !hasEdge(g, serviceAccount.Key(), deployment.Key(), graph.References) {
		t.Fatalf("expected service account reference edge")
	}
	if !hasEdge(g, secret.Key(), deployment.Key(), graph.References) {
		t.Fatalf("expected secret reference edge")
	}
	if !hasDiagnostic(diagnostics, diag.CodeUnresolvedReference) {
		t.Fatalf("expected unresolved reference diagnostic")
	}
}

func TestBuildCRDEdge(t *testing.T) {
	t.Parallel()

	crd := testObject("apiextensions.k8s.io", "v1", "CustomResourceDefinition", "", "widgets.example.com", map[string]any{
		"spec": map[string]any{
			"group": "example.com",
			"names": map[string]any{
				"kind": "Widget",
			},
		},
	})
	cr := testObject("example.com", "v1", "Widget", "demo", "sample", nil)

	fragment, err := builtin.CoreKubernetesSemantics{}.Run(context.Background(), kernel.Snapshot{
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(crd),
			ext.MustObjectSubject(cr),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	g, diagnostics := graph.Build([]model.Object{crd, cr}, ext.EdgesFromRelations(fragment.Relations), fragment.Diagnostics)
	if !hasEdge(g, crd.Key(), cr.Key(), graph.WaitFor) {
		t.Fatalf("expected wait-for edge from CRD to CR")
	}
	if hasDiagnostic(diagnostics, diag.CodeMissingCRD) {
		t.Fatalf("did not expect missing CRD diagnostic")
	}
}

func hasEdge(g graph.Graph, from, to string, kind graph.EdgeKind) bool {
	for _, edge := range g.Edges {
		if edge.From == from && edge.To == to && edge.Kind == kind {
			return true
		}
	}
	return false
}

func hasDiagnostic(items []diag.Diagnostic, code string) bool {
	for _, item := range items {
		if item.Code == code {
			return true
		}
	}
	return false
}

func testObject(group, version, kind, namespace, name string, extra map[string]any) model.Object {
	raw := map[string]any{
		"apiVersion": version,
		"kind":       kind,
		"metadata": map[string]any{
			"name": name,
		},
	}
	if group != "" {
		raw["apiVersion"] = group + "/" + version
	}
	if namespace != "" {
		raw["metadata"].(map[string]any)["namespace"] = namespace
	}
	for key, value := range extra {
		raw[key] = value
	}

	return model.Object{
		ID: model.ObjectID{
			Group:     group,
			Version:   version,
			Kind:      kind,
			Namespace: namespace,
			Name:      name,
		},
		Origin: model.Origin{PhaseHint: 1},
		Raw:    raw,
	}
}
