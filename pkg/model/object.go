package model

import (
	"fmt"
	"sort"
	"strings"
)

type NamespacedName struct {
	Namespace string `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	Name      string `json:"name" yaml:"name"`
}

type ObjectID struct {
	Group     string `json:"group,omitempty" yaml:"group,omitempty"`
	Version   string `json:"version,omitempty" yaml:"version,omitempty"`
	Kind      string `json:"kind" yaml:"kind"`
	Namespace string `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	Name      string `json:"name" yaml:"name"`
}

func (id ObjectID) APIVersion() string {
	if id.Group == "" {
		return id.Version
	}
	return id.Group + "/" + id.Version
}

func (id ObjectID) Key() string {
	group := id.Group
	if group == "" {
		group = "core"
	}

	namespace := id.Namespace
	if namespace == "" {
		namespace = "_cluster"
	}

	return fmt.Sprintf("%s/%s/%s/%s/%s", group, id.Version, id.Kind, namespace, id.Name)
}

func (id ObjectID) ShortRef() string {
	if id.Namespace == "" {
		return fmt.Sprintf("%s %s", id.Kind, id.Name)
	}
	return fmt.Sprintf("%s %s/%s", id.Kind, id.Namespace, id.Name)
}

type SourceRef struct {
	Path          string `json:"path" yaml:"path"`
	DocumentIndex int    `json:"documentIndex" yaml:"documentIndex"`
}

type GeneratedNameInfo struct {
	BaseName              string `json:"baseName" yaml:"baseName"`
	DisableNameSuffixHash bool   `json:"disableNameSuffixHash" yaml:"disableNameSuffixHash"`
}

type Presence string

const (
	PresenceDeclared Presence = "Declared"
	PresenceDerived  Presence = "Derived"
)

type Origin struct {
	Renderer         string             `json:"renderer" yaml:"renderer"`
	RootPath         string             `json:"rootPath" yaml:"rootPath"`
	TemplatePath     string             `json:"templatePath,omitempty" yaml:"templatePath,omitempty"`
	PhaseHint        int                `json:"phaseHint,omitempty" yaml:"phaseHint,omitempty"`
	RuntimeDependent bool               `json:"runtimeDependent,omitempty" yaml:"runtimeDependent,omitempty"`
	SourceTargetKey  string             `json:"sourceTargetKey,omitempty" yaml:"sourceTargetKey,omitempty"`
	SourceObjectKey  string             `json:"sourceObjectKey,omitempty" yaml:"sourceObjectKey,omitempty"`
	Generated        *GeneratedNameInfo `json:"generated,omitempty" yaml:"generated,omitempty"`
	Metadata         map[string]string  `json:"metadata,omitempty" yaml:"metadata,omitempty"`
}

type Object struct {
	AssertionID string         `json:"assertionId,omitempty" yaml:"assertionId,omitempty"`
	Presence    Presence       `json:"presence,omitempty" yaml:"presence,omitempty"`
	ID          ObjectID       `json:"id" yaml:"id"`
	Source      SourceRef      `json:"source" yaml:"source"`
	Origin      Origin         `json:"origin" yaml:"origin"`
	Raw         map[string]any `json:"raw,omitempty" yaml:"raw,omitempty"`
}

func (o Object) Key() string {
	return o.ID.Key()
}

func (o Object) SortKey() string {
	return o.ID.Key()
}

func (o Object) EffectivePresence() Presence {
	if o.Presence == "" {
		return PresenceDeclared
	}
	return o.Presence
}

func (o Object) IsDeclared() bool {
	return o.EffectivePresence() == PresenceDeclared
}

func StableSort(objects []Object) {
	sort.Slice(objects, func(i, j int) bool {
		if objects[i].SortKey() == objects[j].SortKey() {
			if objects[i].Source.Path == objects[j].Source.Path {
				if objects[i].Source.DocumentIndex == objects[j].Source.DocumentIndex {
					return objects[i].AssertionID < objects[j].AssertionID
				}
				return objects[i].Source.DocumentIndex < objects[j].Source.DocumentIndex
			}
			return objects[i].Source.Path < objects[j].Source.Path
		}
		return objects[i].SortKey() < objects[j].SortKey()
	})
}

func ExtractObjectID(raw map[string]any) (ObjectID, error) {
	apiVersion, ok := raw["apiVersion"].(string)
	if !ok || apiVersion == "" {
		return ObjectID{}, fmt.Errorf("object is missing apiVersion")
	}

	kind, ok := raw["kind"].(string)
	if !ok || kind == "" {
		return ObjectID{}, fmt.Errorf("object is missing kind")
	}

	metadata, _ := raw["metadata"].(map[string]any)
	name, _ := metadata["name"].(string)
	if name == "" {
		return ObjectID{}, fmt.Errorf("object %s is missing metadata.name", kind)
	}

	namespace, _ := metadata["namespace"].(string)
	group, version := splitAPIVersion(apiVersion)

	return ObjectID{
		Group:     group,
		Version:   version,
		Kind:      kind,
		Namespace: namespace,
		Name:      name,
	}, nil
}

func splitAPIVersion(apiVersion string) (string, string) {
	parts := strings.SplitN(apiVersion, "/", 2)
	if len(parts) == 1 {
		return "", parts[0]
	}
	return parts[0], parts[1]
}

func IsFluxKustomization(id ObjectID) bool {
	return id.Group == "kustomize.toolkit.fluxcd.io" && id.Kind == "Kustomization"
}

func IsExternalSecret(id ObjectID) bool {
	return id.Group == "external-secrets.io" && id.Kind == "ExternalSecret"
}
