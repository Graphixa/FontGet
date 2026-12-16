# FontGet Commands Reference

This document provides a comprehensive overview of all FontGet commands, their purpose, and usage examples.

## Commands

| Command | Purpose | Example |
|--------|---------|---------|
| [Help](#help) | Show all FontGet commands | `fontget help` |
| [Search](#search) | Search for fonts across sources | `fontget search "roboto"` |
| [Browse](#browse) | Browse the font catalog interactively in the terminal | `fontget browse` |
| [Add](#add) | Install fonts from sources or local files/folders/zips | `fontget add "google.roboto"` |
| [Remove](#remove) | Uninstall fonts from the system | `fontget remove "google.roboto"` |
| [List](#list) | List installed fonts on the system | `fontget list` |
| [Info](#info) | Show detailed info about a font | `fontget info "google.roboto"` |
| [Sources](#sources) | Manage font sources | `fontget sources` |
| [Config](#config) | Manage configuration | `fontget config` |
| [Theme](#theme) | Pick a terminal theme interactively | `fontget theme` |
| [Export](#export) | Export fonts to a manifest | `fontget export --output fonts.json` |
| [Import](#import) | Import fonts from a manifest | `fontget import fonts.json` |
| [Backup](#backup) | Backup installed fonts files to a zip | `fontget backup --scope user` |
| [Version](#version) | Show version/build info | `fontget version` |
| [Update](#update) | Update FontGet | `fontget update` |
| [Completion](#completion) | Generate shell completions | `fontget completion` |
---

## Help

### Purpose
Show all FontGet commands and available options.

### Examples
```bash
fontget help
fontget help add
fontget help sources update
```

## Search

### Purpose
Search for available fonts.

### Flags
- `--category, -c` - Filter by category (e.g., Sans Serif, Serif, Monospace). Use `-c` alone to list categories.
- `--source, -s` - Filter by source (short ID like "google", "nerd", etc. or full name like "Google Fonts")

### Examples
```bash
# Find all fonts containing the word 'sans'
fontget search "sans"

# Find all fonts named 'roboto'
fontget search "roboto"

# Find fonts by category
fontget search "robo" --category "Monospace"

# Find fonts from a specific source
fontget search "roboto" --source "google"
fontget search "roboto" --source "Google Fonts"

# List possible search categories
fontget search -c
```

## Browse

### Purpose
Browse and search the font catalog in the terminal, and install or remove fonts. Uses the same scope and force behavior as [Add](#add) and [Remove](#remove).

### Flags
- `--scope, -s` - Installation scope: `user` (default) or `machine` (admin required)
- `--force, -f` - Overwrite existing fonts when installing from the browser

### Notes
- Tab / Shift+Tab cycles the category filter; type in the search box to filter results.

### Examples
```bash
# Open the font browser
fontget browse

# Machine scope
fontget browse --scope machine

# Force reinstall when installing from the browser
fontget browse --force
```

## Add

**Alias:** `install`

### Purpose
Install fonts from configured sources. You can install one or multiple fonts in a single command.

Fonts can also be installed from a local font file, folder, or zip archive (including FontGet backups).

### Flags
- `--scope, -s` - Installation scope: `user` (default) or `machine` (admin required)
- `--force, -f` - Reinstall even if already installed. Reinstalls in the scope where the font is already installed (see Scope below)
- `--yes, -y` - Skip confirmation when installing a large local folder/zip (50+ fonts)

### Notes
- Fonts can be specified by name (e.g., "Roboto") or Font ID (e.g., "google.roboto").
- Local paths: a `.ttf`/`.otf` file, a folder of fonts, or a `.zip` (including `fontget backup` archives).
- Local installs deduplicate identical files (including leftover zips next to extracts) and skip same-filename conflicts when SFNT metadata differs.
- Reinstall a backup with `fontget add my-backup.zip` (no separate restore command).
- Names with spaces must be quoted: "Open Sans".
- You can pass multiple font names or IDs in one command.
- **Scope (`--scope`):** By default, fonts are installed for your user only. With `sudo` or from an elevated terminal, FontGet will install fonts system-wide unless you add `--scope user`. Use `--scope machine` to specifically install fonts system-wide (so long as you have the write permissions).
- **Default scope:** `machine` when FontGet runs with administrator rights (elevated terminal, `sudo`, or SYSTEM/root in unattended deployments), `user` otherwise. `--scope user` always forces a per-user install. `--scope machine` without the rights fails with an elevation error. Machine installs are recorded in a machine-wide registry (see [Codebase](development/codebase.md#runtime-data-not-in-the-git-tree)), so every user sees them in `fontget list`; each user's own installs and settings stay in `~/.fontget/`.
- **One scope per font:** A font installed machine-wide is already available to every user, so FontGet keeps each Font ID in a single scope:
  - Installing a font to user scope when it is already installed machine-wide is skipped ("already installed machine-wide (all users)").
  - `--force` updates the machine-wide copy instead, which needs an elevated terminal (administrator on Windows, `sudo` on macOS and Linux). Without one, FontGet says so and prints the command to re-run, for example `sudo fontget add roboto --force`. If `fontget` lives outside the system directories (for example `~/.local/bin` from the shell installer, which `sudo` usually cannot see), the printed command uses its full path instead.
  - Installing to machine scope when FontGet previously installed the same font for your user replaces that user copy, because the machine-wide copy now covers you. If the user copy cannot be removed, the install still succeeds and says so.

### Examples
```bash
# Install from any available source
fontget add "roboto"

# Install from specific source
fontget add "google.roboto"

# Install multiple fonts at once
fontget add "google.roboto" "google.open-sans" "nerd.jetbrains-mono"

# Force reinstall (updates the copy in whichever scope it is installed)
fontget add "roboto" --force

# User scope only (e.g. you used sudo but want fonts under your account, not system-wide)
sudo fontget add "roboto" --scope user

# Install from a local font file
fontget add ./OpenSans-Regular.ttf

# Install all fonts within folder
fontget add ./MyFonts

# Reinstall fonts from a FontGet backup zip
fontget add fontget-backup-2026-10-05.zip
```

## Remove

**Alias:** `uninstall`

### Purpose
Remove fonts from your system.

### Flags
- `--scope, -s` - Removal scope (`user`, `machine`, or `all`; system-wide requires admin). When omitted, scope is auto-detected from elevation.

### Notes
- **Default scope:** From an elevated terminal (or with `sudo`), `remove` removes the font from every scope it is installed in. Otherwise it removes your user copy only. If a machine-wide copy remains, FontGet tells you it is still installed machine-wide (all users) and how to remove it (`sudo fontget remove <font>` on macOS and Linux, or run as administrator on Windows).
- Fonts can be specified by name (e.g., "Roboto") or Font ID (e.g., "google.roboto").
- Names with spaces must be quoted: "Open Sans".
- You can remove multiple fonts in one command.
- Critical system fonts are protected and cannot be removed.

### Examples
```bash
# Remove font from user scope
fontget remove "roboto"

# Remove multiple fonts at once
fontget remove "google.roboto" "google.open-sans" "nerd.jetbrains-mono"

# Remove font from machine scope
fontget remove "roboto" --scope machine

# Remove from both scopes
fontget remove "roboto" --scope all
```

## List

### Purpose
List installed fonts.

### Flags
- `--scope, -s` - Filter by installation scope (`user` or `machine`). Omit for both scopes.
- `--type, -t` - Filter by font type (e.g., TTF, OTF)
- `--expand, -x` - Show font styles in hierarchical view
- `--fontget-installed` - Only fonts installed by FontGet

### Notes
- Pass an optional query as a positional argument to filter by family name or Font ID (e.g., `fontget list "roboto"` or `fontget list "google.roboto"`).
- `--scope all` is invalid for list; omit `--scope` to show both user and machine fonts.

### Examples
```bash
# List all installed fonts (both scopes)
fontget list

# List fonts from specific scope
fontget list --scope machine

# List fonts matching a query (family name or Font ID)
fontget list "Roboto"

# List fonts by type
fontget list --type TTF

# Show font styles in hierarchical view
fontget list --expand

# Only fonts installed by FontGet
fontget list --fontget-installed
```

## Info

### Purpose
Display detailed information about a font.

### Flags
- `--license, -l` - Show license information only

### Notes
- Shows font name, ID, source, available variants, license, categories, and tags.

### Examples
```bash
# Show complete font details
fontget info "roboto"

# Show only license information
fontget info "roboto" --license
```

## Sources

### Purpose
Manage font sources.

### Subcommands
- `info` - Show sources information
- `update` - Refresh source configurations and font database
- `validate` - Validate source files
- `manage` - Interactive source management (TUI)
- `add` - Add a custom source (non-interactive)
- `remove` - Remove a custom source
- `enable` / `disable` - Enable or disable a source (built-in or custom)
- `set` - Update a custom source's URL, prefix, or priority

### Flags
- `--verbose, -v` - Show detailed output during updates

### Notes
- Only add sources from trusted locations.
- Built-in sources cannot be removed or modified with `remove` or `set`; use `enable`/`disable` to change their availability.
- Need to create your own source file? See the [Custom Sources Guide](custom-sources.md).

### Sources management (CLI)
For scripts and CI, use the non-interactive subcommands instead of the TUI. For `remove`, `enable`, `disable`, and `set`, the `--name` value can be either the full source name (e.g. "Google Fonts") or the source prefix (e.g. google, nerd, league, fontshare, fontsource, squirrel etc.).

```bash
# Add a custom source (prefix and priority optional)
fontget sources add --name "My Source" --url https://example.com/fonts.json
fontget sources add --name "Custom" --url https://example.com/sources.json --prefix custom --priority 10

# Remove a custom source (use --force or --yes to skip confirmation)
fontget sources remove --name "My Source"
fontget sources remove --name google --force

# Enable or disable any source (by name or prefix)
fontget sources enable --name "Nerd Fonts"
fontget sources disable --name nerd

# Update a custom source's properties (at least one of --url, --prefix, --priority)
fontget sources set --name "My Source" --url https://new.example.com/fonts.json
fontget sources set --name mysource --priority 5 --prefix mysource
```

**Shared sources for all users:** `sources add`, `remove` and `set` take `--scope user|machine`. The default is `user` (your own list in `~/.fontget/manifest.json`), or `machine` for an account with no personal profile (for example SYSTEM or root without `sudo`). `--scope machine` writes the list shared by every user on the computer (`%ProgramData%\FontGet\manifest.json`, `/Library/Application Support/FontGet/manifest.json` on macOS, `/var/lib/fontget/manifest.json` on Linux) and needs administrator rights:

```bash
sudo fontget sources add --name "Corp Fonts" --url https://fonts.example.com/fonts.json --prefix corp --scope machine
```

Everyone sees built-in, shared and personal sources together. Names and prefixes must be unique across all three; if a shared source later clashes with a personal one, the shared source wins and the personal one is skipped with a warning. Shared sources can only be changed with `--scope machine`; they cannot be enabled, disabled or edited per user.

### Examples
```bash
# Show sources information
fontget sources info

# Update all sources
fontget sources update

# Interactive management
fontget sources manage

# Validate sources integrity
fontget sources validate
```

## Config

### Purpose
Manage FontGet configuration settings

### Subcommands
- `info` - Display current config
- `edit` - Open config file in editor
- `validate` - Validate configuration file integrity
- `reset` - Reset configuration to defaults
- `set` - Set a single configuration value by dotted key

### Examples
```bash
# Show current configuration
fontget config info

# Edit configuration file
fontget config edit

# Validate configuration
fontget config validate

# Reset to defaults
fontget config reset

# Set a single key
fontget config set theme.name catppuccin
fontget config set search.resultlimit 50
```

### Notes
- `config validate`: checks config integrity. If it fails, edit with `fontget config edit` or reset with `fontget config reset`.
- `config reset`: replaces the config with defaults while preserving log files.
- `config set`: uses dotted keys (`section.field`); run `fontget config set --help` for the settable key list.
- **Network** (in `~/.fontget/config.yaml`): `RequestTimeout` and `DownloadTimeout` control HTTP and stall-based download behavior. `DownloadUserAgent` sets the `User-Agent` for downloads. FontGet does not run external download tools (`curl`, `wget`, PowerShell); a bot/WAF challenge makes that font candidate fail and FontGet moves to the next candidate if one exists.

## Theme

### Purpose
Open an interactive theme selector with live preview.

### Flags
None (uses global flags only).

### Examples
```bash
fontget theme
```

### Notes
- Theme files live under `~/.fontget/themes/` (plus embedded themes).
- You can also set `Theme.Name` via `fontget config set theme.name <name>` or `fontget config edit`.

## Export

### Purpose
Export installed fonts to a JSON manifest file that can be used to restore fonts on another system

### Flags
- `--output, -o` - Output file path (default: fonts-export.json). Can specify directory or full file path
- `--match, -m` - Export only fonts that match the specified string (name or family)
- `--source, -s` - Export only fonts from the given source (e.g., "Google Fonts", "Nerd Fonts", "Fontsource" etc.)
- `--all, -a` - Export all installed fonts, including those without Font IDs. Without `--all`, only fonts that match repository entries are exported (the default)
- `--force, -f` - Overwrite existing file without confirmation

### Notes
- You cannot use `--match` and `--source` together in the same command.
- By default, only fonts that have a Font ID in the repository are exported; use `--all` to include everything.

### Examples
```bash
# Export to default file (fonts-export.json)
fontget export

# Export to specific file
fontget export "fonts.json"

# Export to directory (creates fonts-export.json in that directory)
fontget export -o "D:\Exports"

# Export to specific file path
fontget export -o "D:\Exports\my-fonts.json"

# Export fonts matching a string
fontget export "fonts.json" --match "Roboto"

# Export fonts from specific source
fontget export "google-fonts.json" --source "Google Fonts"

# Export all installed fonts (including unmatched)
fontget export "fonts.json" --all

# Force overwrite existing export file
fontget export "fonts.json" --force
```

## Import

### Purpose
Import fonts from a FontGet export manifest file (JSON format)


### Flags
- `--scope, -s` - Installation scope override:
  - `user` - Install for current user only
  - `machine` - Install system-wide (requires elevation)
  - If not specified, auto-detects based on elevation
- `--force, -f` - Force installation even if font is already installed

### Examples
```bash
# Import from manifest file
fontget import "fonts.json"

# Import and install to the current user's scope (user only)
fontget import "fonts.json" --scope user

# Import and force install (if fonts are already installed, they're re-installed)
fontget import "fonts.json" --force

# Import and install to the machine scope (all users install)
fontget import "fonts.json" --scope machine
```

## Backup

### Purpose
Backup installed font files to a zip archive organized by source and family name

### Flags
- `--force, -f` - Force overwrite existing archive without confirmation
- `--scope, -s` - Scope to backup: `user`, `machine`, or `both` (default: all accessible)

### Notes
- Automatically detects accessible scopes (user vs machine) based on elevation
- Fonts are deduplicated across scopes
- System fonts are always excluded
- Prompts before overwriting existing backup files (unless `--force` is used)
- Archives are marked with a zip comment (`FontGet backup;format=1`); reinstall with `fontget add <backup.zip>`

### Usage Example
```bash
# Backup to default file (font-backup-YYYY-MM-DD.zip)
fontget backup

# Backup to specific file
fontget backup "fonts-backup.zip"

# Backup to specific directory (creates date-based filename)
fontget backup "D:\Backups"

# Backup to full file path
fontget backup "D:\Backups\my-fonts.zip"

# Backup only user scope fonts
fontget backup "fonts-backup.zip" --scope user

# Backup only machine scope fonts
fontget backup "fonts-backup.zip" --scope machine

# Backup both scopes explicitly
fontget backup "fonts-backup.zip" --scope both

# Force overwrite existing backup without confirmation
fontget backup "fonts-backup.zip" --force
```


## Version

### Purpose
Display version and build information.


### Flags
- `--release-notes` - Show release notes link for the current version

### Examples
```bash
fontget version

# Show version with release notes link
fontget version --release-notes

# Show detailed build information (with --debug flag)
fontget version --debug
```

## Update

### Purpose
Update FontGet to the latest version

### Flags
- `--check, -c` - Only check for updates, don't install
- `--yes, -y` - Skip confirmation prompt and auto-confirm update
- `--version <version>` - Update or downgrade to specific version (e.g., 1.2.1)

### Notes
- Updates are downloaded from GitHub Releases
- Checksums are automatically verified for security
- Binary replacement is atomic and safe across all platforms
- Failed updates automatically roll back to the previous version
- Startup update checks are non-blocking and respect the `UpdateCheckInterval` setting
- There is no automatic background install toggle; updates are applied via `fontget update` (or `--yes` to skip the prompt)

### Examples
```bash
# Check for updates and prompt to install
fontget update

# Only check for updates (don't install)
fontget update --check

# Auto-confirm update (skip confirmation)
fontget update --yes

# Update to specific version
fontget update --version 1.2.3

```

### Configuration
Update behavior can be configured in `config.yaml`:

```yaml
Update:
  CheckForUpdates: true      # Check for updates on startup
  UpdateCheckInterval: 24    # Hours between update checks
  LastUpdateCheck: ""        # ISO timestamp (automatically updated)
```

## Completion

### Purpose
Generate shell completion scripts.

### Flags
- `--install` - Automatically install the completion script to the shell configuration

### Notes
- Supports bash, zsh, fish, and PowerShell. See [Terminal setup](terminal-setup.md) for shell-specific installation and troubleshooting.
- After installation, restart your terminal or reload your shell configuration (Fish picks up `~/.config/fish/completions/` on new sessions).

### Examples
```bash
# Generate completion script for bash (output to stdout)
fontget completion bash

# Generate completion script for zsh
fontget completion zsh

# Generate completion script for fish (output to stdout)
fontget completion fish

# Generate completion script for PowerShell
fontget completion powershell

# Auto-detect shell and install
fontget completion --install

# Install for specific shell
fontget completion bash --install
fontget completion zsh --install
fontget completion fish --install
fontget completion powershell --install
```

**Fish (current session only):** `fontget completion fish | source`


# Full Command Reference

| Command / Subcommand | Purpose | Flags |
|---------------------|---------|-------|
| `add` | Install fonts | `--scope, -s`, `--force, -f`, `--yes, -y` |
| `browse` | Interactive font browser | `--scope, -s`, `--force, -f` |
| `search` | Find fonts | `--category, -c`, `--source, -s` |
| `list` | Show installed fonts | `--scope, -s`, `--type, -t`, `--expand, -x`, `--fontget-installed`, `[query]` |
| `remove` | Uninstall fonts | `--scope, -s` |
| `info` | Show font details | `--license, -l` |
| `sources` | Manage font sources |  |
| &nbsp;&nbsp;&nbsp;- `info` | Show sources information |  |
| &nbsp;&nbsp;&nbsp;- `update` | Refresh source configurations and font database | `--verbose, -v` |
| &nbsp;&nbsp;&nbsp;- `manage` | Interactive management (TUI) |  |
| &nbsp;&nbsp;&nbsp;- `validate` | Validate sources integrity |  |
| &nbsp;&nbsp;&nbsp;- `add` | Add custom source | `--name, -n`, `--url, -u`, `--prefix, -p`, `--priority` |
| &nbsp;&nbsp;&nbsp;- `remove` | Remove custom source | `--name, -n`, `--force, -f`, `--yes, -y` |
| &nbsp;&nbsp;&nbsp;- `enable` | Enable a source | `--name, -n` |
| &nbsp;&nbsp;&nbsp;- `disable` | Disable a source | `--name, -n` |
| &nbsp;&nbsp;&nbsp;- `set` | Update custom source properties | `--name, -n`, `--url, -u`, `--prefix, -p`, `--priority` |
| `config` | Manage configuration |  |
| &nbsp;&nbsp;&nbsp;- `info` | Display current config |  |
| &nbsp;&nbsp;&nbsp;- `edit` | Open config file in editor |  |
| &nbsp;&nbsp;&nbsp;- `validate` | Validate configuration |  |
| &nbsp;&nbsp;&nbsp;- `reset` | Reset to defaults |  |
| &nbsp;&nbsp;&nbsp;- `set` | Set a config key | `<key> <value>` |
| `theme` | Interactive theme selector |  |
| `export` | Export fonts to manifest | `--output, -o`, `--match, -m`, `--source, -s`, `--all, -a`, `--force, -f` |
| `backup` | Backup font files to zip | `--force, -f`, `--scope, -s` |
| `import` | Import fonts from manifest | `--scope, -s`, `--force, -f` |
| `version` | Display version and build information | `--release-notes` |
| `completion` | Generate completion script | `--install` |
| `update` | Update FontGet | `--check, -c`, `--yes, -y`, `--version` |
| _Global Flags_ | Available on all commands | `--verbose, -v`, `--debug`, `--logs`, `--wizard`, `--accept-agreements`, `--accept-defaults` |

---

## Global Flags

These flags are available on all commands. For a concise list, run `fontget --help`.

- `--verbose, -v` - Show detailed operation information (user-friendly)
- `--debug` - Show debug logs with timestamps (for troubleshooting)
- `--logs` - Open the logs directory in your file manager
- `--wizard` - Run the setup wizard to configure FontGet interactively
- `--accept-agreements` - Accept the FontGet terms of use without showing the prompt (for scripts/CI)
- `--accept-defaults` - Use default configuration and skip the setup wizard; combine with `--accept-agreements` for fully non-interactive use

### Flag Combinations
- Use `--verbose` alone for user-friendly detailed output
- Use `--debug` alone for developer diagnostic output with timestamps
- Use `--verbose --debug` together for maximum detail (both user info + diagnostics)

---

## Automation & CI

[!NOTE] For automated CI runs for installing FontGet, see: [Installation — Automation / CI](installation.md#automation--ci).

Use FontGet in scripts, CI (e.g. GitHub Actions), or automation (e.g. Ansible) without interactive prompts:

- **`--accept-agreements`** – Accept the FontGet terms of use (no prompt).
- **`--accept-defaults`** – Use default configuration and skip the setup wizard. On first run without a config, creates default config and manifest so the command can proceed.
- **Both together** – Fully non-interactive: no terms prompt, no wizard, default config created if needed. Ideal for CI.

### Optional Environment Variables

| Variable                      | Purpose                                                                         |
|-------------------------------|---------------------------------------------------------------------------------|
| `FONTGET_ACCEPT_AGREEMENTS=1` | Accept the FontGet terms of use automatically (no prompt)                       |
| `FONTGET_ACCEPT_DEFAULTS=1`   | Use default configuration, skip setup wizard, and create default config/manifest |

### Examples

```bash
# Install a font in CI or a script (first run: creates default config and skips all prompts)
# Flags work on any command (e.g. after the subcommand, like winget):
fontget add Google.Noto-Sans --accept-agreements --accept-defaults

# With env vars (e.g. in GitHub Actions)
export FONTGET_ACCEPT_AGREEMENTS=1
export FONTGET_ACCEPT_DEFAULTS=1
fontget add DejaVuSans
```

If you run FontGet in a non-interactive environment (no TTY) without these flags, the command will fail with instructions to use `--accept-agreements --accept-defaults` (or set the env vars).

---

## Getting Help

- Use `fontget --help` for general help
- Use `fontget <command> --help` for command-specific help
- Use `fontget <command> <subcommand> --help` for subcommand help
