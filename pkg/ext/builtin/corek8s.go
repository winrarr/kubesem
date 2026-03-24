package builtin

import (
	"context"
	"fmt"
	"strings"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
	"kubelens/pkg/refs"
)

type CoreKubernetesSemantics struct{}

func (CoreKubernetesSemantics) Name() string {
	return "builtin.corek8s"
}

func (CoreKubernetesSemantics) Describe() ext.Descriptor {
	return ext.Descriptor{
		Name:        "builtin.corek8s",
		Description: "Adds core Kubernetes dependency edges and offline diagnostics.",
	}
}

func (CoreKubernetesSemantics) Run(_ context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	objects := ext.ObjectsFromSubjects(snapshot.Subjects)
	model.StableSort(objects)

	index := make(map[string]model.Object, len(objects))
	namespaces := map[string]model.Object{}
	crdsByType := map[string][]model.Object{}
	generatedByBase := map[string][]model.Object{}

	for _, obj := range objects {
		index[obj.Key()] = obj
		if obj.ID.Kind == "Namespace" && obj.ID.Group == "" {
			namespaces[obj.ID.Name] = obj
		}
		if obj.ID.Kind == "CustomResourceDefinition" && obj.ID.Group == "apiextensions.k8s.io" {
			if key := crdTypeKey(obj); key != "" {
				crdsByType[key] = append(crdsByType[key], obj)
			}
		}
		if obj.Origin.Generated != nil {
			key := generatedKey(obj.ID.Kind, obj.ID.Namespace, obj.Origin.Generated.BaseName)
			generatedByBase[key] = append(generatedByBase[key], obj)
		}
	}

	fragment := kernel.Fragment{
		Relations:   make([]kernel.Relation, 0),
		Diagnostics: make([]diag.Diagnostic, 0),
	}

	for _, obj := range objects {
		if obj.ID.Namespace != "" && !(obj.ID.Kind == "Namespace" && obj.ID.Group == "") {
			if ns, ok := namespaces[obj.ID.Namespace]; ok {
				fragment.Relations = append(fragment.Relations, ext.MustRelation(graph.Edge{
					From:            ns.Key(),
					FromAssertionID: ns.AssertionID,
					To:              obj.Key(),
					ToAssertionID:   obj.AssertionID,
					Kind:            graph.ApplyBefore,
					ReasonCode:      "namespace-membership",
					Explanation:     fmt.Sprintf("Namespace %q should exist before namespaced resource %s", obj.ID.Namespace, obj.ID.ShortRef()),
					Certainty:       model.Certain,
					Contributor:     "core",
				}))
			} else {
				fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
					Code:       diag.CodeMissingNamespace,
					Severity:   diag.Warning,
					Message:    fmt.Sprintf("%s has namespace %q but no Namespace object is present in the plan", obj.ID.ShortRef(), obj.ID.Namespace),
					SubjectIDs: []string{obj.Key()},
					Details: map[string]string{
						"namespace": obj.ID.Namespace,
					},
				})
			}
		}

		if shouldCheckCRD(obj.ID) {
			key := obj.ID.Group + "/" + obj.ID.Kind
			if crds := crdsByType[key]; len(crds) > 0 {
				for _, crd := range crds {
					fragment.Relations = append(fragment.Relations, ext.MustRelation(graph.Edge{
						From:            crd.Key(),
						FromAssertionID: crd.AssertionID,
						To:              obj.Key(),
						ToAssertionID:   obj.AssertionID,
						Kind:            graph.WaitFor,
						ReasonCode:      "crd-prerequisite",
						Explanation:     fmt.Sprintf("%s should wait for CRD %s to be applied first", obj.ID.ShortRef(), crd.ID.ShortRef()),
						Certainty:       model.Certain,
						Contributor:     "core",
					}))
				}
			} else {
				fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
					Code:       diag.CodeMissingCRD,
					Severity:   diag.Warning,
					Message:    fmt.Sprintf("%s does not have a matching CRD in the rendered set", obj.ID.ShortRef()),
					SubjectIDs: []string{obj.Key()},
					Details: map[string]string{
						"group": obj.ID.Group,
						"kind":  obj.ID.Kind,
					},
				})
			}
		}

		for _, ref := range refs.Extract(obj) {
			targets := resolveReferenceTargets(ref, index, objects)
			if len(targets) == 1 {
				target := targets[0]
				fragment.Relations = append(fragment.Relations, ext.MustRelation(graph.Edge{
					From:            target.Key(),
					FromAssertionID: target.AssertionID,
					To:              obj.Key(),
					ToAssertionID:   obj.AssertionID,
					Kind:            graph.References,
					ReasonCode:      "object-reference",
					Explanation:     fmt.Sprintf("%s references %s via %s", obj.ID.ShortRef(), target.ID.ShortRef(), ref.FieldPath),
					SourceFieldPath: ref.FieldPath,
					Certainty:       model.Certain,
					Contributor:     "refs",
				}))
				if missingKeys := missingReferenceKeys(target, ref); len(missingKeys) > 0 && !ref.Optional {
					fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
						Code:       diag.CodeMissingReferenceKey,
						Severity:   diag.Warning,
						Message:    fmt.Sprintf("%s references %s via %s, but required key %s is not present", obj.ID.ShortRef(), target.ID.ShortRef(), ref.FieldPath, joinQuoted(missingKeys)),
						SubjectIDs: []string{obj.Key(), target.Key()},
						Details: map[string]string{
							"consumer":    obj.Key(),
							"fieldPath":   ref.FieldPath,
							"target":      target.Key(),
							"missingKeys": strings.Join(missingKeys, ","),
						},
					})
				}
				continue
			}
			if len(targets) > 1 {
				diagnosticSubjects := []string{obj.Key()}
				for _, target := range targets {
					fragment.Relations = append(fragment.Relations, ext.MustRelation(graph.Edge{
						From:            target.Key(),
						FromAssertionID: target.AssertionID,
						To:              obj.Key(),
						ToAssertionID:   obj.AssertionID,
						Kind:            graph.UncertainDependency,
						ReasonCode:      "ambiguous-reference",
						Explanation:     fmt.Sprintf("%s may reference %s via %s", obj.ID.ShortRef(), target.ID.ShortRef(), ref.FieldPath),
						SourceFieldPath: ref.FieldPath,
						Certainty:       model.Unknown,
						Contributor:     "refs",
					}))
					diagnosticSubjects = append(diagnosticSubjects, target.Key())
				}
				fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
					Code:       diag.CodeAmbiguousReference,
					Severity:   diag.Warning,
					Message:    fmt.Sprintf("%s references multiple matching candidates for %s via %s", obj.ID.ShortRef(), ref.Target.Kind, ref.FieldPath),
					SubjectIDs: diagnosticSubjects,
					Details: map[string]string{
						"consumer":     obj.Key(),
						"fieldPath":    ref.FieldPath,
						"target":       ref.TargetSelectorString(),
						"matchCount":   fmt.Sprintf("%d", len(targets)),
						"partialMatch": "true",
					},
				})
				continue
			}
			if ref.Optional {
				continue
			}

			ambiguousTargets := generatedByBase[generatedKey(ref.Target.Kind, ref.Target.Namespace, ref.Target.Name)]
			if ref.ExactTarget() && len(ambiguousTargets) > 0 && (ref.Kind == refs.KindSecret || ref.Kind == refs.KindConfigMap) {
				diagObjects := []string{obj.Key()}
				for _, targetObj := range ambiguousTargets {
					fragment.Relations = append(fragment.Relations, ext.MustRelation(graph.Edge{
						From:            targetObj.Key(),
						FromAssertionID: targetObj.AssertionID,
						To:              obj.Key(),
						ToAssertionID:   obj.AssertionID,
						Kind:            graph.UncertainDependency,
						ReasonCode:      "generated-name-ambiguity",
						Explanation:     fmt.Sprintf("%s may depend on generated %s %q via %s", obj.ID.ShortRef(), ref.Target.Kind, ref.Target.Name, ref.FieldPath),
						SourceFieldPath: ref.FieldPath,
						Certainty:       model.Unknown,
						Contributor:     "kustomize",
					}))
					diagObjects = append(diagObjects, targetObj.Key())
				}
				fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
					Code:       diag.CodeGeneratedNameAmbiguity,
					Severity:   diag.Warning,
					Message:    fmt.Sprintf("%s references %s %q, which may map to a generated name", obj.ID.ShortRef(), ref.Target.Kind, ref.Target.Name),
					SubjectIDs: diagObjects,
					Details: map[string]string{
						"consumer":       obj.Key(),
						"fieldPath":      ref.FieldPath,
						"referenceKind":  ref.Target.Kind,
						"referenceName":  ref.Target.Name,
						"referenceScope": ref.Target.Namespace,
					},
				})
				continue
			}

			fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
				Code:       diag.CodeUnresolvedReference,
				Severity:   diag.Warning,
				Message:    fmt.Sprintf("%s references missing %s via %s", obj.ID.ShortRef(), referenceTargetLabel(ref), ref.FieldPath),
				SubjectIDs: []string{obj.Key()},
				Details: map[string]string{
					"fieldPath": ref.FieldPath,
					"target":    ref.TargetSelectorString(),
				},
			})
		}
	}

	kernel.StableSortRelations(fragment.Relations)
	diag.StableSort(fragment.Diagnostics)
	return fragment, nil
}

func resolveReferenceTargets(ref refs.Reference, index map[string]model.Object, objects []model.Object) []model.Object {
	if ref.ExactTarget() {
		if target, ok := index[ref.Target.Key()]; ok {
			return []model.Object{target}
		}
		return nil
	}

	matches := make([]model.Object, 0)
	for _, obj := range objects {
		if ref.Matches(obj.ID) {
			matches = append(matches, obj)
		}
	}
	model.StableSort(matches)
	return matches
}

func referenceTargetLabel(ref refs.Reference) string {
	if ref.MatchAnyVersion || ref.MatchAnyNamespace {
		return ref.TargetSelectorString()
	}
	return ref.Target.ShortRef()
}

func generatedKey(kind, namespace, baseName string) string {
	if namespace == "" {
		namespace = "_cluster"
	}
	return kind + "|" + namespace + "|" + baseName
}

func shouldCheckCRD(id model.ObjectID) bool {
	if id.Group == "" {
		return false
	}
	if id.Kind == "CustomResourceDefinition" && id.Group == "apiextensions.k8s.io" {
		return false
	}
	if builtinAPIGroup(id.Group) {
		return false
	}
	return true
}

func builtinAPIGroup(group string) bool {
	switch group {
	case
		"admissionregistration.k8s.io",
		"apiextensions.k8s.io",
		"apiregistration.k8s.io",
		"apps",
		"authentication.k8s.io",
		"authorization.k8s.io",
		"autoscaling",
		"batch",
		"certificates.k8s.io",
		"coordination.k8s.io",
		"discovery.k8s.io",
		"events.k8s.io",
		"flowcontrol.apiserver.k8s.io",
		"networking.k8s.io",
		"node.k8s.io",
		"policy",
		"rbac.authorization.k8s.io",
		"resource.k8s.io",
		"scheduling.k8s.io",
		"storage.k8s.io":
		return true
	default:
		return false
	}
}

func crdTypeKey(obj model.Object) string {
	spec, _ := obj.Raw["spec"].(map[string]any)
	group, _ := spec["group"].(string)
	names, _ := spec["names"].(map[string]any)
	kind, _ := names["kind"].(string)
	if group == "" || kind == "" {
		return ""
	}
	return group + "/" + kind
}

func missingReferenceKeys(target model.Object, ref refs.Reference) []string {
	if len(ref.Keys) == 0 {
		return nil
	}
	if target.EffectivePresence() != model.PresenceDeclared {
		return nil
	}

	available := map[string]struct{}{}
	switch target.ID.Kind {
	case "Secret":
		addMapKeys(available, nestedStringMap(target.Raw, "data"))
		addMapKeys(available, nestedStringMap(target.Raw, "stringData"))
	case "ConfigMap":
		addMapKeys(available, nestedStringMap(target.Raw, "data"))
		addMapKeys(available, nestedStringMap(target.Raw, "binaryData"))
	default:
		return nil
	}

	missing := make([]string, 0)
	for _, key := range ref.Keys {
		if _, ok := available[key]; ok {
			continue
		}
		missing = append(missing, key)
	}
	return missing
}

func nestedStringMap(raw map[string]any, key string) map[string]any {
	values, _ := raw[key].(map[string]any)
	return values
}

func addMapKeys(dst map[string]struct{}, values map[string]any) {
	for key := range values {
		dst[key] = struct{}{}
	}
}

func joinQuoted(items []string) string {
	if len(items) == 1 {
		return fmt.Sprintf("%q", items[0])
	}
	quoted := make([]string, 0, len(items))
	for _, item := range items {
		quoted = append(quoted, fmt.Sprintf("%q", item))
	}
	return strings.Join(quoted, ", ")
}
