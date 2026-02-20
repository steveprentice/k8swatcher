package config

import "testing"

func TestDefaultConfigIsValid(t *testing.T) {
	cfg := Default()
	cfg.Normalize("default")
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected valid default config, got error: %v", err)
	}
}

func TestNormalizeNamespaceOverridesAllNamespaces(t *testing.T) {
	cfg := Default()
	cfg.AllNamespaces = true
	cfg.Namespaces = []string{"infra", "infra", " argocd ", ""}

	cfg.Normalize("default")

	if cfg.AllNamespaces {
		t.Fatalf("expected allNamespaces=false when namespaces are provided")
	}
	if len(cfg.Namespaces) != 2 {
		t.Fatalf("expected 2 namespaces after dedupe/trim, got %v", cfg.Namespaces)
	}
	if cfg.Namespaces[0] != "argocd" || cfg.Namespaces[1] != "infra" {
		t.Fatalf("unexpected namespaces: %v", cfg.Namespaces)
	}
}

func TestNormalizeFallsBackToDefaultNamespace(t *testing.T) {
	cfg := Default()
	cfg.AllNamespaces = false
	cfg.Namespaces = nil

	cfg.Normalize("kube-system")

	if len(cfg.Namespaces) != 1 || cfg.Namespaces[0] != "kube-system" {
		t.Fatalf("expected fallback namespace kube-system, got %v", cfg.Namespaces)
	}
}
