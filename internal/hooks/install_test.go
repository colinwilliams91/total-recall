package hooks

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/colinwilliams91/total-recall/internal/config"
)

func setupHooksDir(t *testing.T) (root, hooksDir string) {
	t.Helper()
	root = t.TempDir()
	hooksDir = filepath.Join(root, ".git", "hooks")
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		t.Fatalf("mkdir hooks dir: %v", err)
	}
	return root, hooksDir
}

func TestInstallEnabledReturnsOnlyEnabledHooks(t *testing.T) {
	root, hooksDir := setupHooksDir(t)
	installer := NewInstaller(root, hooksDir)

	installed, err := installer.InstallEnabled(config.HooksConfig{PreCommit: true, PrePush: true})
	if err != nil {
		t.Fatalf("InstallEnabled: %v", err)
	}
	if len(installed) != 2 {
		t.Fatalf("expected 2 installs, got %d: %+v", len(installed), installed)
	}
	if installed[0].Name != "pre-commit" || installed[1].Name != "pre-push" {
		t.Fatalf("unexpected install order/names: %+v", installed)
	}
	for _, h := range installed {
		if h.Chained {
			t.Fatalf("%s should not be chained with no existing hook: %+v", h.Name, installed)
		}
		if _, err := os.Stat(filepath.Join(hooksDir, h.Name)); err != nil {
			t.Fatalf("expected %s hook script on disk: %v", h.Name, err)
		}
	}
}

func TestInstallEnabledDetectsChainedHook(t *testing.T) {
	root, hooksDir := setupHooksDir(t)
	existing := filepath.Join(hooksDir, "pre-commit")
	if err := os.WriteFile(existing, []byte("#!/bin/sh\necho user's own hook\n"), 0o755); err != nil {
		t.Fatalf("seed unmanaged hook: %v", err)
	}

	installer := NewInstaller(root, hooksDir)
	installed, err := installer.InstallEnabled(config.HooksConfig{PreCommit: true})
	if err != nil {
		t.Fatalf("InstallEnabled: %v", err)
	}
	if len(installed) != 1 || installed[0].Name != "pre-commit" || !installed[0].Chained {
		t.Fatalf("expected chained pre-commit install, got %+v", installed)
	}
}

func TestInstallEnabledNoHooksEnabled(t *testing.T) {
	root, hooksDir := setupHooksDir(t)
	installer := NewInstaller(root, hooksDir)

	installed, err := installer.InstallEnabled(config.HooksConfig{})
	if err != nil {
		t.Fatalf("InstallEnabled: %v", err)
	}
	if len(installed) != 0 {
		t.Fatalf("expected 0 installs, got %+v", installed)
	}
}
