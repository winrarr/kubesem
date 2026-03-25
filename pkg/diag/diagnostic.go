package diag

import "sort"

type Severity string

const (
	Info    Severity = "Info"
	Warning Severity = "Warning"
	Error   Severity = "Error"
)

const (
	CodeUnresolvedReference    = "UnresolvedReference"
	CodeMissingReferenceKey    = "MissingReferenceKey"
	CodeMissingSubstitutionVar = "MissingSubstitutionVariable"
	CodeMissingCRD             = "MissingCRD"
	CodeRuntimeDependentHelm   = "RuntimeDependentHelm"
	CodeGeneratedNameAmbiguity = "GeneratedNameAmbiguity"
	CodeAmbiguousReference     = "AmbiguousReference"
	CodeMissingNamespace       = "MissingNamespace"
	CodeUnresolvedSource       = "UnresolvedSource"
	CodeUnusedHint             = "UnusedHint"
	CodeStronglyConnectedCycle = "StronglyConnectedCycle"
	CodeRenderFailure          = "RenderFailure"
	CodeConflictingAssertions  = "ConflictingAssertions"
)

type Diagnostic struct {
	Code             string            `json:"code" yaml:"code"`
	Severity         Severity          `json:"severity" yaml:"severity"`
	Message          string            `json:"message" yaml:"message"`
	SubjectIDs       []string          `json:"subjectIds,omitempty" yaml:"subjectIds,omitempty"`
	AssertionParents []string          `json:"assertionParents,omitempty" yaml:"assertionParents,omitempty"`
	Path             string            `json:"path,omitempty" yaml:"path,omitempty"`
	Details          map[string]string `json:"details,omitempty" yaml:"details,omitempty"`
}

func StableSort(diagnostics []Diagnostic) {
	sort.Slice(diagnostics, func(i, j int) bool {
		if diagnostics[i].Code == diagnostics[j].Code {
			if diagnostics[i].Path == diagnostics[j].Path {
				return diagnostics[i].Message < diagnostics[j].Message
			}
			return diagnostics[i].Path < diagnostics[j].Path
		}
		return diagnostics[i].Code < diagnostics[j].Code
	})
}
