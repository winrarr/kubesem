package kernel

import (
	"encoding/json"
	"sort"

	"kubelens/pkg/diag"
	"kubelens/pkg/model"
)

type SnapshotStage string

const (
	SnapshotStageBuildRaw        SnapshotStage = "build.raw"
	SnapshotStageBuildResolved   SnapshotStage = "build.resolved"
	SnapshotStageObserveRaw      SnapshotStage = "observe.raw"
	SnapshotStageObserveResolved SnapshotStage = "observe.resolved"
)

const (
	ConditionReady     = "Ready"
	ConditionHealthy   = "Healthy"
	ConditionAvailable = "Available"
	ConditionSucceeded = "Succeeded"
)

type Hint struct {
	Kind     string         `json:"kind" yaml:"kind"`
	Targets  []HintTarget   `json:"targets,omitempty" yaml:"targets,omitempty"`
	Payload  map[string]any `json:"payload,omitempty" yaml:"payload,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty" yaml:"metadata,omitempty"`
}

type HintTarget struct {
	SubjectID   string            `json:"subjectId,omitempty" yaml:"subjectId,omitempty"`
	AssertionID string            `json:"assertionId,omitempty" yaml:"assertionId,omitempty"`
	Kind        string            `json:"kind,omitempty" yaml:"kind,omitempty"`
	Locator     string            `json:"locator,omitempty" yaml:"locator,omitempty"`
	Extension   string            `json:"extension,omitempty" yaml:"extension,omitempty"`
	Match       map[string]string `json:"match,omitempty" yaml:"match,omitempty"`
}

type HintField struct {
	Name        string `json:"name" yaml:"name"`
	Type        string `json:"type,omitempty" yaml:"type,omitempty"`
	Required    bool   `json:"required" yaml:"required"`
	Description string `json:"description" yaml:"description"`
}

type HintSpec struct {
	Kind          string      `json:"kind" yaml:"kind"`
	Extension     string      `json:"extension" yaml:"extension"`
	Description   string      `json:"description" yaml:"description"`
	PayloadFields []HintField `json:"payloadFields,omitempty" yaml:"payloadFields,omitempty"`
}

type HintUse struct {
	HintKey    string   `json:"hintKey" yaml:"hintKey"`
	Analyzer   string   `json:"analyzer" yaml:"analyzer"`
	Summary    string   `json:"summary" yaml:"summary"`
	SubjectIDs []string `json:"subjectIds,omitempty" yaml:"subjectIds,omitempty"`
}

type Provenance struct {
	Analyzer string            `json:"analyzer,omitempty" yaml:"analyzer,omitempty"`
	Parents  []string          `json:"parents,omitempty" yaml:"parents,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty" yaml:"metadata,omitempty"`
}

type SubjectRef struct {
	ID          string `json:"id" yaml:"id"`
	AssertionID string `json:"assertionId,omitempty" yaml:"assertionId,omitempty"`
}

type ConditionRef struct {
	Subject SubjectRef `json:"subject" yaml:"subject"`
	Name    string     `json:"name" yaml:"name"`
}

type Subject struct {
	ID              string         `json:"id" yaml:"id"`
	AssertionID     string         `json:"assertionId,omitempty" yaml:"assertionId,omitempty"`
	Kind            string         `json:"kind" yaml:"kind"`
	Presence        string         `json:"presence,omitempty" yaml:"presence,omitempty"`
	PlanParticipant bool           `json:"planParticipant,omitempty" yaml:"planParticipant,omitempty"`
	Title           string         `json:"title,omitempty" yaml:"title,omitempty"`
	Body            map[string]any `json:"body,omitempty" yaml:"body,omitempty"`
	Provenance      Provenance     `json:"provenance,omitempty" yaml:"provenance,omitempty"`
}

type Relation struct {
	From       SubjectRef     `json:"from" yaml:"from"`
	To         SubjectRef     `json:"to" yaml:"to"`
	Kind       string         `json:"kind" yaml:"kind"`
	Title      string         `json:"title,omitempty" yaml:"title,omitempty"`
	Body       map[string]any `json:"body,omitempty" yaml:"body,omitempty"`
	Provenance Provenance     `json:"provenance,omitempty" yaml:"provenance,omitempty"`
}

type ConditionClaim struct {
	Subject    SubjectRef     `json:"subject" yaml:"subject"`
	Name       string         `json:"name" yaml:"name"`
	Title      string         `json:"title,omitempty" yaml:"title,omitempty"`
	Body       map[string]any `json:"body,omitempty" yaml:"body,omitempty"`
	Provenance Provenance     `json:"provenance,omitempty" yaml:"provenance,omitempty"`
}

type Supersession struct {
	SubjectID         string         `json:"subjectId" yaml:"subjectId"`
	WinnerAssertionID string         `json:"winnerAssertionId" yaml:"winnerAssertionId"`
	LoserAssertionID  string         `json:"loserAssertionId" yaml:"loserAssertionId"`
	ReasonCode        string         `json:"reasonCode,omitempty" yaml:"reasonCode,omitempty"`
	Title             string         `json:"title,omitempty" yaml:"title,omitempty"`
	Body              map[string]any `json:"body,omitempty" yaml:"body,omitempty"`
	Provenance        Provenance     `json:"provenance,omitempty" yaml:"provenance,omitempty"`
}

const (
	PlanConstraintBefore    = "Before"
	PlanConstraintMinPhase  = "MinPhase"
	PlanConstraintExclude   = "Exclude"
	PlanConstraintSamePhase = "SamePhase"
)

type PlanConstraint struct {
	Kind       string         `json:"kind" yaml:"kind"`
	Subjects   []SubjectRef   `json:"subjects" yaml:"subjects"`
	Title      string         `json:"title,omitempty" yaml:"title,omitempty"`
	Body       map[string]any `json:"body,omitempty" yaml:"body,omitempty"`
	Provenance Provenance     `json:"provenance,omitempty" yaml:"provenance,omitempty"`
}

type GateConstraint struct {
	Subject    SubjectRef     `json:"subject" yaml:"subject"`
	Requires   []ConditionRef `json:"requires" yaml:"requires"`
	Title      string         `json:"title,omitempty" yaml:"title,omitempty"`
	Body       map[string]any `json:"body,omitempty" yaml:"body,omitempty"`
	Provenance Provenance     `json:"provenance,omitempty" yaml:"provenance,omitempty"`
}

type Fragment struct {
	Subjects        []Subject              `json:"subjects,omitempty" yaml:"subjects,omitempty"`
	Relations       []Relation             `json:"relations,omitempty" yaml:"relations,omitempty"`
	Conditions      []ConditionClaim       `json:"conditions,omitempty" yaml:"conditions,omitempty"`
	Supersessions   []Supersession         `json:"supersessions,omitempty" yaml:"supersessions,omitempty"`
	PlanConstraints []PlanConstraint       `json:"planConstraints,omitempty" yaml:"planConstraints,omitempty"`
	GateConstraints []GateConstraint       `json:"gateConstraints,omitempty" yaml:"gateConstraints,omitempty"`
	Diagnostics     []diag.Diagnostic      `json:"diagnostics,omitempty" yaml:"diagnostics,omitempty"`
	AssessmentSeeds []model.AssessmentSeed `json:"assessmentSeeds,omitempty" yaml:"assessmentSeeds,omitempty"`
	HintUses        []HintUse              `json:"hintUses,omitempty" yaml:"hintUses,omitempty"`
}

type Snapshot struct {
	Stage           SnapshotStage    `json:"stage" yaml:"stage"`
	InputPath       string           `json:"inputPath" yaml:"inputPath"`
	RepoRoot        string           `json:"repoRoot" yaml:"repoRoot"`
	Hints           []Hint           `json:"hints,omitempty" yaml:"hints,omitempty"`
	Subjects        []Subject        `json:"subjects,omitempty" yaml:"subjects,omitempty"`
	Relations       []Relation       `json:"relations,omitempty" yaml:"relations,omitempty"`
	Conditions      []ConditionClaim `json:"conditions,omitempty" yaml:"conditions,omitempty"`
	Supersessions   []Supersession   `json:"supersessions,omitempty" yaml:"supersessions,omitempty"`
	PlanConstraints []PlanConstraint `json:"planConstraints,omitempty" yaml:"planConstraints,omitempty"`
	GateConstraints []GateConstraint `json:"gateConstraints,omitempty" yaml:"gateConstraints,omitempty"`
}

type World struct {
	Subjects        []Subject        `json:"subjects" yaml:"subjects"`
	Relations       []Relation       `json:"relations" yaml:"relations"`
	Conditions      []ConditionClaim `json:"conditions,omitempty" yaml:"conditions,omitempty"`
	Supersessions   []Supersession   `json:"supersessions,omitempty" yaml:"supersessions,omitempty"`
	PlanConstraints []PlanConstraint `json:"planConstraints,omitempty" yaml:"planConstraints,omitempty"`
	GateConstraints []GateConstraint `json:"gateConstraints,omitempty" yaml:"gateConstraints,omitempty"`
}

func StableSortHints(items []Hint) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Kind == items[j].Kind {
			return HintKey(items[i]) < HintKey(items[j])
		}
		return items[i].Kind < items[j].Kind
	})
}

func StableSortHintSpecs(items []HintSpec) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Kind == items[j].Kind {
			return items[i].Extension < items[j].Extension
		}
		return items[i].Kind < items[j].Kind
	})
}

func StableSortHintUses(items []HintUse) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].HintKey == items[j].HintKey {
			if items[i].Analyzer == items[j].Analyzer {
				return items[i].Summary < items[j].Summary
			}
			return items[i].Analyzer < items[j].Analyzer
		}
		return items[i].HintKey < items[j].HintKey
	})
}

func StableSortSubjects(items []Subject) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Kind == items[j].Kind {
			if items[i].ID == items[j].ID {
				return SubjectAssertionID(items[i]) < SubjectAssertionID(items[j])
			}
			return items[i].ID < items[j].ID
		}
		return items[i].Kind < items[j].Kind
	})
}

func StableSortRelations(items []Relation) {
	sort.Slice(items, func(i, j int) bool {
		if SubjectRefKey(items[i].From) == SubjectRefKey(items[j].From) {
			if SubjectRefKey(items[i].To) == SubjectRefKey(items[j].To) {
				if items[i].Kind == items[j].Kind {
					return relationBodyKey(items[i].Body) < relationBodyKey(items[j].Body)
				}
				return items[i].Kind < items[j].Kind
			}
			return SubjectRefKey(items[i].To) < SubjectRefKey(items[j].To)
		}
		return SubjectRefKey(items[i].From) < SubjectRefKey(items[j].From)
	})
}

func StableSortConditions(items []ConditionClaim) {
	sort.Slice(items, func(i, j int) bool {
		left := ConditionClaimKey(items[i])
		right := ConditionClaimKey(items[j])
		return left < right
	})
}

func StableSortSupersessions(items []Supersession) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].SubjectID == items[j].SubjectID {
			if items[i].WinnerAssertionID == items[j].WinnerAssertionID {
				if items[i].LoserAssertionID == items[j].LoserAssertionID {
					return stableJSON(items[i].Body) < stableJSON(items[j].Body)
				}
				return items[i].LoserAssertionID < items[j].LoserAssertionID
			}
			return items[i].WinnerAssertionID < items[j].WinnerAssertionID
		}
		return items[i].SubjectID < items[j].SubjectID
	})
}

func StableSortPlanConstraints(items []PlanConstraint) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Kind == items[j].Kind {
			if len(items[i].Subjects) == len(items[j].Subjects) {
				for idx := range items[i].Subjects {
					left := SubjectRefKey(items[i].Subjects[idx])
					right := SubjectRefKey(items[j].Subjects[idx])
					if left == right {
						continue
					}
					return left < right
				}
				return stableJSON(items[i].Body) < stableJSON(items[j].Body)
			}
			return len(items[i].Subjects) < len(items[j].Subjects)
		}
		return items[i].Kind < items[j].Kind
	})
}

func StableSortGateConstraints(items []GateConstraint) {
	sort.Slice(items, func(i, j int) bool {
		left := GateConstraintKey(items[i])
		right := GateConstraintKey(items[j])
		return left < right
	})
}

func HintKey(item Hint) string {
	return item.Kind + "|" + stableJSON(item.Targets) + "|" + stableJSON(item.Payload) + "|" + stableJSON(item.Metadata)
}

func RelationKey(item Relation) string {
	return SubjectRefKey(item.From) + "|" + SubjectRefKey(item.To) + "|" + item.Kind + "|" + relationBodyKey(item.Body)
}

func ConditionClaimKey(item ConditionClaim) string {
	return SubjectRefKey(item.Subject) + "|" + item.Name + "|" + stableJSON(item.Body)
}

func SubjectAssertionID(item Subject) string {
	if item.AssertionID != "" {
		return item.AssertionID
	}
	return item.ID
}

func SubjectAssertionKey(item Subject) string {
	return item.ID + "|" + SubjectAssertionID(item)
}

func SupersessionKey(item Supersession) string {
	return item.SubjectID + "|" + item.WinnerAssertionID + "|" + item.LoserAssertionID + "|" + stableJSON(item.Body)
}

func PlanConstraintKey(item PlanConstraint) string {
	return item.Kind + "|" + stableJSON(item.Subjects) + "|" + stableJSON(item.Body)
}

func GateConstraintKey(item GateConstraint) string {
	return SubjectRefKey(item.Subject) + "|" + stableJSON(item.Requires) + "|" + stableJSON(item.Body)
}

func SubjectRefKey(item SubjectRef) string {
	return item.ID + "|" + item.AssertionID
}

func SubjectRefAssertionKey(item SubjectRef) string {
	if item.AssertionID == "" {
		return item.ID
	}
	return item.ID + "|" + item.AssertionID
}

func relationBodyKey(body map[string]any) string {
	return stableJSON(body)
}

func stableJSON(value any) string {
	if value == nil {
		return ""
	}
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(data)
}
