package load

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

func TestAnalyzePlainFixture(t *testing.T) {
	t.Parallel()

	result, err := Analyze(context.Background(), fixturePath(t, "plain", "app.yaml"), Options{})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}

	if len(result.Objects) != 4 {
		t.Fatalf("objects len = %d, want 4", len(result.Objects))
	}
	if !hasDiagnostic(result.Diagnostics, diag.CodeUnresolvedReference) {
		t.Fatalf("expected unresolved reference diagnostic")
	}
}

func TestAnalyzeKustomizeFixture(t *testing.T) {
	t.Parallel()

	result, err := Analyze(context.Background(), fixturePath(t, "kustomize"), Options{})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}

	var generated int
	for _, obj := range result.Objects {
		if obj.Origin.Generated != nil {
			generated++
			if obj.Origin.Generated.DisableNameSuffixHash {
				t.Fatalf("expected hashed generator names in kustomize fixture")
			}
		}
	}
	if generated < 2 {
		t.Fatalf("expected generated configmap and secret, got %d generated objects", generated)
	}
	if hasDiagnostic(result.Diagnostics, diag.CodeUnresolvedReference) {
		t.Fatalf("did not expect unresolved references for kustomize fixture")
	}
}

func TestAnalyzeHelmFixture(t *testing.T) {
	t.Parallel()

	result, err := Analyze(context.Background(), fixturePath(t, "helm"), Options{})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}

	var runtimeDependent bool
	var earlyCRD bool
	var widget model.Object
	var crd model.Object
	for _, obj := range result.Objects {
		if obj.ID.Kind == "CustomResourceDefinition" {
			earlyCRD = obj.Origin.PhaseHint == 0
			crd = obj
		}
		if obj.ID.Kind == "Widget" {
			widget = obj
		}
	}
	for _, assessment := range result.Assessments {
		if assessment.SubjectID == widget.Key() && assessment.Certainty == model.RuntimeDependent {
			runtimeDependent = true
		}
	}
	if !runtimeDependent {
		t.Fatalf("expected runtime-dependent Helm object")
	}
	if !earlyCRD {
		t.Fatalf("expected early CRD phase hint")
	}
	if !hasPlanConstraint(result.World, kernel.PlanConstraintMinPhase, widget.Key()) {
		t.Fatalf("expected min-phase plan constraint for Helm-rendered widget")
	}
	if !hasEdge(result.Graph, crd.Key(), widget.Key(), graph.WaitFor) {
		t.Fatalf("expected CRD wait-for edge")
	}
	if !hasDiagnostic(result.Diagnostics, diag.CodeRuntimeDependentHelm) {
		t.Fatalf("expected runtime-dependent Helm diagnostic")
	}
}

func TestAnalyzeFluxFixture(t *testing.T) {
	t.Parallel()

	result, err := Analyze(context.Background(), fixturePath(t, "flux", "flux-system", "kustomizations.yaml"), Options{
		Hints: fluxSourceBindingHint(t, "flux"),
	})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}

	var infra model.Object
	var apps model.Object
	var deployment model.Object
	var serviceAccount model.Object
	for _, obj := range result.Objects {
		if isFluxKustomizationObject(obj.ID) && obj.ID.Name == "infra" {
			infra = obj
		}
		if isFluxKustomizationObject(obj.ID) && obj.ID.Name == "apps" {
			apps = obj
		}
		if obj.ID.Kind == "Deployment" && obj.ID.Namespace == "apps" {
			deployment = obj
		}
		if obj.ID.Kind == "ServiceAccount" && obj.ID.Namespace == "apps" && obj.ID.Name == "app" {
			serviceAccount = obj
		}
	}
	if infra.Key() == "" || apps.Key() == "" {
		t.Fatalf("expected Flux Kustomization objects in result")
	}
	if deployment.Key() == "" {
		t.Fatalf("expected apps deployment to be rendered from Flux path")
	}
	if !hasEdge(result.Graph, infra.Key(), apps.Key(), graph.ApplyBefore) {
		t.Fatalf("expected Flux dependsOn ordering edge")
	}
	if serviceAccount.Key() == "" {
		t.Fatalf("expected apps service account to be rendered from Flux path")
	}
	if got, want := nestedString(deployment.Raw, "spec", "template", "spec", "serviceAccountName"), "app"; got != want {
		t.Fatalf("serviceAccountName = %q, want %q", got, want)
	}
	if got, want := deploymentImage(deployment), "nginx:1.25"; got != want {
		t.Fatalf("deployment image = %q, want %q", got, want)
	}
	if !hasEdge(result.Graph, serviceAccount.Key(), deployment.Key(), graph.References) {
		t.Fatalf("expected Flux-substituted serviceAccount reference edge")
	}
	if hasDiagnostic(result.Diagnostics, diag.CodeMissingSubstitutionVar) {
		t.Fatalf("did not expect missing substitution diagnostics for flux fixture")
	}
}

func TestAnalyzeFluxFixtureWithoutSourceBinding(t *testing.T) {
	t.Parallel()

	result, err := Analyze(context.Background(), fixturePath(t, "flux", "flux-system", "kustomizations.yaml"), Options{})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}

	for _, obj := range result.Objects {
		if obj.ID.Kind == "Deployment" && obj.ID.Namespace == "apps" {
			t.Fatalf("did not expect apps deployment without source binding")
		}
	}
	if !hasDiagnostic(result.Diagnostics, diag.CodeUnresolvedSource) {
		t.Fatalf("expected unresolved source diagnostic")
	}
}

func TestAnalyzeESOFixture(t *testing.T) {
	t.Parallel()

	result, err := Analyze(context.Background(), fixturePath(t, "eso", "app.yaml"), Options{})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}

	var externalSecret model.Object
	var derivedSecret model.Object
	var deployment model.Object
	for _, obj := range result.Objects {
		switch {
		case isExternalSecretObject(obj.ID):
			externalSecret = obj
		case obj.ID.Kind == "Secret" && obj.ID.Namespace == "demo" && obj.ID.Name == "app-secret":
			derivedSecret = obj
		case obj.ID.Kind == "Deployment" && obj.ID.Namespace == "demo":
			deployment = obj
		}
	}

	if externalSecret.Key() == "" || derivedSecret.Key() == "" || deployment.Key() == "" {
		t.Fatalf("expected ExternalSecret, derived Secret, and Deployment in result")
	}
	if derivedSecret.EffectivePresence() != model.PresenceDerived {
		t.Fatalf("derived secret presence = %s, want %s", derivedSecret.EffectivePresence(), model.PresenceDerived)
	}
	if !hasPlanConstraint(result.World, kernel.PlanConstraintExclude, derivedSecret.Key()) {
		t.Fatalf("expected exclude plan constraint for derived ESO secret")
	}
	if !hasEdge(result.Graph, externalSecret.Key(), derivedSecret.Key(), graph.ApplyBefore) {
		t.Fatalf("expected ExternalSecret -> derived Secret edge")
	}
	if !hasEdge(result.Graph, derivedSecret.Key(), deployment.Key(), graph.References) {
		t.Fatalf("expected derived Secret -> Deployment reference edge")
	}
	if hasDiagnostic(result.Diagnostics, diag.CodeUnresolvedReference) {
		t.Fatalf("did not expect unresolved reference when ESO derives target Secret")
	}

	secretAssessment := assessmentFor(result.Assessments, derivedSecret.Key())
	if secretAssessment.Certainty != model.RuntimeDependent {
		t.Fatalf("derived secret certainty = %s, want %s", secretAssessment.Certainty, model.RuntimeDependent)
	}
	deploymentAssessment := assessmentFor(result.Assessments, deployment.Key())
	if deploymentAssessment.Certainty != model.RuntimeDependent {
		t.Fatalf("deployment certainty = %s, want %s", deploymentAssessment.Certainty, model.RuntimeDependent)
	}
}

func TestAnalyzeCertManagerFixture(t *testing.T) {
	t.Parallel()

	result, err := Analyze(context.Background(), fixturePath(t, "cert-manager", "app.yaml"), Options{})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}

	var issuer model.Object
	var certificate model.Object
	var derivedSecret model.Object
	var deployment model.Object
	for _, obj := range result.Objects {
		switch {
		case obj.ID.Group == "cert-manager.io" && obj.ID.Kind == "Issuer":
			issuer = obj
		case obj.ID.Group == "cert-manager.io" && obj.ID.Kind == "Certificate":
			certificate = obj
		case obj.ID.Kind == "Secret" && obj.ID.Namespace == "demo" && obj.ID.Name == "app-tls":
			derivedSecret = obj
		case obj.ID.Kind == "Deployment" && obj.ID.Namespace == "demo":
			deployment = obj
		}
	}

	if issuer.Key() == "" || certificate.Key() == "" || derivedSecret.Key() == "" || deployment.Key() == "" {
		t.Fatalf("expected issuer, certificate, derived secret, and deployment in result")
	}
	if derivedSecret.EffectivePresence() != model.PresenceDerived {
		t.Fatalf("derived secret presence = %s, want %s", derivedSecret.EffectivePresence(), model.PresenceDerived)
	}
	if !hasPlanConstraint(result.World, kernel.PlanConstraintExclude, derivedSecret.Key()) {
		t.Fatalf("expected exclude plan constraint for derived cert-manager secret")
	}
	if !hasEdge(result.Graph, issuer.Key(), certificate.Key(), graph.WaitFor) {
		t.Fatalf("expected issuer -> certificate wait-for edge")
	}
	if !hasEdge(result.Graph, certificate.Key(), derivedSecret.Key(), graph.ApplyBefore) {
		t.Fatalf("expected certificate -> derived secret edge")
	}
	if !hasEdge(result.Graph, derivedSecret.Key(), deployment.Key(), graph.References) {
		t.Fatalf("expected derived secret -> deployment reference edge")
	}
	if !hasCondition(result.World.Conditions, certificate.Key(), kernel.ConditionReady) {
		t.Fatalf("expected certificate Ready condition")
	}
	if !hasGate(result.World.GateConstraints, derivedSecret.Key(), certificate.Key(), kernel.ConditionReady) {
		t.Fatalf("expected derived secret gate on certificate Ready")
	}

	deploymentAssessment := assessmentFor(result.Assessments, deployment.Key())
	if deploymentAssessment.Certainty != model.RuntimeDependent {
		t.Fatalf("deployment certainty = %s, want %s", deploymentAssessment.Certainty, model.RuntimeDependent)
	}
}

func TestAnalyzeArgoCDFixture(t *testing.T) {
	t.Parallel()

	result, err := Analyze(context.Background(), fixturePath(t, "argocd", "applications.yaml"), Options{
		Hints: argocdRepoBindingHint(t, "argocd"),
	})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}

	var application model.Object
	var deployment model.Object
	var configMap model.Object
	for _, obj := range result.Objects {
		switch {
		case isArgoCDApplicationObject(obj.ID):
			application = obj
		case obj.ID.Kind == "Deployment" && obj.ID.Namespace == "demo":
			deployment = obj
		case obj.ID.Kind == "ConfigMap" && obj.ID.Namespace == "demo":
			configMap = obj
		}
	}

	if application.Key() == "" || deployment.Key() == "" || configMap.Key() == "" {
		t.Fatalf("expected Argo CD application and managed objects in result")
	}
	if got, want := len(result.HintUses), 2; got != want {
		t.Fatalf("HintUses len = %d, want %d", got, want)
	}
	if !hasCondition(result.World.Conditions, application.Key(), kernel.ConditionReady) {
		t.Fatalf("expected application Ready condition")
	}
	if !hasGate(result.World.GateConstraints, deployment.Key(), application.Key(), kernel.ConditionReady) {
		t.Fatalf("expected deployment gate on application Ready")
	}
	if !hasEdge(result.Graph, configMap.Key(), deployment.Key(), graph.References) {
		t.Fatalf("expected configmap -> deployment reference edge")
	}
	if hasDiagnostic(result.Diagnostics, diag.CodeUnresolvedSource) {
		t.Fatalf("did not expect unresolved source diagnostics with repo binding")
	}
}

func TestAnalyzeReportsMissingReferenceKey(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "app.yaml")
	manifest := `
apiVersion: v1
kind: Namespace
metadata:
  name: demo
---
apiVersion: v1
kind: Secret
metadata:
  name: app-secret
  namespace: demo
stringData:
  password: s3cr3t
---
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
          env:
            - name: TOKEN
              valueFrom:
                secretKeyRef:
                  name: app-secret
                  key: token
`
	if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	result, err := Analyze(context.Background(), path, Options{})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}

	if !hasDiagnostic(result.Diagnostics, diag.CodeMissingReferenceKey) {
		t.Fatalf("expected missing reference key diagnostic")
	}

	var deployment model.Object
	for _, obj := range result.Objects {
		if obj.ID.Kind == "Deployment" && obj.ID.Namespace == "demo" {
			deployment = obj
			break
		}
	}
	if deployment.Key() == "" {
		t.Fatalf("expected deployment in analysis result")
	}
	if assessment := assessmentFor(result.Assessments, deployment.Key()); assessment.Flags.HasUnsatisfiedPrereqs != true {
		t.Fatalf("expected deployment to have unsatisfied prerequisites, got %#v", assessment)
	}
}

func TestAnalyzeDeclaredSecretSupersedesDerivedSecret(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "app.yaml")
	manifest := `
apiVersion: v1
kind: Namespace
metadata:
  name: demo
---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: externalsecrets.external-secrets.io
spec:
  group: external-secrets.io
  names:
    kind: ExternalSecret
    plural: externalsecrets
    singular: externalsecret
  scope: Namespaced
  versions:
    - name: v1beta1
      served: true
      storage: true
      schema:
        openAPIV3Schema:
          type: object
---
apiVersion: external-secrets.io/v1beta1
kind: ExternalSecret
metadata:
  name: app-secret
  namespace: demo
spec:
  target:
    name: app-secret
---
apiVersion: v1
kind: Secret
metadata:
  name: app-secret
  namespace: demo
type: Opaque
stringData:
  token: present
---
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
          env:
            - name: TOKEN
              valueFrom:
                secretKeyRef:
                  name: app-secret
                  key: token
`
	if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	result, err := Analyze(context.Background(), path, Options{})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}

	var secretCount int
	var declaredSecret model.Object
	var deployment model.Object
	for _, obj := range result.Objects {
		switch {
		case obj.ID.Kind == "Secret" && obj.ID.Namespace == "demo" && obj.ID.Name == "app-secret":
			secretCount++
			declaredSecret = obj
		case obj.ID.Kind == "Deployment" && obj.ID.Namespace == "demo":
			deployment = obj
		}
	}
	if got, want := secretCount, 1; got != want {
		t.Fatalf("resolved secret count = %d, want %d", got, want)
	}
	if declaredSecret.EffectivePresence() != model.PresenceDeclared {
		t.Fatalf("resolved secret presence = %s, want %s", declaredSecret.EffectivePresence(), model.PresenceDeclared)
	}
	if assessment := assessmentFor(result.Assessments, declaredSecret.Key()); assessment.Certainty != model.Certain {
		t.Fatalf("declared secret certainty = %s, want %s", assessment.Certainty, model.Certain)
	}
	if assessment := assessmentFor(result.Assessments, deployment.Key()); assessment.Certainty != model.Certain {
		t.Fatalf("deployment certainty = %s, want %s", assessment.Certainty, model.Certain)
	}
	if hasDiagnostic(result.Diagnostics, diag.CodeConflictingAssertions) {
		t.Fatalf("did not expect conflicting assertions diagnostic after supersession resolution")
	}
}

func TestResolveWorldSupersessionFiltersSupersededContributions(t *testing.T) {
	t.Parallel()

	declared := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Version:   "v1",
			Kind:      "Secret",
			Namespace: "demo",
			Name:      "app-secret",
		},
		Source: model.SourceRef{Path: "declared.yaml", DocumentIndex: 0},
		Origin: model.Origin{
			Renderer: "yaml",
		},
	}
	derived := model.Object{
		Presence: model.PresenceDerived,
		ID:       declared.ID,
		Source:   model.SourceRef{Path: "external-secret.yaml", DocumentIndex: 0},
		Origin: model.Origin{
			Renderer:        "eso",
			SourceObjectKey: "external-secrets.io/v1beta1/ExternalSecret/demo/app-secret",
		},
	}

	declaredSubject := ext.MustObjectSubject(declared)
	derivedSubject := ext.MustObjectSubject(derived)
	derivedAssertionKey := ext.ObjectAssertionKey(derived)

	world := kernel.World{
		Subjects: []kernel.Subject{declaredSubject, derivedSubject},
		Relations: []kernel.Relation{{
			From: kernel.SubjectRef{ID: "external-secrets.io/v1beta1/ExternalSecret/demo/app-secret"},
			To:   kernel.SubjectRef{ID: declared.Key()},
			Kind: string(graph.ApplyBefore),
			Provenance: kernel.Provenance{
				Analyzer: "eso",
				Parents:  []string{derivedAssertionKey},
			},
		}},
		Conditions: []kernel.ConditionClaim{{
			Subject: kernel.SubjectRef{
				ID:          declared.Key(),
				AssertionID: kernel.SubjectAssertionID(derivedSubject),
			},
			Name: kernel.ConditionReady,
			Provenance: kernel.Provenance{
				Analyzer: "eso",
				Parents:  []string{derivedAssertionKey},
			},
		}},
		PlanConstraints: []kernel.PlanConstraint{{
			Kind:     kernel.PlanConstraintExclude,
			Subjects: []kernel.SubjectRef{{ID: declared.Key()}},
			Provenance: kernel.Provenance{
				Analyzer: "eso",
				Parents:  []string{derivedAssertionKey},
			},
		}},
		GateConstraints: []kernel.GateConstraint{{
			Subject: kernel.SubjectRef{ID: "apps/v1/Deployment/demo/app"},
			Requires: []kernel.ConditionRef{{
				Subject: kernel.SubjectRef{
					ID:          declared.Key(),
					AssertionID: kernel.SubjectAssertionID(derivedSubject),
				},
				Name: kernel.ConditionReady,
			}},
			Provenance: kernel.Provenance{
				Analyzer: "eso",
				Parents:  []string{derivedAssertionKey},
			},
		}},
		Supersessions: []kernel.Supersession{{
			SubjectID:         declared.Key(),
			WinnerAssertionID: kernel.SubjectAssertionID(declaredSubject),
			LoserAssertionID:  kernel.SubjectAssertionID(derivedSubject),
			ReasonCode:        "declared-supersedes-derived",
		}},
	}

	resolved, diagnostics := resolveWorld(world)
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %#v", diagnostics)
	}
	if got, want := len(resolved.Subjects), 1; got != want {
		t.Fatalf("resolved subjects len = %d, want %d", got, want)
	}
	if got, want := resolved.Subjects[0].Presence, string(model.PresenceDeclared); got != want {
		t.Fatalf("resolved subject presence = %s, want %s", got, want)
	}
	if got, want := len(resolved.Relations), 0; got != want {
		t.Fatalf("resolved relations len = %d, want %d", got, want)
	}
	if got, want := len(resolved.PlanConstraints), 0; got != want {
		t.Fatalf("resolved plan constraints len = %d, want %d", got, want)
	}
	if got, want := len(resolved.Conditions), 0; got != want {
		t.Fatalf("resolved conditions len = %d, want %d", got, want)
	}
	if got, want := len(resolved.GateConstraints), 0; got != want {
		t.Fatalf("resolved gate constraints len = %d, want %d", got, want)
	}
}

func TestRunAnalysisSupportsResolvedBuildStage(t *testing.T) {
	t.Parallel()

	registry := ext.NewRegistry()
	analyzer := &stageTrackingAnalyzer{
		stages: map[kernel.SnapshotStage]int{},
	}
	registry.Register(analyzer)

	state, err := runAnalysis(context.Background(), registry, kernel.Snapshot{
		InputPath: fixturePath(t, "plain", "app.yaml"),
		RepoRoot:  fixturePath(t, "plain"),
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("runAnalysis() error = %v", err)
	}

	if analyzer.stages[kernel.SnapshotStageBuildRaw] == 0 {
		t.Fatalf("expected build.raw stage to run")
	}
	if analyzer.stages[kernel.SnapshotStageBuildResolved] == 0 {
		t.Fatalf("expected build.resolved stage to run")
	}
	if analyzer.stages[kernel.SnapshotStageObserveRaw] == 0 {
		t.Fatalf("expected observe.raw stage to run")
	}
	if analyzer.stages[kernel.SnapshotStageObserveResolved] == 0 {
		t.Fatalf("expected observe.resolved stage to run")
	}
	if !hasSubjectID(state.world.Subjects, "custom/resolved-subject") {
		t.Fatalf("expected resolved-stage subject in raw world")
	}
	if !hasCondition(state.world.Conditions, "custom/resolved-subject", kernel.ConditionReady) {
		t.Fatalf("expected resolved-stage condition in raw world")
	}
	if !hasGate(state.world.GateConstraints, "custom/dependent-subject", "custom/resolved-subject", kernel.ConditionReady) {
		t.Fatalf("expected resolved-stage gate in raw world")
	}
}

func TestRunAnalysisDoesNotRestartRawForResolvedOnlyOperationalFacts(t *testing.T) {
	t.Parallel()

	registry := ext.NewRegistry()
	analyzer := &resolvedOperationalStageAnalyzer{
		stages: map[kernel.SnapshotStage]int{},
	}
	registry.Register(analyzer)

	state, err := runAnalysis(context.Background(), registry, kernel.Snapshot{
		InputPath: fixturePath(t, "plain", "app.yaml"),
		RepoRoot:  fixturePath(t, "plain"),
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("runAnalysis() error = %v", err)
	}

	if got, want := analyzer.stages[kernel.SnapshotStageBuildRaw], 2; got != want {
		t.Fatalf("build.raw runs = %d, want %d", got, want)
	}
	if got, want := analyzer.stages[kernel.SnapshotStageBuildResolved], 2; got != want {
		t.Fatalf("build.resolved runs = %d, want %d", got, want)
	}
	if !hasCondition(state.world.Conditions, "custom/operational-subject", kernel.ConditionReady) {
		t.Fatalf("expected resolved-only condition in raw world")
	}
	if !hasGate(state.world.GateConstraints, "custom/dependent-subject", "custom/operational-subject", kernel.ConditionReady) {
		t.Fatalf("expected resolved-only gate in raw world")
	}
	if !hasPlanConstraint(state.world, kernel.PlanConstraintMinPhase, "custom/dependent-subject") {
		t.Fatalf("expected resolved-only plan constraint in raw world")
	}
}

func TestAnalyzeReportsUnusedHints(t *testing.T) {
	t.Parallel()

	result, err := Analyze(context.Background(), fixturePath(t, "plain"), Options{
		Hints: []ext.Hint{{
			Kind: "flux.source-binding",
			Payload: map[string]any{
				"sourceKey":    "source.toolkit.fluxcd.io/v1/GitRepository/flux-system/platform",
				"artifactRoot": fixturePath(t, "plain"),
			},
		}},
	})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}
	if !hasDiagnostic(result.Diagnostics, diag.CodeUnusedHint) {
		t.Fatalf("expected unused hint diagnostic, got %#v", result.Diagnostics)
	}
}

func TestFilterDiagnosticsForResolvedWorldIgnoresInactiveAssertionParent(t *testing.T) {
	t.Parallel()

	obj := model.Object{
		Presence: model.PresenceDeclared,
		ID: model.ObjectID{
			Version:   "v1",
			Kind:      "Secret",
			Namespace: "demo",
			Name:      "app-secret",
		},
		Origin: model.Origin{Renderer: "yaml"},
	}
	subject := ext.MustObjectSubject(obj)
	world := kernel.World{Subjects: []kernel.Subject{subject}}

	filtered := filterDiagnosticsForResolvedWorld([]diag.Diagnostic{
		{
			Code:             diag.CodeUnresolvedReference,
			Severity:         diag.Warning,
			Message:          "stale diagnostic",
			SubjectIDs:       []string{obj.Key()},
			AssertionParents: []string{"other-subject|inactive-assertion"},
		},
		{
			Code:             diag.CodeUnresolvedReference,
			Severity:         diag.Warning,
			Message:          "active diagnostic",
			SubjectIDs:       []string{obj.Key()},
			AssertionParents: []string{kernel.SubjectAssertionKey(subject)},
		},
	}, world)

	if got, want := len(filtered), 1; got != want {
		t.Fatalf("filtered diagnostics len = %d, want %d", got, want)
	}
	if got, want := filtered[0].Message, "active diagnostic"; got != want {
		t.Fatalf("filtered diagnostics[0].Message = %q, want %q", got, want)
	}
}

func TestAnalyzeFluxESOFixture(t *testing.T) {
	t.Parallel()

	result, err := Analyze(context.Background(), fixturePath(t, "flux-eso", "flux-system", "kustomizations.yaml"), Options{
		Hints: fluxSourceBindingHint(t, "flux-eso"),
	})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}

	var infra model.Object
	var apps model.Object
	var externalSecret model.Object
	var deployment model.Object
	for _, obj := range result.Objects {
		switch {
		case isFluxKustomizationObject(obj.ID) && obj.ID.Name == "infra":
			infra = obj
		case isFluxKustomizationObject(obj.ID) && obj.ID.Name == "apps":
			apps = obj
		case isExternalSecretObject(obj.ID):
			externalSecret = obj
		case obj.ID.Kind == "Deployment" && obj.ID.Namespace == "apps" && obj.ID.Name == "app":
			deployment = obj
		}
	}

	if infra.Key() == "" || apps.Key() == "" || externalSecret.Key() == "" || deployment.Key() == "" {
		t.Fatalf("expected Flux Kustomizations, ExternalSecret, and Deployment in result")
	}
	if !hasEdge(result.Graph, infra.Key(), apps.Key(), graph.ApplyBefore) {
		t.Fatalf("expected Flux dependsOn edge")
	}
	if !hasEdgeWithReason(result.Graph, externalSecret.Key(), deployment.Key(), graph.ApplyBefore, "flux-managed-dependency") {
		t.Fatalf("expected Flux-managed ordering edge from infra object to apps deployment")
	}
	deploymentAssessment := assessmentFor(result.Assessments, deployment.Key())
	if deploymentAssessment.Certainty != model.RuntimeDependent {
		t.Fatalf("deployment certainty = %s, want %s", deploymentAssessment.Certainty, model.RuntimeDependent)
	}
	lastPhase := result.Plan.Phases[len(result.Plan.Phases)-1]
	if !containsString(lastPhase.SubjectIDs, deployment.Key()) {
		t.Fatalf("expected deployment to end up in the latest apply phase")
	}
}

func fixturePath(t *testing.T, parts ...string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	all := append([]string{filepath.Dir(file), "..", "..", "fixtures"}, parts...)
	return filepath.Join(all...)
}

func hasDiagnostic(items []diag.Diagnostic, code string) bool {
	for _, item := range items {
		if item.Code == code {
			return true
		}
	}
	return false
}

func hasEdge(g graph.Graph, from, to string, kind graph.EdgeKind) bool {
	for _, edge := range g.Edges {
		if edge.From == from && edge.To == to && edge.Kind == kind {
			return true
		}
	}
	return false
}

func hasEdgeWithReason(g graph.Graph, from, to string, kind graph.EdgeKind, reason string) bool {
	for _, edge := range g.Edges {
		if edge.From == from && edge.To == to && edge.Kind == kind && edge.ReasonCode == reason {
			return true
		}
	}
	return false
}

func hasPlanConstraint(world kernel.World, kind, subjectID string) bool {
	for _, item := range world.PlanConstraints {
		if item.Kind != kind {
			continue
		}
		for _, candidate := range item.Subjects {
			if candidate.ID == subjectID {
				return true
			}
		}
	}
	return false
}

func hasSubjectID(items []kernel.Subject, subjectID string) bool {
	for _, item := range items {
		if item.ID == subjectID {
			return true
		}
	}
	return false
}

func hasCondition(items []kernel.ConditionClaim, subjectID, name string) bool {
	for _, item := range items {
		if item.Subject.ID == subjectID && item.Name == name {
			return true
		}
	}
	return false
}

func hasGate(items []kernel.GateConstraint, subjectID, requiredSubjectID, conditionName string) bool {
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

func assessmentFor(items []model.Assessment, objectKey string) model.Assessment {
	for _, item := range items {
		if item.SubjectID == objectKey {
			return item
		}
	}
	return model.Assessment{}
}

func fluxSourceBindingHint(t *testing.T, root string) []ext.Hint {
	t.Helper()
	return []ext.Hint{{
		Kind: "flux.source-binding",
		Payload: map[string]any{
			"sourceKey":    "source.toolkit.fluxcd.io/v1/GitRepository/flux-system/platform",
			"artifactRoot": fixturePath(t, root),
		},
	}}
}

func argocdRepoBindingHint(t *testing.T, root string) []ext.Hint {
	t.Helper()
	return []ext.Hint{{
		Kind: "argocd.repo-binding",
		Payload: map[string]any{
			"repoURL":      "https://example.com/platform.git",
			"artifactRoot": fixturePath(t, root),
		},
	}}
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func nestedString(raw map[string]any, path ...string) string {
	current := raw
	for _, part := range path[:len(path)-1] {
		next, _ := current[part].(map[string]any)
		current = next
		if current == nil {
			return ""
		}
	}
	value, _ := current[path[len(path)-1]].(string)
	return value
}

func deploymentImage(obj model.Object) string {
	spec, _ := obj.Raw["spec"].(map[string]any)
	template, _ := spec["template"].(map[string]any)
	podSpec, _ := template["spec"].(map[string]any)
	containers, _ := podSpec["containers"].([]any)
	if len(containers) == 0 {
		return ""
	}
	container, _ := containers[0].(map[string]any)
	image, _ := container["image"].(string)
	return image
}

func isFluxKustomizationObject(id model.ObjectID) bool {
	return id.Group == "kustomize.toolkit.fluxcd.io" && id.Kind == "Kustomization"
}

func isExternalSecretObject(id model.ObjectID) bool {
	return id.Group == "external-secrets.io" && id.Kind == "ExternalSecret"
}

func isArgoCDApplicationObject(id model.ObjectID) bool {
	return id.Group == "argoproj.io" && id.Kind == "Application"
}

type stageTrackingAnalyzer struct {
	stages map[kernel.SnapshotStage]int
}

func (a *stageTrackingAnalyzer) Name() string {
	return "test.stage-tracking"
}

func (a *stageTrackingAnalyzer) Describe() ext.Descriptor {
	return ext.Descriptor{Name: a.Name()}
}

func (a *stageTrackingAnalyzer) Run(_ context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	a.stages[snapshot.Stage]++

	switch snapshot.Stage {
	case kernel.SnapshotStageBuildRaw:
		return kernel.Fragment{
			Subjects: []kernel.Subject{
				ext.SubjectFromTarget(ext.Target{
					Type:                  ext.TargetTypePath,
					Locator:               snapshot.InputPath,
					PreferredMaterializer: "yaml",
					SourceExtension:       a.Name(),
					Metadata: map[string]string{
						"required": "true",
					},
				}),
				{
					ID:              "custom/raw-subject",
					Kind:            "custom.subject",
					PlanParticipant: true,
					Title:           "raw subject",
					Provenance:      kernel.Provenance{Analyzer: a.Name()},
				},
				{
					ID:              "custom/dependent-subject",
					Kind:            "custom.subject",
					PlanParticipant: true,
					Title:           "dependent subject",
					Provenance:      kernel.Provenance{Analyzer: a.Name()},
				},
			},
		}, nil
	case kernel.SnapshotStageBuildResolved:
		if !hasSubjectID(snapshot.Subjects, "custom/raw-subject") {
			return kernel.Fragment{}, nil
		}
		return kernel.Fragment{
			Subjects: []kernel.Subject{{
				ID:              "custom/resolved-subject",
				Kind:            "custom.subject",
				PlanParticipant: true,
				Title:           "resolved subject",
				Provenance:      kernel.Provenance{Analyzer: a.Name()},
			}},
			Conditions: []kernel.ConditionClaim{{
				Subject:    kernel.SubjectRef{ID: "custom/resolved-subject"},
				Name:       kernel.ConditionReady,
				Provenance: kernel.Provenance{Analyzer: a.Name()},
			}},
			GateConstraints: []kernel.GateConstraint{{
				Subject: kernel.SubjectRef{ID: "custom/dependent-subject"},
				Requires: []kernel.ConditionRef{{
					Subject: kernel.SubjectRef{ID: "custom/resolved-subject"},
					Name:    kernel.ConditionReady,
				}},
				Provenance: kernel.Provenance{Analyzer: a.Name()},
			}},
		}, nil
	default:
		return kernel.Fragment{}, nil
	}
}

type resolvedOperationalStageAnalyzer struct {
	stages map[kernel.SnapshotStage]int
}

func (a *resolvedOperationalStageAnalyzer) Name() string {
	return "test.resolved-operational"
}

func (a *resolvedOperationalStageAnalyzer) Describe() ext.Descriptor {
	return ext.Descriptor{Name: a.Name()}
}

func (a *resolvedOperationalStageAnalyzer) Run(_ context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	a.stages[snapshot.Stage]++

	switch snapshot.Stage {
	case kernel.SnapshotStageBuildRaw:
		return kernel.Fragment{
			Subjects: []kernel.Subject{
				ext.SubjectFromTarget(ext.Target{
					Type:                  ext.TargetTypePath,
					Locator:               snapshot.InputPath,
					PreferredMaterializer: "yaml",
					SourceExtension:       a.Name(),
					Metadata: map[string]string{
						"required": "true",
					},
				}),
				{
					ID:              "custom/operational-subject",
					Kind:            "custom.subject",
					PlanParticipant: true,
					Title:           "operational subject",
					Provenance:      kernel.Provenance{Analyzer: a.Name()},
				},
				{
					ID:              "custom/dependent-subject",
					Kind:            "custom.subject",
					PlanParticipant: true,
					Title:           "dependent subject",
					Provenance:      kernel.Provenance{Analyzer: a.Name()},
				},
			},
		}, nil
	case kernel.SnapshotStageBuildResolved:
		if hasCondition(snapshot.Conditions, "custom/operational-subject", kernel.ConditionReady) {
			return kernel.Fragment{}, nil
		}
		return kernel.Fragment{
			Conditions: []kernel.ConditionClaim{{
				Subject:    kernel.SubjectRef{ID: "custom/operational-subject"},
				Name:       kernel.ConditionReady,
				Provenance: kernel.Provenance{Analyzer: a.Name()},
			}},
			PlanConstraints: []kernel.PlanConstraint{{
				Kind: kernel.PlanConstraintMinPhase,
				Subjects: []kernel.SubjectRef{{
					ID: "custom/dependent-subject",
				}},
				Body: map[string]any{
					"minPhase": 2,
				},
				Provenance: kernel.Provenance{Analyzer: a.Name()},
			}},
			GateConstraints: []kernel.GateConstraint{{
				Subject: kernel.SubjectRef{ID: "custom/dependent-subject"},
				Requires: []kernel.ConditionRef{{
					Subject: kernel.SubjectRef{ID: "custom/operational-subject"},
					Name:    kernel.ConditionReady,
				}},
				Provenance: kernel.Provenance{Analyzer: a.Name()},
			}},
		}, nil
	default:
		return kernel.Fragment{}, nil
	}
}
