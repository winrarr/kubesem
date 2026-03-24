package builtin

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

type ArgoCDApplicationExtension struct{}

func (ArgoCDApplicationExtension) Name() string {
	return "builtin.argocd-application"
}

func (ArgoCDApplicationExtension) Describe() ext.Descriptor {
	return ext.Descriptor{
		Name:        "builtin.argocd-application",
		Description: "Adds Argo CD Application source discovery, local source binding, and managed-object gates.",
		HintSpecs: []ext.HintSpec{{
			Kind:        "argocd.repo-binding",
			Extension:   "builtin.argocd-application",
			Description: "Bind an Argo CD repoURL and optional targetRevision to a local artifact root for offline source materialization.",
			PayloadFields: []ext.HintField{
				{Name: "repoURL", Type: "string", Required: true, Description: "Repository URL from Application source.repoURL."},
				{Name: "artifactRoot", Type: "string", Required: true, Description: "Local directory containing the resolved repository root."},
				{Name: "targetRevision", Type: "string", Required: false, Description: "Optional revision selector for applications that pin targetRevision."},
			},
		}},
	}
}

func (ArgoCDApplicationExtension) Run(_ context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	switch snapshot.Stage {
	case kernel.SnapshotStageBuildResolved:
		return argoCDBuildResolved(snapshot), nil
	case kernel.SnapshotStageObserveResolved:
		return argoCDObserveResolved(snapshot), nil
	default:
		return kernel.Fragment{}, nil
	}
}

func argoCDBuildResolved(snapshot kernel.Snapshot) kernel.Fragment {
	objects := ext.ObjectsFromSubjects(snapshot.Subjects)
	bindings := argoRepoBindings(snapshot.Hints)
	projectsByKey := make(map[string]model.Object)
	managedByApplication := make(map[string][]model.Object)
	for _, obj := range objects {
		if isArgoCDAppProject(obj.ID) {
			projectsByKey[obj.Key()] = obj
		}
		if obj.Origin.SourceObjectKey == "" {
			continue
		}
		managedByApplication[obj.Origin.SourceObjectKey] = append(managedByApplication[obj.Origin.SourceObjectKey], obj)
	}

	fragment := kernel.Fragment{
		Subjects:        make([]kernel.Subject, 0),
		Relations:       make([]kernel.Relation, 0),
		Conditions:      make([]kernel.ConditionClaim, 0),
		GateConstraints: make([]kernel.GateConstraint, 0),
	}

	for _, obj := range objects {
		if !isArgoCDApplication(obj.ID) {
			continue
		}

		fragment.Conditions = append(fragment.Conditions, kernel.ConditionClaim{
			Subject: kernel.SubjectRef{
				ID:          obj.Key(),
				AssertionID: obj.AssertionID,
			},
			Name:  kernel.ConditionReady,
			Title: fmt.Sprintf("%s exposes a Ready condition", obj.ID.ShortRef()),
			Body: map[string]any{
				"reasonCode": "argocd-application-ready",
			},
			Provenance: kernel.Provenance{
				Analyzer: "builtin.argocd-application",
			},
		})

		if project, ok := resolveArgoProject(obj, projectsByKey); ok {
			fragment.Relations = append(fragment.Relations, ext.MustRelation(graph.Edge{
				From:            project.Key(),
				FromAssertionID: project.AssertionID,
				To:              obj.Key(),
				ToAssertionID:   obj.AssertionID,
				Kind:            graph.References,
				ReasonCode:      "argocd-project",
				Explanation:     fmt.Sprintf("%s references Argo CD AppProject %s via spec.project", obj.ID.ShortRef(), project.ID.ShortRef()),
				SourceFieldPath: "spec.project",
				Certainty:       model.Certain,
				Contributor:     "argocd",
			}))
		}

		for _, source := range argoApplicationSources(obj) {
			binding, ok := resolveArgoRepoBinding(bindings, source.RepoURL, source.TargetRevision)
			if !ok || source.Path == "" {
				continue
			}
			discoveredTargets, err := sourceTargetsForBoundPath(binding.ArtifactRoot, source.Path, "builtin.argocd-application", obj.Key(), map[string]string{
				"sourceIndex": strconv.Itoa(source.Index),
			})
			if err != nil {
				continue
			}
			for _, target := range discoveredTargets {
				fragment.Subjects = append(fragment.Subjects, ext.MustTargetSubject(target))
			}
		}

		for _, managed := range managedByApplication[obj.Key()] {
			if managed.Key() == obj.Key() {
				continue
			}
			fragment.GateConstraints = append(fragment.GateConstraints, kernel.GateConstraint{
				Subject: kernel.SubjectRef{
					ID:          managed.Key(),
					AssertionID: managed.AssertionID,
				},
				Requires: []kernel.ConditionRef{{
					Subject: kernel.SubjectRef{
						ID:          obj.Key(),
						AssertionID: obj.AssertionID,
					},
					Name: kernel.ConditionReady,
				}},
				Title: fmt.Sprintf("%s requires Argo CD Application %s to become Ready", managed.ID.ShortRef(), obj.ID.ShortRef()),
				Body: map[string]any{
					"reasonCode": "argocd-application-ready",
				},
				Provenance: kernel.Provenance{
					Analyzer: "builtin.argocd-application",
				},
			})
		}
	}

	kernel.StableSortSubjects(fragment.Subjects)
	kernel.StableSortRelations(fragment.Relations)
	kernel.StableSortConditions(fragment.Conditions)
	kernel.StableSortGateConstraints(fragment.GateConstraints)
	return fragment
}

func argoCDObserveResolved(snapshot kernel.Snapshot) kernel.Fragment {
	objects := ext.ObjectsFromSubjects(snapshot.Subjects)
	bindings := argoRepoBindings(snapshot.Hints)
	projectsByKey := make(map[string]model.Object)
	for _, obj := range objects {
		if isArgoCDAppProject(obj.ID) {
			projectsByKey[obj.Key()] = obj
		}
	}
	fragment := kernel.Fragment{
		Diagnostics: make([]diag.Diagnostic, 0),
		HintUses:    make([]kernel.HintUse, 0),
	}

	for _, obj := range objects {
		if !isArgoCDApplication(obj.ID) {
			continue
		}

		if projectRef, ok := argoApplicationProjectRef(obj); ok {
			if _, exists := projectsByKey[projectRef.Key()]; !exists {
				fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
					Code:       diag.CodeUnresolvedReference,
					Severity:   diag.Warning,
					Message:    fmt.Sprintf("%s references missing Argo CD AppProject %s via spec.project", obj.ID.ShortRef(), projectRef.ShortRef()),
					SubjectIDs: []string{obj.Key()},
					Details: map[string]string{
						"fieldPath": "spec.project",
						"target":    projectRef.Key(),
					},
				})
			}
		}

		for _, source := range argoApplicationSources(obj) {
			if source.Path == "" {
				message := fmt.Sprintf("%s source %s is not a local path materialization candidate", obj.ID.ShortRef(), source.FieldPath)
				if source.Chart != "" {
					message = fmt.Sprintf("%s source %s uses chart %q, which is not materialized offline by the builtin Argo CD analyzer", obj.ID.ShortRef(), source.FieldPath, source.Chart)
				}
				fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
					Code:       diag.CodeUnresolvedSource,
					Severity:   diag.Warning,
					Message:    message,
					SubjectIDs: []string{obj.Key()},
					Details: map[string]string{
						"fieldPath": source.FieldPath,
						"repoURL":   source.RepoURL,
					},
				})
				continue
			}

			binding, ok := resolveArgoRepoBinding(bindings, source.RepoURL, source.TargetRevision)
			if !ok {
				fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
					Code:       diag.CodeUnresolvedSource,
					Severity:   diag.Warning,
					Message:    fmt.Sprintf("%s references repo %q at %s, but no Argo CD repo-binding hint was supplied", obj.ID.ShortRef(), source.RepoURL, source.FieldPath),
					SubjectIDs: []string{obj.Key()},
					Details: map[string]string{
						"fieldPath":      source.FieldPath,
						"repoURL":        source.RepoURL,
						"targetRevision": source.TargetRevision,
						"hintKind":       "argocd.repo-binding",
					},
				})
				continue
			}

			if _, err := sourceTargetsForBoundPath(binding.ArtifactRoot, source.Path, "builtin.argocd-application", obj.Key(), map[string]string{
				"sourceIndex": strconv.Itoa(source.Index),
			}); err != nil {
				fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
					Code:       diag.CodeUnresolvedSource,
					Severity:   diag.Warning,
					Message:    fmt.Sprintf("%s resolves repo %q, but %s path %q could not be materialized locally", obj.ID.ShortRef(), source.RepoURL, source.FieldPath, source.Path),
					SubjectIDs: []string{obj.Key()},
					Details: map[string]string{
						"fieldPath":      source.FieldPath,
						"repoURL":        source.RepoURL,
						"targetRevision": source.TargetRevision,
						"path":           source.Path,
						"artifactRoot":   filepath.Clean(binding.ArtifactRoot),
						"error":          err.Error(),
					},
				})
				continue
			}

			fragment.HintUses = append(fragment.HintUses, kernel.HintUse{
				HintKey:  binding.HintKey,
				Analyzer: "builtin.argocd-application",
				Summary:  fmt.Sprintf("resolved Argo CD source %s for %s", source.FieldPath, obj.ID.ShortRef()),
				SubjectIDs: []string{
					obj.Key(),
				},
			})
		}
	}

	diag.StableSort(fragment.Diagnostics)
	kernel.StableSortHintUses(fragment.HintUses)
	return fragment
}

func argoApplicationProjectRef(obj model.Object) (model.ObjectID, bool) {
	spec, _ := obj.Raw["spec"].(map[string]any)
	project, _ := spec["project"].(string)
	if project == "" || project == "default" {
		return model.ObjectID{}, false
	}

	return model.ObjectID{
		Group:     obj.ID.Group,
		Version:   obj.ID.Version,
		Kind:      "AppProject",
		Namespace: obj.ID.Namespace,
		Name:      project,
	}, true
}

func resolveArgoProject(obj model.Object, projectsByKey map[string]model.Object) (model.Object, bool) {
	projectRef, ok := argoApplicationProjectRef(obj)
	if !ok {
		return model.Object{}, false
	}
	project, ok := projectsByKey[projectRef.Key()]
	return project, ok
}

type argoApplicationSource struct {
	Index          int
	FieldPath      string
	RepoURL        string
	Path           string
	Chart          string
	TargetRevision string
}

type argoRepoBinding struct {
	RepoURL        string
	TargetRevision string
	ArtifactRoot   string
	HintKey        string
}

func argoApplicationSources(obj model.Object) []argoApplicationSource {
	spec, _ := obj.Raw["spec"].(map[string]any)

	sourcesRaw, _ := spec["sources"].([]any)
	if len(sourcesRaw) > 0 {
		sources := make([]argoApplicationSource, 0, len(sourcesRaw))
		for idx, item := range sourcesRaw {
			source, ok := argoApplicationSourceFromMap(item, idx, fmt.Sprintf("spec.sources[%d]", idx))
			if !ok {
				continue
			}
			sources = append(sources, source)
		}
		return sources
	}

	source, ok := argoApplicationSourceFromMap(spec["source"], 0, "spec.source")
	if !ok {
		return nil
	}
	return []argoApplicationSource{source}
}

func argoApplicationSourceFromMap(raw any, index int, fieldPath string) (argoApplicationSource, bool) {
	sourceRaw, _ := raw.(map[string]any)
	if sourceRaw == nil {
		return argoApplicationSource{}, false
	}
	repoURL, _ := sourceRaw["repoURL"].(string)
	path, _ := sourceRaw["path"].(string)
	chart, _ := sourceRaw["chart"].(string)
	targetRevision, _ := sourceRaw["targetRevision"].(string)
	if repoURL == "" && path == "" && chart == "" {
		return argoApplicationSource{}, false
	}
	return argoApplicationSource{
		Index:          index,
		FieldPath:      fieldPath,
		RepoURL:        repoURL,
		Path:           path,
		Chart:          chart,
		TargetRevision: targetRevision,
	}, true
}

func argoRepoBindings(hints []ext.Hint) []argoRepoBinding {
	bindings := make([]argoRepoBinding, 0)
	for _, hint := range hints {
		if hint.Kind != "argocd.repo-binding" {
			continue
		}
		repoURL := ext.HintPayloadString(hint, "repoURL")
		artifactRoot := ext.HintPayloadString(hint, "artifactRoot")
		if repoURL == "" || artifactRoot == "" {
			continue
		}
		bindings = append(bindings, argoRepoBinding{
			RepoURL:        repoURL,
			TargetRevision: ext.HintPayloadString(hint, "targetRevision"),
			ArtifactRoot:   filepath.Clean(artifactRoot),
			HintKey:        kernel.HintKey(hint),
		})
	}
	return bindings
}

func resolveArgoRepoBinding(bindings []argoRepoBinding, repoURL, targetRevision string) (argoRepoBinding, bool) {
	if repoURL == "" {
		return argoRepoBinding{}, false
	}

	for _, binding := range bindings {
		if binding.RepoURL != repoURL {
			continue
		}
		if binding.TargetRevision == targetRevision && targetRevision != "" {
			return binding, true
		}
	}
	for _, binding := range bindings {
		if binding.RepoURL == repoURL && binding.TargetRevision == "" {
			return binding, true
		}
	}
	return argoRepoBinding{}, false
}
