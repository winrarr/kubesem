package builtin

import "kubelens/pkg/ext"

func DefaultRegistry() *ext.Registry {
	registry := ext.NewRegistry()
	registry.Register(FilesystemDiscovery{})
	registry.Register(YAMLMaterializer{})
	registry.Register(KustomizeMaterializer{})
	registry.Register(HelmMaterializer{})
	registry.Register(FluxKustomizationMaterializer{})
	registry.Register(CertManagerExtension{})
	registry.Register(ESOExtension{})
	registry.Register(KubernetesObjectResolution{})
	registry.Register(CoreKubernetesSemantics{})
	registry.Register(FluxKustomizationExtension{})
	registry.Register(ArgoCDApplicationExtension{})
	return registry
}
