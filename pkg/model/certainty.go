package model

// Certainty is a user-facing projection of an assessment. It is not the core
// semantic domain; RiskTags are.
type Certainty string

const (
	Certain          Certainty = "Certain"
	Conditional      Certainty = "Conditional"
	RuntimeDependent Certainty = "RuntimeDependent"
	Unknown          Certainty = "Unknown"
)

func CertaintyFromTags(tags []RiskTag) Certainty {
	set := make(map[RiskTag]struct{}, len(tags))
	for _, tag := range tags {
		set[tag] = struct{}{}
	}

	if _, ok := set[TagRuntimeState]; ok {
		return RuntimeDependent
	}
	for _, tag := range []RiskTag{
		TagAmbiguousReference,
		TagAmbiguousUpstream,
		TagMissingNamespace,
		TagMissingCRD,
		TagUnresolvedSource,
		TagUnresolvedReference,
		TagUnsatisfiedPrerequisite,
		TagCycleMember,
	} {
		if _, ok := set[tag]; ok {
			return Unknown
		}
	}
	if _, ok := set[TagConditionalInput]; ok {
		return Conditional
	}
	return Certain
}
