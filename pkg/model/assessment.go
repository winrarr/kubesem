package model

import "sort"

type RiskTag string

const (
	TagConditionalInput        RiskTag = "conditional-input"
	TagRuntimeState            RiskTag = "runtime-state"
	TagAmbiguousReference      RiskTag = "ambiguous-reference"
	TagAmbiguousUpstream       RiskTag = "ambiguous-upstream"
	TagMissingNamespace        RiskTag = "missing-namespace"
	TagMissingCRD              RiskTag = "missing-crd"
	TagUnresolvedSource        RiskTag = "unresolved-source"
	TagUnresolvedReference     RiskTag = "unresolved-reference"
	TagUnsatisfiedPrerequisite RiskTag = "unsatisfied-prerequisite"
	TagCycleMember             RiskTag = "cycle-member"
)

type AssessmentFlags struct {
	RuntimeDependent       bool `json:"runtimeDependent" yaml:"runtimeDependent"`
	HasAmbiguousDependency bool `json:"hasAmbiguousDependency" yaml:"hasAmbiguousDependency"`
	HasUnsatisfiedPrereqs  bool `json:"hasUnsatisfiedPrereqs" yaml:"hasUnsatisfiedPrereqs"`
	PhaseTentative         bool `json:"phaseTentative" yaml:"phaseTentative"`
}

type EvidenceKind string

const (
	EvidenceRenderer    EvidenceKind = "Renderer"
	EvidenceExtension   EvidenceKind = "Extension"
	EvidenceDiagnostic  EvidenceKind = "Diagnostic"
	EvidenceCycle       EvidenceKind = "Cycle"
	EvidencePropagation EvidenceKind = "Propagation"
)

type Evidence struct {
	Kind            EvidenceKind      `json:"kind" yaml:"kind"`
	Tag             RiskTag           `json:"tag" yaml:"tag"`
	Summary         string            `json:"summary" yaml:"summary"`
	DiagnosticCode  string            `json:"diagnosticCode,omitempty" yaml:"diagnosticCode,omitempty"`
	FromSubjectID   string            `json:"fromSubjectId,omitempty" yaml:"fromSubjectId,omitempty"`
	RelationKind    string            `json:"relationKind,omitempty" yaml:"relationKind,omitempty"`
	RelationCode    string            `json:"relationCode,omitempty" yaml:"relationCode,omitempty"`
	SourceFieldPath string            `json:"sourceFieldPath,omitempty" yaml:"sourceFieldPath,omitempty"`
	Details         map[string]string `json:"details,omitempty" yaml:"details,omitempty"`
}

type Propagation struct {
	Tag             RiskTag `json:"tag" yaml:"tag"`
	FromSubjectID   string  `json:"fromSubjectId" yaml:"fromSubjectId"`
	RelationKind    string  `json:"relationKind" yaml:"relationKind"`
	RelationCode    string  `json:"relationCode" yaml:"relationCode"`
	SourceFieldPath string  `json:"sourceFieldPath,omitempty" yaml:"sourceFieldPath,omitempty"`
	Summary         string  `json:"summary" yaml:"summary"`
}

type Assessment struct {
	SubjectID     string          `json:"subjectId" yaml:"subjectId"`
	SubjectKind   string          `json:"subjectKind,omitempty" yaml:"subjectKind,omitempty"`
	LocalTags     []RiskTag       `json:"localTags,omitempty" yaml:"localTags,omitempty"`
	EffectiveTags []RiskTag       `json:"effectiveTags,omitempty" yaml:"effectiveTags,omitempty"`
	Certainty     Certainty       `json:"certainty" yaml:"certainty"`
	Flags         AssessmentFlags `json:"flags" yaml:"flags"`
	Evidence      []Evidence      `json:"evidence,omitempty" yaml:"evidence,omitempty"`
	Propagations  []Propagation   `json:"propagations,omitempty" yaml:"propagations,omitempty"`
}

type AssessmentSeed struct {
	SubjectID        string     `json:"subjectId" yaml:"subjectId"`
	AssertionID      string     `json:"assertionId,omitempty" yaml:"assertionId,omitempty"`
	AssertionParents []string   `json:"assertionParents,omitempty" yaml:"assertionParents,omitempty"`
	Tags             []RiskTag  `json:"tags,omitempty" yaml:"tags,omitempty"`
	Evidence         []Evidence `json:"evidence,omitempty" yaml:"evidence,omitempty"`
}

func FlagsFromTags(tags []RiskTag) AssessmentFlags {
	set := make(map[RiskTag]struct{}, len(tags))
	for _, tag := range tags {
		set[tag] = struct{}{}
	}

	flags := AssessmentFlags{}
	if _, ok := set[TagRuntimeState]; ok {
		flags.RuntimeDependent = true
	}
	if _, ok := set[TagAmbiguousReference]; ok {
		flags.HasAmbiguousDependency = true
	}
	if _, ok := set[TagAmbiguousUpstream]; ok {
		flags.HasAmbiguousDependency = true
	}
	for _, tag := range []RiskTag{
		TagMissingNamespace,
		TagMissingCRD,
		TagUnresolvedSource,
		TagUnresolvedReference,
		TagUnsatisfiedPrerequisite,
	} {
		if _, ok := set[tag]; ok {
			flags.HasUnsatisfiedPrereqs = true
			break
		}
	}
	if _, ok := set[TagCycleMember]; ok {
		flags.PhaseTentative = true
	}
	if flags.HasAmbiguousDependency || flags.HasUnsatisfiedPrereqs {
		flags.PhaseTentative = true
	}

	return flags
}

func StableSortAssessments(items []Assessment) {
	sort.Slice(items, func(i, j int) bool {
		return items[i].SubjectID < items[j].SubjectID
	})
}

func StableSortPropagations(items []Propagation) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Tag == items[j].Tag {
			if items[i].FromSubjectID == items[j].FromSubjectID {
				if items[i].RelationKind == items[j].RelationKind {
					if items[i].RelationCode == items[j].RelationCode {
						return items[i].SourceFieldPath < items[j].SourceFieldPath
					}
					return items[i].RelationCode < items[j].RelationCode
				}
				return items[i].RelationKind < items[j].RelationKind
			}
			return items[i].FromSubjectID < items[j].FromSubjectID
		}
		return items[i].Tag < items[j].Tag
	})
}

func StableSortEvidence(items []Evidence) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Tag == items[j].Tag {
			if items[i].Kind == items[j].Kind {
				if items[i].FromSubjectID == items[j].FromSubjectID {
					if items[i].RelationCode == items[j].RelationCode {
						return items[i].Summary < items[j].Summary
					}
					return items[i].RelationCode < items[j].RelationCode
				}
				return items[i].FromSubjectID < items[j].FromSubjectID
			}
			return items[i].Kind < items[j].Kind
		}
		return items[i].Tag < items[j].Tag
	})
}
