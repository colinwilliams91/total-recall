package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/colinwilliams91/total-recall/internal/config"
	"github.com/colinwilliams91/total-recall/internal/hooks"
)

func TestWriteSplashHeaderContainsBrandAndVersion(t *testing.T) {
	restore := zeroSplashDelays(t)
	defer restore()

	var buf bytes.Buffer
	writeSplashHeader(&buf, "v1.2.3")

	out := buf.String()
	if !strings.Contains(out, "*** TOTAL RECALL v1.2.3 :: MEMORY SYSTEMS ***") {
		t.Fatalf("expected brand + version header, got:\n%s", out)
	}
	if !strings.Contains(out, strings.Repeat("-", 40)) {
		t.Fatalf("expected a rule under the header, got:\n%s", out)
	}
}

func TestWriteSplashHeaderTypewriterIsTransparentAtZeroDelay(t *testing.T) {
	// The typewriter reveal must not change the bytes written — zeroing the
	// delays (as tests do) has to produce the identical output.
	restore := zeroSplashDelays(t)
	defer restore()

	var buf bytes.Buffer
	writeSplashHeader(&buf, "dev")

	if strings.Count(buf.String(), "TOTAL RECALL") != 1 {
		t.Fatalf("header should contain exactly one brand occurrence, got:\n%s", buf.String())
	}
}

func TestWriteBootStepAlignsStatusColumn(t *testing.T) {
	restore := zeroSplashDelays(t)
	defer restore()

	var buf bytes.Buffer
	writeBootStep(&buf, "checking memory db", "OK")
	writeBootStep(&buf, "loading concept registry", "OK")

	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 boot lines, got %d:\n%s", len(lines), buf.String())
	}
	// Every status must start at the same column so the statuses stack.
	var statusCols []int
	for _, line := range lines {
		statusCols = append(statusCols, strings.LastIndex(line, " OK"))
	}
	if statusCols[0] != statusCols[1] {
		t.Fatalf("status columns misaligned: %v (%v)", statusCols, lines)
	}
	if statusCols[0] != bootStatusColumn {
		t.Fatalf("expected status at column %d, got %d:\n%s", bootStatusColumn, statusCols[0], lines)
	}
}

func TestWriteBootStepLongLabelKeepsOneDot(t *testing.T) {
	restore := zeroSplashDelays(t)
	defer restore()

	var buf bytes.Buffer
	writeBootStep(&buf, "a very long step label that overruns the leader slot", "OK")

	if out := buf.String(); !strings.HasSuffix(out, ". OK\n") {
		t.Fatalf("expected a single-dot leader between label and status, got:\n%s", out)
	}
}

func TestAiProviderStatusEchoesModel(t *testing.T) {
	cfg := config.DefaultUserConfig()
	cfg.AI.Provider = "anthropic"
	cfg.AI.Model = "claude-sonnet-4"
	if got := aiProviderStatus(&cfg); got != "anthropic / claude-sonnet-4" {
		t.Fatalf("aiProviderStatus = %q, want provider/model echo", got)
	}

	cfg.AI.Model = ""
	if got := aiProviderStatus(&cfg); got != "anthropic" {
		t.Fatalf("aiProviderStatus with empty model = %q, want provider alone", got)
	}
}

// zeroSplashDelays zeroes the splash reveal pauses so tests run instantly,
// and returns a restore func (the package vars are plain stub points, in the
// same spirit as osExit).
func zeroSplashDelays(t *testing.T) func() {
	t.Helper()
	oldType, oldDot := typeDelay, dotDelay
	typeDelay, dotDelay = 0, 0
	return func() { typeDelay, dotDelay = oldType, oldDot }
}

func TestConfirmFieldButtonColumnMatchesAcrossPrompts(t *testing.T) {
	// The repo flow asks three confirms back to back with different
	// description lengths; huh's default centering put each Yes/No pair at a
	// different column (the misalignment reported in the repo TUI). confirmField
	// left-aligns instead — every pair must start at the same column.
	preCommit, commitMsg, prePush := true, false, false
	fields := []*huh.Confirm{
		confirmField("Enable pre-commit hook?",
			"Triggers a recall check on every commit. Highest signal — runs most frequently.",
			&preCommit),
		confirmField("Enable commit-msg hook?",
			"No-op on its own — pre-commit handles all recall dispatch on commit. Enable only to chain an existing commit-msg hook.",
			&commitMsg),
		confirmField("Enable pre-push hook?",
			"Architecture-level recall across all commits in the push. Less frequent.",
			&prePush),
	}

	var cols []int
	for _, f := range fields {
		f.WithWidth(80).WithKeyMap(huh.NewDefaultKeyMap())
		view := f.View()

		col := -1
		for _, line := range strings.Split(view, "\n") {
			if idx := strings.Index(line, "Yes"); idx >= 0 {
				// ANSI sequences carry zero display width, so measuring the
				// prefix with lipgloss.Width gives the true visual column.
				col = lipgloss.Width(line[:idx])
				break
			}
		}
		if col < 0 {
			t.Fatalf("no Yes button rendered in view:\n%s", view)
		}
		cols = append(cols, col)
	}

	if cols[0] != cols[1] || cols[1] != cols[2] {
		t.Fatalf("Yes/No buttons misaligned across prompts: %v", cols)
	}
}

func TestPostCommitHookScriptContainsSentinel(t *testing.T) {
	script := buildPostCommitHookScript("/usr/local/bin/torec")
	if !strings.Contains(script, "# total-recall managed") {
		t.Fatalf("expected sentinel comment in script, got:\n%s", script)
	}
}

func TestPostCommitHookScriptContainsPowerShellHandoff(t *testing.T) {
	script := buildPostCommitHookScript(`C:\Users\colin\go\bin\torec.exe`)
	if !strings.Contains(script, `powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "& 'C:\Users\colin\go\bin\torec.exe' ask"`) {
		t.Fatalf("expected PowerShell handoff with baked path in script, got:\n%s", script)
	}
}

func TestPostCommitHookScriptContainsExecFallback(t *testing.T) {
	script := buildPostCommitHookScript(`C:\Users\colin\go\bin\torec.exe`)
	if !strings.Contains(script, `exec "C:/Users/colin/go/bin/torec.exe" ask`) {
		t.Fatalf("expected exec with forward-slash baked path in script, got:\n%s", script)
	}
}

func TestPostCommitHookScriptBakesPathWithForwardSlashesForSh(t *testing.T) {
	script := buildPostCommitHookScript(`C:\Users\colin\go\bin\torec.exe`)
	// The sh fallback must receive the path with forward slashes so MSYS sh
	// (the shell Git uses to run hooks on Windows) can exec the .exe directly.
	if !strings.Contains(script, `exec "C:/Users/colin/go/bin/torec.exe" ask`) {
		t.Fatalf("expected forward-slash path in sh fallback, got:\n%s", script)
	}
	// The PowerShell branch must keep the native backslash path (PowerShell
	// accepts both, but the path came from os.Executable() verbatim).
	if !strings.Contains(script, `'C:\Users\colin\go\bin\torec.exe'`) {
		t.Fatalf("expected backslash path in PowerShell branch, got:\n%s", script)
	}
}

func TestPostCommitHookScriptTemplateHasPercentSPlaceholders(t *testing.T) {
	// Guard against someone reverting to PATH-based lookup (the bare `exec torec
	// ask` form). The template MUST contain two %%s placeholders — one for the
	// PowerShell branch, one for the sh fallback — so the baked binary path is
	// always injected at torec repo time. See buildPostCommitHookScript docs.
	if strings.Count(postCommitHookScriptTmpl, "%s") != 2 {
		t.Fatalf("expected exactly 2 %%s placeholders in template, got:\n%s", postCommitHookScriptTmpl)
	}
}

func TestPostCommitHookScriptReferencesTRRepo(t *testing.T) {
	script := buildPostCommitHookScript("/usr/local/bin/torec")
	if !strings.Contains(script, "torec repo") {
		t.Fatalf("expected 'torec repo' reference in generated-by comment, got:\n%s", script)
	}
}

func TestRunRepoOutsideGitFailsWithExactMessage(t *testing.T) {
	origFindRepoRoot := hooks.FindRepoRoot
	hooks.FindRepoRoot = func() (string, error) {
		return "", os.ErrNotExist
	}
	defer func() { hooks.FindRepoRoot = origFindRepoRoot }()

	origOsExit := osExit
	var exitCode int
	osExit = func(code int) { exitCode = code }
	defer func() { osExit = origOsExit }()

	var buf bytes.Buffer
	origStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	runRepo()

	w.Close()
	buf.ReadFrom(r)
	os.Stdout = origStdout

	output := buf.String()
	expected := "Total Recall only works with git projects. cd into a project and run torec repo."
	if !strings.Contains(output, expected) {
		t.Fatalf("expected exact message %q in output, got %q", expected, output)
	}
	if exitCode != 1 {
		t.Fatalf("expected exit code 1, got %d", exitCode)
	}
}

func TestResolveHooksDirAbsolutizesRelative(t *testing.T) {
	tmpDir := t.TempDir()
	repoDir := filepath.Join(tmpDir, "test-repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = repoDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}

	origDir, _ := os.Getwd()
	os.Chdir(repoDir)
	defer os.Chdir(origDir)

	hooksDir, err := hooks.ResolveHooksDir(repoDir)
	if err != nil {
		t.Fatalf("ResolveHooksDir: %v", err)
	}

	if !filepath.IsAbs(hooksDir) {
		t.Fatalf("expected absolute path, got %q", hooksDir)
	}
	normalized := filepath.ToSlash(hooksDir)
	if !strings.HasSuffix(normalized, ".git/hooks") {
		t.Fatalf("expected path ending in .git/hooks, got %q", hooksDir)
	}
}

func TestResolveHooksDirWorktree(t *testing.T) {
	tmpDir := t.TempDir()
	mainDir := filepath.Join(tmpDir, "main-repo")
	worktreeDir := filepath.Join(tmpDir, "worktree")

	// Resolve symlinks so git invocations agree on a canonical path
	// (macOS: /var -> /private/var; Windows: 8.3 short names).
	if resolved, err := filepath.EvalSymlinks(tmpDir); err == nil {
		tmpDir = resolved
		mainDir = filepath.Join(tmpDir, "main-repo")
		worktreeDir = filepath.Join(tmpDir, "worktree")
	}

	if err := os.MkdirAll(mainDir, 0o755); err != nil {
		t.Fatalf("mkdir main: %v", err)
	}

	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "test@test"},
		{"config", "user.name", "test"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = mainDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	cmd := exec.Command("git", "commit", "--allow-empty", "-m", "initial", "-q")
	cmd.Dir = mainDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}

	cmd = exec.Command("git", "worktree", "add", worktreeDir, "-b", "worktree-branch")
	cmd.Dir = mainDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v\n%s", err, out)
	}

	origDir, _ := os.Getwd()
	os.Chdir(worktreeDir)
	defer os.Chdir(origDir)

	hooksDir, err := hooks.ResolveHooksDir(worktreeDir)
	if err != nil {
		t.Fatalf("ResolveHooksDir: %v", err)
	}

	if !filepath.IsAbs(hooksDir) {
		t.Fatalf("expected absolute path, got %q", hooksDir)
	}

	// Compare against git's own output from the main repo, so both paths are
	// in canonical form (avoids macOS /var -> /private/var symlink mismatches
	// and Windows 8.3 short-name mismatches like RUNNER~1 vs runneradmin).
	mainCmd := exec.Command("git", "rev-parse", "--git-path", "hooks")
	mainCmd.Dir = mainDir
	mainOut, err := mainCmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse from main: %v", err)
	}
	mainHooksDir := strings.TrimSpace(string(mainOut))
	if !filepath.IsAbs(mainHooksDir) {
		mainHooksDir = filepath.Join(mainDir, mainHooksDir)
	}
	normalizedMainHooks := filepath.ToSlash(mainHooksDir)
	normalizedHooks := filepath.ToSlash(hooksDir)
	if normalizedHooks != normalizedMainHooks {
		t.Fatalf("expected hooks dir %q, got %q", normalizedMainHooks, normalizedHooks)
	}
}
