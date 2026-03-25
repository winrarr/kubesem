package builtin

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"kubelens/pkg/ext"
	"kubelens/pkg/kernel"
)

func TestFluxKustomizationMaterializerSubstitutesPostBuildValues(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "app.yaml")
	manifest := `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: app
  namespace: apps
spec:
  selector:
    matchLabels:
      app: app
  template:
    metadata:
      labels:
        app: app
    spec:
      serviceAccountName: ${APP_SERVICE_ACCOUNT}
      containers:
        - name: app
          image: nginx:${IMAGE_TAG}
`
	if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	kustomization := fluxObject("apps", "./apps", nil)
	kustomization.Raw["spec"].(map[string]any)["postBuild"] = map[string]any{
		"substitute": map[string]any{
			"IMAGE_TAG": "1.25",
		},
		"substituteFrom": []any{
			map[string]any{
				"kind": "ConfigMap",
				"name": "app-vars",
			},
		},
	}
	varsConfigMap := builtinTestObject("", "v1", "ConfigMap", "flux-system", "app-vars", map[string]any{
		"data": map[string]any{
			"APP_SERVICE_ACCOUNT": "app",
		},
	})
	target := newPathTarget(path, fluxManagedMaterializer, FluxKustomizationExtension{}.Name(), kustomization.Key(), nil)

	fragment, err := FluxKustomizationMaterializer{}.Run(context.Background(), kernel.Snapshot{
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(kustomization),
			ext.MustObjectSubject(varsConfigMap),
			ext.MustTargetSubject(target),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	objects := ext.ObjectsFromSubjects(fragment.Subjects)
	if got, want := len(objects), 1; got != want {
		t.Fatalf("objects len = %d, want %d", got, want)
	}

	deployment := objects[0]
	if got, want := nestedStringValue(deployment.Raw["spec"].(map[string]any), "template", "spec", "serviceAccountName"), "app"; got != want {
		t.Fatalf("serviceAccountName = %q, want %q", got, want)
	}

	containers := deployment.Raw["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)["containers"].([]any)
	image, _ := containers[0].(map[string]any)["image"].(string)
	if got, want := image, "nginx:1.25"; got != want {
		t.Fatalf("image = %q, want %q", got, want)
	}

	if got, want := deployment.Origin.SourceObjectKey, kustomization.Key(); got != want {
		t.Fatalf("Origin.SourceObjectKey = %q, want %q", got, want)
	}
}

func TestFluxKustomizationMaterializerHonorsDisabledSubstitution(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "app.yaml")
	manifest := `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: app
  namespace: apps
  annotations:
    kustomize.toolkit.fluxcd.io/substitute: disabled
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
          image: nginx:${IMAGE_TAG}
`
	if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	kustomization := fluxObject("apps", "./apps", nil)
	kustomization.Raw["spec"].(map[string]any)["postBuild"] = map[string]any{
		"substitute": map[string]any{
			"IMAGE_TAG": "1.25",
		},
	}
	target := newPathTarget(path, fluxManagedMaterializer, FluxKustomizationExtension{}.Name(), kustomization.Key(), nil)

	fragment, err := FluxKustomizationMaterializer{}.Run(context.Background(), kernel.Snapshot{
		Subjects: []kernel.Subject{
			ext.MustObjectSubject(kustomization),
			ext.MustTargetSubject(target),
		},
	}, ext.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	objects := ext.ObjectsFromSubjects(fragment.Subjects)
	if got, want := len(objects), 1; got != want {
		t.Fatalf("objects len = %d, want %d", got, want)
	}

	containers := objects[0].Raw["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)["containers"].([]any)
	image, _ := containers[0].(map[string]any)["image"].(string)
	if got, want := image, "nginx:${IMAGE_TAG}"; got != want {
		t.Fatalf("image = %q, want %q", got, want)
	}
}
