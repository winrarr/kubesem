package model

import "testing"

func TestCertaintyFromTags(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		tags []RiskTag
		want Certainty
	}{
		{name: "certain", want: Certain},
		{name: "conditional", tags: []RiskTag{TagConditionalInput}, want: Conditional},
		{name: "runtime dependent dominates", tags: []RiskTag{TagConditionalInput, TagRuntimeState}, want: RuntimeDependent},
		{name: "structural risk is unknown", tags: []RiskTag{TagUnresolvedReference}, want: Unknown},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := CertaintyFromTags(tc.tags); got != tc.want {
				t.Fatalf("CertaintyFromTags(%v) = %s, want %s", tc.tags, got, tc.want)
			}
		})
	}
}

func TestFlagsFromTags(t *testing.T) {
	t.Parallel()

	flags := FlagsFromTags([]RiskTag{
		TagRuntimeState,
		TagAmbiguousReference,
		TagUnsatisfiedPrerequisite,
		TagCycleMember,
	})
	if !flags.RuntimeDependent {
		t.Fatalf("expected runtime dependent flag")
	}
	if !flags.HasAmbiguousDependency {
		t.Fatalf("expected ambiguous dependency flag")
	}
	if !flags.HasUnsatisfiedPrereqs {
		t.Fatalf("expected unsatisfied prerequisites flag")
	}
	if !flags.PhaseTentative {
		t.Fatalf("expected tentative phase flag")
	}
}
