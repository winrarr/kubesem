package ext

import (
	"context"
	"sort"

	"kubelens/pkg/kernel"
)

const TargetTypePath = "path"

const (
	SubjectKindAnalysisTargetPath = "analysis.target.path"
	SubjectKindKubernetesObject   = "k8s.object"
)

type AnalyzeOptions struct {
	HelmValuesFiles []string
	Hints           []kernel.Hint
}

type Hint = kernel.Hint
type HintField = kernel.HintField
type HintSpec = kernel.HintSpec
type HintUse = kernel.HintUse

type Target struct {
	AssertionID           string            `json:"assertionId,omitempty" yaml:"assertionId,omitempty"`
	Type                  string            `json:"type" yaml:"type"`
	Locator               string            `json:"locator" yaml:"locator"`
	PreferredMaterializer string            `json:"preferredMaterializer,omitempty" yaml:"preferredMaterializer,omitempty"`
	SourceExtension       string            `json:"sourceExtension,omitempty" yaml:"sourceExtension,omitempty"`
	SourceObjectKey       string            `json:"sourceObjectKey,omitempty" yaml:"sourceObjectKey,omitempty"`
	Metadata              map[string]string `json:"metadata,omitempty" yaml:"metadata,omitempty"`
}

func (t Target) Key() string {
	return t.Type + "|" + t.Locator + "|" + t.PreferredMaterializer
}

type Descriptor struct {
	Name        string     `json:"name" yaml:"name"`
	Description string     `json:"description,omitempty" yaml:"description,omitempty"`
	HintSpecs   []HintSpec `json:"hintSpecs,omitempty" yaml:"hintSpecs,omitempty"`
}

type Analyzer interface {
	Name() string
	Describe() Descriptor
	Run(context.Context, kernel.Snapshot, AnalyzeOptions) (kernel.Fragment, error)
}

func StableSortHints(items []Hint) {
	kernel.StableSortHints(items)
}

func StableSortHintSpecs(items []HintSpec) {
	kernel.StableSortHintSpecs(items)
}

func StableSortTargets(items []Target) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Type == items[j].Type {
			if items[i].Locator == items[j].Locator {
				if items[i].PreferredMaterializer == items[j].PreferredMaterializer {
					return items[i].AssertionID < items[j].AssertionID
				}
				return items[i].PreferredMaterializer < items[j].PreferredMaterializer
			}
			return items[i].Locator < items[j].Locator
		}
		return items[i].Type < items[j].Type
	})
}
