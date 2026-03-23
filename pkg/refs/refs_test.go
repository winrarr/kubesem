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
						"containers": []any{
							map[string]any{
								"envFrom": []any{
									map[string]any{
										"configMapRef": map[string]any{"name": "app-config"},
									},
								},
								"env": []any{
									map[string]any{
										"valueFrom": map[string]any{
											"secretKeyRef": map[string]any{"name": "app-secret"},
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
	if len(refs) != 3 {
		t.Fatalf("Extract() len = %d, want 3", len(refs))
	}
}
