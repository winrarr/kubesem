package analyzerprotocol

import "kubelens/pkg/kernel"

const (
	CommandDescribe = "describe"
	CommandRun      = "run"
)

type Request struct {
	Command  string           `json:"command" yaml:"command"`
	Describe *DescribeRequest `json:"describe,omitempty" yaml:"describe,omitempty"`
	Run      *RunRequest      `json:"run,omitempty" yaml:"run,omitempty"`
}

type DescribeRequest struct{}

type RunRequest struct {
	Snapshot Snapshot       `json:"snapshot" yaml:"snapshot"`
	Options  AnalyzeOptions `json:"options,omitempty" yaml:"options,omitempty"`
}

type Snapshot struct {
	Stage           kernel.SnapshotStage    `json:"stage" yaml:"stage"`
	InputPath       string                  `json:"inputPath" yaml:"inputPath"`
	RepoRoot        string                  `json:"repoRoot" yaml:"repoRoot"`
	Hints           []kernel.Hint           `json:"hints,omitempty" yaml:"hints,omitempty"`
	Subjects        []kernel.Subject        `json:"subjects,omitempty" yaml:"subjects,omitempty"`
	Relations       []kernel.Relation       `json:"relations,omitempty" yaml:"relations,omitempty"`
	Conditions      []kernel.ConditionClaim `json:"conditions,omitempty" yaml:"conditions,omitempty"`
	Supersessions   []kernel.Supersession   `json:"supersessions,omitempty" yaml:"supersessions,omitempty"`
	PlanConstraints []kernel.PlanConstraint `json:"planConstraints,omitempty" yaml:"planConstraints,omitempty"`
	GateConstraints []kernel.GateConstraint `json:"gateConstraints,omitempty" yaml:"gateConstraints,omitempty"`
}

type AnalyzeOptions struct {
	HelmValuesFiles []string `json:"helmValuesFiles,omitempty" yaml:"helmValuesFiles,omitempty"`
}

type Response struct {
	Descriptor *Descriptor `json:"descriptor,omitempty" yaml:"descriptor,omitempty"`
	Fragment   *Fragment   `json:"fragment,omitempty" yaml:"fragment,omitempty"`
	Error      *Error      `json:"error,omitempty" yaml:"error,omitempty"`
}

type Descriptor struct {
	Name        string     `json:"name" yaml:"name"`
	Description string     `json:"description,omitempty" yaml:"description,omitempty"`
	HintSpecs   []HintSpec `json:"hintSpecs,omitempty" yaml:"hintSpecs,omitempty"`
}

type HintSpec struct {
	Kind          string      `json:"kind" yaml:"kind"`
	Extension     string      `json:"extension" yaml:"extension"`
	Description   string      `json:"description" yaml:"description"`
	PayloadFields []HintField `json:"payloadFields,omitempty" yaml:"payloadFields,omitempty"`
}

type HintField struct {
	Name        string `json:"name" yaml:"name"`
	Type        string `json:"type,omitempty" yaml:"type,omitempty"`
	Required    bool   `json:"required" yaml:"required"`
	Description string `json:"description" yaml:"description"`
}

type Fragment struct {
	Subjects        []kernel.Subject        `json:"subjects,omitempty" yaml:"subjects,omitempty"`
	Relations       []kernel.Relation       `json:"relations,omitempty" yaml:"relations,omitempty"`
	Conditions      []kernel.ConditionClaim `json:"conditions,omitempty" yaml:"conditions,omitempty"`
	Supersessions   []kernel.Supersession   `json:"supersessions,omitempty" yaml:"supersessions,omitempty"`
	PlanConstraints []kernel.PlanConstraint `json:"planConstraints,omitempty" yaml:"planConstraints,omitempty"`
	GateConstraints []kernel.GateConstraint `json:"gateConstraints,omitempty" yaml:"gateConstraints,omitempty"`
	Diagnostics     []Diagnostic            `json:"diagnostics,omitempty" yaml:"diagnostics,omitempty"`
	AssessmentSeeds []AssessmentSeed        `json:"assessmentSeeds,omitempty" yaml:"assessmentSeeds,omitempty"`
	HintUses        []kernel.HintUse        `json:"hintUses,omitempty" yaml:"hintUses,omitempty"`
}

type Diagnostic struct {
	Code             string            `json:"code" yaml:"code"`
	Severity         string            `json:"severity" yaml:"severity"`
	Message          string            `json:"message" yaml:"message"`
	SubjectIDs       []string          `json:"subjectIds,omitempty" yaml:"subjectIds,omitempty"`
	AssertionParents []string          `json:"assertionParents,omitempty" yaml:"assertionParents,omitempty"`
	Path             string            `json:"path,omitempty" yaml:"path,omitempty"`
	Details          map[string]string `json:"details,omitempty" yaml:"details,omitempty"`
}

type AssessmentSeed struct {
	SubjectID        string     `json:"subjectId" yaml:"subjectId"`
	AssertionID      string     `json:"assertionId,omitempty" yaml:"assertionId,omitempty"`
	AssertionParents []string   `json:"assertionParents,omitempty" yaml:"assertionParents,omitempty"`
	Tags             []string   `json:"tags,omitempty" yaml:"tags,omitempty"`
	Evidence         []Evidence `json:"evidence,omitempty" yaml:"evidence,omitempty"`
}

type Evidence struct {
	Kind            string            `json:"kind" yaml:"kind"`
	Tag             string            `json:"tag" yaml:"tag"`
	Summary         string            `json:"summary" yaml:"summary"`
	DiagnosticCode  string            `json:"diagnosticCode,omitempty" yaml:"diagnosticCode,omitempty"`
	FromSubjectID   string            `json:"fromSubjectId,omitempty" yaml:"fromSubjectId,omitempty"`
	RelationKind    string            `json:"relationKind,omitempty" yaml:"relationKind,omitempty"`
	RelationCode    string            `json:"relationCode,omitempty" yaml:"relationCode,omitempty"`
	SourceFieldPath string            `json:"sourceFieldPath,omitempty" yaml:"sourceFieldPath,omitempty"`
	Details         map[string]string `json:"details,omitempty" yaml:"details,omitempty"`
}

type Error struct {
	Message string `json:"message" yaml:"message"`
}
