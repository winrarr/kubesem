package builtin

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

type ESOExtension struct{}

func (ESOExtension) Name() string {
	return "builtin.eso"
}

func (ESOExtension) Describe() ext.Descriptor {
	return ext.Descriptor{
		Name:        "builtin.eso",
		Description: "Adds ExternalSecret, SecretStore, and derived Secret semantics.",
		HintSpecs: []ext.HintSpec{{
			Kind:        "eso.cluster-resource-namespace",
			Extension:   "builtin.eso",
			Description: "Namespace used by ESO for cluster-scoped store Secret refs when the store spec omits namespace.",
			PayloadFields: []ext.HintField{
				{Name: "namespace", Type: "string", Required: true, Description: "Controller clusterResourceNamespace for ClusterSecretStore Secret refs."},
			},
		}},
	}
}

func (ESOExtension) Run(_ context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	switch snapshot.Stage {
	case kernel.SnapshotStageBuildResolved:
		return esoBuildResolved(snapshot), nil
	case kernel.SnapshotStageObserveResolved:
		return esoObserveResolved(snapshot), nil
	default:
		return kernel.Fragment{}, nil
	}
}

func esoBuildResolved(snapshot kernel.Snapshot) kernel.Fragment {
	objects := ext.ObjectsFromSubjects(snapshot.Subjects)
	objectsByKey := make(map[string]model.Object, len(objects))
	declaredByKey := make(map[string]bool, len(snapshot.Subjects))
	for _, obj := range objects {
		objectsByKey[obj.Key()] = obj
	}
	for _, subject := range snapshot.Subjects {
		if subject.Kind != ext.SubjectKindKubernetesObject {
			continue
		}
		if model.Presence(subject.Presence) == model.PresenceDeclared {
			declaredByKey[subject.ID] = true
		}
	}

	result := kernel.Fragment{
		Subjects:        make([]kernel.Subject, 0),
		Relations:       make([]kernel.Relation, 0),
		Conditions:      make([]kernel.ConditionClaim, 0),
		HintUses:        make([]kernel.HintUse, 0),
		PlanConstraints: make([]kernel.PlanConstraint, 0),
		GateConstraints: make([]kernel.GateConstraint, 0),
	}
	clusterResourceNamespace, clusterResourceNamespaceHintKey := esoClusterResourceNamespace(snapshot.Hints)

	for _, obj := range objects {
		if isExternalSecret(obj.ID) || isExternalSecretStore(obj.ID) {
			result.Conditions = append(result.Conditions, esoReadyCondition(obj))
		}
	}

	for _, obj := range objects {
		if isExternalSecretStore(obj.ID) {
			for _, ref := range externalSecretStoreSecretRefs(obj, clusterResourceNamespace) {
				if ref.NeedsClusterResourceNamespaceHint {
					continue
				}
				target, ok := objectsByKey[ref.Target.Key()]
				if !ok {
					continue
				}
				result.Relations = append(result.Relations, ext.MustRelation(graph.Edge{
					From:            target.Key(),
					FromAssertionID: target.AssertionID,
					To:              obj.Key(),
					ToAssertionID:   obj.AssertionID,
					Kind:            graph.References,
					ReasonCode:      ref.ReasonCode,
					Explanation:     fmt.Sprintf("%s references Secret %s via %s", obj.ID.ShortRef(), target.ID.ShortRef(), ref.FieldPath),
					SourceFieldPath: ref.FieldPath,
					Certainty:       model.Certain,
					Contributor:     "eso",
				}))
				if ref.UsesClusterResourceNamespaceHint && clusterResourceNamespaceHintKey != "" {
					result.HintUses = append(result.HintUses, kernel.HintUse{
						HintKey:  clusterResourceNamespaceHintKey,
						Analyzer: "builtin.eso",
						Summary:  fmt.Sprintf("resolved ClusterSecretStore secret ref %s for %s", ref.FieldPath, obj.ID.ShortRef()),
						SubjectIDs: []string{
							obj.Key(),
						},
					})
				}
			}
		}

		if !isExternalSecret(obj.ID) {
			continue
		}

		for _, ref := range externalSecretTemplateRefs(obj) {
			if target, ok := objectsByKey[ref.Target.Key()]; ok {
				result.Relations = append(result.Relations, ext.MustRelation(graph.Edge{
					From:            target.Key(),
					FromAssertionID: target.AssertionID,
					To:              obj.Key(),
					ToAssertionID:   obj.AssertionID,
					Kind:            graph.References,
					ReasonCode:      ref.ReasonCode,
					Explanation:     fmt.Sprintf("%s references template source %s via %s", obj.ID.ShortRef(), target.ID.ShortRef(), ref.FieldPath),
					SourceFieldPath: ref.FieldPath,
					Certainty:       model.Certain,
					Contributor:     "eso",
				}))
			}
		}

		stores := externalSecretStoreCandidates(obj, objects)
		for _, store := range stores {
			result.Relations = append(result.Relations, ext.MustRelation(graph.Edge{
				From:            store.Key(),
				FromAssertionID: store.AssertionID,
				To:              obj.Key(),
				ToAssertionID:   obj.AssertionID,
				Kind:            graph.WaitFor,
				ReasonCode:      "eso-secret-store",
				Explanation:     fmt.Sprintf("%s waits on ESO store %s via spec.secretStoreRef", obj.ID.ShortRef(), store.ID.ShortRef()),
				SourceFieldPath: "spec.secretStoreRef",
				Certainty:       model.Certain,
				Contributor:     "eso",
			}))
		}
		if len(stores) == 1 {
			result.GateConstraints = append(result.GateConstraints, kernel.GateConstraint{
				Subject: kernel.SubjectRef{
					ID:          obj.Key(),
					AssertionID: obj.AssertionID,
				},
				Requires: []kernel.ConditionRef{{
					Subject: kernel.SubjectRef{
						ID:          stores[0].Key(),
						AssertionID: stores[0].AssertionID,
					},
					Name: kernel.ConditionReady,
				}},
				Title: fmt.Sprintf("%s requires ESO store %s to become Ready", obj.ID.ShortRef(), stores[0].ID.ShortRef()),
				Body: map[string]any{
					"reasonCode":      "eso-secret-store-ready",
					"sourceFieldPath": "spec.secretStoreRef",
				},
				Provenance: kernel.Provenance{
					Analyzer: "builtin.eso",
				},
			})
		}

		target, creates := externalSecretTarget(obj)
		if !creates {
			continue
		}
		if declaredByKey[target.Key()] {
			continue
		}

		metadata := map[string]any{
			"name":      target.Name,
			"namespace": target.Namespace,
		}
		raw := map[string]any{
			"apiVersion": "v1",
			"kind":       "Secret",
			"metadata":   metadata,
		}
		if secretType := externalSecretTemplateType(obj.Raw); secretType != "" {
			raw["type"] = secretType
		}

		derived := model.Object{
			Presence: model.PresenceDerived,
			ID:       target,
			Source:   obj.Source,
			Origin: model.Origin{
				Renderer:        "eso",
				RootPath:        obj.Origin.RootPath,
				PhaseHint:       obj.Origin.PhaseHint,
				SourceObjectKey: obj.Key(),
				Metadata: map[string]string{
					"controller": "external-secrets",
				},
			},
			Raw: raw,
		}

		derivedSubject := ext.MustObjectSubject(derived)
		derived.AssertionID = derivedSubject.AssertionID
		derivedAssertionKey := ext.ObjectAssertionKey(derived)
		if _, exists := objectsByKey[target.Key()]; !exists {
			result.Subjects = append(result.Subjects, derivedSubject)
			result.PlanConstraints = append(result.PlanConstraints, ext.PlanConstraintsFromObject(derived)...)
			result.Relations = append(result.Relations, kernel.Relation{
				From: kernel.SubjectRef{
					ID:          obj.Key(),
					AssertionID: obj.AssertionID,
				},
				To: kernel.SubjectRef{
					ID:          derived.Key(),
					AssertionID: derived.AssertionID,
				},
				Kind:  string(graph.ApplyBefore),
				Title: fmt.Sprintf("%s should exist before ESO can materialize %s", obj.ID.ShortRef(), derived.ID.ShortRef()),
				Body: map[string]any{
					"reasonCode":     "external-secret-target",
					"explanation":    fmt.Sprintf("%s should exist before ESO can materialize %s", obj.ID.ShortRef(), derived.ID.ShortRef()),
					"certainty":      string(model.Certain),
					"contributor":    "eso",
					"planDependency": true,
				},
				Provenance: kernel.Provenance{
					Analyzer: "eso",
					Parents:  []string{derivedAssertionKey},
				},
			})
			result.GateConstraints = append(result.GateConstraints, kernel.GateConstraint{
				Subject: kernel.SubjectRef{
					ID:          derived.Key(),
					AssertionID: derived.AssertionID,
				},
				Requires: []kernel.ConditionRef{{
					Subject: kernel.SubjectRef{
						ID:          obj.Key(),
						AssertionID: obj.AssertionID,
					},
					Name: kernel.ConditionReady,
				}},
				Title: fmt.Sprintf("%s requires ExternalSecret %s to become Ready", derived.ID.ShortRef(), obj.ID.ShortRef()),
				Body: map[string]any{
					"reasonCode": "eso-external-secret-ready",
				},
				Provenance: kernel.Provenance{
					Analyzer: "builtin.eso",
				},
			})
		}
	}

	kernel.StableSortSubjects(result.Subjects)
	kernel.StableSortRelations(result.Relations)
	kernel.StableSortConditions(result.Conditions)
	kernel.StableSortHintUses(result.HintUses)
	kernel.StableSortPlanConstraints(result.PlanConstraints)
	kernel.StableSortGateConstraints(result.GateConstraints)
	return result
}

func esoObserveResolved(snapshot kernel.Snapshot) kernel.Fragment {
	objects := ext.ObjectsFromSubjects(snapshot.Subjects)
	objectsByKey := make(map[string]model.Object, len(objects))
	for _, obj := range objects {
		objectsByKey[obj.Key()] = obj
	}

	fragment := kernel.Fragment{
		Diagnostics:     make([]diag.Diagnostic, 0),
		AssessmentSeeds: make([]model.AssessmentSeed, 0),
	}
	clusterResourceNamespace, _ := esoClusterResourceNamespace(snapshot.Hints)

	for _, obj := range objects {
		if isExternalSecretStore(obj.ID) {
			for _, ref := range externalSecretStoreSecretRefs(obj, clusterResourceNamespace) {
				if ref.NeedsClusterResourceNamespaceHint {
					fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
						Code:       diag.CodeUnresolvedReference,
						Severity:   diag.Warning,
						Message:    fmt.Sprintf("%s references Secret %q via %s, but the namespace depends on ESO clusterResourceNamespace", obj.ID.ShortRef(), ref.Target.Name, ref.FieldPath),
						SubjectIDs: []string{obj.Key()},
						Details: map[string]string{
							"fieldPath": ref.FieldPath,
							"target":    ref.Target.Name,
							"hintKind":  "eso.cluster-resource-namespace",
						},
					})
					continue
				}
				if _, ok := objectsByKey[ref.Target.Key()]; ok {
					continue
				}
				fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
					Code:       diag.CodeUnresolvedReference,
					Severity:   diag.Warning,
					Message:    fmt.Sprintf("%s references missing Secret %s via %s", obj.ID.ShortRef(), ref.Target.ShortRef(), ref.FieldPath),
					SubjectIDs: []string{obj.Key()},
					Details: map[string]string{
						"fieldPath": ref.FieldPath,
						"target":    ref.Target.Key(),
					},
				})
			}
		}

		if !isExternalSecret(obj.ID) {
			continue
		}

		for _, ref := range externalSecretTemplateRefs(obj) {
			if _, ok := objectsByKey[ref.Target.Key()]; ok {
				continue
			}
			fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
				Code:       diag.CodeUnresolvedReference,
				Severity:   diag.Warning,
				Message:    fmt.Sprintf("%s references missing template source %s via %s", obj.ID.ShortRef(), ref.Target.ShortRef(), ref.FieldPath),
				SubjectIDs: []string{obj.Key()},
				Details: map[string]string{
					"fieldPath": ref.FieldPath,
					"target":    ref.Target.Key(),
				},
			})
		}

		if _, ok := externalSecretStoreRef(obj); !ok {
			fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
				Code:       diag.CodeUnresolvedReference,
				Severity:   diag.Warning,
				Message:    fmt.Sprintf("%s does not have a resolvable ESO secretStoreRef", obj.ID.ShortRef()),
				SubjectIDs: []string{obj.Key()},
				Details: map[string]string{
					"fieldPath": "spec.secretStoreRef",
				},
			})
		} else if len(externalSecretStoreCandidates(obj, objects)) == 0 {
			ref, _ := externalSecretStoreRef(obj)
			fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
				Code:       diag.CodeUnresolvedReference,
				Severity:   diag.Warning,
				Message:    fmt.Sprintf("%s references missing ESO store %s via spec.secretStoreRef", obj.ID.ShortRef(), ref.ShortRef()),
				SubjectIDs: []string{obj.Key()},
				Details: map[string]string{
					"fieldPath": "spec.secretStoreRef",
					"target":    ref.Key(),
				},
			})
		}

		derived, ok := externalSecretDerivedSecret(obj)
		if !ok {
			continue
		}
		if existing, exists := objectsByKey[derived.Key()]; exists && existing.IsDeclared() {
			continue
		}
		derivedSubject := ext.MustObjectSubject(derived)
		derived.AssertionID = derivedSubject.AssertionID
		derivedAssertionKey := ext.ObjectAssertionKey(derived)
		fragment.AssessmentSeeds = append(fragment.AssessmentSeeds, model.AssessmentSeed{
			SubjectID:        derived.Key(),
			AssertionID:      derived.AssertionID,
			AssertionParents: []string{derivedAssertionKey},
			Tags:             []model.RiskTag{model.TagRuntimeState},
			Evidence: []model.Evidence{{
				Kind:          model.EvidenceExtension,
				Tag:           model.TagRuntimeState,
				FromSubjectID: obj.Key(),
				Summary:       fmt.Sprintf("ESO may create %s at runtime from %s", derived.ID.ShortRef(), obj.ID.ShortRef()),
				Details: map[string]string{
					"extension": "eso",
				},
			}},
		})
	}

	diag.StableSort(fragment.Diagnostics)
	return fragment
}

func esoReadyCondition(obj model.Object) kernel.ConditionClaim {
	return kernel.ConditionClaim{
		Subject: kernel.SubjectRef{
			ID:          obj.Key(),
			AssertionID: obj.AssertionID,
		},
		Name:  kernel.ConditionReady,
		Title: fmt.Sprintf("%s exposes a Ready condition", obj.ID.ShortRef()),
		Body: map[string]any{
			"reasonCode": "eso-ready-condition",
		},
		Provenance: kernel.Provenance{
			Analyzer: "builtin.eso",
		},
	}
}

func externalSecretStoreCandidates(externalSecret model.Object, objects []model.Object) []model.Object {
	ref, ok := externalSecretStoreRef(externalSecret)
	if !ok {
		return nil
	}

	candidates := make([]model.Object, 0)
	for _, obj := range objects {
		if obj.ID.Group != ref.Group || obj.ID.Version != ref.Version || obj.ID.Kind != ref.Kind || obj.ID.Name != ref.Name {
			continue
		}
		if obj.ID.Namespace != ref.Namespace {
			continue
		}
		candidates = append(candidates, obj)
	}
	model.StableSort(candidates)
	return candidates
}

func externalSecretStoreRef(obj model.Object) (model.ObjectID, bool) {
	spec, _ := obj.Raw["spec"].(map[string]any)
	storeRef, _ := spec["secretStoreRef"].(map[string]any)
	name, _ := storeRef["name"].(string)
	if name == "" {
		return model.ObjectID{}, false
	}

	kind, _ := storeRef["kind"].(string)
	if kind == "" {
		kind = "SecretStore"
	}

	namespace := obj.ID.Namespace
	if kind == "ClusterSecretStore" {
		namespace = ""
	}

	return model.ObjectID{
		Group:     obj.ID.Group,
		Version:   obj.ID.Version,
		Kind:      kind,
		Namespace: namespace,
		Name:      name,
	}, true
}

func externalSecretDerivedSecret(obj model.Object) (model.Object, bool) {
	target, creates := externalSecretTarget(obj)
	if !creates {
		return model.Object{}, false
	}

	metadata := map[string]any{
		"name":      target.Name,
		"namespace": target.Namespace,
	}
	raw := map[string]any{
		"apiVersion": "v1",
		"kind":       "Secret",
		"metadata":   metadata,
	}
	if secretType := externalSecretTemplateType(obj.Raw); secretType != "" {
		raw["type"] = secretType
	}

	return model.Object{
		Presence: model.PresenceDerived,
		ID:       target,
		Source:   obj.Source,
		Origin: model.Origin{
			Renderer:        "eso",
			RootPath:        obj.Origin.RootPath,
			PhaseHint:       obj.Origin.PhaseHint,
			SourceObjectKey: obj.Key(),
			Metadata: map[string]string{
				"controller": "external-secrets",
			},
		},
		Raw: raw,
	}, true
}

type esoReference struct {
	Target     model.ObjectID
	FieldPath  string
	ReasonCode string
}

type esoStoreSecretReference struct {
	Target                            model.ObjectID
	FieldPath                         string
	ReasonCode                        string
	UsesClusterResourceNamespaceHint  bool
	NeedsClusterResourceNamespaceHint bool
}

func externalSecretTemplateRefs(obj model.Object) []esoReference {
	if obj.ID.Namespace == "" {
		return nil
	}

	spec, _ := obj.Raw["spec"].(map[string]any)
	targetRaw, _ := spec["target"].(map[string]any)
	templateRaw, _ := targetRaw["template"].(map[string]any)

	refs := collectESOTemplateRefs(obj.ID.Namespace, "spec.target.template.templateFrom", templateRaw["templateFrom"])
	refs = append(refs, collectESOTemplateRefs(obj.ID.Namespace, "spec.target.templateFrom", targetRaw["templateFrom"])...)
	return refs
}

func collectESOTemplateRefs(namespace, fieldPath string, raw any) []esoReference {
	items, _ := raw.([]any)
	refs := make([]esoReference, 0, len(items))
	for _, item := range items {
		entry, _ := item.(map[string]any)
		if name := nestedStringValue(entry, "configMap", "name"); name != "" {
			refs = append(refs, esoReference{
				Target:     model.ObjectID{Version: "v1", Kind: "ConfigMap", Namespace: namespace, Name: name},
				FieldPath:  fieldPath,
				ReasonCode: "eso-template-from",
			})
		}
		if name := nestedStringValue(entry, "secret", "name"); name != "" {
			refs = append(refs, esoReference{
				Target:     model.ObjectID{Version: "v1", Kind: "Secret", Namespace: namespace, Name: name},
				FieldPath:  fieldPath,
				ReasonCode: "eso-template-from",
			})
		}
	}
	return refs
}

func externalSecretStoreSecretRefs(obj model.Object, clusterResourceNamespace string) []esoStoreSecretReference {
	if !isExternalSecretStore(obj.ID) {
		return nil
	}

	spec, _ := obj.Raw["spec"].(map[string]any)
	refs := make([]esoStoreSecretReference, 0)
	collectESOStoreSecretRefs(obj, spec, "spec", clusterResourceNamespace, &refs)
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].FieldPath == refs[j].FieldPath {
			return refs[i].Target.Key() < refs[j].Target.Key()
		}
		return refs[i].FieldPath < refs[j].FieldPath
	})
	return refs
}

func collectESOStoreSecretRefs(store model.Object, raw any, path string, refsNamespace string, refs *[]esoStoreSecretReference) {
	switch typed := raw.(type) {
	case map[string]any:
		if ref, ok := esoStoreSecretRefAtPath(store, path, typed, refsNamespace); ok {
			*refs = append(*refs, ref)
		}
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			collectESOStoreSecretRefs(store, typed[key], path+"."+key, refsNamespace, refs)
		}
	case []any:
		for idx, item := range typed {
			collectESOStoreSecretRefs(store, item, fmt.Sprintf("%s[%d]", path, idx), refsNamespace, refs)
		}
	}
}

func esoStoreSecretRefAtPath(store model.Object, path string, raw map[string]any, clusterResourceNamespace string) (esoStoreSecretReference, bool) {
	if !strings.HasSuffix(strings.ToLower(lastPathSegment(path)), "secretref") {
		return esoStoreSecretReference{}, false
	}

	name, _ := raw["name"].(string)
	if name == "" {
		return esoStoreSecretReference{}, false
	}

	ref := esoStoreSecretReference{
		Target: model.ObjectID{
			Version: "v1",
			Kind:    "Secret",
			Name:    name,
		},
		FieldPath:  path + ".name",
		ReasonCode: "eso-store-secret-ref",
	}

	switch namespace, _ := raw["namespace"].(string); {
	case namespace != "":
		ref.Target.Namespace = namespace
	case store.ID.Kind == "SecretStore" && store.ID.Namespace != "":
		ref.Target.Namespace = store.ID.Namespace
	case clusterResourceNamespace != "":
		ref.Target.Namespace = clusterResourceNamespace
		ref.UsesClusterResourceNamespaceHint = true
	default:
		ref.NeedsClusterResourceNamespaceHint = true
	}

	return ref, true
}

func esoClusterResourceNamespace(hints []ext.Hint) (string, string) {
	for _, hint := range hints {
		if hint.Kind != "eso.cluster-resource-namespace" {
			continue
		}
		namespace := ext.HintPayloadString(hint, "namespace")
		if namespace == "" {
			continue
		}
		return namespace, kernel.HintKey(hint)
	}
	return "", ""
}

func lastPathSegment(path string) string {
	if path == "" {
		return ""
	}
	lastDot := strings.LastIndex(path, ".")
	if lastDot >= 0 {
		path = path[lastDot+1:]
	}
	if bracket := strings.Index(path, "["); bracket >= 0 {
		path = path[:bracket]
	}
	return path
}

func externalSecretTarget(obj model.Object) (model.ObjectID, bool) {
	if !isExternalSecret(obj.ID) || obj.ID.Namespace == "" {
		return model.ObjectID{}, false
	}

	spec, _ := obj.Raw["spec"].(map[string]any)
	targetRaw, _ := spec["target"].(map[string]any)
	targetName, _ := targetRaw["name"].(string)
	if targetName == "" {
		targetName = obj.ID.Name
	}

	creationPolicy, _ := targetRaw["creationPolicy"].(string)
	switch creationPolicy {
	case "", "Owner", "Orphan":
		return model.ObjectID{
			Version:   "v1",
			Kind:      "Secret",
			Namespace: obj.ID.Namespace,
			Name:      targetName,
		}, true
	default:
		return model.ObjectID{}, false
	}
}

func externalSecretTemplateType(raw map[string]any) string {
	spec, _ := raw["spec"].(map[string]any)
	targetRaw, _ := spec["target"].(map[string]any)
	templateRaw, _ := targetRaw["template"].(map[string]any)
	secretType, _ := templateRaw["type"].(string)
	return secretType
}
