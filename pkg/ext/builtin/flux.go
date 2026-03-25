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
	conditions := make([]kernel.ConditionClaim, 0)
	gates := make([]kernel.GateConstraint, 0)
	hintUses := make([]kernel.HintUse, 0)

	bindings := fluxSourceBindings(snapshot.Hints)
	objectsByKey := make(map[string]model.Object, len(objects))
	managedBySource := make(map[string][]model.Object)
	for _, obj := range objects {
		objectsByKey[obj.Key()] = obj
		if isFluxSource(obj.ID) || isFluxKustomization(obj.ID) {
			conditions = append(conditions, fluxReadyCondition(obj))
		}
		if obj.Origin.SourceObjectKey != "" {
			managedBySource[obj.Origin.SourceObjectKey] = append(managedBySource[obj.Origin.SourceObjectKey], obj)
		}
	}

	for _, obj := range objects {
		if !isFluxKustomization(obj.ID) {
			continue
		}

		for _, ref := range fluxConfigRefs(obj) {
			target, ok := objectsByKey[ref.Target.Key()]
			if !ok {
				if ref.Optional {
					continue
				}
				diagnostics = append(diagnostics, diag.Diagnostic{
					Code:       diag.CodeUnresolvedReference,
					Severity:   diag.Warning,
					Message:    fmt.Sprintf("%s references missing %s via %s", obj.ID.ShortRef(), ref.Target.ShortRef(), ref.FieldPath),
					SubjectIDs: []string{obj.Key()},
					Details: map[string]string{
						"fieldPath": ref.FieldPath,
						"target":    ref.Target.Key(),
					},
				})
				continue
			}
			relations = append(relations, ext.MustRelation(graph.Edge{
				From:            target.Key(),
				FromAssertionID: target.AssertionID,
				To:              obj.Key(),
				ToAssertionID:   obj.AssertionID,
				Kind:            graph.References,
				ReasonCode:      ref.ReasonCode,
				Explanation:     fmt.Sprintf("%s references %s via %s", obj.ID.ShortRef(), target.ID.ShortRef(), ref.FieldPath),
				SourceFieldPath: ref.FieldPath,
				Certainty:       model.Certain,
				Contributor:     "flux",
			}))
		}

		for _, ref := range fluxHealthCheckRefs(obj) {
			target, ok := objectsByKey[ref.Target.Key()]
			if !ok {
				diagnostics = append(diagnostics, diag.Diagnostic{
					Code:       diag.CodeUnresolvedReference,
					Severity:   diag.Warning,
					Message:    fmt.Sprintf("%s references missing health check target %s via %s", obj.ID.ShortRef(), ref.Target.ShortRef(), ref.FieldPath),
					SubjectIDs: []string{obj.Key()},
					Details: map[string]string{
						"fieldPath": ref.FieldPath,
						"target":    ref.Target.Key(),
					},
				})
				continue
			}
			relations = append(relations, ext.MustRelation(graph.Edge{
				From:            target.Key(),
				FromAssertionID: target.AssertionID,
				To:              obj.Key(),
				ToAssertionID:   obj.AssertionID,
				Kind:            graph.WaitFor,
				ReasonCode:      "flux-health-check",
				Explanation:     fmt.Sprintf("%s waits on health check target %s via %s", obj.ID.ShortRef(), target.ID.ShortRef(), ref.FieldPath),
				SourceFieldPath: ref.FieldPath,
				Certainty:       model.Certain,
				Contributor:     "flux",
			}))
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

		if source, ok := objectsByKey[sourceRef.Key()]; ok {
			relations = append(relations, ext.MustRelation(graph.Edge{
				From:            source.Key(),
				FromAssertionID: source.AssertionID,
				To:              obj.Key(),
				ToAssertionID:   obj.AssertionID,
				Kind:            graph.References,
				ReasonCode:      "flux-source-ref",
				Explanation:     fmt.Sprintf("%s references Flux source %s via spec.sourceRef", obj.ID.ShortRef(), source.ID.ShortRef()),
				SourceFieldPath: "spec.sourceRef",
				Certainty:       model.Certain,
				Contributor:     "flux",
			}))
			gates = append(gates, kernel.GateConstraint{
				Subject: kernel.SubjectRef{
					ID:          obj.Key(),
					AssertionID: obj.AssertionID,
				},
				Requires: []kernel.ConditionRef{{
					Subject: kernel.SubjectRef{
						ID:          source.Key(),
						AssertionID: source.AssertionID,
					},
					Name: kernel.ConditionReady,
				}},
				Title: fmt.Sprintf("%s requires Flux source %s to become Ready", obj.ID.ShortRef(), source.ID.ShortRef()),
				Body: map[string]any{
					"reasonCode":      "flux-source-ready",
					"sourceFieldPath": "spec.sourceRef",
				},
				Provenance: kernel.Provenance{
					Analyzer: "builtin.flux-kustomization",
				},
			})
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

		path := fluxSpecPath(obj.Raw)
		if path != "" {
			discoveredTargets, err := sourceTargetsForBoundPath(artifactRoot, path, "builtin.flux-kustomization", obj.Key(), nil)
			if err != nil {
				diagnostics = append(diagnostics, diag.Diagnostic{
					Code:       diag.CodeUnresolvedSource,
					Severity:   diag.Warning,
					Message:    fmt.Sprintf("%s resolves Flux source %s, but spec.path %q could not be materialized locally", obj.ID.ShortRef(), sourceRef.ShortRef(), path),
					SubjectIDs: []string{obj.Key()},
					Details: map[string]string{
						"fieldPath": "spec.path",
						"source":    sourceRef.Key(),
						"path":      path,
						"error":     err.Error(),
					},
				})
			} else {
				for _, target := range discoveredTargets {
					target.PreferredMaterializer = fluxManagedMaterializer
					targets = append(targets, ext.MustTargetSubject(target))
				}
				hintUses = append(hintUses, kernel.HintUse{
					HintKey:  bindingHintKey(snapshot.Hints, sourceRef.Key()),
					Analyzer: "builtin.flux-kustomization",
					Summary:  fmt.Sprintf("resolved Flux source %s for %s", sourceRef.ShortRef(), obj.ID.ShortRef()),
					SubjectIDs: []string{
						obj.Key(),
					},
				})
			}
		}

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
				gates = append(gates, kernel.GateConstraint{
					Subject: kernel.SubjectRef{
						ID:          obj.Key(),
						AssertionID: obj.AssertionID,
					},
					Requires: []kernel.ConditionRef{{
						Subject: kernel.SubjectRef{
							ID:          target.Key(),
							AssertionID: target.AssertionID,
						},
						Name: kernel.ConditionReady,
					}},
					Title: fmt.Sprintf("%s requires Flux Kustomization %s to become Ready", obj.ID.ShortRef(), target.ID.ShortRef()),
					Body: map[string]any{
						"reasonCode":      "flux-depends-on-ready",
						"sourceFieldPath": "spec.dependsOn",
					},
					Provenance: kernel.Provenance{
						Analyzer: "builtin.flux-kustomization",
					},
				})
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

		for _, managed := range managedBySource[obj.Key()] {
			if managed.Key() == obj.Key() {
				continue
			}
			gates = append(gates, kernel.GateConstraint{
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
				Title: fmt.Sprintf("%s requires Flux Kustomization %s to become Ready", managed.ID.ShortRef(), obj.ID.ShortRef()),
				Body: map[string]any{
					"reasonCode": "flux-kustomization-ready",
				},
				Provenance: kernel.Provenance{
					Analyzer: "builtin.flux-kustomization",
				},
			})
		}
	}

	kernel.StableSortSubjects(targets)
	kernel.StableSortRelations(relations)
	kernel.StableSortConditions(conditions)
	kernel.StableSortGateConstraints(gates)
	diag.StableSort(diagnostics)
	kernel.StableSortHintUses(hintUses)
	return kernel.Fragment{
		Subjects:        targets,
		Relations:       relations,
		Conditions:      conditions,
		GateConstraints: gates,
		Diagnostics:     diagnostics,
		HintUses:        hintUses,
	}, nil
}

func fluxReadyCondition(obj model.Object) kernel.ConditionClaim {
	return kernel.ConditionClaim{
		Subject: kernel.SubjectRef{
			ID:          obj.Key(),
			AssertionID: obj.AssertionID,
		},
		Name:  kernel.ConditionReady,
		Title: fmt.Sprintf("%s exposes a Ready condition", obj.ID.ShortRef()),
		Body: map[string]any{
			"reasonCode": "flux-ready-condition",
		},
		Provenance: kernel.Provenance{
			Analyzer: "builtin.flux-kustomization",
		},
	}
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

type fluxReference struct {
	Target     model.ObjectID
	FieldPath  string
	ReasonCode string
	Optional   bool
}

func fluxConfigRefs(obj model.Object) []fluxReference {
	spec, _ := obj.Raw["spec"].(map[string]any)
	refs := make([]fluxReference, 0, 4)

	if name := nestedStringValue(spec, "decryption", "secretRef", "name"); name != "" && obj.ID.Namespace != "" {
		refs = append(refs, fluxReference{
			Target:     model.ObjectID{Version: "v1", Kind: "Secret", Namespace: obj.ID.Namespace, Name: name},
			FieldPath:  "spec.decryption.secretRef.name",
			ReasonCode: "flux-decryption-secret",
		})
	}
	if name := nestedStringValue(spec, "kubeConfig", "secretRef", "name"); name != "" && obj.ID.Namespace != "" {
		refs = append(refs, fluxReference{
			Target:     model.ObjectID{Version: "v1", Kind: "Secret", Namespace: obj.ID.Namespace, Name: name},
			FieldPath:  "spec.kubeConfig.secretRef.name",
			ReasonCode: "flux-kubeconfig-secret",
		})
	}

	postBuild, _ := spec["postBuild"].(map[string]any)
	substituteFromRaw, _ := postBuild["substituteFrom"].([]any)
	for _, item := range substituteFromRaw {
		entry, _ := item.(map[string]any)
		kind, _ := entry["kind"].(string)
		name, _ := entry["name"].(string)
		if name == "" || obj.ID.Namespace == "" {
			continue
		}
		version := "v1"
		targetKind := kind
		switch kind {
		case "Secret", "ConfigMap":
		default:
			continue
		}
		optional, _ := entry["optional"].(bool)
		refs = append(refs, fluxReference{
			Target:     model.ObjectID{Version: version, Kind: targetKind, Namespace: obj.ID.Namespace, Name: name},
			FieldPath:  "spec.postBuild.substituteFrom",
			ReasonCode: "flux-postbuild-substitute-from",
			Optional:   optional,
		})
	}

	return refs
}

func fluxHealthCheckRefs(obj model.Object) []fluxReference {
	spec, _ := obj.Raw["spec"].(map[string]any)
	healthChecksRaw, _ := spec["healthChecks"].([]any)
	refs := make([]fluxReference, 0, len(healthChecksRaw))
	for _, item := range healthChecksRaw {
		entry, _ := item.(map[string]any)
		apiVersion, _ := entry["apiVersion"].(string)
		kind, _ := entry["kind"].(string)
		name, _ := entry["name"].(string)
		if kind == "" || name == "" {
			continue
		}
		group, version := splitAPIVersion(apiVersion)
		if version == "" {
			continue
		}
		namespace, _ := entry["namespace"].(string)
		if namespace == "" && obj.ID.Namespace != "" {
			namespace = obj.ID.Namespace
		}
		refs = append(refs, fluxReference{
			Target: model.ObjectID{
				Group:     group,
				Version:   version,
				Kind:      kind,
				Namespace: namespace,
				Name:      name,
			},
			FieldPath:  "spec.healthChecks",
			ReasonCode: "flux-health-check",
		})
	}
	return refs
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
