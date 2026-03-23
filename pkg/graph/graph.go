package graph

import (
	"sort"

	"kubelens/pkg/diag"
	"kubelens/pkg/model"
)

type EdgeKind string

const (
	ApplyBefore         EdgeKind = "ApplyBefore"
	WaitFor             EdgeKind = "WaitFor"
	References          EdgeKind = "References"
	UncertainDependency EdgeKind = "UncertainDependency"
)

type Edge struct {
	From            string          `json:"from" yaml:"from"`
	FromAssertionID string          `json:"fromAssertionId,omitempty" yaml:"fromAssertionId,omitempty"`
	To              string          `json:"to" yaml:"to"`
	ToAssertionID   string          `json:"toAssertionId,omitempty" yaml:"toAssertionId,omitempty"`
	Kind            EdgeKind        `json:"kind" yaml:"kind"`
	ReasonCode      string          `json:"reasonCode" yaml:"reasonCode"`
	Explanation     string          `json:"explanation" yaml:"explanation"`
	SourceFieldPath string          `json:"sourceFieldPath,omitempty" yaml:"sourceFieldPath,omitempty"`
	Certainty       model.Certainty `json:"certainty" yaml:"certainty"`
	Contributor     string          `json:"contributor,omitempty" yaml:"contributor,omitempty"`
}

type Graph struct {
	Objects []model.Object `json:"objects" yaml:"objects"`
	Edges   []Edge         `json:"edges" yaml:"edges"`
}

func Build(objects []model.Object, contributedEdges []Edge, diagnostics []diag.Diagnostic) (Graph, []diag.Diagnostic) {
	stableObjects := append([]model.Object(nil), objects...)
	model.StableSort(stableObjects)

	objectSet := make(map[string]struct{}, len(stableObjects))
	for _, obj := range stableObjects {
		objectSet[obj.Key()] = struct{}{}
	}

	edges := make([]Edge, 0, len(contributedEdges))
	edgeSet := map[string]struct{}{}
	for _, edge := range contributedEdges {
		if edge.From == "" || edge.To == "" {
			continue
		}
		if _, ok := objectSet[edge.From]; !ok {
			continue
		}
		if _, ok := objectSet[edge.To]; !ok {
			continue
		}
		key := string(edge.Kind) + "|" + edge.From + "|" + edge.FromAssertionID + "|" + edge.To + "|" + edge.ToAssertionID + "|" + edge.ReasonCode + "|" + edge.SourceFieldPath
		if _, exists := edgeSet[key]; exists {
			continue
		}
		edgeSet[key] = struct{}{}
		edges = append(edges, edge)
	}

	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From == edges[j].From {
			if edges[i].To == edges[j].To {
				if edges[i].Kind == edges[j].Kind {
					if edges[i].ReasonCode == edges[j].ReasonCode {
						return edges[i].SourceFieldPath < edges[j].SourceFieldPath
					}
					return edges[i].ReasonCode < edges[j].ReasonCode
				}
				return edges[i].Kind < edges[j].Kind
			}
			return edges[i].To < edges[j].To
		}
		return edges[i].From < edges[j].From
	})

	stableDiagnostics := append([]diag.Diagnostic(nil), diagnostics...)
	diag.StableSort(stableDiagnostics)

	return Graph{
		Objects: stableObjects,
		Edges:   edges,
	}, stableDiagnostics
}
