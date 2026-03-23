package refs

import "kubelens/pkg/model"

type Kind string

const (
	KindSecret         Kind = "Secret"
	KindConfigMap      Kind = "ConfigMap"
	KindServiceAccount Kind = "ServiceAccount"
)

type Reference struct {
	From      model.ObjectID `json:"from" yaml:"from"`
	Kind      Kind           `json:"kind" yaml:"kind"`
	Target    model.ObjectID `json:"target" yaml:"target"`
	FieldPath string         `json:"fieldPath,omitempty" yaml:"fieldPath,omitempty"`
	Generated bool           `json:"generated,omitempty" yaml:"generated,omitempty"`
}

func Extract(obj model.Object) []Reference {
	return extractPodSpecRefs(obj)
}

func extractPodSpecRefs(obj model.Object) []Reference {
	podSpec := podSpecFor(obj)
	if podSpec == nil {
		return nil
	}

	result := make([]Reference, 0)
	namespace := obj.ID.Namespace

	if name := stringField(podSpec, "serviceAccountName"); name != "" {
		result = append(result, Reference{
			From: obj.ID,
			Kind: KindServiceAccount,
			Target: model.ObjectID{
				Version:   "v1",
				Kind:      "ServiceAccount",
				Namespace: namespace,
				Name:      name,
			},
			FieldPath: "spec.serviceAccountName",
		})
	}

	for _, name := range stringFieldSlice(podSpec, "imagePullSecrets") {
		result = append(result, Reference{
			From: obj.ID,
			Kind: KindSecret,
			Target: model.ObjectID{
				Version:   "v1",
				Kind:      "Secret",
				Namespace: namespace,
				Name:      name,
			},
			FieldPath: "spec.imagePullSecrets",
		})
	}

	for _, volume := range sliceField(podSpec, "volumes") {
		if secret := nestedString(volume, "secret", "secretName"); secret != "" {
			result = append(result, Reference{
				From: obj.ID,
				Kind: KindSecret,
				Target: model.ObjectID{
					Version:   "v1",
					Kind:      "Secret",
					Namespace: namespace,
					Name:      secret,
				},
				FieldPath: "spec.volumes.secret.secretName",
			})
		}
		if configMap := nestedString(volume, "configMap", "name"); configMap != "" {
			result = append(result, Reference{
				From: obj.ID,
				Kind: KindConfigMap,
				Target: model.ObjectID{
					Version:   "v1",
					Kind:      "ConfigMap",
					Namespace: namespace,
					Name:      configMap,
				},
				FieldPath: "spec.volumes.configMap.name",
			})
		}

		for _, source := range nestedSlice(volume, "projected", "sources") {
			if secret := nestedString(source, "secret", "name"); secret != "" {
				result = append(result, Reference{
					From: obj.ID,
					Kind: KindSecret,
					Target: model.ObjectID{
						Version:   "v1",
						Kind:      "Secret",
						Namespace: namespace,
						Name:      secret,
					},
					FieldPath: "spec.volumes.projected.sources.secret.name",
				})
			}
			if configMap := nestedString(source, "configMap", "name"); configMap != "" {
				result = append(result, Reference{
					From: obj.ID,
					Kind: KindConfigMap,
					Target: model.ObjectID{
						Version:   "v1",
						Kind:      "ConfigMap",
						Namespace: namespace,
						Name:      configMap,
					},
					FieldPath: "spec.volumes.projected.sources.configMap.name",
				})
			}
		}
	}

	for _, container := range append(sliceField(podSpec, "initContainers"), append(sliceField(podSpec, "containers"), sliceField(podSpec, "ephemeralContainers")...)...) {
		for _, envFrom := range nestedSlice(container, "envFrom") {
			if secret := nestedString(envFrom, "secretRef", "name"); secret != "" {
				result = append(result, Reference{
					From: obj.ID,
					Kind: KindSecret,
					Target: model.ObjectID{
						Version:   "v1",
						Kind:      "Secret",
						Namespace: namespace,
						Name:      secret,
					},
					FieldPath: "spec.containers.envFrom.secretRef.name",
				})
			}
			if configMap := nestedString(envFrom, "configMapRef", "name"); configMap != "" {
				result = append(result, Reference{
					From: obj.ID,
					Kind: KindConfigMap,
					Target: model.ObjectID{
						Version:   "v1",
						Kind:      "ConfigMap",
						Namespace: namespace,
						Name:      configMap,
					},
					FieldPath: "spec.containers.envFrom.configMapRef.name",
				})
			}
		}

		for _, env := range nestedSlice(container, "env") {
			if secret := nestedString(env, "valueFrom", "secretKeyRef", "name"); secret != "" {
				result = append(result, Reference{
					From: obj.ID,
					Kind: KindSecret,
					Target: model.ObjectID{
						Version:   "v1",
						Kind:      "Secret",
						Namespace: namespace,
						Name:      secret,
					},
					FieldPath: "spec.containers.env.valueFrom.secretKeyRef.name",
				})
			}
			if configMap := nestedString(env, "valueFrom", "configMapKeyRef", "name"); configMap != "" {
				result = append(result, Reference{
					From: obj.ID,
					Kind: KindConfigMap,
					Target: model.ObjectID{
						Version:   "v1",
						Kind:      "ConfigMap",
						Namespace: namespace,
						Name:      configMap,
					},
					FieldPath: "spec.containers.env.valueFrom.configMapKeyRef.name",
				})
			}
		}
	}

	return result
}

func podSpecFor(obj model.Object) map[string]any {
	switch obj.ID.Kind {
	case "Pod":
		return nestedMap(obj.Raw, "spec")
	case "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "ReplicationController", "Job":
		return nestedMap(obj.Raw, "spec", "template", "spec")
	case "CronJob":
		return nestedMap(obj.Raw, "spec", "jobTemplate", "spec", "template", "spec")
	default:
		return nil
	}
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
