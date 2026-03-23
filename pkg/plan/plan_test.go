package plan

import (
	"testing"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

func TestBuildPhases(t *testing.T) {
	t.Parallel()

	a := object("ConfigMap", "a")
	b := object("Deployment", "b")
	c := object("Deployment", "c")
	world := worldFor(a, b, c)
	world.Relations = append(world.Relations,
		ext.MustRelation(graph.Edge{From: a.Key(), To: b.Key(), Kind: graph.References}),
		ext.MustRelation(graph.Edge{From: b.Key(), To: c.Key(), Kind: graph.ApplyBefore}),
	)

	plan, diagnostics := Build(world)
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %#v", diagnostics)
	}
	if len(plan.Phases) != 3 {
		t.Fatalf("phases len = %d, want 3", len(plan.Phases))
	}
	if got, want := plan.Phases[0].Index, 1; got != want {
		t.Fatalf("phase[0].Index = %d, want %d", got, want)
	}
}

func TestBuildCycleDiagnostics(t *testing.T) {
	t.Parallel()

	a := object("ConfigMap", "a")
	b := object("Deployment", "b")
	world := worldFor(a, b)
	world.Relations = append(world.Relations,
		ext.MustRelation(graph.Edge{From: a.Key(), To: b.Key(), Kind: graph.ApplyBefore}),
		ext.MustRelation(graph.Edge{From: b.Key(), To: a.Key(), Kind: graph.ApplyBefore}),
	)

	plan, diagnostics := Build(world)
	if len(plan.Cycles) != 1 {
		t.Fatalf("cycles len = %d, want 1", len(plan.Cycles))
	}
	if !containsCode(diagnostics, diag.CodeStronglyConnectedCycle) {
		t.Fatalf("expected strongly connected cycle diagnostic")
	}
}

func TestBuildSkipsDerivedObjectsInOutputPhases(t *testing.T) {
	t.Parallel()

	externalSecret := object("ExternalSecret", "app-secret")
	externalSecret.ID.Group = "external-secrets.io"
	externalSecret.ID.Namespace = "demo"
	derivedSecret := object("Secret", "app-secret")
	derivedSecret.ID.Namespace = "demo"
	derivedSecret.Presence = model.PresenceDerived
	deployment := object("Deployment", "app")
	deployment.ID.Group = "apps"
	deployment.ID.Namespace = "demo"

	world := worldFor(externalSecret, derivedSecret, deployment)
	world.Relations = append(world.Relations,
		ext.MustRelation(graph.Edge{From: externalSecret.Key(), To: derivedSecret.Key(), Kind: graph.ApplyBefore}),
		ext.MustRelation(graph.Edge{From: derivedSecret.Key(), To: deployment.Key(), Kind: graph.References}),
	)

	plan, diagnostics := Build(world)
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %#v", diagnostics)
	}
	if len(plan.Phases) != 2 {
		t.Fatalf("phases len = %d, want 2", len(plan.Phases))
	}
	if got, want := len(plan.Phases[1].SubjectIDs), 1; got != want {
		t.Fatalf("phase[1] subject count = %d, want %d", got, want)
	}
	if got, want := plan.Phases[1].SubjectIDs[0], deployment.Key(); got != want {
		t.Fatalf("phase[1] subject = %s, want %s", got, want)
	}
}

func TestBuildHonorsMinPhaseConstraint(t *testing.T) {
	t.Parallel()

	crd := object("CustomResourceDefinition", "widgets.example.com")
	crd.ID.Group = "apiextensions.k8s.io"
	workload := object("Deployment", "app")
	workload.ID.Group = "apps"

	world := worldFor(crd, workload)
	world.PlanConstraints = append(world.PlanConstraints, kernel.PlanConstraint{
		Kind:     kernel.PlanConstraintMinPhase,
		Subjects: []kernel.SubjectRef{{ID: workload.Key()}},
		Body:     map[string]any{"minPhase": 1},
	})

	plan, diagnostics := Build(world)
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %#v", diagnostics)
	}
	if len(plan.Phases) != 2 {
		t.Fatalf("phases len = %d, want 2", len(plan.Phases))
	}
	if got, want := plan.Phases[0].SubjectIDs[0], crd.Key(); got != want {
		t.Fatalf("phase[0] subject = %s, want %s", got, want)
	}
	if got, want := plan.Phases[1].SubjectIDs[0], workload.Key(); got != want {
		t.Fatalf("phase[1] subject = %s, want %s", got, want)
	}
}

func TestBuildHonorsBeforeConstraint(t *testing.T) {
	t.Parallel()

	left := object("Namespace", "infra")
	right := object("Namespace", "apps")
	world := worldFor(left, right)
	world.PlanConstraints = append(world.PlanConstraints, kernel.PlanConstraint{
		Kind:     kernel.PlanConstraintBefore,
		Subjects: []kernel.SubjectRef{{ID: left.Key()}, {ID: right.Key()}},
	})

	plan, diagnostics := Build(world)
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %#v", diagnostics)
	}
	if len(plan.Phases) != 2 {
		t.Fatalf("phases len = %d, want 2", len(plan.Phases))
	}
	if got, want := plan.Phases[0].SubjectIDs[0], left.Key(); got != want {
		t.Fatalf("phase[0] subject = %s, want %s", got, want)
	}
	if got, want := plan.Phases[1].SubjectIDs[0], right.Key(); got != want {
		t.Fatalf("phase[1] subject = %s, want %s", got, want)
	}
}

func TestBuildHonorsExcludeConstraint(t *testing.T) {
	t.Parallel()

	namespace := object("Namespace", "apps")
	deployment := object("Deployment", "app")
	deployment.ID.Group = "apps"
	deployment.ID.Namespace = "apps"
	world := worldFor(namespace, deployment)
	world.PlanConstraints = append(world.PlanConstraints, kernel.PlanConstraint{
		Kind:     kernel.PlanConstraintExclude,
		Subjects: []kernel.SubjectRef{{ID: namespace.Key()}},
	})

	plan, diagnostics := Build(world)
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %#v", diagnostics)
	}
	if len(plan.Phases) != 1 {
		t.Fatalf("phases len = %d, want 1", len(plan.Phases))
	}
	if got, want := plan.Phases[0].SubjectIDs[0], deployment.Key(); got != want {
		t.Fatalf("phase[0] subject = %s, want %s", got, want)
	}
}

func TestBuildHonorsSamePhaseConstraint(t *testing.T) {
	t.Parallel()

	left := object("ConfigMap", "a")
	right := object("Deployment", "b")
	world := worldFor(left, right)
	world.Relations = append(world.Relations, ext.MustRelation(graph.Edge{From: left.Key(), To: right.Key(), Kind: graph.ApplyBefore}))
	world.PlanConstraints = append(world.PlanConstraints, kernel.PlanConstraint{
		Kind:     kernel.PlanConstraintSamePhase,
		Subjects: []kernel.SubjectRef{{ID: left.Key()}, {ID: right.Key()}},
	})

	plan, diagnostics := Build(world)
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %#v", diagnostics)
	}
	if len(plan.Phases) != 1 {
		t.Fatalf("phases len = %d, want 1", len(plan.Phases))
	}
	if got, want := len(plan.Phases[0].SubjectIDs), 2; got != want {
		t.Fatalf("phase[0] subject count = %d, want %d", got, want)
	}
}

func TestBuildHonorsGateConstraint(t *testing.T) {
	t.Parallel()

	prerequisite := object("ConfigMap", "settings")
	workload := object("Deployment", "app")
	workload.ID.Group = "apps"

	world := worldFor(prerequisite, workload)
	world.GateConstraints = append(world.GateConstraints, kernel.GateConstraint{
		Subject: kernel.SubjectRef{ID: workload.Key()},
		Requires: []kernel.ConditionRef{{
			Subject: kernel.SubjectRef{ID: prerequisite.Key()},
			Name:    kernel.ConditionReady,
		}},
	})

	plan, diagnostics := Build(world)
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %#v", diagnostics)
	}
	if len(plan.Phases) != 2 {
		t.Fatalf("phases len = %d, want 2", len(plan.Phases))
	}
	if got, want := plan.Phases[0].SubjectIDs[0], prerequisite.Key(); got != want {
		t.Fatalf("phase[0] subject = %s, want %s", got, want)
	}
	if got, want := plan.Phases[1].SubjectIDs[0], workload.Key(); got != want {
		t.Fatalf("phase[1] subject = %s, want %s", got, want)
	}
}

func object(kind, name string) model.Object {
	return model.Object{
		ID: model.ObjectID{Version: "v1", Kind: kind, Name: name},
		Origin: model.Origin{
			PhaseHint: 1,
		},
	}
}

func worldFor(objects ...model.Object) kernel.World {
	subjects := make([]kernel.Subject, 0, len(objects))
	for _, obj := range objects {
		subjects = append(subjects, ext.MustObjectSubject(obj))
	}
	kernel.StableSortSubjects(subjects)
	return kernel.World{Subjects: subjects}
}

func containsCode(items []diag.Diagnostic, code string) bool {
	for _, item := range items {
		if item.Code == code {
			return true
		}
	}
	return false
}
