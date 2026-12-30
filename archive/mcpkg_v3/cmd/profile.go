package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"mcpkg/minecraft"
	"mcpkg/profiles"
)

type profileOptions struct {
	name         string
	gameDir      string
	gameVersion  string
	noInput      bool
	launcher     string
	launcherRoot string
	instance     string
	instanceDir  string
}

func newProfile() *cobra.Command {
	command := &cobra.Command{Use: "profile", Short: "Create and inspect installation profiles"}
	command.AddCommand(createProfile(), listProfiles(), showProfile())
	return command
}

func createProfile() *cobra.Command {
	var opts profileOptions
	command := &cobra.Command{
		Use: "create [NAME]", Short: "Create a Fabric profile (interactive when needed)",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return createProfileWithOptions(cmd, args, opts)
		},
	}
	flags := command.Flags()
	flags.StringVar(&opts.name, "name", "", "Profile name (alternative to positional NAME)")
	flags.StringVarP(&opts.gameVersion, "mc", "m", "", "Minecraft version")
	flags.StringVar(&opts.gameDir, "dir", "", "Exact Minecraft game directory")
	flags.StringVar(&opts.instanceDir, "instance-dir", "", "Exact launcher instance root (resolves .minecraft)")
	flags.StringVar(&opts.launcher, "launcher", "", "Launcher ID: multimc, prism, minecraft")
	flags.StringVar(&opts.launcherRoot, "launcher-root", "", "Exact launcher data root (with --launcher and --instance)")
	flags.StringVar(&opts.instance, "instance", "", "Launcher instance name (with --launcher)")
	flags.BoolVar(&opts.noInput, "no-input", false, "Never prompt; fail when required inputs are missing")
	command.RegisterFlagCompletionFunc("mc", completeGameVersions)
	command.RegisterFlagCompletionFunc("launcher", completeLaunchers)
	command.RegisterFlagCompletionFunc("instance", completeLauncherInstances)
	for _, flag := range []string{"dir", "instance-dir", "launcher-root"} {
		_ = command.MarkFlagDirname(flag)
	}
	command.ValidArgsFunction = cobra.NoFileCompletions
	return command
}

// Compatibility with the original procedural call path and existing tests.
func createProfileRun(cmd *cobra.Command, args []string, name, gameDir, gameVersion string, noInput bool) error {
	return createProfileWithOptions(cmd, args, profileOptions{
		name: name, gameDir: gameDir, gameVersion: gameVersion, noInput: noInput,
	})
}

func createProfileWithOptions(cmd *cobra.Command, args []string, opts profileOptions) error {
	if len(args) > 0 {
		if opts.name != "" && opts.name != args[0] {
			return errors.New("use either NAME or --name, not both")
		}
		opts.name = args[0]
	}
	selected, err := explicitInstance(opts)
	if err != nil {
		return err
	}
	if selected.GameDir != "" {
		opts.gameDir = selected.GameDir
	}
	if isInteractive(cmd) && !opts.noInput && (opts.name == "" || opts.gameVersion == "" || opts.gameDir == "") {
		return createInteractiveProfile(cmd, opts, selected)
	}
	if opts.name == "" || opts.gameVersion == "" {
		return errors.New("profile name and Minecraft version are required: NAME --mc VERSION (or run in a terminal to answer prompts)")
	}
	return createWithInstance(cmd, opts.name, opts.gameDir, opts.gameVersion, selected)
}

func explicitInstance(opts profileOptions) (minecraft.Instance, error) {
	hasLocator := opts.instanceDir != "" || opts.instance != "" || opts.launcher != "" || opts.launcherRoot != ""
	if opts.gameDir != "" && hasLocator {
		return minecraft.Instance{}, errors.New("--dir cannot be combined with instance locator flags")
	}
	if opts.instanceDir != "" {
		if opts.instance != "" || opts.launcherRoot != "" {
			return minecraft.Instance{}, errors.New("--instance-dir cannot be combined with --instance or --launcher-root")
		}
		selected, err := minecraft.ResolveInstanceRoot(opts.instanceDir)
		if err != nil {
			return selected, err
		}
		selected.LauncherID = opts.launcher
		return selected, nil
	}
	if hasLocator {
		return minecraft.FindInstance(opts.launcher, opts.instance, opts.launcherRoot)
	}
	return minecraft.Instance{}, nil
}

func createInteractiveProfile(cmd *cobra.Command, opts profileOptions, selected minecraft.Instance) error {
	reader := newReader(cmd)
	name, version, err := promptProfileDetailsWithReader(cmd, reader, opts.name, opts.gameVersion)
	if err != nil {
		return err
	}
	if opts.gameDir == "" {
		selected, err = promptInstance(cmd, reader)
		if err != nil {
			return err
		}
		opts.gameDir = selected.GameDir
	}
	return createWithInstance(cmd, name, opts.gameDir, version, selected)
}

func create(cmd *cobra.Command, name, gameDir, gameVersion string) error {
	return createWithInstance(cmd, name, gameDir, gameVersion, minecraft.Instance{})
}

func createWithInstance(cmd *cobra.Command, name, gameDir, gameVersion string, selected minecraft.Instance) error {
	if !profiles.ValidName(name) {
		return errors.New("invalid profile name: use letters, numbers, underscores, or hyphens")
	}
	if gameVersion == "" {
		return errors.New("Minecraft version is required")
	}
	_, err := profiles.Load(name)
	if err == nil {
		return fmt.Errorf("profile %q already exists", name)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	directory, err := minecraft.GameDir(gameDir)
	if err != nil {
		return err
	}
	p := &profiles.Profile{
		Name: name, MinecraftVersion: gameVersion, Loader: "fabric", GameDir: directory,
		Launcher: selected.LauncherID, InstanceDir: selected.InstanceDir,
	}
	meta, err := minecraft.InspectProfile(p)
	if err != nil {
		return err
	}
	p.LoaderVersion = meta.LoaderVersion
	if err := profiles.Save(p); err != nil {
		return err
	}
	view := newDisplay(cmd)
	shownDirectory := filepath.Clean(p.GameDir)
	if view.rich {
		shownDirectory = displayPath(shownDirectory)
	}
	view.success(fmt.Sprintf("Created %s (Minecraft %s, Fabric) at %s", p.Name, p.MinecraftVersion, shownDirectory))
	return nil
}

func listProfiles() *cobra.Command {
	return &cobra.Command{Use: "list", Short: "List profiles", Args: cobra.NoArgs, RunE: profileList}
}

func profileList(cmd *cobra.Command, _ []string) error {
	names, err := profiles.Names()
	if err != nil {
		return err
	}
	view := newDisplay(cmd)
	view.heading("Profiles")
	if len(names) == 0 && view.rich {
		view.note("No profiles. Run mcpkg profile create to get started")
	}
	for _, name := range names {
		if view.rich {
			fmt.Fprintf(view.out, "  %s %s\n", view.paint(colorAccent, "•"), name)
			continue
		}
		fmt.Fprintln(view.out, name)
	}
	return nil
}

func showProfile() *cobra.Command {
	return &cobra.Command{
		Use: "show [NAME]", Short: "Show a profile by name or --profile",
		Args: cobra.MaximumNArgs(1), RunE: profileShow, ValidArgsFunction: completeProfiles,
	}
}

func profileShow(cmd *cobra.Command, args []string) error {
	name := ""
	if len(args) > 0 {
		name = args[0]
	}
	p, err := loadProfile(cmd, name)
	if err != nil {
		return err
	}
	view := newDisplay(cmd)
	if view.rich {
		view.heading("Profile / " + p.Name)
		view.field("Minecraft", p.MinecraftVersion)
		view.field("Loader", "Fabric")
		view.pathField("Game directory", p.GameDir)
		view.field("Tracked mods", fmt.Sprint(len(p.Mods)))
		if p.Launcher != "" {
			view.field("Launcher", minecraft.LauncherName(p.Launcher))
		}
		showProfileDebug(view, p)
		return nil
	}
	fmt.Fprintf(view.out, "%s: %s / Fabric\nGame: %s\nMods: %d\n", p.Name, p.MinecraftVersion, p.GameDir, len(p.Mods))
	if p.Launcher != "" {
		fmt.Fprintf(view.out, "Launcher: %s\n", minecraft.LauncherName(p.Launcher))
	}
	showProfileDebug(view, p)
	return nil
}

func showProfileDebug(view display, p *profiles.Profile) {
	if !debugMode {
		return
	}
	if p.InstanceDir != "" {
		view.pathField("Instance directory", p.InstanceDir)
	}
	view.field("Absolute game dir", p.GameDir)
	if p.InstanceDir != "" {
		view.field("Absolute instance dir", p.InstanceDir)
	}
	if p.LoaderVersion != "" {
		view.field("Saved loader version", p.LoaderVersion)
	}
	meta, err := minecraft.InspectProfile(p)
	if err != nil {
		view.caution("Instance metadata: " + err.Error())
	}
	if !meta.Present {
		view.note("Instance metadata: not available")
		return
	}
	view.field("Metadata source", "mmc-pack.json")
	if meta.MinecraftVersion != "" {
		view.field("Installed Minecraft", meta.MinecraftVersion)
	}
	if meta.IntermediaryVersion != "" {
		view.field("Fabric intermediary", meta.IntermediaryVersion)
	}
	if meta.LoaderVersion != "" {
		view.field("Installed loader", meta.Loader+" "+meta.LoaderVersion)
	}
}
