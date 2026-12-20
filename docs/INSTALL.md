# Platform Install Guide

The full install-and-setup flow (init, config, daemon, hooks) lives in the
[README](../README.md#setup). This guide covers the platform-specific bits:
how to get the `torec` binary onto each OS, and how to remove it again.

Total Recall ships as a single static Go binary. Three install methods exist:

| Method | Platforms | Requires |
|---------|-----------|----------|
| `go install` | all | Go 1.25.5+ |
| Package managers (brew cask / scoop) | macOS / Windows | tag `v1.0.0` or later |
| Release archive | all | nothing |

Winget is post-1.0.0 (see `GTM.md`). Linux package-manager distribution is not
planned; use the release archive or `go install`.

## Linux

### Install (release archive)

```sh
# Pick the archive matching your architecture
curl -LO https://github.com/colinwilliams91/total-recall/releases/latest/download/total-recall_<version>_linux_amd64.tar.gz
tar -xzf total-recall_*_linux_amd64.tar.gz

# Put it on your PATH (user-level; no sudo)
mkdir -p ~/.local/bin
mv torec ~/.local/bin/   # ensure ~/.local/bin is on PATH
torec --version
```

### Install (with Go)

```sh
go install github.com/colinwilliams91/total-recall/cmd/torec@latest
command -v torec   # $GOBIN or $(go env GOPATH)/bin; must be on PATH
```

### Daemon autostart (optional)

Run `torec init` and accept the autostart prompt. It installs a systemd user
unit (`~/.config/systemd/user/torec.service`) that starts the daemon at login.
It deliberately has no `Restart=` — `torec stop` stays authoritative until the
next login. Check it with `systemctl --user status torec`.

### Uninstall

Seven layers can exist — binary, user config, user cache, repo config, git
hooks, daemon (a process, stopped with `torec stop`), autostart entry. Remove
each independently; user config and user cache both live under `~/.tr`:

```sh
torec stop                          # stop the daemon (if running)
systemctl --user disable --now torec 2>/dev/null  # autostart entry, if installed
rm -f ~/.config/systemd/user/torec.service
systemctl --user daemon-reload

cd <each repo using torec>
git rm .tr.yaml 2>/dev/null         # repo config (keep or remove, your call)
rm -f .git/hooks/pre-commit .git/hooks/commit-msg .git/hooks/pre-push .git/hooks/post-commit
rm -f .git/hooks/pre-commit.bat .git/hooks/commit-msg.bat .git/hooks/pre-push.bat  # .bat twins for environments invoking hooks outside Git Bash
rm -f ~/.local/bin/torec            # or: go remove-style, delete from $GOPATH/bin

rm -rf ~/.tr                        # user config + user cache
```

The binary is stateless — deleting it does not touch your config or data. The
hooks are static scripts: the dispatch hooks (pre-commit, pre-push) POST to
`localhost:7331` and, with the daemon gone, just print a no-daemon advisory;
commit-msg is an intentional no-op. post-commit is different — it execs the
binary at the path baked in at `torec repo` time to run `ask`, so with the
binary gone it fails loudly with "No such file or directory". Remove the hooks
per repo.

## macOS

### Install (Homebrew)

```sh
brew install --cask colinwilliams91/tap/total-recall
# or
brew tap colinwilliams91/tap https://github.com/colinwilliams91/homebrew-tap
brew install --cask total-recall
```

The cask clears the Gatekeeper quarantine bit on install (binaries are
unsigned). When signing/notarization lands, that step goes away.

### Install (Go)

Same `go install` line as Linux above.

### Uninstall

```sh
brew uninstall --cask total-recall
brew untap colinwilliams91/tap
launchctl bootout gui/$(id -u) ~/Library/LaunchAgents/com.colinwilliams91.total-recall.plist 2>/dev/null
rm -f ~/Library/LaunchAgents/com.colinwilliams91.total-recall.plist   # autostart entry
rm -rf ~/.tr
```

Plus the per-repo hook/config removal as in the Linux section.

## Windows

### Install (Scoop)

```powershell
scoop bucket add colinwilliams91 https://github.com/colinwilliams91/scoop-bucket
scoop install total-recall
```

### Install (Go)

Same `go install` line; on Windows the binary is `torec.exe` under `%GOPATH%\bin`.

### Uninstall

```powershell
scoop uninstall total-recall
scoop bucket rm colinwilliams91
Remove-Item "$env:APPDATA\Microsoft\Windows\Start Menu\Programs\Startup\torec-autostart.cmd" -ErrorAction SilentlyContinue  # autostart entry
Remove-Item -Recurse -Force "$env:USERPROFILE\.tr"
```

Plus the per-repo hook/config removal as in the Linux section.

## Troubleshooting

- `command -v torec` finds nothing → the install dir is not on `PATH`
- Hooks print a no-daemon advisory → start `torec serve` (or check the
  autostart entry), or remove the hooks from that repo
- `torec status` shows the daemon down with full config → see PR #69's status
  fix; the pidfile is `<data-dir>/daemon.pid`
