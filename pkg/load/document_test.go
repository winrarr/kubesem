package load

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"kubelens/pkg/ext"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

func TestAnalyzeDocumentGolden(t *testing.T) {
	t.Parallel()

	cases := map[string][]string{
		"plain":        {"plain", "app.yaml"},
		"kustomize":    {"kustomize"},
		"helm":         {"helm"},
		"flux":         {"flux", "flux-system", "kustomizations.yaml"},
		"eso":          {"eso", "app.yaml"},
		"flux-eso":     {"flux-eso", "flux-system", "kustomizations.yaml"},
		"cert-manager": {"cert-manager", "app.yaml"},
		"argocd":       {"argocd", "applications.yaml"},
	}

	for name, parts := range cases {
		t.Run(name, func(t *testing.T) {
			opts := Options{}
			switch name {
			case "flux":
				opts.Hints = []ext.Hint{{
					Kind: "flux.source-binding",
					Payload: map[string]any{
						"sourceKey":    "source.toolkit.fluxcd.io/v1/GitRepository/flux-system/platform",
						"artifactRoot": fixturePath(t, "flux"),
					},
				}}
			case "flux-eso":
				opts.Hints = []ext.Hint{{
					Kind: "flux.source-binding",
					Payload: map[string]any{
						"sourceKey":    "source.toolkit.fluxcd.io/v1/GitRepository/flux-system/platform",
						"artifactRoot": fixturePath(t, "flux-eso"),
					},
				}}
			case "argocd":
				opts.Hints = []ext.Hint{{
					Kind: "argocd.repo-binding",
					Payload: map[string]any{
						"repoURL":      "https://example.com/platform.git",
						"artifactRoot": fixturePath(t, "argocd"),
					},
				}}
			}
			document, err := AnalyzeDocument(context.Background(), fixturePath(t, parts...), opts)
			if err != nil {
				t.Fatalf("AnalyzeDocument() error = %v", err)
			}

			data, err := json.MarshalIndent(document, "", "  ")
			if err != nil {
				t.Fatalf("json.MarshalIndent() error = %v", err)
			}
			data = append(canonicalizeFixturePaths(t, data), '\n')

			goldenPath := filepath.Join(testdataPath(t), name+".golden.json")
			if os.Getenv("UPDATE_GOLDEN") == "1" {
				if err := os.WriteFile(goldenPath, data, 0o644); err != nil {
					t.Fatalf("WriteFile(%s) error = %v", goldenPath, err)
				}
				return
			}
			want, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("ReadFile(%s) error = %v", goldenPath, err)
			}

			if string(data) != string(want) {
				t.Fatalf("golden mismatch for %s\nwant:\n%s\ngot:\n%s", name, string(want), string(data))
			}
		})
	}
}

func TestDocumentResolveSelectorsAndQueries(t *testing.T) {
	t.Parallel()

	document, err := AnalyzeDocument(context.Background(), fixturePath(t, "flux", "flux-system", "kustomizations.yaml"), Options{
		Hints: []ext.Hint{{
			Kind: "flux.source-binding",
			Payload: map[string]any{
				"sourceKey":    "source.toolkit.fluxcd.io/v1/GitRepository/flux-system/platform",
				"artifactRoot": fixturePath(t, "flux"),
			},
		}},
	})
	if err != nil {
		t.Fatalf("AnalyzeDocument() error = %v", err)
	}

	resolved, err := document.ResolveObjectKey("Namespace/apps")
	if err != nil {
		t.Fatalf("ResolveObjectKey() error = %v", err)
	}
	if got, want := resolved, "core/v1/Namespace/_cluster/apps"; got != want {
		t.Fatalf("ResolveObjectKey() = %q, want %q", got, want)
	}

	subjectID, err := document.ResolveSubjectID("Deployment/apps/app")
	if err != nil {
		t.Fatalf("ResolveSubjectID() error = %v", err)
	}
	if got, want := subjectID, "apps/v1/Deployment/apps/app"; got != want {
		t.Fatalf("ResolveSubjectID() = %q, want %q", got, want)
	}

	subjectExplanation, err := document.ExplainSubject("Deployment/apps/app")
	if err != nil {
		t.Fatalf("ExplainSubject() error = %v", err)
	}
	if got, want := subjectExplanation.SubjectID, "apps/v1/Deployment/apps/app"; got != want {
		t.Fatalf("ExplainSubject().SubjectID = %q, want %q", got, want)
	}
	if subjectExplanation.Assessment.SubjectID != subjectExplanation.SubjectID {
		t.Fatalf("ExplainSubject().Assessment.SubjectID = %q, want %q", subjectExplanation.Assessment.SubjectID, subjectExplanation.SubjectID)
	}
	if len(subjectExplanation.Assertions) == 0 {
		t.Fatalf("expected assertions in subject explanation")
	}
	if len(subjectExplanation.IncomingRelations) == 0 {
		t.Fatalf("expected incoming relations for deployment explanation")
	}

	explanation, err := document.ExplainObject("Deployment/apps/app")
	if err != nil {
		t.Fatalf("ExplainObject() error = %v", err)
	}
	if got, want := explanation.Object.Key, "apps/v1/Deployment/apps/app"; got != want {
		t.Fatalf("ExplainObject().Object.Key = %q, want %q", got, want)
	}
	if explanation.Assessment.SubjectID != explanation.Object.Key {
		t.Fatalf("ExplainObject().Assessment.SubjectID = %q, want %q", explanation.Assessment.SubjectID, explanation.Object.Key)
	}
	if len(explanation.IncomingEdges) == 0 {
		t.Fatalf("expected incoming edges for deployment explanation")
	}

	impact, err := document.ImpactSubject("Namespace/apps")
	if err != nil {
		t.Fatalf("ImpactSubject() error = %v", err)
	}
	if len(impact.TransitiveDependents) == 0 {
		t.Fatalf("expected transitive dependents for namespace impact")
	}
}

func TestExplainSubjectShowsAllAssertions(t *testing.T) {
	t.Parallel()

	declared := kernel.Subject{
		ID:          "core/v1/Secret/demo/app-secret",
		AssertionID: "declared",
		Kind:        "k8s.object",
		Presence:    string(model.PresenceDeclared),
		Title:       "Secret demo/app-secret",
	}
	derived := kernel.Subject{
		ID:          "core/v1/Secret/demo/app-secret",
		AssertionID: "derived",
		Kind:        "k8s.object",
		Presence:    string(model.PresenceDerived),
		Title:       "Secret demo/app-secret",
	}
	document := Document{
		Subjects: []kernel.Subject{declared, derived},
		Supersessions: []kernel.Supersession{{
			SubjectID:         declared.ID,
			WinnerAssertionID: declared.AssertionID,
			LoserAssertionID:  derived.AssertionID,
			ReasonCode:        "declared-supersedes-derived",
		}},
	}

	explanation, err := document.ExplainSubject(declared.ID)
	if err != nil {
		t.Fatalf("ExplainSubject() error = %v", err)
	}
	if got, want := len(explanation.Assertions), 2; got != want {
		t.Fatalf("len(Assertions) = %d, want %d", got, want)
	}
	activeCount := 0
	supersededCount := 0
	for _, item := range explanation.Assertions {
		if item.Active {
			activeCount++
			if got, want := item.Subject.Presence, string(model.PresenceDeclared); got != want {
				t.Fatalf("active assertion presence = %q, want %q", got, want)
			}
			continue
		}
		supersededCount++
		if got, want := item.Subject.Presence, string(model.PresenceDerived); got != want {
			t.Fatalf("superseded assertion presence = %q, want %q", got, want)
		}
		if len(item.SupersededBy) == 0 {
			t.Fatalf("expected superseded assertion to list a winner")
		}
	}
	if got, want := activeCount, 1; got != want {
		t.Fatalf("active assertion count = %d, want %d", got, want)
	}
	if got, want := supersededCount, 1; got != want {
		t.Fatalf("superseded assertion count = %d, want %d", got, want)
	}
	if got, want := len(explanation.Supersessions), 1; got != want {
		t.Fatalf("len(Supersessions) = %d, want %d", got, want)
	}
}

func canonicalizeFixturePaths(t *testing.T, data []byte) []byte {
	t.Helper()
	root := fixturePath(t)
	return []byte(strings.ReplaceAll(string(data), root, "$FIXTURE_ROOT"))
}

func testdataPath(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(file), "testdata")
}
