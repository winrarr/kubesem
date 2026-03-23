package builtin

import (
	"context"
	"fmt"
	"path/filepath"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

type FluxKustomizationExtension struct{}

func (FluxKustomizationExtension) Name() string {
	return "builtin.flux-kustomization"
}

func (FluxKustomizationExtension) Describe() ext.Descriptor {
	return ext.Descriptor{
		Name:        "builtin.flux-kustomization",
		Description: "Adds Flux Kustomization discovery and dependency semantics.",
		HintSpecs: []ext.HintSpec{{
			Kind:        "flux.source-binding",
			Extension:   "builtin.flux-kustomization",
			Description: "Bind a Flux sourceRef to a local artifact root so spec.path can be materialized offline.",
			PayloadFields: []ext.HintField{
				{Name: "sourceKey", Type: "string", Required: true, Description: "Full object key of the referenced Flux source object."},
				{Name: "artifactRoot", Type: "string", Required: true, Description: "Local directory containing the resolved source artifact root."},
			},
		}},
	}
}

func (FluxKustomizationExtension) Run(_ context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	objects := ext.ObjectsFromSubjects(snapshot.Subjects)
	targets := make([]kernel.Subject, 0)
	diagnostics := make([]diag.Diagnostic, 0)
	relations := make([]kernel.Relation, 0)
	hintUses := make([]kernel.HintUse, 0)

	bindings := fluxSourceBindings(snapshot.Hints)
	objectsByKey := make(map[string]model.Object, len(objects))
	managedBySource := make(map[string][]model.Object)
	for _, obj := range objects {
		objectsByKey[obj.Key()] = obj
		if obj.Origin.SourceObjectKey != "" {
			managedBySource[obj.Origin.SourceObjectKey] = append(managedBySource[obj.Origin.SourceObjectKey], obj)
		}
	}

	for _, obj := range objects {
		if !model.IsFluxKustomization(obj.ID) {
			continue
		}

		path := fluxSpecPath(obj.Raw)
		if path == "" {
			continue
		}

		sourceRef, ok := fluxSourceRef(obj)
		if !ok {
			diagnostics = append(diagnostics, diag.Diagnostic{
				Code:       diag.CodeUnresolvedSource,
				Severity:   diag.Warning,
				Message:    fmt.Sprintf("%s does not have a resolvable Flux sourceRef for offline materialization", obj.ID.ShortRef()),
				SubjectIDs: []string{obj.Key()},
				Details: map[string]string{
					"fieldPath": "spec.sourceRef",
				},
			})
			continue
		}

		artifactRoot, ok := bindings[sourceRef.Key()]
		if !ok {
			diagnostics = append(diagnostics, diag.Diagnostic{
				Code:       diag.CodeUnresolvedSource,
				Severity:   diag.Warning,
				Message:    fmt.Sprintf("%s references Flux source %s, but no local source-binding hint was supplied", obj.ID.ShortRef(), sourceRef.ShortRef()),
				SubjectIDs: []string{obj.Key()},
				Details: map[string]string{
					"fieldPath": "spec.sourceRef",
					"source":    sourceRef.Key(),
					"hintKind":  "flux.source-binding",
				},
			})
			continue
		}

		targetPath := filepath.Clean(filepath.Join(artifactRoot, path))
		targets = append(targets, ext.MustTargetSubject(newPathTarget(targetPath, preferredMaterializerForPath(targetPath), "builtin.flux-kustomization", obj.Key(), nil)))
		hintUses = append(hintUses, kernel.HintUse{
			HintKey:  bindingHintKey(snapshot.Hints, sourceRef.Key()),
			Analyzer: "builtin.flux-kustomization",
			Summary:  fmt.Sprintf("resolved Flux source %s for %s", sourceRef.ShortRef(), obj.ID.ShortRef()),
			SubjectIDs: []string{
				obj.Key(),
			},
		})

		for _, dep := range fluxDependsOn(obj) {
			targetID := model.ObjectID{
				Group:     "kustomize.toolkit.fluxcd.io",
				Version:   obj.ID.Version,
				Kind:      "Kustomization",
				Namespace: dep.Namespace,
				Name:      dep.Name,
			}
			target, ok := objectsByKey[targetID.Key()]
			if ok {
				relations = append(relations, ext.MustRelation(graph.Edge{
					From:            target.Key(),
					FromAssertionID: target.AssertionID,
					To:              obj.Key(),
					ToAssertionID:   obj.AssertionID,
					Kind:            graph.ApplyBefore,
					ReasonCode:      "flux-depends-on",
					Explanation:     fmt.Sprintf("%s depends on Flux Kustomization %s via spec.dependsOn", obj.ID.ShortRef(), target.ID.ShortRef()),
					SourceFieldPath: "spec.dependsOn",
					Certainty:       model.Certain,
					Contributor:     "flux",
				}))
				for _, upstream := range managedBySource[target.Key()] {
					for _, downstream := range managedBySource[obj.Key()] {
						relations = append(relations, ext.MustRelation(graph.Edge{
							From:            upstream.Key(),
							FromAssertionID: upstream.AssertionID,
							To:              downstream.Key(),
							ToAssertionID:   downstream.AssertionID,
							Kind:            graph.ApplyBefore,
							ReasonCode:      "flux-managed-dependency",
							Explanation:     fmt.Sprintf("%s should be applied before %s because their source Flux Kustomizations are ordered by spec.dependsOn", upstream.ID.ShortRef(), downstream.ID.ShortRef()),
							SourceFieldPath: "spec.dependsOn",
							Certainty:       model.Certain,
							Contributor:     "flux",
						}))
					}
				}
				continue
			}

			diagnostics = append(diagnostics, diag.Diagnostic{
				Code:       diag.CodeUnresolvedReference,
				Severity:   diag.Warning,
				Message:    fmt.Sprintf("%s references missing Kustomization %q via spec.dependsOn", obj.ID.ShortRef(), targetID.Name),
				SubjectIDs: []string{obj.Key()},
				Details: map[string]string{
					"fieldPath": "spec.dependsOn",
					"target":    targetID.Key(),
				},
			})
		}
	}

	kernel.StableSortSubjects(targets)
	kernel.StableSortRelations(relations)
	diag.StableSort(diagnostics)
	kernel.StableSortHintUses(hintUses)
	return kernel.Fragment{
		Subjects:    targets,
		Relations:   relations,
		Diagnostics: diagnostics,
		HintUses:    hintUses,
	}, nil
}

func fluxSpecPath(raw map[string]any) string {
	spec, _ := raw["spec"].(map[string]any)
	path, _ := spec["path"].(string)
	return path
}

func fluxSourceRef(obj model.Object) (model.ObjectID, bool) {
	spec, _ := obj.Raw["spec"].(map[string]any)
	sourceRef, _ := spec["sourceRef"].(map[string]any)
	kind, _ := sourceRef["kind"].(string)
	name, _ := sourceRef["name"].(string)
	if kind == "" || name == "" {
		return model.ObjectID{}, false
	}

	group := "source.toolkit.fluxcd.io"
	version := "v1"
	if apiVersion, _ := sourceRef["apiVersion"].(string); apiVersion != "" {
		group, version = splitAPIVersion(apiVersion)
	}

	namespace, _ := sourceRef["namespace"].(string)
	if namespace == "" {
		namespace = obj.ID.Namespace
	}

	return model.ObjectID{
		Group:     group,
		Version:   version,
		Kind:      kind,
		Namespace: namespace,
		Name:      name,
	}, true
}

func fluxDependsOn(obj model.Object) []model.NamespacedName {
	spec, _ := obj.Raw["spec"].(map[string]any)
	dependsOnRaw, _ := spec["dependsOn"].([]any)
	dependsOn := make([]model.NamespacedName, 0, len(dependsOnRaw))
	for _, item := range dependsOnRaw {
		entry, _ := item.(map[string]any)
		name, _ := entry["name"].(string)
		if name == "" {
			continue
		}
		namespace, _ := entry["namespace"].(string)
		if namespace == "" {
			namespace = obj.ID.Namespace
		}
		dependsOn = append(dependsOn, model.NamespacedName{
			Namespace: namespace,
			Name:      name,
		})
	}
	return dependsOn
}

func fluxSourceBindings(hints []ext.Hint) map[string]string {
	bindings := map[string]string{}
	for _, hint := range hints {
		if hint.Kind != "flux.source-binding" {
			continue
		}
		sourceKey := ext.HintPayloadString(hint, "sourceKey")
		artifactRoot := ext.HintPayloadString(hint, "artifactRoot")
		if sourceKey == "" || artifactRoot == "" {
			continue
		}
		bindings[sourceKey] = filepath.Clean(artifactRoot)
	}
	return bindings
}

func bindingHintKey(hints []ext.Hint, sourceKey string) string {
	for _, hint := range hints {
		if hint.Kind != "flux.source-binding" {
			continue
		}
		if ext.HintPayloadString(hint, "sourceKey") != sourceKey {
			continue
		}
		return kernel.HintKey(hint)
	}
	return ""
}

func splitAPIVersion(apiVersion string) (string, string) {
	for idx := range apiVersion {
		if apiVersion[idx] == '/' {
			return apiVersion[:idx], apiVersion[idx+1:]
		}
	}
	return "", apiVersion
}
