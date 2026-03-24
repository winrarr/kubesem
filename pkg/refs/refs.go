package refs

import (
	"sort"
	"strings"

	"kubelens/pkg/model"
)

type Kind string

const (
	KindObject                Kind = "Object"
	KindSecret                Kind = "Secret"
	KindConfigMap             Kind = "ConfigMap"
	KindService               Kind = "Service"
	KindServiceAccount        Kind = "ServiceAccount"
	KindPersistentVolumeClaim Kind = "PersistentVolumeClaim"
	KindPersistentVolume      Kind = "PersistentVolume"
	KindStorageClass          Kind = "StorageClass"
	KindPriorityClass         Kind = "PriorityClass"
	KindRuntimeClass          Kind = "RuntimeClass"
	KindNode                  Kind = "Node"
	KindRole                  Kind = "Role"
	KindClusterRole           Kind = "ClusterRole"
	KindIngressClass          Kind = "IngressClass"
	KindPriorityLevelConfig   Kind = "PriorityLevelConfiguration"
)

type Reference struct {
	From              model.ObjectID `json:"from" yaml:"from"`
	Kind              Kind           `json:"kind" yaml:"kind"`
	Target            model.ObjectID `json:"target" yaml:"target"`
	FieldPath         string         `json:"fieldPath,omitempty" yaml:"fieldPath,omitempty"`
	Generated         bool           `json:"generated,omitempty" yaml:"generated,omitempty"`
	Optional          bool           `json:"optional,omitempty" yaml:"optional,omitempty"`
	Keys              []string       `json:"keys,omitempty" yaml:"keys,omitempty"`
	MatchAnyVersion   bool           `json:"matchAnyVersion,omitempty" yaml:"matchAnyVersion,omitempty"`
	MatchAnyNamespace bool           `json:"matchAnyNamespace,omitempty" yaml:"matchAnyNamespace,omitempty"`
}

func Extract(obj model.Object) []Reference {
	result := make([]Reference, 0)
	result = append(result, extractPodSpecRefs(obj)...)
	result = append(result, extractStatefulSetRefs(obj)...)
	result = append(result, extractServiceAccountRefs(obj)...)
	result = append(result, extractIngressRefs(obj)...)
	result = append(result, extractIngressClassRefs(obj)...)
	result = append(result, extractRBACRefs(obj)...)
	result = append(result, extractAutoscalingRefs(obj)...)
	result = append(result, extractStorageRefs(obj)...)
	result = append(result, extractVolumeAttachmentRefs(obj)...)
	result = append(result, extractFlowControlRefs(obj)...)
	result = append(result, extractAdmissionRefs(obj)...)
	result = append(result, extractAPIServiceRefs(obj)...)
	result = append(result, extractEndpointSliceRefs(obj)...)
	stableSortReferences(result)
	return result
}

func extractPodSpecRefs(obj model.Object) []Reference {
	podSpec := podSpecFor(obj)
	if podSpec == nil {
		return nil
	}

	result := make([]Reference, 0)
	namespace := obj.ID.Namespace

	if name := stringField(podSpec, "serviceAccountName"); name != "" {
		result = append(result, reference(obj.ID, KindServiceAccount, targetID("", "v1", "ServiceAccount", namespace, name), "spec.serviceAccountName"))
	}
	if name := stringField(podSpec, "priorityClassName"); name != "" {
		result = append(result, reference(obj.ID, KindPriorityClass, targetID("scheduling.k8s.io", "v1", "PriorityClass", "", name), "spec.priorityClassName"))
	}
	if name := stringField(podSpec, "runtimeClassName"); name != "" {
		result = append(result, reference(obj.ID, KindRuntimeClass, targetID("node.k8s.io", "v1", "RuntimeClass", "", name), "spec.runtimeClassName"))
	}

	for _, name := range stringFieldSlice(podSpec, "imagePullSecrets") {
		result = append(result, reference(obj.ID, KindSecret, targetID("", "v1", "Secret", namespace, name), "spec.imagePullSecrets"))
	}

	for _, volume := range sliceField(podSpec, "volumes") {
		if secret := nestedString(volume, "secret", "secretName"); secret != "" {
			ref := reference(obj.ID, KindSecret, targetID("", "v1", "Secret", namespace, secret), "spec.volumes.secret.secretName")
			ref.Optional = nestedBool(volume, "secret", "optional")
			ref.Keys = itemKeys(volume, "secret", "items")
			result = append(result, ref)
		}
		if configMap := nestedString(volume, "configMap", "name"); configMap != "" {
			ref := reference(obj.ID, KindConfigMap, targetID("", "v1", "ConfigMap", namespace, configMap), "spec.volumes.configMap.name")
			ref.Optional = nestedBool(volume, "configMap", "optional")
			ref.Keys = itemKeys(volume, "configMap", "items")
			result = append(result, ref)
		}
		if claimName := nestedString(volume, "persistentVolumeClaim", "claimName"); claimName != "" {
			result = append(result, reference(obj.ID, KindPersistentVolumeClaim, targetID("", "v1", "PersistentVolumeClaim", namespace, claimName), "spec.volumes.persistentVolumeClaim.claimName"))
		}

		for _, source := range nestedSlice(volume, "projected", "sources") {
			if secret := nestedString(source, "secret", "name"); secret != "" {
				ref := reference(obj.ID, KindSecret, targetID("", "v1", "Secret", namespace, secret), "spec.volumes.projected.sources.secret.name")
				ref.Optional = nestedBool(source, "secret", "optional")
				ref.Keys = itemKeys(source, "secret", "items")
				result = append(result, ref)
			}
			if configMap := nestedString(source, "configMap", "name"); configMap != "" {
				ref := reference(obj.ID, KindConfigMap, targetID("", "v1", "ConfigMap", namespace, configMap), "spec.volumes.projected.sources.configMap.name")
				ref.Optional = nestedBool(source, "configMap", "optional")
				ref.Keys = itemKeys(source, "configMap", "items")
				result = append(result, ref)
			}
		}
	}

	containers := append(sliceField(podSpec, "initContainers"), append(sliceField(podSpec, "containers"), sliceField(podSpec, "ephemeralContainers")...)...)
	for _, container := range containers {
		for _, envFrom := range nestedSlice(container, "envFrom") {
			if secret := nestedString(envFrom, "secretRef", "name"); secret != "" {
				ref := reference(obj.ID, KindSecret, targetID("", "v1", "Secret", namespace, secret), "spec.containers.envFrom.secretRef.name")
				ref.Optional = nestedBool(envFrom, "secretRef", "optional")
				result = append(result, ref)
			}
			if configMap := nestedString(envFrom, "configMapRef", "name"); configMap != "" {
				ref := reference(obj.ID, KindConfigMap, targetID("", "v1", "ConfigMap", namespace, configMap), "spec.containers.envFrom.configMapRef.name")
				ref.Optional = nestedBool(envFrom, "configMapRef", "optional")
				result = append(result, ref)
			}
		}

		for _, env := range nestedSlice(container, "env") {
			if secret := nestedString(env, "valueFrom", "secretKeyRef", "name"); secret != "" {
				ref := reference(obj.ID, KindSecret, targetID("", "v1", "Secret", namespace, secret), "spec.containers.env.valueFrom.secretKeyRef.name")
				ref.Optional = nestedBool(env, "valueFrom", "secretKeyRef", "optional")
				ref.Keys = singletonStringSlice(nestedString(env, "valueFrom", "secretKeyRef", "key"))
				result = append(result, ref)
			}
			if configMap := nestedString(env, "valueFrom", "configMapKeyRef", "name"); configMap != "" {
				ref := reference(obj.ID, KindConfigMap, targetID("", "v1", "ConfigMap", namespace, configMap), "spec.containers.env.valueFrom.configMapKeyRef.name")
				ref.Optional = nestedBool(env, "valueFrom", "configMapKeyRef", "optional")
				ref.Keys = singletonStringSlice(nestedString(env, "valueFrom", "configMapKeyRef", "key"))
				result = append(result, ref)
			}
		}
	}

	return result
}

func extractServiceAccountRefs(obj model.Object) []Reference {
	if obj.ID.Group != "" || obj.ID.Kind != "ServiceAccount" {
		return nil
	}

	result := make([]Reference, 0)
	for _, name := range stringFieldSlice(obj.Raw, "secrets") {
		result = append(result, reference(obj.ID, KindSecret, targetID("", "v1", "Secret", obj.ID.Namespace, name), "secrets"))
	}
	for _, name := range stringFieldSlice(obj.Raw, "imagePullSecrets") {
		result = append(result, reference(obj.ID, KindSecret, targetID("", "v1", "Secret", obj.ID.Namespace, name), "imagePullSecrets"))
	}
	return result
}

func extractIngressRefs(obj model.Object) []Reference {
	if obj.ID.Group != "networking.k8s.io" || obj.ID.Kind != "Ingress" {
		return nil
	}

	spec := nestedMap(obj.Raw, "spec")
	if spec == nil {
		return nil
	}

	result := make([]Reference, 0)
	if name := stringField(spec, "ingressClassName"); name != "" {
		result = append(result, reference(obj.ID, KindIngressClass, targetID("networking.k8s.io", "v1", "IngressClass", "", name), "spec.ingressClassName"))
	}
	for _, tls := range sliceField(spec, "tls") {
		if secretName := stringField(tls, "secretName"); secretName != "" {
			result = append(result, reference(obj.ID, KindSecret, targetID("", "v1", "Secret", obj.ID.Namespace, secretName), "spec.tls.secretName"))
		}
	}
	if serviceName := nestedString(spec, "defaultBackend", "service", "name"); serviceName != "" {
		result = append(result, reference(obj.ID, KindService, targetID("", "v1", "Service", obj.ID.Namespace, serviceName), "spec.defaultBackend.service.name"))
	}
	for _, rule := range sliceField(spec, "rules") {
		for _, path := range nestedSlice(rule, "http", "paths") {
			if serviceName := nestedString(path, "backend", "service", "name"); serviceName != "" {
				result = append(result, reference(obj.ID, KindService, targetID("", "v1", "Service", obj.ID.Namespace, serviceName), "spec.rules.http.paths.backend.service.name"))
			}
		}
	}
	return result
}

func extractIngressClassRefs(obj model.Object) []Reference {
	if obj.ID.Group != "networking.k8s.io" || obj.ID.Kind != "IngressClass" {
		return nil
	}

	parameters := nestedMap(obj.Raw, "spec", "parameters")
	if parameters == nil {
		return nil
	}

	group := stringField(parameters, "apiGroup")
	kind := stringField(parameters, "kind")
	name := stringField(parameters, "name")
	if group == "" || kind == "" || name == "" {
		return nil
	}

	namespace := ""
	switch stringField(parameters, "scope") {
	case "", "Cluster":
		namespace = ""
	case "Namespace":
		namespace = stringField(parameters, "namespace")
		if namespace == "" {
			return nil
		}
	default:
		return nil
	}

	ref := reference(obj.ID, KindObject, targetID(group, "", kind, namespace, name), "spec.parameters")
	ref.MatchAnyVersion = true
	return []Reference{ref}
}

func extractRBACRefs(obj model.Object) []Reference {
	if obj.ID.Group != "rbac.authorization.k8s.io" {
		return nil
	}

	switch obj.ID.Kind {
	case "RoleBinding":
		return append(roleRef(obj, obj.ID.Namespace), serviceAccountSubjectRefs(obj, obj.ID.Namespace)...)
	case "ClusterRoleBinding":
		return append(roleRef(obj, ""), serviceAccountSubjectRefs(obj, "")...)
	default:
		return nil
	}
}

func roleRef(obj model.Object, namespace string) []Reference {
	roleRef := nestedMap(obj.Raw, "roleRef")
	if roleRef == nil {
		return nil
	}

	kind := stringField(roleRef, "kind")
	name := stringField(roleRef, "name")
	if kind == "" || name == "" {
		return nil
	}

	targetNamespace := namespace
	refKind := KindObject
	switch kind {
	case "Role":
		refKind = KindRole
	case "ClusterRole":
		refKind = KindClusterRole
		targetNamespace = ""
	default:
		return nil
	}

	return []Reference{reference(obj.ID, refKind, targetID("rbac.authorization.k8s.io", "v1", kind, targetNamespace, name), "roleRef")}
}

func serviceAccountSubjectRefs(obj model.Object, defaultNamespace string) []Reference {
	result := make([]Reference, 0)
	for _, subject := range sliceField(obj.Raw, "subjects") {
		if stringField(subject, "kind") != "ServiceAccount" {
			continue
		}
		name := stringField(subject, "name")
		if name == "" {
			continue
		}
		namespace := stringField(subject, "namespace")
		if namespace == "" {
			namespace = defaultNamespace
		}
		if namespace == "" {
			continue
		}
		result = append(result, reference(obj.ID, KindServiceAccount, targetID("", "v1", "ServiceAccount", namespace, name), "subjects"))
	}
	return result
}

func extractAutoscalingRefs(obj model.Object) []Reference {
	if obj.ID.Group != "autoscaling" || obj.ID.Kind != "HorizontalPodAutoscaler" {
		return nil
	}

	scaleTargetRef := nestedMap(obj.Raw, "spec", "scaleTargetRef")
	if scaleTargetRef == nil {
		return nil
	}

	apiVersion := stringField(scaleTargetRef, "apiVersion")
	kind := stringField(scaleTargetRef, "kind")
	name := stringField(scaleTargetRef, "name")
	if kind == "" || name == "" {
		return nil
	}

	group, version := splitAPIVersion(apiVersion)
	if version == "" {
		return nil
	}

	return []Reference{reference(obj.ID, KindObject, targetID(group, version, kind, obj.ID.Namespace, name), "spec.scaleTargetRef")}
}

func extractStorageRefs(obj model.Object) []Reference {
	switch {
	case obj.ID.Group == "" && obj.ID.Kind == "PersistentVolumeClaim":
		return extractPVCRefs(obj)
	case obj.ID.Group == "" && obj.ID.Kind == "PersistentVolume":
		return extractPVRefs(obj)
	default:
		return nil
	}
}

func extractPVCRefs(obj model.Object) []Reference {
	spec := nestedMap(obj.Raw, "spec")
	if spec == nil {
		return nil
	}

	result := make([]Reference, 0)
	if className := stringField(spec, "storageClassName"); className != "" {
		result = append(result, reference(obj.ID, KindStorageClass, targetID("storage.k8s.io", "v1", "StorageClass", "", className), "spec.storageClassName"))
	}
	if volumeName := stringField(spec, "volumeName"); volumeName != "" {
		result = append(result, reference(obj.ID, KindPersistentVolume, targetID("", "v1", "PersistentVolume", "", volumeName), "spec.volumeName"))
	}
	return result
}

func extractPVRefs(obj model.Object) []Reference {
	spec := nestedMap(obj.Raw, "spec")
	if spec == nil {
		return nil
	}

	result := make([]Reference, 0)
	if className := stringField(spec, "storageClassName"); className != "" {
		result = append(result, reference(obj.ID, KindStorageClass, targetID("storage.k8s.io", "v1", "StorageClass", "", className), "spec.storageClassName"))
	}
	claimRef := nestedMap(spec, "claimRef")
	if claimRef != nil {
		name := stringField(claimRef, "name")
		namespace := stringField(claimRef, "namespace")
		if name != "" && namespace != "" {
			result = append(result, reference(obj.ID, KindPersistentVolumeClaim, targetID("", "v1", "PersistentVolumeClaim", namespace, name), "spec.claimRef"))
		}
	}
	for _, candidate := range []struct {
		namePath      []string
		namespacePath []string
		fieldPath     string
	}{
		{
			namePath:      []string{"csi", "controllerExpandSecretRef", "name"},
			namespacePath: []string{"csi", "controllerExpandSecretRef", "namespace"},
			fieldPath:     "spec.csi.controllerExpandSecretRef.name",
		},
		{
			namePath:      []string{"csi", "controllerPublishSecretRef", "name"},
			namespacePath: []string{"csi", "controllerPublishSecretRef", "namespace"},
			fieldPath:     "spec.csi.controllerPublishSecretRef.name",
		},
		{
			namePath:      []string{"csi", "nodePublishSecretRef", "name"},
			namespacePath: []string{"csi", "nodePublishSecretRef", "namespace"},
			fieldPath:     "spec.csi.nodePublishSecretRef.name",
		},
		{
			namePath:      []string{"csi", "nodeStageSecretRef", "name"},
			namespacePath: []string{"csi", "nodeStageSecretRef", "namespace"},
			fieldPath:     "spec.csi.nodeStageSecretRef.name",
		},
		{
			namePath:      []string{"csi", "nodeExpandSecretRef", "name"},
			namespacePath: []string{"csi", "nodeExpandSecretRef", "namespace"},
			fieldPath:     "spec.csi.nodeExpandSecretRef.name",
		},
	} {
		name := nestedString(spec, candidate.namePath...)
		namespace := nestedString(spec, candidate.namespacePath...)
		if name == "" || namespace == "" {
			continue
		}
		result = append(result, reference(obj.ID, KindSecret, targetID("", "v1", "Secret", namespace, name), candidate.fieldPath))
	}
	return result
}

func extractAdmissionRefs(obj model.Object) []Reference {
	if obj.ID.Group != "admissionregistration.k8s.io" {
		return nil
	}
	if obj.ID.Kind != "MutatingWebhookConfiguration" && obj.ID.Kind != "ValidatingWebhookConfiguration" {
		return nil
	}

	result := make([]Reference, 0)
	for _, webhook := range sliceField(obj.Raw, "webhooks") {
		name := nestedString(webhook, "clientConfig", "service", "name")
		namespace := nestedString(webhook, "clientConfig", "service", "namespace")
		if name == "" || namespace == "" {
			continue
		}
		result = append(result, reference(obj.ID, KindService, targetID("", "v1", "Service", namespace, name), "webhooks.clientConfig.service.name"))
	}
	return result
}

func extractFlowControlRefs(obj model.Object) []Reference {
	if obj.ID.Group != "flowcontrol.apiserver.k8s.io" || obj.ID.Kind != "FlowSchema" {
		return nil
	}

	name := nestedString(obj.Raw, "spec", "priorityLevelConfiguration", "name")
	if name == "" {
		return nil
	}

	return []Reference{reference(obj.ID, KindPriorityLevelConfig, targetID("flowcontrol.apiserver.k8s.io", obj.ID.Version, "PriorityLevelConfiguration", "", name), "spec.priorityLevelConfiguration.name")}
}

func extractAPIServiceRefs(obj model.Object) []Reference {
	if obj.ID.Group != "apiregistration.k8s.io" || obj.ID.Kind != "APIService" {
		return nil
	}

	name := nestedString(obj.Raw, "spec", "service", "name")
	namespace := nestedString(obj.Raw, "spec", "service", "namespace")
	if name == "" || namespace == "" {
		return nil
	}

	return []Reference{reference(obj.ID, KindService, targetID("", "v1", "Service", namespace, name), "spec.service.name")}
}

func extractEndpointSliceRefs(obj model.Object) []Reference {
	if obj.ID.Group != "discovery.k8s.io" || obj.ID.Kind != "EndpointSlice" || obj.ID.Namespace == "" {
		return nil
	}

	metadata := nestedMap(obj.Raw, "metadata")
	labels := nestedMap(metadata, "labels")
	serviceName := stringField(labels, "kubernetes.io/service-name")
	if serviceName == "" {
		return nil
	}

	return []Reference{reference(obj.ID, KindService, targetID("", "v1", "Service", obj.ID.Namespace, serviceName), "metadata.labels.kubernetes.io/service-name")}
}

func stableSortReferences(items []Reference) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].FieldPath == items[j].FieldPath {
			if items[i].TargetSortKey() == items[j].TargetSortKey() {
				if items[i].Kind == items[j].Kind {
					return items[i].From.Key() < items[j].From.Key()
				}
				return items[i].Kind < items[j].Kind
			}
			return items[i].TargetSortKey() < items[j].TargetSortKey()
		}
		return items[i].FieldPath < items[j].FieldPath
	})
}

func reference(from model.ObjectID, kind Kind, target model.ObjectID, fieldPath string) Reference {
	return Reference{
		From:      from,
		Kind:      kind,
		Target:    target,
		FieldPath: fieldPath,
	}
}

func (r Reference) ExactTarget() bool {
	return !r.MatchAnyVersion && !r.MatchAnyNamespace
}

func (r Reference) Matches(id model.ObjectID) bool {
	if r.Target.Group != id.Group {
		return false
	}
	if r.Target.Kind != id.Kind {
		return false
	}
	if r.Target.Name != id.Name {
		return false
	}
	if !r.MatchAnyVersion && r.Target.Version != id.Version {
		return false
	}
	if !r.MatchAnyNamespace && r.Target.Namespace != id.Namespace {
		return false
	}
	return true
}

func (r Reference) TargetSortKey() string {
	version := r.Target.Version
	if r.MatchAnyVersion {
		version = "*" + version
	}
	namespace := r.Target.Namespace
	if r.MatchAnyNamespace {
		namespace = "*" + namespace
	} else if namespace == "" {
		namespace = "_cluster"
	}
	group := r.Target.Group
	if group == "" {
		group = "core"
	}
	return group + "/" + version + "/" + r.Target.Kind + "/" + namespace + "/" + r.Target.Name
}

func (r Reference) TargetSelectorString() string {
	version := r.Target.Version
	if r.MatchAnyVersion {
		version = "*"
	} else if version == "" {
		version = "-"
	}
	namespace := r.Target.Namespace
	if r.MatchAnyNamespace {
		namespace = "*"
	} else if namespace == "" {
		namespace = "_cluster"
	}
	group := r.Target.Group
	if group == "" {
		group = "core"
	}
	return group + "/" + version + "/" + r.Target.Kind + "/" + namespace + "/" + r.Target.Name
}

func targetID(group, version, kind, namespace, name string) model.ObjectID {
	return model.ObjectID{
		Group:     group,
		Version:   version,
		Kind:      kind,
		Namespace: namespace,
		Name:      name,
	}
}

func splitAPIVersion(apiVersion string) (string, string) {
	parts := strings.SplitN(apiVersion, "/", 2)
	if len(parts) == 1 {
		return "", parts[0]
	}
	return parts[0], parts[1]
}

func podSpecFor(obj model.Object) map[string]any {
	switch obj.ID.Kind {
	case "Pod":
		return nestedMap(obj.Raw, "spec")
	case "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "ReplicationController", "Job":
		return nestedMap(obj.Raw, "spec", "template", "spec")
	case "CronJob":
		return nestedMap(obj.Raw, "spec", "jobTemplate", "spec", "template", "spec")
	case "PodTemplate":
		return nestedMap(obj.Raw, "template", "spec")
	default:
		return nil
	}
}

func extractStatefulSetRefs(obj model.Object) []Reference {
	if obj.ID.Group != "apps" || obj.ID.Kind != "StatefulSet" {
		return nil
	}
	spec := nestedMap(obj.Raw, "spec")
	serviceName := stringField(spec, "serviceName")
	if serviceName == "" {
		return nil
	}
	return []Reference{reference(obj.ID, KindService, targetID("", "v1", "Service", obj.ID.Namespace, serviceName), "spec.serviceName")}
}

func extractVolumeAttachmentRefs(obj model.Object) []Reference {
	if obj.ID.Group != "storage.k8s.io" || obj.ID.Kind != "VolumeAttachment" {
		return nil
	}

	result := make([]Reference, 0, 2)
	if volumeName := nestedString(obj.Raw, "spec", "source", "persistentVolumeName"); volumeName != "" {
		result = append(result, reference(obj.ID, KindPersistentVolume, targetID("", "v1", "PersistentVolume", "", volumeName), "spec.source.persistentVolumeName"))
	}
	if nodeName := nestedString(obj.Raw, "spec", "nodeName"); nodeName != "" {
		result = append(result, reference(obj.ID, KindNode, targetID("", "v1", "Node", "", nodeName), "spec.nodeName"))
	}
	return result
}

func nestedMap(current map[string]any, path ...string) map[string]any {
	next := current
	for _, part := range path {
		if next == nil {
			return nil
		}
		value, _ := next[part].(map[string]any)
		next = value
	}
	return next
}

func nestedSlice(current map[string]any, path ...string) []map[string]any {
	next := current
	for idx, part := range path {
		if idx == len(path)-1 {
			return sliceField(next, part)
		}
		next = nestedMap(next, part)
	}
	return nil
}

func sliceField(current map[string]any, key string) []map[string]any {
	if current == nil {
		return nil
	}
	items, _ := current[key].([]any)
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		entry, _ := item.(map[string]any)
		if entry != nil {
			result = append(result, entry)
		}
	}
	return result
}

func stringField(current map[string]any, key string) string {
	if current == nil {
		return ""
	}
	value, _ := current[key].(string)
	return value
}

func nestedString(current map[string]any, path ...string) string {
	if len(path) == 0 {
		return ""
	}
	parent := nestedMap(current, path[:len(path)-1]...)
	return stringField(parent, path[len(path)-1])
}

func nestedBool(current map[string]any, path ...string) bool {
	if len(path) == 0 {
		return false
	}
	parent := nestedMap(current, path[:len(path)-1]...)
	if parent == nil {
		return false
	}
	value, _ := parent[path[len(path)-1]].(bool)
	return value
}

func stringFieldSlice(current map[string]any, key string) []string {
	items := sliceField(current, key)
	result := make([]string, 0, len(items))
	for _, item := range items {
		if name := stringField(item, "name"); name != "" {
			result = append(result, name)
		}
	}
	return result
}

func itemKeys(current map[string]any, path ...string) []string {
	items := nestedSlice(current, path...)
	result := make([]string, 0, len(items))
	for _, item := range items {
		if key := stringField(item, "key"); key != "" {
			result = append(result, key)
		}
	}
	return result
}

func singletonStringSlice(value string) []string {
	if value == "" {
		return nil
	}
	return []string{value}
}
