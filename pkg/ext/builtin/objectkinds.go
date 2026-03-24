package builtin

import "kubelens/pkg/model"

func isFluxKustomization(id model.ObjectID) bool {
	return id.Group == "kustomize.toolkit.fluxcd.io" && id.Kind == "Kustomization"
}

func isFluxSource(id model.ObjectID) bool {
	if id.Group != "source.toolkit.fluxcd.io" {
		return false
	}
	switch id.Kind {
	case "GitRepository", "Bucket", "OCIRepository", "HelmRepository", "HelmChart":
		return true
	default:
		return false
	}
}

func isExternalSecret(id model.ObjectID) bool {
	return id.Group == "external-secrets.io" && id.Kind == "ExternalSecret"
}

func isExternalSecretStore(id model.ObjectID) bool {
	if id.Group != "external-secrets.io" {
		return false
	}
	return id.Kind == "SecretStore" || id.Kind == "ClusterSecretStore"
}

func isCertificate(id model.ObjectID) bool {
	return id.Group == "cert-manager.io" && id.Kind == "Certificate"
}

func isCertManagerIssuer(id model.ObjectID) bool {
	if id.Group != "cert-manager.io" {
		return false
	}
	return id.Kind == "Issuer" || id.Kind == "ClusterIssuer"
}

func isArgoCDApplication(id model.ObjectID) bool {
	return id.Group == "argoproj.io" && id.Kind == "Application"
}

func isArgoCDAppProject(id model.ObjectID) bool {
	return id.Group == "argoproj.io" && id.Kind == "AppProject"
}
