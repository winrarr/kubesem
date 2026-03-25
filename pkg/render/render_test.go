package render

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRenderKustomizeAllowsCrossRootPatchPaths(t *testing.T) {
	root := t.TempDir()

	baseDir := filepath.Join(root, "base")
	overlayDir := filepath.Join(root, "overlay")
	patchesDir := filepath.Join(root, "patches")

	for _, dir := range []string{baseDir, overlayDir, patchesDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	if err := os.WriteFile(filepath.Join(baseDir, "deployment.yaml"), []byte(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: app
spec:
  selector:
    matchLabels:
      app: app
  template:
    metadata:
      labels:
        app: app
    spec:
      containers:
        - name: app
          image: nginx:1.25
`), 0o644); err != nil {
		t.Fatalf("write deployment: %v", err)
	}

	if err := os.WriteFile(filepath.Join(patchesDir, "deployment-patch.yaml"), []byte(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: app
spec:
  template:
    spec:
      containers:
        - name: app
          image: nginx:1.26
`), 0o644); err != nil {
		t.Fatalf("write patch: %v", err)
	}

	if err := os.WriteFile(filepath.Join(overlayDir, "kustomization.yaml"), []byte(`apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - ../base/deployment.yaml
patchesStrategicMerge:
  - ../patches/deployment-patch.yaml
`), 0o644); err != nil {
		t.Fatalf("write kustomization: %v", err)
	}

	result, err := RenderKustomize(context.Background(), overlayDir)
	if err != nil {
		t.Fatalf("RenderKustomize error = %v", err)
	}
	if len(result.Objects) != 1 {
		t.Fatalf("object count = %d, want 1", len(result.Objects))
	}

	containers, ok := nestedMap(result.Objects[0].Raw, "spec", "template", "spec")["containers"].([]any)
	if !ok || len(containers) != 1 {
		t.Fatalf("containers = %#v, want single container", containers)
	}
	container, _ := containers[0].(map[string]any)
	if got, _ := container["image"].(string); got != "nginx:1.26" {
		t.Fatalf("container image = %q, want %q", got, "nginx:1.26")
	}
}

func nestedMap(raw map[string]any, path ...string) map[string]any {
	current := raw
	for _, key := range path {
		next, _ := current[key].(map[string]any)
		current = next
	}
	return current
}
