package model

import "testing"

func TestExtractObjectID(t *testing.T) {
	t.Parallel()

	id, err := ExtractObjectID(map[string]any{
		"apiVersion": "apps/v1",
		"kind":       "Deployment",
		"metadata": map[string]any{
			"name":      "web",
			"namespace": "demo",
		},
	})
	if err != nil {
		t.Fatalf("ExtractObjectID() error = %v", err)
	}

	if id.Group != "apps" || id.Version != "v1" || id.Kind != "Deployment" {
		t.Fatalf("unexpected id: %#v", id)
	}
	if got, want := id.Key(), "apps/v1/Deployment/demo/web"; got != want {
		t.Fatalf("Key() = %q, want %q", got, want)
	}
}

func TestStableSort(t *testing.T) {
	t.Parallel()

	objects := []Object{
		{
			ID:     ObjectID{Version: "v1", Kind: "Namespace", Name: "zeta"},
			Source: SourceRef{Path: "/tmp/b.yaml", DocumentIndex: 1},
		},
		{
			ID:     ObjectID{Version: "v1", Kind: "Namespace", Name: "alpha"},
			Source: SourceRef{Path: "/tmp/a.yaml", DocumentIndex: 0},
		},
	}

	StableSort(objects)
	if got, want := objects[0].ID.Name, "alpha"; got != want {
		t.Fatalf("first object = %q, want %q", got, want)
	}
}
