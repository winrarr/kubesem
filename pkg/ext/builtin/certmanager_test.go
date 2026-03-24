package builtin

import (
	"context"
	"testing"

	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

func TestCertManagerExtensionBuildResolvedDerivesSecretAndGates(t *testing.T) {
	t.Parallel()

	issuer := certManagerIssuerObject("selfsigned")
	certificate := certManagerCertificateObject("app-tls", "app-tls", "selfsigned")

	fragment, err := CertManagerExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageBuildResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(issuer),
			ext.MustObjectSubject(certificate),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	objects := ext.ObjectsFromSubjects(fragment.Subjects)
	if got, want := len(objects), 1; got != want {
		t.Fatalf("derived objects len = %d, want %d", got, want)
	}
	derivedSecret := objects[0]
	if got, want := derivedSecret.ID.Kind, "Secret"; got != want {
		t.Fatalf("derived kind = %q, want %q", got, want)
	}
	if got, want := derivedSecret.EffectivePresence(), model.PresenceDerived; got != want {
		t.Fatalf("derived presence = %s, want %s", got, want)
	}

	if got, want := len(fragment.Conditions), 2; got != want {
		t.Fatalf("Conditions len = %d, want %d", got, want)
	}
	if !hasConditionClaim(fragment.Conditions, issuer.Key(), kernel.ConditionReady) {
		t.Fatalf("expected issuer Ready condition in %#v", fragment.Conditions)
	}
	if !hasConditionClaim(fragment.Conditions, certificate.Key(), kernel.ConditionReady) {
		t.Fatalf("expected certificate Ready condition in %#v", fragment.Conditions)
	}

	edges := ext.EdgesFromRelations(fragment.Relations)
	if !hasReasonedEdge(edges, issuer.Key(), certificate.Key(), graph.WaitFor, "cert-manager-issuer") {
		t.Fatalf("expected issuer wait-for edge in %#v", fragment.Relations)
	}
	if !hasReasonedEdge(edges, certificate.Key(), derivedSecret.Key(), graph.ApplyBefore, "cert-manager-secret-target") {
		t.Fatalf("expected certificate -> derived secret edge in %#v", fragment.Relations)
	}

	if !hasGateConstraint(fragment.GateConstraints, certificate.Key(), issuer.Key(), kernel.ConditionReady) {
		t.Fatalf("expected certificate issuer gate in %#v", fragment.GateConstraints)
	}
	if !hasGateConstraint(fragment.GateConstraints, derivedSecret.Key(), certificate.Key(), kernel.ConditionReady) {
		t.Fatalf("expected derived secret certificate gate in %#v", fragment.GateConstraints)
	}

	if !hasPlanConstraint(fragment.PlanConstraints, kernel.PlanConstraintExclude, derivedSecret.Key()) {
		t.Fatalf("expected exclude constraint for derived secret")
	}
}

func TestCertManagerExtensionObserveResolvedReportsMissingIssuerAndSeedsRuntimeState(t *testing.T) {
	t.Parallel()

	certificate := certManagerCertificateObject("app-tls", "app-tls", "missing")

	fragment, err := CertManagerExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageObserveResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(certificate),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if got, want := len(fragment.Diagnostics), 1; got != want {
		t.Fatalf("Diagnostics len = %d, want %d", got, want)
	}
	if got, want := fragment.Diagnostics[0].Code, "UnresolvedReference"; got != want {
		t.Fatalf("diagnostic code = %q, want %q", got, want)
	}

	if got, want := len(fragment.AssessmentSeeds), 1; got != want {
		t.Fatalf("AssessmentSeeds len = %d, want %d", got, want)
	}
	seed := fragment.AssessmentSeeds[0]
	if got, want := seed.SubjectID, "core/v1/Secret/demo/app-tls"; got != want {
		t.Fatalf("seed subject = %q, want %q", got, want)
	}
	if len(seed.Tags) != 1 || seed.Tags[0] != model.TagRuntimeState {
		t.Fatalf("unexpected seed tags %#v", seed.Tags)
	}
}

func TestCertManagerExtensionBuildResolvedDerivesIngressShimCertificate(t *testing.T) {
	t.Parallel()

	ingress := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     "networking.k8s.io",
			Version:   "v1",
			Kind:      "Ingress",
			Namespace: "demo",
			Name:      "app",
		},
		Source: model.SourceRef{
			Path:          "/repo/ingress.yaml",
			DocumentIndex: 0,
		},
		Origin: model.Origin{
			Renderer: "yaml",
			RootPath: "/repo",
		},
		Raw: map[string]any{
			"apiVersion": "networking.k8s.io/v1",
			"kind":       "Ingress",
			"metadata": map[string]any{
				"name":      "app",
				"namespace": "demo",
				"annotations": map[string]any{
					"cert-manager.io/issuer": "selfsigned",
				},
			},
			"spec": map[string]any{
				"tls": []any{
					map[string]any{
						"secretName": "app-tls",
						"hosts":      []any{"app.example.com"},
					},
				},
			},
		},
	}

	fragment, err := CertManagerExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageBuildResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(ingress),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	objects := ext.ObjectsFromSubjects(fragment.Subjects)
	if got, want := len(objects), 1; got != want {
		t.Fatalf("derived objects len = %d, want %d", got, want)
	}
	derivedCertificate := objects[0]
	if got, want := derivedCertificate.ID.Kind, "Certificate"; got != want {
		t.Fatalf("derived kind = %q, want %q", got, want)
	}
	if got, want := derivedCertificate.ID.Name, "app-tls"; got != want {
		t.Fatalf("derived name = %q, want %q", got, want)
	}
	edges := ext.EdgesFromRelations(fragment.Relations)
	if !hasReasonedEdge(edges, ingress.Key(), derivedCertificate.Key(), graph.ApplyBefore, "cert-manager-ingress-shim") {
		t.Fatalf("expected ingress shim edge in %#v", fragment.Relations)
	}
	if !hasPlanConstraint(fragment.PlanConstraints, kernel.PlanConstraintExclude, derivedCertificate.Key()) {
		t.Fatalf("expected exclude plan constraint for ingress-shim certificate")
	}
}

func TestCertManagerExtensionAddsIssuerSecretRelationsAndDiagnostics(t *testing.T) {
	t.Parallel()

	secret := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Version:   "v1",
			Kind:      "Secret",
			Namespace: "demo",
			Name:      "ca-keypair",
		},
		Raw: map[string]any{
			"apiVersion": "v1",
			"kind":       "Secret",
			"metadata": map[string]any{
				"name":      "ca-keypair",
				"namespace": "demo",
			},
		},
	}
	issuer := certManagerIssuerObject("ca")
	issuer.Raw["spec"] = map[string]any{
		"ca": map[string]any{
			"secretName": "ca-keypair",
		},
		"vault": map[string]any{
			"auth": map[string]any{
				"tokenSecretRef": map[string]any{
					"name": "missing-token",
				},
			},
		},
	}

	buildFragment, err := CertManagerExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageBuildResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(secret),
			ext.MustObjectSubject(issuer),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !hasReasonedEdge(ext.EdgesFromRelations(buildFragment.Relations), secret.Key(), issuer.Key(), graph.References, "cert-manager-ca-secret") {
		t.Fatalf("expected issuer secret relation in %#v", buildFragment.Relations)
	}

	observeFragment, err := CertManagerExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageObserveResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(secret),
			ext.MustObjectSubject(issuer),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	foundMissingSecret := false
	for _, item := range observeFragment.Diagnostics {
		if item.Code == "UnresolvedReference" && item.Details["fieldPath"] == "spec.vault.auth.tokenSecretRef.name" {
			foundMissingSecret = true
			break
		}
	}
	if !foundMissingSecret {
		t.Fatalf("expected missing issuer secret diagnostic in %#v", observeFragment.Diagnostics)
	}
}

func TestCertManagerExtensionAddsCertificateSecretRelationsAndDiagnostics(t *testing.T) {
	t.Parallel()

	secret := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Version:   "v1",
			Kind:      "Secret",
			Namespace: "demo",
			Name:      "jks-password",
		},
		Raw: map[string]any{
			"apiVersion": "v1",
			"kind":       "Secret",
			"metadata": map[string]any{
				"name":      "jks-password",
				"namespace": "demo",
			},
		},
	}
	certificate := certManagerCertificateObject("app-tls", "app-tls", "selfsigned")
	certificate.Raw["spec"].(map[string]any)["keystores"] = map[string]any{
		"jks": map[string]any{
			"passwordSecretRef": map[string]any{
				"name": "jks-password",
			},
		},
		"pkcs12": map[string]any{
			"passwordSecretRef": map[string]any{
				"name": "missing-password",
			},
		},
	}

	buildFragment, err := CertManagerExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageBuildResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(secret),
			ext.MustObjectSubject(certificate),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !hasReasonedEdge(ext.EdgesFromRelations(buildFragment.Relations), secret.Key(), certificate.Key(), graph.References, "cert-manager-jks-password-secret") {
		t.Fatalf("expected certificate secret relation in %#v", buildFragment.Relations)
	}

	observeFragment, err := CertManagerExtension{}.Run(context.Background(), kernel.Snapshot{
		Stage: kernel.SnapshotStageObserveResolved,
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(secret),
			ext.MustObjectSubject(certificate),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	foundMissingSecret := false
	for _, item := range observeFragment.Diagnostics {
		if item.Code == "UnresolvedReference" && item.Details["fieldPath"] == "spec.keystores.pkcs12.passwordSecretRef.name" {
			foundMissingSecret = true
			break
		}
	}
	if !foundMissingSecret {
		t.Fatalf("expected missing certificate secret diagnostic in %#v", observeFragment.Diagnostics)
	}
}

func certManagerIssuerObject(name string) model.Object {
	return model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     "cert-manager.io",
			Version:   "v1",
			Kind:      "Issuer",
			Namespace: "demo",
			Name:      name,
		},
		Source: model.SourceRef{
			Path:          "/repo/cert-manager.yaml",
			DocumentIndex: 0,
		},
		Origin: model.Origin{
			Renderer: "yaml",
			RootPath: "/repo",
		},
		Raw: map[string]any{
			"apiVersion": "cert-manager.io/v1",
			"kind":       "Issuer",
			"metadata": map[string]any{
				"name":      name,
				"namespace": "demo",
			},
			"spec": map[string]any{
				"selfSigned": map[string]any{},
			},
		},
	}
}

func certManagerCertificateObject(name, secretName, issuerName string) model.Object {
	return model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Group:     "cert-manager.io",
			Version:   "v1",
			Kind:      "Certificate",
			Namespace: "demo",
			Name:      name,
		},
		Source: model.SourceRef{
			Path:          "/repo/cert-manager.yaml",
			DocumentIndex: 1,
		},
		Origin: model.Origin{
			Renderer: "yaml",
			RootPath: "/repo",
		},
		Raw: map[string]any{
			"apiVersion": "cert-manager.io/v1",
			"kind":       "Certificate",
			"metadata": map[string]any{
				"name":      name,
				"namespace": "demo",
			},
			"spec": map[string]any{
				"secretName": secretName,
				"issuerRef": map[string]any{
					"name": issuerName,
				},
				"dnsNames": []any{"app.example.com"},
			},
		},
	}
}

func hasConditionClaim(items []kernel.ConditionClaim, subjectID, conditionName string) bool {
	for _, item := range items {
		if item.Subject.ID == subjectID && item.Name == conditionName {
			return true
		}
	}
	return false
}

func hasGateConstraint(items []kernel.GateConstraint, subjectID, requiredSubjectID, conditionName string) bool {
	for _, item := range items {
		if item.Subject.ID != subjectID {
			continue
		}
		for _, requirement := range item.Requires {
			if requirement.Subject.ID == requiredSubjectID && requirement.Name == conditionName {
				return true
			}
		}
	}
	return false
}

func hasPlanConstraint(items []kernel.PlanConstraint, kind, subjectID string) bool {
	for _, item := range items {
		if item.Kind != kind {
			continue
		}
		for _, subject := range item.Subjects {
			if subject.ID == subjectID {
				return true
			}
		}
	}
	return false
}
