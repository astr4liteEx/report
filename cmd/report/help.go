package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	ckcli "github.com/astr4liteEx/chainkit/cli"
	"github.com/astr4liteEx/chainkit/extension"
	ckterm "github.com/astr4liteEx/chainkit/term"
	"github.com/astr4liteEx/report/internal/plugin"
	"github.com/astr4liteEx/report/internal/report"
	"github.com/astr4liteEx/report/sdk"
)

// commands are the built-in commands, the tree --describe and help walk.
func (e *env) commands() []*cobra.Command {
	return []*cobra.Command{
		e.assembleCommand(), e.completionCommand(), e.configCommand(), e.evidenceCommand(),
		e.docCommand(report.FindingKind), e.helpCommand(), e.lsCommand(), e.newCommand(),
		e.docCommand(report.PageKind), e.scopeCommand(), e.tableCommand(), e.validateCommand(), e.versionCommand(),
	}
}

// pluginRecords describes the plugins on PATH. A plugin named like a
// built-in is shadowed: the built-in always runs.
func (e *env) pluginRecords() []sdk.Command {
	ps := plugin.Discover(os.Getenv("PATH"))
	dir, _ := e.reportDir()
	answers := describer(dir).Describe(ps)
	var out []sdk.Command
	for _, p := range ps {
		r := sdk.Command{Kind: "command", Name: p.Name, Source: sdk.SourceExtension, Path: p.Path, Shadowed: isBuiltin(p.Name)}
		a := answers[p.Name]
		if a.Err != nil {
			e.log.Warn(fmt.Sprintf("plugin %s: %v", p.Name, a.Err))
		} else {
			d := a.Desc
			rd, err := d.RecordDescription()
			if err != nil {
				e.log.Warn(fmt.Sprintf("plugin %s: %v", p.Name, err))
			} else {
				r.Description = rd
				r.Incompatible = plugin.Compatible(d.Requires, versionInfo()) != nil
			}
		}
		out = append(out, r)
	}
	return out
}

func (e *env) helpCommand() *cobra.Command {
	var all bool
	c := &cobra.Command{
		Use:         "help [command [action]]",
		Short:       "List the commands report can run, built-in and plugin; with a command, show its usage",
		Annotations: io_("", "records"),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			names := slices.Clone(builtinNames)
			for _, p := range plugin.Discover(os.Getenv("PATH")) {
				names = append(names, p.Name)
			}
			return names, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return e.helpFor(cmd.Root(), args)
			}
			for _, c := range cmd.Root().Commands() {
				if !isBuiltin(c.Name()) {
					continue
				}
				r := ckcli.DescribeCommand(c)
				r.Kind = "command" // DescribeCommand leaves the kind to Emit
				if err := e.out.Write(r); err != nil {
					return err
				}
			}
			for _, r := range e.pluginRecords() {
				if (r.Incompatible || r.Shadowed) && !all {
					continue
				}
				if err := e.out.Write(r); err != nil {
					return err
				}
			}
			return nil
		},
	}
	c.Flags().BoolVar(&all, "all", false, "List every command, plugins this report can't run as they ask or a built-in hides too")
	return c
}

// helpFor shows one command's help: a built-in's from cobra, a plugin's
// from its description, both drawn by root's help function (fang's).
func (e *env) helpFor(root *cobra.Command, args []string) error {
	if isBuiltin(args[0]) {
		c, _, err := root.Find(args)
		if err != nil || c == root {
			return usagef("no command %q", strings.Join(args, " "))
		}
		c.SetOut(e.stdout)
		return c.Help()
	}
	for _, r := range e.pluginRecords() {
		if r.Name == args[0] {
			return e.pluginHelp(root, r)
		}
	}
	return usagef("no command %q: not built in, and no report-%s on PATH", args[0], args[0])
}

func (e *env) completionCommand() *cobra.Command {
	return &cobra.Command{
		Use:       "completion bash|zsh|fish|powershell",
		Short:     "Print the shell completion script for bash, zsh, fish or powershell",
		Args:      cobra.ExactArgs(1),
		ValidArgs: []string{"bash", "zsh", "fish", "powershell"},
		RunE: func(cmd *cobra.Command, args []string) error {
			root := cmd.Root()
			switch args[0] {
			case "bash":
				return root.GenBashCompletionV2(e.stdout, true)
			case "zsh":
				return root.GenZshCompletion(e.stdout)
			case "fish":
				return root.GenFishCompletion(e.stdout, true)
			case "powershell":
				return root.GenPowerShellCompletionWithDesc(e.stdout)
			}
			return usagef("no completion for %q: bash, zsh, fish or powershell", args[0])
		},
	}
}

// runPlugin runs report-<name> with args untouched, in place of report where
// the system allows; a plugin that prints records, run on a terminal,
// runs as report's child instead, its records shown as tables. A plugin
// whose requires this report doesn't fit runs after one warning.
func (e *env) runPlugin(name string, args []string) int {
	p, err := plugin.Lookup(os.Getenv("PATH"), name)
	if errors.Is(err, plugin.ErrNotFound) {
		fmt.Fprintf(e.stderr, "report: unknown command %q: not built in, and no report-%s on PATH\nRun 'report help' for the commands.\n", ckterm.CleanLine(name), ckterm.CleanLine(name))
		return ckcli.ExitUsage
	}
	dir, _ := e.reportDir()
	d := describer(dir)
	a := d.Describe([]plugin.Plugin{p})[name]
	if a.Err == nil {
		if err := plugin.Compatible(a.Desc.Requires, versionInfo()); err != nil {
			e.log.Warn(fmt.Sprintf("plugin %s may not work with this report: %v", name, err))
		}
	}
	if a.Err == nil && e.tablesFor(a.Desc, args) {
		return e.pluginTables(p, args, d.Env)
	}
	if !e.trusted[name] {
		if e.trusted == nil {
			e.trusted = map[string]bool{}
		}
		e.trusted[name] = true
		fmt.Fprintf(e.stderr, "report: warning: %s is a plugin on PATH; %s\n", ckterm.CleanLine(name), extension.Trust)
	}
	code, err := plugin.Exec(p, args, d.Env)
	if err != nil {
		e.log.Error(fmt.Sprintf("plugin %s: %v", name, err))
		return ckcli.ExitExtensionFailed
	}
	return code
}

// pluginCompletion completes a plugin's arguments by running it with
// cobra's __complete, as a cobra-built plugin answers.
func pluginCompletion(p plugin.Plugin) cobra.CompletionFunc {
	return func(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completeFromPlugin(p, args, toComplete)
	}
}

// pluginHelp draws a plugin's help the way a built-in's is drawn, from its
// --describe answer: a command made for the purpose, standing alone so
// report's own flags don't show as the plugin's. report doesn't know a
// plugin's flags; its usage names them.
func (e *env) pluginHelp(root *cobra.Command, r sdk.Command) error {
	long := ckterm.CleanBlock(r.Summary)
	var about []string
	if r.Input != "" {
		about = append(about, "input: "+ckterm.CleanLine(r.Input))
	}
	if r.Output != "" {
		about = append(about, "output: "+ckterm.CleanLine(r.Output))
	}
	if len(r.Roles) > 0 {
		about = append(about, "roles: "+ckterm.CleanLine(strings.Join(r.Roles, ", ")))
	}
	about = append(about, "plugin: "+ckterm.CleanLine(r.Path))
	long += "\n\n" + strings.Join(about, "\n") + "\n\n" + extension.Trust
	usage := ckterm.CleanLine(r.Usage)
	if usage == "" {
		usage = "report " + r.Name + " [args]"
	}
	c := &cobra.Command{Use: "report " + r.Name, Short: ckterm.CleanBlock(r.Summary), Long: long, Example: usage, Run: func(*cobra.Command, []string) {}}
	c.SetOut(e.stdout)
	root.HelpFunc()(c, nil)
	return nil
}
