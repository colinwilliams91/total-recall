# Tasks: TUI boot-log styling

- [x] 1. Boot-log renderer — `cmd/torec/splash.go`: `writeSplashHeader`
  (typewriter + rule), `writeBootStep` (label, animated dot leader, status at
  fixed column), reveal pauses as zeroable package vars.
- [x] 2. Init splash — `runInit`/`runInitAutostart` route their step
  feedback through `writeBootStep`; old `✓`/prose lines fold into the boot
  log; version comes from the build's `version` var.
- [x] 3. Init tests — model-isolation coverage for header, zero-delay
  transparency, alignment, long labels, provider echo (suite stays
  sleep-free).
- [x] 4. Confirm alignment — `confirmField` helper in `cmd/torec/form.go`
  with `WithButtonAlignment(lipgloss.Left)`; all five confirm call sites
  (3 repo, 2 init) route through it.
- [x] 5. Alignment test — render the three real repo confirms and assert the
  Yes button lands on the same visual column (fails against huh's default
  centering).
- [x] 6. Repo boot-log summary — `runRepo` renders repo config, per-hook
  INSTALLED/(chained), hooks dir, daemon pointer, post-commit INSTALLED as
  boot lines; `📬`/`⚠` stay prose.
- [x] 7. `hooks.InstallEnabled` returns structured `HookInstall{Name,
  Chained}` results (no printing in core); update both callers; add
  `internal/hooks/install_test.go`.
- [x] 8. Verify: `go build`, `go vet`, full `go test ./...`,
  `golangci-lint run` (0 issues); goldens untouched.
