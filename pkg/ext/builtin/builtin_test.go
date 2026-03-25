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

	root := fixturePath(t, "flux")
	infra := fluxObject("infra", "./infra", nil)
	apps := fluxObject("apps", "./apps", []map[string]string{{"name": "infra"}})

	fragment, err := FluxKustomizationExtension{}.Run(context.Background(), kernel.Snapshot{
		InputPath: "/repo",
		RepoRoot:  "/repo",
		Hints: []kernel.Hint{{
			Kind: "flux.source-binding",
			Payload: map[string]any{
				"sourceKey":    "source.toolkit.fluxcd.io/v1/GitRepository/flux-system/platform",
				"artifactRoot": root,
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

	root := fixturePath(t, "flux")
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
				"artifactRoot": root,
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

func TestFluxKustomizationExtensionRejectsEscapedPathButKeepsDependsOnSemantics(t *testing.T) {
	t.Parallel()

	root := fixturePath(t, "flux")
	infra := fluxObject("infra", "./infra", nil)
	apps := fluxObject("apps", "../escape", []map[string]string{{"name": "infra"}})

	fragment, err := FluxKustomizationExtension{}.Run(context.Background(), kernel.Snapshot{
		InputPath: "/repo/flux-system/kustomizations.yaml",
		RepoRoot:  "/repo",
		Hints: []kernel.Hint{{
			Kind: "flux.source-binding",
			Payload: map[string]any{
				"sourceKey":    "source.toolkit.fluxcd.io/v1/GitRepository/flux-system/platform",
				"artifactRoot": root,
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

	if !hasReasonedEdge(ext.EdgesFromRelations(fragment.Relations), infra.Key(), apps.Key(), graph.ApplyBefore, "flux-depends-on") {
		t.Fatalf("expected Flux dependsOn edge in %#v", fragment.Relations)
	}
	if len(fragment.Diagnostics) != 1 || fragment.Diagnostics[0].Code != diag.CodeUnresolvedSource {
		t.Fatalf("expected unresolved source diagnostic, got %#v", fragment.Diagnostics)
	}
	if got := len(ext.TargetsFromSubjects(fragment.Subjects)); got != 1 {
		t.Fatalf("expected only the valid target to be discovered, got %d", got)
	}
}

func TestFluxKustomizationExtensionAddsReadyConditionsAndGates(t *testing.T) {
	t.Parallel()

	root := fixturePath(t, "flux")
	source := fluxSourceObject("platform")
	infra := fluxObject("infra", "./infra", nil)
	apps := fluxObject("apps", "./apps", []map[string]string{{"name": "infra"}})
	managed := model.Object{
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
				"sourceKey":    source.Key(),
				"artifactRoot": root,
			},
		}},
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(source),
			ext.MustObjectSubject(infra),
			ext.MustObjectSubject(apps),
			ext.MustObjectSubject(managed),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if !hasConditionClaim(fragment.Conditions, source.Key(), kernel.ConditionReady) {
		t.Fatalf("expected source Ready condition in %#v", fragment.Conditions)
	}
	if !hasConditionClaim(fragment.Conditions, apps.Key(), kernel.ConditionReady) {
		t.Fatalf("expected kustomization Ready condition in %#v", fragment.Conditions)
	}

	edges := ext.EdgesFromRelations(fragment.Relations)
	if !hasReasonedEdge(edges, source.Key(), apps.Key(), graph.References, "flux-source-ref") {
		t.Fatalf("expected sourceRef relation in %#v", fragment.Relations)
	}
	if !hasGateConstraint(fragment.GateConstraints, apps.Key(), source.Key(), kernel.ConditionReady) {
		t.Fatalf("expected source ready gate in %#v", fragment.GateConstraints)
	}
	if !hasGateConstraint(fragment.GateConstraints, apps.Key(), infra.Key(), kernel.ConditionReady) {
		t.Fatalf("expected dependsOn ready gate in %#v", fragment.GateConstraints)
	}
	if !hasGateConstraint(fragment.GateConstraints, managed.Key(), apps.Key(), kernel.ConditionReady) {
		t.Fatalf("expected managed object gate in %#v", fragment.GateConstraints)
	}
}

func TestFluxKustomizationExtensionAddsConfigAndHealthCheckRelations(t *testing.T) {
	t.Parallel()

	kustomization := fluxObject("apps", "./apps", nil)
	kustomization.Raw["spec"].(map[string]any)["decryption"] = map[string]any{
		"secretRef": map[string]any{
			"name": "sops-age",
		},
	}
	kustomization.Raw["spec"].(map[string]any)["kubeConfig"] = map[string]any{
		"secretRef": map[string]any{
			"name": "remote-cluster",
		},
	}
	kustomization.Raw["spec"].(map[string]any)["postBuild"] = map[string]any{
		"substituteFrom": []any{
			map[string]any{
				"kind": "ConfigMap",
				"name": "app-vars",
			},
		},
	}
	kustomization.Raw["spec"].(map[string]any)["healthChecks"] = []any{
		map[string]any{
			"apiVersion": "apps/v1",
			"kind":       "Deployment",
			"name":       "app",
			"namespace":  "apps",
		},
	}

	decryptionSecret := builtinTestObject("", "v1", "Secret", "flux-system", "sops-age", nil)
	kubeConfigSecret := builtinTestObject("", "v1", "Secret", "flux-system", "remote-cluster", nil)
	varsConfigMap := builtinTestObject("", "v1", "ConfigMap", "flux-system", "app-vars", nil)
	healthTarget := builtinTestObject("apps", "v1", "Deployment", "apps", "app", nil)

	fragment, err := FluxKustomizationExtension{}.Run(context.Background(), kernel.Snapshot{
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(kustomization),
			ext.MustObjectSubject(decryptionSecret),
			ext.MustObjectSubject(kubeConfigSecret),
			ext.MustObjectSubject(varsConfigMap),
			ext.MustObjectSubject(healthTarget),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	edges := ext.EdgesFromRelations(fragment.Relations)
	if !hasReasonedEdge(edges, decryptionSecret.Key(), kustomization.Key(), graph.References, "flux-decryption-secret") {
		t.Fatalf("expected decryption secret relation in %#v", fragment.Relations)
	}
	if !hasReasonedEdge(edges, kubeConfigSecret.Key(), kustomization.Key(), graph.References, "flux-kubeconfig-secret") {
		t.Fatalf("expected kubeconfig secret relation in %#v", fragment.Relations)
	}
	if !hasReasonedEdge(edges, varsConfigMap.Key(), kustomization.Key(), graph.References, "flux-postbuild-substitute-from") {
		t.Fatalf("expected postBuild substituteFrom relation in %#v", fragment.Relations)
	}
	if !hasReasonedEdge(edges, healthTarget.Key(), kustomization.Key(), graph.WaitFor, "flux-health-check") {
		t.Fatalf("expected health check wait relation in %#v", fragment.Relations)
	}
}

func TestFluxKustomizationExtensionSkipsDiagnosticsForOptionalMissingPostBuildSource(t *testing.T) {
	t.Parallel()

	root := fixturePath(t, "flux")
	kustomization := fluxObject("apps", "./apps", nil)
	source := fluxSourceObject("platform")
	kustomization.Raw["spec"].(map[string]any)["postBuild"] = map[string]any{
		"substituteFrom": []any{
			map[string]any{
				"kind":     "ConfigMap",
				"name":     "optional-vars",
				"optional": true,
			},
		},
	}

	fragment, err := FluxKustomizationExtension{}.Run(context.Background(), kernel.Snapshot{
		Hints: []kernel.Hint{{
			Kind: "flux.source-binding",
			Payload: map[string]any{
				"sourceKey":    source.Key(),
				"artifactRoot": root,
			},
		}},
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(kustomization),
			ext.MustObjectSubject(source),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(fragment.Diagnostics) != 0 {
		t.Fatalf("expected no diagnostics for optional substituteFrom source, got %#v", fragment.Diagnostics)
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

func TestCoreKubernetesSemanticsReportsMissingReferenceKey(t *testing.T) {
	t.Parallel()

	namespace := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Version: "v1",
			Kind:    "Namespace",
			Name:    "demo",
		},
		Raw: map[string]any{
			"apiVersion": "v1",
			"kind":       "Namespace",
			"metadata": map[string]any{
				"name": "demo",
			},
		},
	}
	secret := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Version:   "v1",
			Kind:      "Secret",
			Namespace: "demo",
			Name:      "app-secret",
		},
		Raw: map[string]any{
			"apiVersion": "v1",
			"kind":       "Secret",
			"metadata": map[string]any{
				"name":      "app-secret",
				"namespace": "demo",
			},
			"stringData": map[string]any{
				"password": "s3cr3t",
			},
		},
	}
	deployment := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     "apps",
			Version:   "v1",
			Kind:      "Deployment",
			Namespace: "demo",
			Name:      "app",
		},
		Raw: map[string]any{
			"apiVersion": "apps/v1",
			"kind":       "Deployment",
			"metadata": map[string]any{
				"name":      "app",
				"namespace": "demo",
			},
			"spec": map[string]any{
				"selector": map[string]any{
					"matchLabels": map[string]any{"app": "app"},
				},
				"template": map[string]any{
					"metadata": map[string]any{
						"labels": map[string]any{"app": "app"},
					},
					"spec": map[string]any{
						"containers": []any{
							map[string]any{
								"name":  "app",
								"image": "nginx",
								"env": []any{
									map[string]any{
										"valueFrom": map[string]any{
											"secretKeyRef": map[string]any{
												"name": "app-secret",
												"key":  "token",
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	fragment, err := CoreKubernetesSemantics{}.Run(context.Background(), kernel.Snapshot{
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(namespace),
			ext.MustObjectSubject(secret),
			ext.MustObjectSubject(deployment),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if !hasReasonedEdge(ext.EdgesFromRelations(fragment.Relations), secret.Key(), deployment.Key(), graph.References, "object-reference") {
		t.Fatalf("expected object reference edge in %#v", fragment.Relations)
	}
	if len(fragment.Diagnostics) != 1 || fragment.Diagnostics[0].Code != diag.CodeMissingReferenceKey {
		t.Fatalf("expected missing reference key diagnostic, got %#v", fragment.Diagnostics)
	}
}

func TestCoreKubernetesSemanticsSkipsMissingOptionalReference(t *testing.T) {
	t.Parallel()

	namespace := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Version: "v1",
			Kind:    "Namespace",
			Name:    "demo",
		},
		Raw: map[string]any{
			"apiVersion": "v1",
			"kind":       "Namespace",
			"metadata": map[string]any{
				"name": "demo",
			},
		},
	}
	deployment := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     "apps",
			Version:   "v1",
			Kind:      "Deployment",
			Namespace: "demo",
			Name:      "app",
		},
		Raw: map[string]any{
			"apiVersion": "apps/v1",
			"kind":       "Deployment",
			"metadata": map[string]any{
				"name":      "app",
				"namespace": "demo",
			},
			"spec": map[string]any{
				"selector": map[string]any{
					"matchLabels": map[string]any{"app": "app"},
				},
				"template": map[string]any{
					"metadata": map[string]any{
						"labels": map[string]any{"app": "app"},
					},
					"spec": map[string]any{
						"containers": []any{
							map[string]any{
								"name":  "app",
								"image": "nginx",
								"envFrom": []any{
									map[string]any{
										"configMapRef": map[string]any{
											"name":     "missing-config",
											"optional": true,
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	fragment, err := CoreKubernetesSemantics{}.Run(context.Background(), kernel.Snapshot{
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(namespace),
			ext.MustObjectSubject(deployment),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(fragment.Diagnostics) != 0 {
		t.Fatalf("expected no diagnostics for optional reference, got %#v", fragment.Diagnostics)
	}
}

func TestCoreKubernetesSemanticsAddsBroadNativeReferenceEdges(t *testing.T) {
	t.Parallel()

	namespace := builtinTestObject("", "v1", "Namespace", "", "demo", nil)
	serviceAccount := builtinTestObject("", "v1", "ServiceAccount", "demo", "app", nil)
	role := builtinTestObject("rbac.authorization.k8s.io", "v1", "Role", "demo", "reader", nil)
	deployment := builtinTestObject("apps", "v1", "Deployment", "demo", "app", map[string]any{
		"spec": map[string]any{
			"selector": map[string]any{
				"matchLabels": map[string]any{"app": "app"},
			},
			"template": map[string]any{
				"metadata": map[string]any{
					"labels": map[string]any{"app": "app"},
				},
			},
		},
	})
	hpa := builtinTestObject("autoscaling", "v2", "HorizontalPodAutoscaler", "demo", "app", map[string]any{
		"spec": map[string]any{
			"scaleTargetRef": map[string]any{
				"apiVersion": "apps/v1",
				"kind":       "Deployment",
				"name":       "app",
			},
		},
	})
	ingressClass := builtinTestObject("networking.k8s.io", "v1", "IngressClass", "", "nginx", nil)
	service := builtinTestObject("", "v1", "Service", "demo", "app", nil)
	defaultBackend := builtinTestObject("", "v1", "Service", "demo", "default-backend", nil)
	tlsSecret := builtinTestObject("", "v1", "Secret", "demo", "web-tls", nil)
	ingress := builtinTestObject("networking.k8s.io", "v1", "Ingress", "demo", "web", map[string]any{
		"spec": map[string]any{
			"ingressClassName": "nginx",
			"tls": []any{
				map[string]any{"secretName": "web-tls"},
			},
			"defaultBackend": map[string]any{
				"service": map[string]any{"name": "default-backend"},
			},
			"rules": []any{
				map[string]any{
					"http": map[string]any{
						"paths": []any{
							map[string]any{
								"backend": map[string]any{
									"service": map[string]any{"name": "app"},
								},
							},
						},
					},
				},
			},
		},
	})
	roleBinding := builtinTestObject("rbac.authorization.k8s.io", "v1", "RoleBinding", "demo", "readers", map[string]any{
		"roleRef": map[string]any{
			"kind": "Role",
			"name": "reader",
		},
		"subjects": []any{
			map[string]any{
				"kind": "ServiceAccount",
				"name": "app",
			},
		},
	})
	storageClass := builtinTestObject("storage.k8s.io", "v1", "StorageClass", "", "fast", nil)
	node := builtinTestObject("", "v1", "Node", "", "node-a", nil)
	pv := builtinTestObject("", "v1", "PersistentVolume", "", "pv-data", map[string]any{
		"spec": map[string]any{
			"storageClassName": "fast",
			"claimRef": map[string]any{
				"name":      "data",
				"namespace": "demo",
			},
		},
	})
	pvc := builtinTestObject("", "v1", "PersistentVolumeClaim", "demo", "data", map[string]any{
		"spec": map[string]any{
			"storageClassName": "fast",
			"volumeName":       "pv-data",
		},
	})
	extensionService := builtinTestObject("", "v1", "Service", "demo", "metrics", nil)
	apiService := builtinTestObject("apiregistration.k8s.io", "v1", "APIService", "", "v1.metrics.k8s.io", map[string]any{
		"spec": map[string]any{
			"service": map[string]any{
				"name":      "metrics",
				"namespace": "demo",
			},
		},
	})
	priorityLevel := builtinTestObject("flowcontrol.apiserver.k8s.io", "v1beta3", "PriorityLevelConfiguration", "", "workload-low", nil)
	flowSchema := builtinTestObject("flowcontrol.apiserver.k8s.io", "v1beta3", "FlowSchema", "", "workload-low", map[string]any{
		"spec": map[string]any{
			"priorityLevelConfiguration": map[string]any{
				"name": "workload-low",
			},
		},
	})
	volumeAttachment := builtinTestObject("storage.k8s.io", "v1", "VolumeAttachment", "", "csi-pv-data-node-a", map[string]any{
		"spec": map[string]any{
			"attacher": "csi.example.com",
			"nodeName": "node-a",
			"source": map[string]any{
				"persistentVolumeName": "pv-data",
			},
		},
	})
	webhookService := builtinTestObject("", "v1", "Service", "demo", "webhook", nil)
	webhookConfig := builtinTestObject("admissionregistration.k8s.io", "v1", "ValidatingWebhookConfiguration", "", "validators", map[string]any{
		"webhooks": []any{
			map[string]any{
				"clientConfig": map[string]any{
					"service": map[string]any{
						"name":      "webhook",
						"namespace": "demo",
					},
				},
			},
		},
	})

	fragment, err := CoreKubernetesSemantics{}.Run(context.Background(), kernel.Snapshot{
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(namespace),
			ext.MustObjectSubject(serviceAccount),
			ext.MustObjectSubject(role),
			ext.MustObjectSubject(deployment),
			ext.MustObjectSubject(hpa),
			ext.MustObjectSubject(ingressClass),
			ext.MustObjectSubject(service),
			ext.MustObjectSubject(defaultBackend),
			ext.MustObjectSubject(tlsSecret),
			ext.MustObjectSubject(ingress),
			ext.MustObjectSubject(roleBinding),
			ext.MustObjectSubject(storageClass),
			ext.MustObjectSubject(node),
			ext.MustObjectSubject(pv),
			ext.MustObjectSubject(pvc),
			ext.MustObjectSubject(extensionService),
			ext.MustObjectSubject(apiService),
			ext.MustObjectSubject(priorityLevel),
			ext.MustObjectSubject(flowSchema),
			ext.MustObjectSubject(volumeAttachment),
			ext.MustObjectSubject(webhookService),
			ext.MustObjectSubject(webhookConfig),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(fragment.Diagnostics) != 0 {
		t.Fatalf("expected no diagnostics, got %#v", fragment.Diagnostics)
	}

	edges := ext.EdgesFromRelations(fragment.Relations)
	for _, check := range []struct {
		from   string
		to     string
		reason string
	}{
		{from: ingressClass.Key(), to: ingress.Key(), reason: "object-reference"},
		{from: tlsSecret.Key(), to: ingress.Key(), reason: "object-reference"},
		{from: defaultBackend.Key(), to: ingress.Key(), reason: "object-reference"},
		{from: service.Key(), to: ingress.Key(), reason: "object-reference"},
		{from: role.Key(), to: roleBinding.Key(), reason: "object-reference"},
		{from: serviceAccount.Key(), to: roleBinding.Key(), reason: "object-reference"},
		{from: deployment.Key(), to: hpa.Key(), reason: "object-reference"},
		{from: storageClass.Key(), to: pv.Key(), reason: "object-reference"},
		{from: storageClass.Key(), to: pvc.Key(), reason: "object-reference"},
		{from: pv.Key(), to: pvc.Key(), reason: "object-reference"},
		{from: extensionService.Key(), to: apiService.Key(), reason: "object-reference"},
		{from: priorityLevel.Key(), to: flowSchema.Key(), reason: "object-reference"},
		{from: pv.Key(), to: volumeAttachment.Key(), reason: "object-reference"},
		{from: node.Key(), to: volumeAttachment.Key(), reason: "object-reference"},
		{from: webhookService.Key(), to: webhookConfig.Key(), reason: "object-reference"},
	} {
		if !hasReasonedEdge(edges, check.from, check.to, graph.References, check.reason) {
			t.Fatalf("expected %s -> %s edge in %#v", check.from, check.to, edges)
		}
	}
}

func TestCoreKubernetesSemanticsResolvesVersionlessIngressClassParameters(t *testing.T) {
	t.Parallel()

	parametersCRD := builtinTestObject("apiextensions.k8s.io", "v1", "CustomResourceDefinition", "", "ingressparameters.example.com", map[string]any{
		"spec": map[string]any{
			"group": "example.com",
			"names": map[string]any{
				"kind": "IngressParameters",
			},
		},
	})
	parameters := builtinTestObject("example.com", "v1alpha1", "IngressParameters", "", "nginx", nil)
	ingressClass := builtinTestObject("networking.k8s.io", "v1", "IngressClass", "", "nginx", map[string]any{
		"spec": map[string]any{
			"controller": "example.com/ingress-controller",
			"parameters": map[string]any{
				"apiGroup": "example.com",
				"kind":     "IngressParameters",
				"name":     "nginx",
			},
		},
	})

	fragment, err := CoreKubernetesSemantics{}.Run(context.Background(), kernel.Snapshot{
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(parametersCRD),
			ext.MustObjectSubject(parameters),
			ext.MustObjectSubject(ingressClass),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if !hasReasonedEdge(ext.EdgesFromRelations(fragment.Relations), parameters.Key(), ingressClass.Key(), graph.References, "object-reference") {
		t.Fatalf("expected versionless parameters reference in %#v", fragment.Relations)
	}
}

func TestCoreKubernetesSemanticsMarksAmbiguousPartialReferences(t *testing.T) {
	t.Parallel()

	parametersCRD := builtinTestObject("apiextensions.k8s.io", "v1", "CustomResourceDefinition", "", "ingressparameters.example.com", map[string]any{
		"spec": map[string]any{
			"group": "example.com",
			"names": map[string]any{
				"kind": "IngressParameters",
			},
		},
	})
	parametersAlpha := builtinTestObject("example.com", "v1alpha1", "IngressParameters", "", "nginx", nil)
	parametersBeta := builtinTestObject("example.com", "v1beta1", "IngressParameters", "", "nginx", nil)
	ingressClass := builtinTestObject("networking.k8s.io", "v1", "IngressClass", "", "nginx", map[string]any{
		"spec": map[string]any{
			"controller": "example.com/ingress-controller",
			"parameters": map[string]any{
				"apiGroup": "example.com",
				"kind":     "IngressParameters",
				"name":     "nginx",
			},
		},
	})

	fragment, err := CoreKubernetesSemantics{}.Run(context.Background(), kernel.Snapshot{
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(parametersCRD),
			ext.MustObjectSubject(parametersAlpha),
			ext.MustObjectSubject(parametersBeta),
			ext.MustObjectSubject(ingressClass),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	edges := ext.EdgesFromRelations(fragment.Relations)
	if !hasReasonedEdge(edges, parametersAlpha.Key(), ingressClass.Key(), graph.UncertainDependency, "ambiguous-reference") {
		t.Fatalf("expected uncertain dependency from first candidate in %#v", fragment.Relations)
	}
	if !hasReasonedEdge(edges, parametersBeta.Key(), ingressClass.Key(), graph.UncertainDependency, "ambiguous-reference") {
		t.Fatalf("expected uncertain dependency from second candidate in %#v", fragment.Relations)
	}
	found := false
	for _, item := range fragment.Diagnostics {
		if item.Code == diag.CodeAmbiguousReference {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected ambiguous reference diagnostic in %#v", fragment.Diagnostics)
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

func fluxSourceObject(name string) model.Object {
	return model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     "source.toolkit.fluxcd.io",
			Version:   "v1",
			Kind:      "GitRepository",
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
			"apiVersion": "source.toolkit.fluxcd.io/v1",
			"kind":       "GitRepository",
			"metadata": map[string]any{
				"name":      name,
				"namespace": "flux-system",
			},
			"spec": map[string]any{
				"url": "https://example.com/platform.git",
			},
		},
	}
}

func builtinTestObject(group, version, kind, namespace, name string, extra map[string]any) model.Object {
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
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     group,
			Version:   version,
			Kind:      kind,
			Namespace: namespace,
			Name:      name,
		},
		Origin: model.Origin{
			Renderer: "yaml",
		},
		Raw: raw,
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
