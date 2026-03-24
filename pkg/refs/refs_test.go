package refs

import (
	"testing"

	"kubelens/pkg/model"
)

func TestExtractPodSpecRefs(t *testing.T) {
	t.Parallel()

	obj := model.Object{
		ID: model.ObjectID{
			Group:     "apps",
			Version:   "v1",
			Kind:      "Deployment",
			Namespace: "demo",
			Name:      "app",
		},
		Raw: map[string]any{
			"spec": map[string]any{
				"template": map[string]any{
					"spec": map[string]any{
						"serviceAccountName": "app",
						"priorityClassName":  "high-priority",
						"runtimeClassName":   "gvisor",
						"volumes": []any{
							map[string]any{
								"secret": map[string]any{
									"secretName": "app-secret",
									"optional":   true,
									"items": []any{
										map[string]any{"key": "password"},
									},
								},
							},
							map[string]any{
								"persistentVolumeClaim": map[string]any{
									"claimName": "data",
								},
							},
						},
						"containers": []any{
							map[string]any{
								"envFrom": []any{
									map[string]any{
										"configMapRef": map[string]any{"name": "app-config", "optional": true},
									},
								},
								"env": []any{
									map[string]any{
										"valueFrom": map[string]any{
											"secretKeyRef": map[string]any{"name": "app-secret", "key": "password"},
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

	refs := Extract(obj)
	if got, want := len(refs), 7; got != want {
		t.Fatalf("Extract() len = %d, want %d", got, want)
	}

	if _, ok := findRef(refs, "spec.serviceAccountName", "ServiceAccount", "demo", "app"); !ok {
		t.Fatalf("expected service account ref in %#v", refs)
	}
	if _, ok := findRef(refs, "spec.priorityClassName", "PriorityClass", "", "high-priority"); !ok {
		t.Fatalf("expected priority class ref in %#v", refs)
	}
	if _, ok := findRef(refs, "spec.runtimeClassName", "RuntimeClass", "", "gvisor"); !ok {
		t.Fatalf("expected runtime class ref in %#v", refs)
	}
	if ref, ok := findRef(refs, "spec.volumes.secret.secretName", "Secret", "demo", "app-secret"); !ok || !ref.Optional || len(ref.Keys) != 1 || ref.Keys[0] != "password" {
		t.Fatalf("volume secret ref = %#v, want optional key validation", ref)
	}
	if _, ok := findRef(refs, "spec.volumes.persistentVolumeClaim.claimName", "PersistentVolumeClaim", "demo", "data"); !ok {
		t.Fatalf("expected pvc ref in %#v", refs)
	}
	if ref, ok := findRef(refs, "spec.containers.envFrom.configMapRef.name", "ConfigMap", "demo", "app-config"); !ok || !ref.Optional {
		t.Fatalf("envFrom configMap ref = %#v, want optional=true", ref)
	}
	if ref, ok := findRef(refs, "spec.containers.env.valueFrom.secretKeyRef.name", "Secret", "demo", "app-secret"); !ok || len(ref.Keys) != 1 || ref.Keys[0] != "password" {
		t.Fatalf("secretKeyRef = %#v, want required key password", ref)
	}
}

func TestExtractIngressRefs(t *testing.T) {
	t.Parallel()

	obj := model.Object{
		ID: model.ObjectID{
			Group:     "networking.k8s.io",
			Version:   "v1",
			Kind:      "Ingress",
			Namespace: "demo",
			Name:      "web",
		},
		Raw: map[string]any{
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
										"service": map[string]any{"name": "web"},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	refs := Extract(obj)
	if got, want := len(refs), 4; got != want {
		t.Fatalf("Extract() len = %d, want %d", got, want)
	}
	if _, ok := findRef(refs, "spec.ingressClassName", "IngressClass", "", "nginx"); !ok {
		t.Fatalf("expected ingress class ref in %#v", refs)
	}
	if _, ok := findRef(refs, "spec.tls.secretName", "Secret", "demo", "web-tls"); !ok {
		t.Fatalf("expected ingress tls secret ref in %#v", refs)
	}
	if _, ok := findRef(refs, "spec.defaultBackend.service.name", "Service", "demo", "default-backend"); !ok {
		t.Fatalf("expected ingress default backend ref in %#v", refs)
	}
	if _, ok := findRef(refs, "spec.rules.http.paths.backend.service.name", "Service", "demo", "web"); !ok {
		t.Fatalf("expected ingress path backend ref in %#v", refs)
	}
}

func TestExtractIngressClassRefs(t *testing.T) {
	t.Parallel()

	obj := model.Object{
		ID: model.ObjectID{
			Group:   "networking.k8s.io",
			Version: "v1",
			Kind:    "IngressClass",
			Name:    "nginx",
		},
		Raw: map[string]any{
			"spec": map[string]any{
				"controller": "example.com/ingress-controller",
				"parameters": map[string]any{
					"apiGroup": "example.com",
					"kind":     "IngressParameters",
					"name":     "nginx",
				},
			},
		},
	}

	refs := Extract(obj)
	if got, want := len(refs), 1; got != want {
		t.Fatalf("Extract() len = %d, want %d", got, want)
	}
	ref := refs[0]
	if got, want := ref.FieldPath, "spec.parameters"; got != want {
		t.Fatalf("FieldPath = %q, want %q", got, want)
	}
	if got, want := ref.Target.Group, "example.com"; got != want {
		t.Fatalf("Target.Group = %q, want %q", got, want)
	}
	if got, want := ref.Target.Kind, "IngressParameters"; got != want {
		t.Fatalf("Target.Kind = %q, want %q", got, want)
	}
	if !ref.MatchAnyVersion {
		t.Fatalf("expected MatchAnyVersion=true for versionless parameters ref")
	}
}

func TestExtractRBACAndStorageRefs(t *testing.T) {
	t.Parallel()

	roleBinding := model.Object{
		ID: model.ObjectID{
			Group:     "rbac.authorization.k8s.io",
			Version:   "v1",
			Kind:      "RoleBinding",
			Namespace: "demo",
			Name:      "readers",
		},
		Raw: map[string]any{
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
		},
	}

	pvc := model.Object{
		ID: model.ObjectID{
			Version:   "v1",
			Kind:      "PersistentVolumeClaim",
			Namespace: "demo",
			Name:      "data",
		},
		Raw: map[string]any{
			"spec": map[string]any{
				"storageClassName": "fast",
				"volumeName":       "pv-data",
			},
		},
	}

	pv := model.Object{
		ID: model.ObjectID{
			Version: "v1",
			Kind:    "PersistentVolume",
			Name:    "pv-data",
		},
		Raw: map[string]any{
			"spec": map[string]any{
				"storageClassName": "fast",
				"claimRef": map[string]any{
					"name":      "data",
					"namespace": "demo",
				},
				"csi": map[string]any{
					"nodeStageSecretRef": map[string]any{
						"name":      "csi-secret",
						"namespace": "demo",
					},
				},
			},
		},
	}

	roleBindingRefs := Extract(roleBinding)
	if got, want := len(roleBindingRefs), 2; got != want {
		t.Fatalf("role binding refs len = %d, want %d", got, want)
	}
	if _, ok := findRef(roleBindingRefs, "roleRef", "Role", "demo", "reader"); !ok {
		t.Fatalf("expected role ref in %#v", roleBindingRefs)
	}
	if _, ok := findRef(roleBindingRefs, "subjects", "ServiceAccount", "demo", "app"); !ok {
		t.Fatalf("expected serviceaccount subject ref in %#v", roleBindingRefs)
	}

	pvcRefs := Extract(pvc)
	if got, want := len(pvcRefs), 2; got != want {
		t.Fatalf("pvc refs len = %d, want %d", got, want)
	}
	if _, ok := findRef(pvcRefs, "spec.storageClassName", "StorageClass", "", "fast"); !ok {
		t.Fatalf("expected storageclass ref in %#v", pvcRefs)
	}
	if _, ok := findRef(pvcRefs, "spec.volumeName", "PersistentVolume", "", "pv-data"); !ok {
		t.Fatalf("expected pv ref in %#v", pvcRefs)
	}

	pvRefs := Extract(pv)
	if got, want := len(pvRefs), 3; got != want {
		t.Fatalf("pv refs len = %d, want %d", got, want)
	}
	if _, ok := findRef(pvRefs, "spec.claimRef", "PersistentVolumeClaim", "demo", "data"); !ok {
		t.Fatalf("expected claim ref in %#v", pvRefs)
	}
	if _, ok := findRef(pvRefs, "spec.csi.nodeStageSecretRef.name", "Secret", "demo", "csi-secret"); !ok {
		t.Fatalf("expected csi secret ref in %#v", pvRefs)
	}
}

func TestExtractAdmissionAndAPIServiceRefs(t *testing.T) {
	t.Parallel()

	webhook := model.Object{
		ID: model.ObjectID{
			Group:   "admissionregistration.k8s.io",
			Version: "v1",
			Kind:    "ValidatingWebhookConfiguration",
			Name:    "validators",
		},
		Raw: map[string]any{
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
		},
	}

	apiService := model.Object{
		ID: model.ObjectID{
			Group:   "apiregistration.k8s.io",
			Version: "v1",
			Kind:    "APIService",
			Name:    "v1.metrics.k8s.io",
		},
		Raw: map[string]any{
			"spec": map[string]any{
				"service": map[string]any{
					"name":      "metrics",
					"namespace": "demo",
				},
			},
		},
	}

	webhookRefs := Extract(webhook)
	if got, want := len(webhookRefs), 1; got != want {
		t.Fatalf("webhook refs len = %d, want %d", got, want)
	}
	if _, ok := findRef(webhookRefs, "webhooks.clientConfig.service.name", "Service", "demo", "webhook"); !ok {
		t.Fatalf("expected webhook service ref in %#v", webhookRefs)
	}

	apiServiceRefs := Extract(apiService)
	if got, want := len(apiServiceRefs), 1; got != want {
		t.Fatalf("apiservice refs len = %d, want %d", got, want)
	}
	if _, ok := findRef(apiServiceRefs, "spec.service.name", "Service", "demo", "metrics"); !ok {
		t.Fatalf("expected apiservice service ref in %#v", apiServiceRefs)
	}
}

func TestExtractStatefulSetAndPodTemplateRefs(t *testing.T) {
	t.Parallel()

	statefulSet := model.Object{
		ID: model.ObjectID{
			Group:     "apps",
			Version:   "v1",
			Kind:      "StatefulSet",
			Namespace: "demo",
			Name:      "db",
		},
		Raw: map[string]any{
			"spec": map[string]any{
				"serviceName": "db-headless",
				"template": map[string]any{
					"spec": map[string]any{
						"serviceAccountName": "db",
					},
				},
			},
		},
	}

	podTemplate := model.Object{
		ID: model.ObjectID{
			Version:   "v1",
			Kind:      "PodTemplate",
			Namespace: "demo",
			Name:      "job-template",
		},
		Raw: map[string]any{
			"template": map[string]any{
				"spec": map[string]any{
					"serviceAccountName": "worker",
				},
			},
		},
	}

	statefulSetRefs := Extract(statefulSet)
	if got, want := len(statefulSetRefs), 2; got != want {
		t.Fatalf("statefulset refs len = %d, want %d", got, want)
	}
	if _, ok := findRef(statefulSetRefs, "spec.serviceName", "Service", "demo", "db-headless"); !ok {
		t.Fatalf("expected statefulset service ref in %#v", statefulSetRefs)
	}
	if _, ok := findRef(statefulSetRefs, "spec.serviceAccountName", "ServiceAccount", "demo", "db"); !ok {
		t.Fatalf("expected statefulset podspec ref in %#v", statefulSetRefs)
	}

	podTemplateRefs := Extract(podTemplate)
	if got, want := len(podTemplateRefs), 1; got != want {
		t.Fatalf("podtemplate refs len = %d, want %d", got, want)
	}
	if _, ok := findRef(podTemplateRefs, "spec.serviceAccountName", "ServiceAccount", "demo", "worker"); !ok {
		t.Fatalf("expected podtemplate service account ref in %#v", podTemplateRefs)
	}
}

func TestExtractFlowControlVolumeAttachmentAndEndpointSliceRefs(t *testing.T) {
	t.Parallel()

	flowSchema := model.Object{
		ID: model.ObjectID{
			Group:   "flowcontrol.apiserver.k8s.io",
			Version: "v1beta3",
			Kind:    "FlowSchema",
			Name:    "workload-low",
		},
		Raw: map[string]any{
			"spec": map[string]any{
				"priorityLevelConfiguration": map[string]any{
					"name": "workload-low",
				},
			},
		},
	}

	attachment := model.Object{
		ID: model.ObjectID{
			Group:   "storage.k8s.io",
			Version: "v1",
			Kind:    "VolumeAttachment",
			Name:    "csi-pv-data-node-a",
		},
		Raw: map[string]any{
			"spec": map[string]any{
				"attacher": "csi.example.com",
				"nodeName": "node-a",
				"source": map[string]any{
					"persistentVolumeName": "pv-data",
				},
			},
		},
	}

	endpointSlice := model.Object{
		ID: model.ObjectID{
			Group:     "discovery.k8s.io",
			Version:   "v1",
			Kind:      "EndpointSlice",
			Namespace: "demo",
			Name:      "app-abcde",
		},
		Raw: map[string]any{
			"metadata": map[string]any{
				"name":      "app-abcde",
				"namespace": "demo",
				"labels": map[string]any{
					"kubernetes.io/service-name": "app",
				},
			},
		},
	}

	flowRefs := Extract(flowSchema)
	if got, want := len(flowRefs), 1; got != want {
		t.Fatalf("flowschema refs len = %d, want %d", got, want)
	}
	if _, ok := findRef(flowRefs, "spec.priorityLevelConfiguration.name", "PriorityLevelConfiguration", "", "workload-low"); !ok {
		t.Fatalf("expected priority level config ref in %#v", flowRefs)
	}

	attachmentRefs := Extract(attachment)
	if got, want := len(attachmentRefs), 2; got != want {
		t.Fatalf("volumeattachment refs len = %d, want %d", got, want)
	}
	if _, ok := findRef(attachmentRefs, "spec.source.persistentVolumeName", "PersistentVolume", "", "pv-data"); !ok {
		t.Fatalf("expected volumeattachment pv ref in %#v", attachmentRefs)
	}
	if _, ok := findRef(attachmentRefs, "spec.nodeName", "Node", "", "node-a"); !ok {
		t.Fatalf("expected volumeattachment node ref in %#v", attachmentRefs)
	}

	endpointSliceRefs := Extract(endpointSlice)
	if got, want := len(endpointSliceRefs), 1; got != want {
		t.Fatalf("endpointslice refs len = %d, want %d", got, want)
	}
	if _, ok := findRef(endpointSliceRefs, "metadata.labels.kubernetes.io/service-name", "Service", "demo", "app"); !ok {
		t.Fatalf("expected endpointslice service ref in %#v", endpointSliceRefs)
	}
}

func findRef(refs []Reference, fieldPath, kind, namespace, name string) (Reference, bool) {
	for _, ref := range refs {
		if ref.FieldPath != fieldPath {
			continue
		}
		if ref.Target.Kind != kind {
			continue
		}
		if ref.Target.Namespace != namespace {
			continue
		}
		if ref.Target.Name != name {
			continue
		}
		return ref, true
	}
	return Reference{}, false
}
