package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"fontget/internal/cmdutils"
	"fontget/internal/config"
	"fontget/internal/output"
	"fontget/internal/paths"
	"fontget/internal/shared"
	"fontget/internal/ui"

	"github.com/spf13/cobra"
)

var sourcesAddCmd = &cobra.Command{
	Use:   "add",
	Short: "Add a custom font source",
	Long: `Add a custom font source. Name and URL are required.

Prefix defaults from the name; priority defaults after built-in sources.`,
	Example: `  fontget sources add --name "My Source" --url https://example.com/fonts.json
  fontget sources add --name "My Source" --url https://example.com/fonts.json --prefix mysrc --priority 10`,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runSourcesAdd,
}

var sourcesRemoveCmd = &cobra.Command{
	Use:   "remove",
	Short: "Remove a custom font source",
	Long:  `Remove a custom source by name or prefix. Built-in sources cannot be removed.`,
	Example: `  fontget sources remove --name "My Source"
  fontget sources remove --name mysource --force`,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runSourcesRemove,
}

var sourcesEnableCmd = &cobra.Command{
	Use:   "enable",
	Short: "Enable a font source",
	Long:  `Enable a built-in or custom source by name or prefix.`,
	Example: `  fontget sources enable --name "Nerd Fonts"
  fontget sources enable --name nerd`,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runSourcesEnable,
}

var sourcesDisableCmd = &cobra.Command{
	Use:   "disable",
	Short: "Disable a font source",
	Long:  `Disable a built-in or custom source by name or prefix.`,
	Example: `  fontget sources disable --name "Nerd Fonts"
  fontget sources disable --name nerd`,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runSourcesDisable,
}

var sourcesSetCmd = &cobra.Command{
	Use:   "set",
	Short: "Update a custom source",
	Long: `Update a custom source's URL, prefix, or priority (by name or prefix).

Built-in sources cannot be modified. Provide at least one of --url, --prefix, or --priority.`,
	Example: `  fontget sources set --name "My Source" --url https://example.com/fonts.json
  fontget sources set --name mysource --priority 5 --prefix mysource`,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runSourcesSet,
}

func initSourcesCLI() {
	sourcesCmd.AddCommand(sourcesAddCmd)
	sourcesCmd.AddCommand(sourcesRemoveCmd)
	sourcesCmd.AddCommand(sourcesEnableCmd)
	sourcesCmd.AddCommand(sourcesDisableCmd)
	sourcesCmd.AddCommand(sourcesSetCmd)

	sourcesAddCmd.Flags().StringP("name", "n", "", "Source name (required)")
	sourcesAddCmd.Flags().StringP("url", "u", "", "Source URL (required; http or https)")
	sourcesAddCmd.Flags().StringP("prefix", "p", "", "Source prefix (default: from name)")
	sourcesAddCmd.Flags().Int("priority", 0, "Priority (lower is higher; default: next available)")
	sourcesAddCmd.Flags().String("scope", "", sourcesScopeUsage)
	sourcesRemoveCmd.Flags().String("scope", "", sourcesScopeUsage)
	sourcesSetCmd.Flags().String("scope", "", sourcesScopeUsage)
	_ = sourcesAddCmd.MarkFlagRequired("name")
	_ = sourcesAddCmd.MarkFlagRequired("url")

	sourcesRemoveCmd.Flags().StringP("name", "n", "", "Source name or prefix (required)")
	sourcesRemoveCmd.Flags().BoolP("force", "f", false, "Skip confirmation")
	sourcesRemoveCmd.Flags().BoolP("yes", "y", false, "Skip confirmation")
	_ = sourcesRemoveCmd.MarkFlagRequired("name")

	sourcesEnableCmd.Flags().StringP("name", "n", "", "Source name or prefix (required)")
	_ = sourcesEnableCmd.MarkFlagRequired("name")

	sourcesDisableCmd.Flags().StringP("name", "n", "", "Source name or prefix (required)")
	_ = sourcesDisableCmd.MarkFlagRequired("name")

	sourcesSetCmd.Flags().StringP("name", "n", "", "Source name or prefix (required)")
	sourcesSetCmd.Flags().StringP("url", "u", "", "New URL")
	sourcesSetCmd.Flags().StringP("prefix", "p", "", "New prefix")
	sourcesSetCmd.Flags().Int("priority", -1, "New priority (positive integer)")
	_ = sourcesSetCmd.MarkFlagRequired("name")
}

const sourcesScopeUsage = "Source list to change: user (personal, default) or machine (shared by all users; needs administrator rights)"

// sourcesList is the list that sources add/remove/set change: the personal list
// (scope user) or the shared machine-wide list (scope machine).
type sourcesList struct {
	merged  *config.Manifest // built-in + shared + personal: used for clash checks and priorities
	edit    *config.Manifest // the manifest whose Sources are changed
	machine bool
}

// loadSourcesList picks the list from --scope. Without --scope it is the personal list,
// or the shared list when the account has no personal home (root/SYSTEM).
func loadSourcesList(cmd *cobra.Command) (*sourcesList, error) {
	scope, _ := cmd.Flags().GetString("scope")
	if scope == "" {
		scope = "user"
		if _, err := paths.Home(); err != nil {
			scope = "machine"
		}
	}
	if scope != "user" && scope != "machine" {
		return nil, fmt.Errorf("invalid scope %q: use 'user' or 'machine'", scope)
	}
	merged, err := config.LoadManifest()
	if err != nil {
		return nil, fmt.Errorf("cannot load sources manifest: %w", err)
	}
	l := &sourcesList{merged: merged, edit: merged, machine: scope == "machine"}
	if l.machine {
		shared, err := config.LoadSharedSources()
		if err != nil {
			return nil, fmt.Errorf("cannot load shared sources: %w", err)
		}
		l.edit = &config.Manifest{Sources: shared}
	}
	return l, nil
}

func (l *sourcesList) save() error {
	if l.machine {
		return config.SaveSharedSources(l.edit.Sources)
	}
	return config.SaveManifest(l.edit)
}

// sourcesFail prints err as a CLI error and returns it marked as already printed.
func sourcesFail(err error) error {
	msg := err.Error()
	fmt.Println()
	cmdutils.PrintErrorf("%s", strings.ToUpper(msg[:1])+msg[1:])
	fmt.Println()
	return shared.AlreadyPrinted(err)
}

// rejectSharedEdit fails when name is a shared source in a personal-list manifest
// (shared sources are only changed with --scope machine).
func rejectSharedEdit(m *config.Manifest, name, action string) error {
	if m.Sources[name].Shared {
		return sourcesFail(fmt.Errorf("source %q is shared by an administrator and cannot be %s here; use --scope machine (needs administrator rights)", name, action))
	}
	return nil
}

func runSourcesAdd(cmd *cobra.Command, _ []string) error {
	name, _ := cmd.Flags().GetString("name")
	url, _ := cmd.Flags().GetString("url")
	prefix, _ := cmd.Flags().GetString("prefix")
	priority, _ := cmd.Flags().GetInt("priority")

	name = strings.TrimSpace(name)
	url = strings.TrimSpace(url)
	prefix = strings.TrimSpace(prefix)

	if GetLogger() != nil {
		GetLogger().Info("sources add: name=%q url=%q prefix=%q priority=%d", name, url, prefix, priority)
	}
	output.GetDebug().State("sources add: name=%q url=%q prefix=%q priority=%d", name, url, prefix, priority)

	l, err := loadSourcesList(cmd)
	if err != nil {
		return sourcesFail(err)
	}
	manifest := l.merged

	effectivePrefix := strings.ToLower(prefix)
	if effectivePrefix == "" {
		effectivePrefix = AutoGeneratePrefix(name)
	}
	if msg := config.SourceClash(manifest, name, effectivePrefix, ""); msg != "" {
		return sourcesFail(errors.New(msg))
	}

	existing := convertManifestToSourceItems(manifest)
	result := ValidateSourceForm(name, url, prefix, existing, -1)
	if !result.IsValid {
		fmt.Println()
		cmdutils.PrintErrorf("%s", result.GetFirstError())
		fmt.Println()
		return shared.AlreadyPrinted(fmt.Errorf("validation: %s", result.GetFirstError()))
	}

	if prefix == "" {
		prefix = AutoGeneratePrefix(name)
	}
	prefix = strings.ToLower(prefix)

	if priority <= 0 {
		priority = nextCustomSourcePriority(manifest)
	}

	filename := generateFilename(name)
	l.edit.Sources[name] = config.SourceConfig{
		URL:      url,
		Prefix:   prefix,
		Enabled:  true,
		Filename: filename,
		Priority: priority,
	}

	if err := l.save(); err != nil {
		return sourcesFail(fmt.Errorf("failed to save sources: %w", err))
	}

	fmt.Println()
	fmt.Printf("%s\n", ui.SuccessText.Render(fmt.Sprintf("Added source %q.", name)))
	return nil
}

func runSourcesRemove(cmd *cobra.Command, _ []string) error {
	name, _ := cmd.Flags().GetString("name")
	force, _ := cmd.Flags().GetBool("force")
	yes, _ := cmd.Flags().GetBool("yes")
	name = strings.TrimSpace(name)
	skipConfirm := force || yes

	if GetLogger() != nil {
		GetLogger().Info("sources remove: name=%q force=%v", name, skipConfirm)
	}

	l, err := loadSourcesList(cmd)
	if err != nil {
		return sourcesFail(err)
	}
	manifest := l.edit

	resolvedName, err := resolveSourceName(manifest, name)
	if err != nil {
		fmt.Println()
		cmdutils.PrintErrorf("Source %q not found.", name)
		fmt.Println()
		return shared.AlreadyPrinted(err)
	}
	name = resolvedName

	if config.IsBuiltInSource(name) {
		fmt.Println()
		cmdutils.PrintErrorf("Cannot remove built-in source %q. Only custom sources can be removed.", name)
		fmt.Println()
		return shared.AlreadyPrinted(fmt.Errorf("cannot remove built-in source"))
	}
	if err := rejectSharedEdit(manifest, name, "removed"); err != nil {
		return err
	}

	if _, exists := manifest.Sources[name]; !exists {
		fmt.Println()
		cmdutils.PrintErrorf("Source %q not found.", name)
		fmt.Println()
		return shared.AlreadyPrinted(fmt.Errorf("source not found"))
	}

	if !skipConfirm {
		fmt.Println()
		fmt.Printf("Remove source %q? [y/N] ", name)
		scanner := bufio.NewScanner(os.Stdin)
		if !scanner.Scan() {
			fmt.Println()
			return nil
		}
		answer := strings.TrimSpace(strings.ToLower(scanner.Text()))
		if answer != "y" && answer != "yes" {
			fmt.Println("Not removed.")
			return nil
		}
	}

	delete(manifest.Sources, name)
	if err := l.save(); err != nil {
		return sourcesFail(fmt.Errorf("failed to save sources: %w", err))
	}

	fmt.Println()
	fmt.Printf("%s\n", ui.SuccessText.Render(fmt.Sprintf("Removed source %q.", name)))
	return nil
}

func runSourcesEnable(cmd *cobra.Command, _ []string) error {
	name, _ := cmd.Flags().GetString("name")
	name = strings.TrimSpace(name)

	manifest, err := config.LoadManifest()
	if err != nil {
		fmt.Println()
		cmdutils.PrintErrorf("Cannot load sources manifest: %v", err)
		fmt.Println()
		return shared.AlreadyPrinted(err)
	}

	resolvedName, err := resolveSourceName(manifest, name)
	if err != nil {
		fmt.Println()
		cmdutils.PrintErrorf("Source %q not found.", name)
		fmt.Println()
		return shared.AlreadyPrinted(err)
	}
	name = resolvedName
	if err := rejectSharedEdit(manifest, name, "enabled or disabled"); err != nil {
		return err
	}

	source := manifest.Sources[name]
	source.Enabled = true
	manifest.Sources[name] = source

	if err := config.SaveManifest(manifest); err != nil {
		fmt.Println()
		cmdutils.PrintErrorf("Failed to save manifest: %v", err)
		fmt.Println()
		return shared.AlreadyPrinted(err)
	}

	fmt.Println()
	fmt.Printf("%s\n", ui.SuccessText.Render(fmt.Sprintf("Enabled source %q.", name)))
	return nil
}

func runSourcesDisable(cmd *cobra.Command, _ []string) error {
	name, _ := cmd.Flags().GetString("name")
	name = strings.TrimSpace(name)

	manifest, err := config.LoadManifest()
	if err != nil {
		fmt.Println()
		cmdutils.PrintErrorf("Cannot load sources manifest: %v", err)
		fmt.Println()
		return shared.AlreadyPrinted(err)
	}

	resolvedName, err := resolveSourceName(manifest, name)
	if err != nil {
		fmt.Println()
		cmdutils.PrintErrorf("Source %q not found.", name)
		fmt.Println()
		return shared.AlreadyPrinted(err)
	}
	name = resolvedName
	if err := rejectSharedEdit(manifest, name, "enabled or disabled"); err != nil {
		return err
	}

	source := manifest.Sources[name]
	source.Enabled = false
	manifest.Sources[name] = source

	if err := config.SaveManifest(manifest); err != nil {
		fmt.Println()
		cmdutils.PrintErrorf("Failed to save manifest: %v", err)
		fmt.Println()
		return shared.AlreadyPrinted(err)
	}

	fmt.Println()
	fmt.Printf("%s\n", ui.SuccessText.Render(fmt.Sprintf("Disabled source %q.", name)))
	return nil
}

func runSourcesSet(cmd *cobra.Command, _ []string) error {
	name, _ := cmd.Flags().GetString("name")
	url, _ := cmd.Flags().GetString("url")
	prefix, _ := cmd.Flags().GetString("prefix")
	priority, _ := cmd.Flags().GetInt("priority")
	name = strings.TrimSpace(name)
	url = strings.TrimSpace(url)
	prefix = strings.TrimSpace(prefix)

	hasURL := url != ""
	hasPrefix := prefix != ""
	hasPriority := priority >= 0
	if !hasURL && !hasPrefix && !hasPriority {
		fmt.Println()
		cmdutils.PrintErrorf("At least one of --url, --prefix, or --priority must be provided.")
		fmt.Println()
		return shared.AlreadyPrinted(fmt.Errorf("no properties to update"))
	}

	l, err := loadSourcesList(cmd)
	if err != nil {
		return sourcesFail(err)
	}
	manifest := l.edit

	resolvedName, err := resolveSourceName(manifest, name)
	if err != nil {
		fmt.Println()
		cmdutils.PrintErrorf("Source %q not found.", name)
		fmt.Println()
		return shared.AlreadyPrinted(err)
	}
	name = resolvedName

	if config.IsBuiltInSource(name) {
		fmt.Println()
		cmdutils.PrintErrorf("Cannot modify built-in source %q. Use sources enable/disable to change availability.", name)
		fmt.Println()
		return shared.AlreadyPrinted(fmt.Errorf("cannot modify built-in source"))
	}
	if err := rejectSharedEdit(manifest, name, "modified"); err != nil {
		return err
	}

	source := manifest.Sources[name]
	existing := convertManifestToSourceItems(l.merged)
	editingIndex := FindSourceIndex(existing, name)
	if hasURL {
		if err := ValidateURL(url); err != nil {
			fmt.Println()
			cmdutils.PrintErrorf("%v", err)
			fmt.Println()
			return shared.AlreadyPrinted(err)
		}
		for i, s := range existing {
			if s.URL == url && (i != editingIndex) {
				fmt.Println()
				cmdutils.PrintErrorf("Another source already has URL %q.", url)
				fmt.Println()
				return shared.AlreadyPrinted(fmt.Errorf("duplicate URL"))
			}
		}
		source.URL = url
	}
	if hasPrefix {
		prefix = strings.ToLower(prefix)
		if err := ValidatePrefix(prefix); err != nil {
			fmt.Println()
			cmdutils.PrintErrorf("%v", err)
			fmt.Println()
			return shared.AlreadyPrinted(err)
		}
		for i, s := range existing {
			if s.Prefix == prefix && (i != editingIndex) {
				fmt.Println()
				cmdutils.PrintErrorf("Another source already has prefix %q.", prefix)
				fmt.Println()
				return shared.AlreadyPrinted(fmt.Errorf("duplicate prefix"))
			}
		}
		source.Prefix = prefix
	}
	if hasPriority {
		if priority < 1 {
			fmt.Println()
			cmdutils.PrintErrorf("Priority must be a positive integer.")
			fmt.Println()
			return shared.AlreadyPrinted(fmt.Errorf("invalid priority"))
		}
		source.Priority = priority
	}

	manifest.Sources[name] = source

	if err := l.save(); err != nil {
		return sourcesFail(fmt.Errorf("failed to save sources: %w", err))
	}

	fmt.Println()
	fmt.Printf("%s\n", ui.SuccessText.Render(fmt.Sprintf("Updated source %q.", name)))
	return nil
}

// resolveSourceName returns the manifest source name (key) for the given identifier, which may be either the full source name or the source prefix. If not found, returns "" and an error.
func resolveSourceName(manifest *config.Manifest, identifier string) (string, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return "", fmt.Errorf("source not found")
	}
	if _, exists := manifest.Sources[identifier]; exists {
		return identifier, nil
	}
	identLower := strings.ToLower(identifier)
	var match string
	for name, source := range manifest.Sources {
		if strings.ToLower(source.Prefix) == identLower {
			if match != "" {
				return "", fmt.Errorf("source not found")
			}
			match = name
		}
	}
	if match != "" {
		return match, nil
	}
	return "", fmt.Errorf("source not found")
}

// nextCustomSourcePriority returns the next priority for a custom source (max custom priority + 1, or 100 if none).
func nextCustomSourcePriority(manifest *config.Manifest) int {
	maxPriority := 99
	for n, s := range manifest.Sources {
		if !config.IsBuiltInSource(n) && s.Priority > maxPriority {
			maxPriority = s.Priority
		}
	}
	return maxPriority + 1
}
