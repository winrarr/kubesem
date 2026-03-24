package builtin

import (
	"context"
	"fmt"
	"sort"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

type CertManagerExtension struct{}

func (CertManagerExtension) Name() string {
	return "builtin.cert-manager"
}

func (CertManagerExtension) Describe() ext.Descriptor {
	return ext.Descriptor{
		Name:        "builtin.cert-manager",
		Description: "Adds cert-manager issuer, certificate, and derived Secret semantics.",
	}
}

func (CertManagerExtension) Run(_ context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	switch snapshot.Stage {
	case kernel.SnapshotStageBuildResolved:
		return certManagerBuildResolved(snapshot), nil
	case kernel.SnapshotStageObserveResolved:
		return certManagerObserveResolved(snapshot), nil
	default:
		return kernel.Fragment{}, nil
	}
}

func certManagerBuildResolved(snapshot kernel.Snapshot) kernel.Fragment {
	objects := ext.ObjectsFromSubjects(snapshot.Subjects)
	objectsByKey := make(map[string]model.Object, len(objects))
	for _, obj := range objects {
		objectsByKey[obj.Key()] = obj
	}

	fragment := kernel.Fragment{
		Subjects:        make([]kernel.Subject, 0),
		Relations:       make([]kernel.Relation, 0),
		Conditions:      make([]kernel.ConditionClaim, 0),
		PlanConstraints: make([]kernel.PlanConstraint, 0),
		GateConstraints: make([]kernel.GateConstraint, 0),
	}

	for _, obj := range objects {
		switch {
		case isCertManagerIssuer(obj.ID):
			fragment.Conditions = append(fragment.Conditions, certManagerReadyCondition(obj))
			for _, ref := range certManagerIssuerSecretRefs(obj) {
				if target, ok := objectsByKey[ref.Target.Key()]; ok {
					fragment.Relations = append(fragment.Relations, ext.MustRelation(graph.Edge{
						From:            target.Key(),
						FromAssertionID: target.AssertionID,
						To:              obj.Key(),
						ToAssertionID:   obj.AssertionID,
						Kind:            graph.References,
						ReasonCode:      ref.ReasonCode,
						Explanation:     fmt.Sprintf("%s references Secret %s via %s", obj.ID.ShortRef(), target.ID.ShortRef(), ref.FieldPath),
						SourceFieldPath: ref.FieldPath,
						Certainty:       model.Certain,
						Contributor:     "cert-manager",
					}))
				}
			}
		case isCertificate(obj.ID):
			fragment.Conditions = append(fragment.Conditions, certManagerReadyCondition(obj))
			for _, ref := range certManagerCertificateSecretRefs(obj) {
				if target, ok := objectsByKey[ref.Target.Key()]; ok {
					fragment.Relations = append(fragment.Relations, ext.MustRelation(graph.Edge{
						From:            target.Key(),
						FromAssertionID: target.AssertionID,
						To:              obj.Key(),
						ToAssertionID:   obj.AssertionID,
						Kind:            graph.References,
						ReasonCode:      ref.ReasonCode,
						Explanation:     fmt.Sprintf("%s references Secret %s via %s", obj.ID.ShortRef(), target.ID.ShortRef(), ref.FieldPath),
						SourceFieldPath: ref.FieldPath,
						Certainty:       model.Certain,
						Contributor:     "cert-manager",
					}))
				}
			}

			issuers := certManagerIssuerCandidates(obj, objects)
			for _, issuer := range issuers {
				fragment.Relations = append(fragment.Relations, ext.MustRelation(graph.Edge{
					From:            issuer.Key(),
					FromAssertionID: issuer.AssertionID,
					To:              obj.Key(),
					ToAssertionID:   obj.AssertionID,
					Kind:            graph.WaitFor,
					ReasonCode:      "cert-manager-issuer",
					Explanation:     fmt.Sprintf("%s waits on cert-manager issuer %s", obj.ID.ShortRef(), issuer.ID.ShortRef()),
					SourceFieldPath: "spec.issuerRef",
					Certainty:       model.Certain,
					Contributor:     "cert-manager",
				}))
			}
			if len(issuers) == 1 {
				fragment.GateConstraints = append(fragment.GateConstraints, kernel.GateConstraint{
					Subject: kernel.SubjectRef{
						ID:          obj.Key(),
						AssertionID: obj.AssertionID,
					},
					Requires: []kernel.ConditionRef{{
						Subject: kernel.SubjectRef{
							ID:          issuers[0].Key(),
							AssertionID: issuers[0].AssertionID,
						},
						Name: kernel.ConditionReady,
					}},
					Title: fmt.Sprintf("%s requires issuer %s to become Ready", obj.ID.ShortRef(), issuers[0].ID.ShortRef()),
					Body: map[string]any{
						"reasonCode":      "cert-manager-issuer-ready",
						"sourceFieldPath": "spec.issuerRef",
					},
					Provenance: kernel.Provenance{
						Analyzer: "builtin.cert-manager",
					},
				})
			}

			derived, ok := certificateDerivedSecret(obj)
			if !ok {
				continue
			}
			if existing, exists := objectsByKey[derived.Key()]; exists && existing.IsDeclared() {
				continue
			}

			derivedSubject := ext.MustObjectSubject(derived)
			derived.AssertionID = derivedSubject.AssertionID
			fragment.Subjects = append(fragment.Subjects, derivedSubject)
			fragment.PlanConstraints = append(fragment.PlanConstraints, ext.PlanConstraintsFromObject(derived)...)
			fragment.Relations = append(fragment.Relations, ext.MustRelation(graph.Edge{
				From:            obj.Key(),
				FromAssertionID: obj.AssertionID,
				To:              derived.Key(),
				ToAssertionID:   derived.AssertionID,
				Kind:            graph.ApplyBefore,
				ReasonCode:      "cert-manager-secret-target",
				Explanation:     fmt.Sprintf("%s should exist before cert-manager can materialize %s", obj.ID.ShortRef(), derived.ID.ShortRef()),
				Certainty:       model.Certain,
				Contributor:     "cert-manager",
			}))
			fragment.GateConstraints = append(fragment.GateConstraints, kernel.GateConstraint{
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
				Title: fmt.Sprintf("%s requires certificate %s to become Ready", derived.ID.ShortRef(), obj.ID.ShortRef()),
				Body: map[string]any{
					"reasonCode": "cert-manager-certificate-ready",
				},
				Provenance: kernel.Provenance{
					Analyzer: "builtin.cert-manager",
				},
			})
		}
	}

	for _, obj := range objects {
		for _, derived := range ingressShimCertificates(obj) {
			if existing, exists := objectsByKey[derived.Key()]; exists {
				if existing.IsDeclared() {
					continue
				}
				continue
			}
			derivedSubject := ext.MustObjectSubject(derived)
			derived.AssertionID = derivedSubject.AssertionID
			objectsByKey[derived.Key()] = derived
			fragment.Subjects = append(fragment.Subjects, derivedSubject)
			fragment.PlanConstraints = append(fragment.PlanConstraints, ext.PlanConstraintsFromObject(derived)...)
			fragment.Relations = append(fragment.Relations, ext.MustRelation(graph.Edge{
				From:            obj.Key(),
				FromAssertionID: obj.AssertionID,
				To:              derived.Key(),
				ToAssertionID:   derived.AssertionID,
				Kind:            graph.ApplyBefore,
				ReasonCode:      "cert-manager-ingress-shim",
				Explanation:     fmt.Sprintf("%s may cause cert-manager ingress-shim to create %s", obj.ID.ShortRef(), derived.ID.ShortRef()),
				Certainty:       model.Certain,
				Contributor:     "cert-manager",
			}))
		}
	}

	kernel.StableSortSubjects(fragment.Subjects)
	kernel.StableSortRelations(fragment.Relations)
	kernel.StableSortConditions(fragment.Conditions)
	kernel.StableSortPlanConstraints(fragment.PlanConstraints)
	kernel.StableSortGateConstraints(fragment.GateConstraints)
	return fragment
}

func certManagerObserveResolved(snapshot kernel.Snapshot) kernel.Fragment {
	objects := ext.ObjectsFromSubjects(snapshot.Subjects)
	objectsByKey := make(map[string]model.Object, len(objects))
	for _, obj := range objects {
		objectsByKey[obj.Key()] = obj
	}

	fragment := kernel.Fragment{
		Diagnostics:     make([]diag.Diagnostic, 0),
		AssessmentSeeds: make([]model.AssessmentSeed, 0),
	}

	for _, obj := range objects {
		if isCertManagerIssuer(obj.ID) {
			for _, ref := range certManagerIssuerSecretRefs(obj) {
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

		if !isCertificate(obj.ID) {
			continue
		}

		for _, ref := range certManagerCertificateSecretRefs(obj) {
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

		if _, ok := certificateIssuerRef(obj); !ok {
			fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
				Code:       diag.CodeUnresolvedReference,
				Severity:   diag.Warning,
				Message:    fmt.Sprintf("%s does not have a resolvable cert-manager issuerRef", obj.ID.ShortRef()),
				SubjectIDs: []string{obj.Key()},
				Details: map[string]string{
					"fieldPath": "spec.issuerRef",
				},
			})
		} else if len(certManagerIssuerCandidates(obj, objects)) == 0 {
			ref, _ := certificateIssuerRef(obj)
			fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
				Code:       diag.CodeUnresolvedReference,
				Severity:   diag.Warning,
				Message:    fmt.Sprintf("%s references missing cert-manager issuer %s via spec.issuerRef", obj.ID.ShortRef(), ref.ShortRef()),
				SubjectIDs: []string{obj.Key()},
				Details: map[string]string{
					"fieldPath": "spec.issuerRef",
					"target":    ref.Key(),
				},
			})
		}

		derived, ok := certificateDerivedSecret(obj)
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
				Summary:       fmt.Sprintf("cert-manager may create %s at runtime from %s", derived.ID.ShortRef(), obj.ID.ShortRef()),
				Details: map[string]string{
					"extension": "cert-manager",
				},
			}},
		})
	}

	for _, obj := range objects {
		for _, derived := range ingressShimCertificates(obj) {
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
					Summary:       fmt.Sprintf("cert-manager ingress-shim may create %s at runtime from %s", derived.ID.ShortRef(), obj.ID.ShortRef()),
					Details: map[string]string{
						"extension": "cert-manager",
					},
				}},
			})
		}
	}

	diag.StableSort(fragment.Diagnostics)
	return fragment
}

func certManagerReadyCondition(obj model.Object) kernel.ConditionClaim {
	return kernel.ConditionClaim{
		Subject: kernel.SubjectRef{
			ID:          obj.Key(),
			AssertionID: obj.AssertionID,
		},
		Name:  kernel.ConditionReady,
		Title: fmt.Sprintf("%s exposes a Ready condition", obj.ID.ShortRef()),
		Body: map[string]any{
			"reasonCode": "cert-manager-ready-condition",
		},
		Provenance: kernel.Provenance{
			Analyzer: "builtin.cert-manager",
		},
	}
}

func certManagerIssuerCandidates(certificate model.Object, objects []model.Object) []model.Object {
	ref, ok := certificateIssuerRef(certificate)
	if !ok {
		return nil
	}

	candidates := make([]model.Object, 0)
	for _, obj := range objects {
		if obj.ID.Group != ref.Group || obj.ID.Kind != ref.Kind || obj.ID.Name != ref.Name {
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

func certificateIssuerRef(obj model.Object) (model.ObjectID, bool) {
	spec, _ := obj.Raw["spec"].(map[string]any)
	issuerRef, _ := spec["issuerRef"].(map[string]any)
	name, _ := issuerRef["name"].(string)
	if name == "" {
		return model.ObjectID{}, false
	}

	group, _ := issuerRef["group"].(string)
	if group == "" {
		group = "cert-manager.io"
	}
	kind, _ := issuerRef["kind"].(string)
	if kind == "" {
		kind = "Issuer"
	}

	namespace := obj.ID.Namespace
	if kind == "ClusterIssuer" {
		namespace = ""
	}

	return model.ObjectID{
		Group:     group,
		Version:   "v1",
		Kind:      kind,
		Namespace: namespace,
		Name:      name,
	}, true
}

func certificateDerivedSecret(obj model.Object) (model.Object, bool) {
	if !isCertificate(obj.ID) || obj.ID.Namespace == "" {
		return model.Object{}, false
	}

	spec, _ := obj.Raw["spec"].(map[string]any)
	secretName, _ := spec["secretName"].(string)
	if secretName == "" {
		return model.Object{}, false
	}

	return model.Object{
		Presence: model.PresenceDerived,
		ID: model.ObjectID{
			Version:   "v1",
			Kind:      "Secret",
			Namespace: obj.ID.Namespace,
			Name:      secretName,
		},
		Source: obj.Source,
		Origin: model.Origin{
			Renderer:        "cert-manager",
			RootPath:        obj.Origin.RootPath,
			PhaseHint:       obj.Origin.PhaseHint,
			SourceObjectKey: obj.Key(),
			Metadata: map[string]string{
				"controller": "cert-manager",
			},
		},
		Raw: map[string]any{
			"apiVersion": "v1",
			"kind":       "Secret",
			"metadata": map[string]any{
				"name":      secretName,
				"namespace": obj.ID.Namespace,
			},
			"type": "kubernetes.io/tls",
		},
	}, true
}

type certManagerReference struct {
	Target     model.ObjectID
	FieldPath  string
	ReasonCode string
}

func certManagerIssuerSecretRefs(obj model.Object) []certManagerReference {
	if obj.ID.Kind != "Issuer" || obj.ID.Namespace == "" {
		return nil
	}

	spec, _ := obj.Raw["spec"].(map[string]any)
	refs := make([]certManagerReference, 0, 3)
	if name := nestedStringValue(spec, "ca", "secretName"); name != "" {
		refs = append(refs, certManagerReference{
			Target:     model.ObjectID{Version: "v1", Kind: "Secret", Namespace: obj.ID.Namespace, Name: name},
			FieldPath:  "spec.ca.secretName",
			ReasonCode: "cert-manager-ca-secret",
		})
	}
	if name := nestedStringValue(spec, "acme", "privateKeySecretRef", "name"); name != "" {
		refs = append(refs, certManagerReference{
			Target:     model.ObjectID{Version: "v1", Kind: "Secret", Namespace: obj.ID.Namespace, Name: name},
			FieldPath:  "spec.acme.privateKeySecretRef.name",
			ReasonCode: "cert-manager-acme-private-key-secret",
		})
	}
	if name := nestedStringValue(spec, "vault", "auth", "tokenSecretRef", "name"); name != "" {
		refs = append(refs, certManagerReference{
			Target:     model.ObjectID{Version: "v1", Kind: "Secret", Namespace: obj.ID.Namespace, Name: name},
			FieldPath:  "spec.vault.auth.tokenSecretRef.name",
			ReasonCode: "cert-manager-vault-token-secret",
		})
	}
	return refs
}

func certManagerCertificateSecretRefs(obj model.Object) []certManagerReference {
	if !isCertificate(obj.ID) || obj.ID.Namespace == "" {
		return nil
	}

	spec, _ := obj.Raw["spec"].(map[string]any)
	refs := make([]certManagerReference, 0, 2)
	if name := nestedStringValue(spec, "keystores", "jks", "passwordSecretRef", "name"); name != "" {
		refs = append(refs, certManagerReference{
			Target:     model.ObjectID{Version: "v1", Kind: "Secret", Namespace: obj.ID.Namespace, Name: name},
			FieldPath:  "spec.keystores.jks.passwordSecretRef.name",
			ReasonCode: "cert-manager-jks-password-secret",
		})
	}
	if name := nestedStringValue(spec, "keystores", "pkcs12", "passwordSecretRef", "name"); name != "" {
		refs = append(refs, certManagerReference{
			Target:     model.ObjectID{Version: "v1", Kind: "Secret", Namespace: obj.ID.Namespace, Name: name},
			FieldPath:  "spec.keystores.pkcs12.passwordSecretRef.name",
			ReasonCode: "cert-manager-pkcs12-password-secret",
		})
	}
	return refs
}

func ingressShimCertificates(obj model.Object) []model.Object {
	if obj.ID.Group != "networking.k8s.io" || obj.ID.Kind != "Ingress" || obj.ID.Namespace == "" {
		return nil
	}

	issuerRef, issuerRaw, ok := ingressShimIssuerRef(obj)
	if !ok {
		return nil
	}

	spec, _ := obj.Raw["spec"].(map[string]any)
	tlsEntries, _ := spec["tls"].([]any)
	hostsBySecret := make(map[string]map[string]struct{})
	for _, item := range tlsEntries {
		entry, _ := item.(map[string]any)
		secretName, _ := entry["secretName"].(string)
		if secretName == "" {
			continue
		}
		hostSet := hostsBySecret[secretName]
		if hostSet == nil {
			hostSet = map[string]struct{}{}
			hostsBySecret[secretName] = hostSet
		}
		hosts, _ := entry["hosts"].([]any)
		for _, host := range hosts {
			name, _ := host.(string)
			if name == "" {
				continue
			}
			hostSet[name] = struct{}{}
		}
	}

	certificates := make([]model.Object, 0, len(hostsBySecret))
	for secretName, hostSet := range hostsBySecret {
		hostNames := make([]string, 0, len(hostSet))
		for host := range hostSet {
			hostNames = append(hostNames, host)
		}
		sort.Strings(hostNames)

		dnsNames := make([]any, 0, len(hostNames))
		for _, host := range hostNames {
			dnsNames = append(dnsNames, host)
		}
		spec := map[string]any{
			"secretName": secretName,
			"issuerRef":  issuerRaw,
		}
		if len(dnsNames) > 0 {
			spec["dnsNames"] = dnsNames
		}
		certificates = append(certificates, model.Object{
			Presence: model.PresenceDerived,
			ID: model.ObjectID{
				Group:     "cert-manager.io",
				Version:   "v1",
				Kind:      "Certificate",
				Namespace: obj.ID.Namespace,
				Name:      secretName,
			},
			Source: obj.Source,
			Origin: model.Origin{
				Renderer:        "cert-manager",
				RootPath:        obj.Origin.RootPath,
				PhaseHint:       obj.Origin.PhaseHint,
				SourceObjectKey: obj.Key(),
				Metadata: map[string]string{
					"controller": "ingress-shim",
					"issuerRef":  issuerRef.Key(),
				},
			},
			Raw: map[string]any{
				"apiVersion": "cert-manager.io/v1",
				"kind":       "Certificate",
				"metadata": map[string]any{
					"name":      secretName,
					"namespace": obj.ID.Namespace,
				},
				"spec": spec,
			},
		})
	}

	model.StableSort(certificates)
	return certificates
}

func ingressShimIssuerRef(obj model.Object) (model.ObjectID, map[string]any, bool) {
	metadata, _ := obj.Raw["metadata"].(map[string]any)
	annotations, _ := metadata["annotations"].(map[string]any)

	if name, _ := annotations["cert-manager.io/cluster-issuer"].(string); name != "" {
		return model.ObjectID{
				Group:   "cert-manager.io",
				Version: "v1",
				Kind:    "ClusterIssuer",
				Name:    name,
			}, map[string]any{
				"name":  name,
				"kind":  "ClusterIssuer",
				"group": "cert-manager.io",
			}, true
	}

	name, _ := annotations["cert-manager.io/issuer"].(string)
	if name == "" {
		return model.ObjectID{}, nil, false
	}

	kind, _ := annotations["cert-manager.io/issuer-kind"].(string)
	if kind == "" {
		kind = "Issuer"
	}
	group, _ := annotations["cert-manager.io/issuer-group"].(string)
	if group == "" {
		group = "cert-manager.io"
	}
	namespace := obj.ID.Namespace
	if kind == "ClusterIssuer" {
		namespace = ""
	}

	return model.ObjectID{
			Group:     group,
			Version:   "v1",
			Kind:      kind,
			Namespace: namespace,
			Name:      name,
		}, map[string]any{
			"name":  name,
			"kind":  kind,
			"group": group,
		}, true
}
