// Command report defines and enforces the report format over a plain
// folder, and hands every command it doesn't know to a report-<command>
// plugin.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/fang/v2"
	"github.com/spf13/cobra"

	ckcli "github.com/astr4liteEx/chainkit/cli"
	ckterm "github.com/astr4liteEx/chainkit/term"
	"github.com/astr4liteEx/report/internal/cli"
	"github.com/astr4liteEx/report/internal/plugin"
	"github.com/astr4liteEx/report/internal/report"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// env is one run of report: its streams and global flags. Commands never
// touch os.Stdin, os.Stdout or os.Stderr, so tests run them in-process.
type env struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	log            *slog.Logger
	diag           *ckterm.Diagnostics // problems on a terminal's stderr; nil elsewhere
	reportFlag     string              // --report
	json           bool                // --json
	command        string              // the command running, "scope match"
	out            *cli.Output
	err            error // what the command running returned
	pluginCode     int   // a plugin's exit code, when one ran
}

// The ways a command fails, each with its exit code. Anything else is a
// failure (exit 1) whose message report prints.
type usageError struct{ msg string } // exit 2: called wrongly

func (u usageError) Error() string { return u.msg }

func usagef(format string, a ...any) error { return usageError{fmt.Sprintf(format, a...)} }

var (
	// errReported: the command has printed its problems; exit 1.
	errReported = errors.New("problems reported")
	// errDeclined: the user answered no; nothing was written. Exit 1.
	errDeclined = errors.New("declined")
)

// exitConflict is exit 3: the report changed while report ran; nothing was
// written. The shared exit names call this state unavailable.
const exitConflict = 3

// run runs report with args and returns the exit code. Only main calls
// os.Exit, so deferred calls always run.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	e := &env{stdin: stdin, stdout: stdout, stderr: stderr, log: cli.NewLogger(stderr)}
	if isTerminal(stderr) {
		e.diag = ckterm.NewDiagnostics(stderr, cli.NewStyle(stderr), "")
		e.diag.Tool, e.diag.Terminal = "report", true
		defer func() { _ = e.diag.Totals() }()
	}
	e.globalsFromArgs(args)
	args = redirectHelp(args)
	if name, rest, ok := pluginDescribe(args); ok {
		return e.runPlugin(name, rest)
	}
	tool := e.tool()
	if len(args) == 0 {
		// report alone shows the root help on stderr, through fang as --help
		// does, and exits 2.
		e.stdout = stderr
		e.execute(tool, []string{"--help"})
		return ckcli.ExitUsage
	}
	return e.execute(tool, args)
}

// execute runs a built-in through the shared tree and fang's help. The
// shared Run is not used because report's plugin drawing, conflict exit and
// styled usage errors need the command's own error handler.
func (e *env) execute(tool *ckcli.Tool, args []string) int {
	tree, err := tool.NewTree()
	if err != nil {
		e.log.Error(err.Error())
		return ckcli.ExitUsage
	}
	root := tree.Root
	root.SetArgs(args)
	root.SetIn(e.stdin)
	root.SetOut(e.stdout)
	root.SetErr(e.stderr)
	root.SetFlagErrorFunc(func(c *cobra.Command, ferr error) error {
		e.command = commandName(c)
		return usageError{ferr.Error()}
	})
	if hasDescribe(args) {
		if code, ok := e.describe(root, tool, args); ok {
			return code
		}
	}
	e.err = nil
	ferr := fang.Execute(context.Background(), root,
		fang.WithoutVersion(), fang.WithoutCompletions(), fang.WithoutManpage(),
		fang.WithColorSchemeFunc(fang.AnsiColorScheme), fang.WithErrorHandler(e.printUsage))
	if ferr != nil && e.err == nil {
		return ckcli.ExitUsage // cobra's own: an unknown flag or command
	}
	if e.pluginCode != 0 {
		return e.pluginCode
	}
	return e.exit(e.err)
}

// describe answers --describe for the tool and its built-in entries
// without running anything. Plugins answered theirs before execute.
func (e *env) describe(root *cobra.Command, tool *ckcli.Tool, args []string) (int, bool) {
	var words []string
	for _, a := range args {
		if a == "--" {
			words = append(words, a)
			continue
		}
		if a != "--describe" {
			words = append(words, a)
		}
	}
	target, _, ferr := root.Find(words)
	if ferr != nil || target == nil {
		return 0, false
	}
	out := cli.NewOutput(e.stdout, false, true)
	if target == root {
		if len(positional(words)) > 0 {
			e.log.Error(fmt.Sprintf("unknown command %q", strings.Join(positional(words), " ")))
			return ckcli.ExitUsage, true
		}
		if err := out.Write(ckcli.DescribeRoot(tool)); err != nil {
			e.log.Error(err.Error())
			return ckcli.ExitProblems, true
		}
		return ckcli.ExitOK, true
	}
	r := ckcli.DescribeCommand(target)
	r.Kind = "command"
	if err := out.Write(r); err != nil {
		e.log.Error(err.Error())
		return ckcli.ExitProblems, true
	}
	return ckcli.ExitOK, true
}

// positional returns the words that name commands, skipping flags and the
// values of the tool's global flags.
func positional(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return append(out, args[i+1:]...)
		}
		if a == "-" || !strings.HasPrefix(a, "-") {
			out = append(out, a)
			continue
		}
		name, _, hasValue := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		if hasValue {
			continue
		}
		if name == "report" {
			i++
		}
	}
	return out
}

// globalsFromArgs reads the global flags before the command, as report's
// help entry points and plugin dispatch need them before the tree runs.
// The tree parses them again for the command itself.
func (e *env) globalsFromArgs(args []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json":
			e.json = true
		case a == "--report":
			if i+1 < len(args) {
				i++
				e.reportFlag = args[i]
			}
		case strings.HasPrefix(a, "--report="):
			e.reportFlag = strings.TrimPrefix(a, "--report=")
		case a == "-h" || a == "--help" || a == "--" || strings.HasPrefix(a, "-"):
			return
		default:
			return
		}
	}
}

// redirectHelp keeps report's entry points: a global -h or --help before a
// command shows that command's help, plugins included. Cobra alone would
// show the root's help.
func redirectHelp(args []string) []string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return args
		case a == "-h" || a == "--help":
			if i+1 == len(args) {
				return args
			}
			out := append([]string{}, args[:i]...)
			out = append(out, "help")
			return append(out, args[i+1:]...)
		case a == "--json":
		case a == "--report":
			i++
		case strings.HasPrefix(a, "--report="):
		case strings.HasPrefix(a, "-"):
			return args
		default:
			return args
		}
	}
	return args
}

// pluginDescribe hands an extension's --describe to the extension itself,
// as report always has, before the shared tree answers it for a built-in.
func pluginDescribe(args []string) (string, []string, bool) {
	name, rest := commandNameArgs(args)
	if name == "" || isBuiltin(name) || !hasArg(rest[1:], "--describe") {
		return "", nil, false
	}
	return name, rest[1:], true
}

// commandNameArgs returns the command word and the arguments from it on,
// skipping the global flags before it.
func commandNameArgs(args []string) (string, []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			if i+1 < len(args) {
				return args[i+1], args[i+1:]
			}
			return "", nil
		case a == "--json":
		case a == "--report":
			i++
		case strings.HasPrefix(a, "--report="):
		case a == "-h" || a == "--help":
			return "", nil
		case strings.HasPrefix(a, "-"):
			return "", nil
		default:
			return a, args[i:]
		}
	}
	return "", nil
}

func hasDescribe(args []string) bool { return hasArg(args, "--describe") }

func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == want {
			return true
		}
	}
	return false
}

// tool is report's shared command tree. Extensions stay known to the local
// plugin package, which also describes and checks them: the tree only
// needs the entries so root help and dispatch include them.
func (e *env) tool() *ckcli.Tool {
	builtins := e.commands()
	for _, c := range builtins {
		c.GroupID = builtinGroup(c.Name())
		e.wireCommand(c)
	}
	commands := append(builtins, e.pluginCommands()...)
	t := &ckcli.Tool{
		Name:    "report",
		Summary: "Write penetration-test reports as plain files",
		Long:    "Write penetration-test reports as plain files.\n\nAny other command runs the report-<command> plugin on PATH; 'report help' lists every command.",
		Version: rptVersion(),
		Format:  report.FormatVersion,
		SchemaVersions: map[string]int{
			"finding": report.SchemaVersion, "page": report.SchemaVersion,
			"scope": report.SchemaVersion, "config": report.SchemaVersion,
			"evidence": report.SchemaVersion, "report": report.SchemaVersion,
			"location": report.SchemaVersion,
		},
		Commands: commands,
		Globals:  e.globals,
		// Extensions are handled here, by the plugin package the tests
		// replace; an empty search path keeps the shared tree from
		// discovering and dispatching them a second time.
		Path: filepath.Join(os.TempDir(), ".report-no-extensions"),
		Self: self(),
	}
	return t
}

func (e *env) globals(root *cobra.Command) {
	if e.json {
		// A global --json before the command was true by the time fang
		// drew the help, as it always has been.
		f := root.PersistentFlags().Lookup("json")
		f.DefValue = "true"
		_ = root.PersistentFlags().Set("json", "true")
	}
	root.PersistentFlags().StringVar(&e.reportFlag, "report", e.reportFlag, "Report folder (default $REPORT_REPORT_DIR, then the nearest folder with report.yaml)")
	root.RegisterFlagCompletionFunc("report", cobra.FixedCompletions(nil, cobra.ShellCompDirectiveFilterDirs))
	root.AddGroup(
		&cobra.Group{ID: "start", Title: "Start"},
		&cobra.Group{ID: "finding", Title: "Findings"},
		&cobra.Group{ID: "page", Title: "Pages"},
		&cobra.Group{ID: "scope", Title: "Scope"},
		&cobra.Group{ID: "evidence", Title: "Evidence"},
		&cobra.Group{ID: "check", Title: "Check and assemble"},
		&cobra.Group{ID: "setup", Title: "Setup"},
		&cobra.Group{ID: "plugin", Title: "Plugin commands"},
	)
}

// pluginCommands are the report-<name> plugins on PATH as cobra entries, so
// root help groups them and dispatch runs them exactly as before.
func (e *env) pluginCommands() []*cobra.Command {
	var out []*cobra.Command
	for _, p := range plugin.Discover(os.Getenv("PATH")) {
		if isBuiltin(p.Name) {
			continue
		}
		p := p
		out = append(out, &cobra.Command{
			Use: p.Name, Short: "The plugin " + p.Path, GroupID: "plugin", DisableFlagParsing: true,
			ValidArgsFunction: pluginCompletion(p),
			RunE: func(cc *cobra.Command, args []string) error {
				e.json, _ = cc.Root().PersistentFlags().GetBool("json")
				e.pluginCode = e.runPlugin(p.Name, args)
				return nil
			},
		})
	}
	return out
}

// wireCommand makes a runnable command build its output, sync the global
// flags and translate its error to the shared command layer's.
func (e *env) wireCommand(c *cobra.Command) {
	for _, sub := range c.Commands() {
		e.wireCommand(sub)
	}
	if c.RunE == nil {
		return
	}
	runE := c.RunE
	c.RunE = func(cc *cobra.Command, args []string) error {
		e.command = commandName(cc)
		e.json, _ = cc.Root().PersistentFlags().GetBool("json")
		e.out = cli.NewOutput(e.stdout, stdoutIsTerminal(e.stdout), e.json)
		rerr := runE(cc, args)
		if ferr := e.out.Flush(); rerr == nil {
			rerr = ferr
		}
		e.err = e.commandError(rerr)
		var u ckcli.UsageError
		if errors.As(e.err, &u) {
			return e.err
		}
		return nil
	}
}

// exit maps what a command returned to its exit code, printing what
// hasn't been printed.
func (e *env) exit(err error) int {
	var u ckcli.UsageError
	var x *ckcli.ExitError
	switch {
	case err == nil:
		return ckcli.ExitOK
	case errors.As(err, &u):
		return ckcli.ExitUsage // already printed by printUsage
	case errors.As(err, &x):
		return x.Code
	case errors.Is(err, ckcli.ErrProblems):
		return ckcli.ExitProblems
	}
	e.log.Error(err.Error())
	return ckcli.ExitProblems
}

// printUsage prints a usage error, pointing at the command's help: fang's
// style on a terminal, two plain lines elsewhere.
func (e *env) printUsage(w io.Writer, styles fang.Styles, err error) {
	help := "report --help"
	if e.command != "" {
		help = "report " + e.command + " --help"
	}
	if !isTerminal(e.stderr) {
		fmt.Fprintf(w, "report: %s\nRun '%s' for usage.\n", ckterm.CleanLine(err.Error()), help)
		return
	}
	fmt.Fprintln(w, styles.ErrorHeader.String())
	fmt.Fprintln(w, styles.ErrorText.Render(ckterm.CleanLine(err.Error())+"."))
	fmt.Fprintln(w)
	fmt.Fprintln(w, styles.ErrorText.UnsetWidth().Render("Run")+styles.Program.Flag.Render(" "+help+" ")+styles.ErrorText.UnsetWidth().UnsetMargins().UnsetTransform().Render("for usage."))
	fmt.Fprintln(w)
}

// commandError maps what a command returned to the shared layer's errors.
func (e *env) commandError(err error) error {
	var u usageError
	var ue ckcli.UsageError
	var xe *ckcli.ExitError
	var c *report.ConflictError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ue), errors.As(err, &xe):
		return err
	case errors.As(err, &u):
		return ckcli.Usagef("%s", u.msg)
	case errors.As(err, &c):
		e.log.Error(fmt.Sprintf("%s changed while report ran; nothing was written: run the command again", c.Path))
		return ckcli.Exit(exitConflict, nil)
	case errors.Is(err, errReported), errors.Is(err, errDeclined):
		return ckcli.ErrProblems
	}
	e.log.Error(err.Error())
	return ckcli.ErrProblems
}

// commandName is the command's path below report: "finding set".
func commandName(c *cobra.Command) string {
	return strings.TrimSpace(strings.TrimPrefix(c.CommandPath(), "report"))
}

// isBuiltin reports whether name is a built-in command. Built-ins come
// first, so no plugin can shadow one.
func isBuiltin(name string) bool {
	return slices.Contains(builtinNames, name)
}

// builtinGroup puts each built-in under the task a person starts from in
// report --help. Command names do not change.
func builtinGroup(name string) string {
	groups := map[string]string{
		"new": "start", "ls": "start",
		"finding":  "finding",
		"page":     "page",
		"scope":    "scope",
		"evidence": "evidence",
		"validate": "check", "assemble": "check", "table": "check",
		"config": "setup", "completion": "setup", "help": "setup", "version": "setup",
	}
	return groups[name]
}

var builtinNames = []string{"assemble", "completion", "config", "evidence", "finding", "help", "ls", "new", "page", "scope", "table", "validate", "version"}

// isTerminal reports whether w is a terminal; anything that isn't a file,
// a test's buffer, is a pipe.
func isTerminal(w any) bool { return ckcli.IsTerminal(w) }

// cwd is the working directory, or "." when it can't be had.
func cwd() string {
	d, err := os.Getwd()
	if err != nil {
		return "."
	}
	return d
}

// reportDir is the report every command acts on.
func (e *env) reportDir() (string, error) {
	return report.Root(report.Where{Flag: e.reportFlag, Env: os.Getenv("REPORT_REPORT_DIR"), Cwd: cwd()})
}

// load finds and loads the report. The caller closes it.
func (e *env) load() (*report.Model, error) {
	dir, err := e.reportDir()
	if err != nil {
		return nil, err
	}
	m, err := report.Load(dir)
	if err != nil {
		return nil, err
	}
	if e.diag != nil {
		e.diag.Root = dir
	}
	if e.out != nil && m.Config.Err == nil {
		e.out.Severities = m.Config.Severities
	}
	return m, nil
}

// self is this report's path, for plugins to call back into.
func self() string {
	p, err := os.Executable()
	if err != nil {
		return "report"
	}
	return p
}
