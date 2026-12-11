package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// TestHelpAppearance runs the built executable, not the command builders.
// These snapshots predate the move to shared CLI and terminal packages.
func TestHelpAppearance(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "report")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build report: %v\n%s", err, out)
	}
	for _, subdir := range []string{"empty", "plugins", "home", "cache", "config"} {
		if err := os.Mkdir(filepath.Join(dir, subdir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	plugins := map[string]string{
		"tag":     `{"summary":"Tag findings","usage":"report tag --label name < findings.jsonl","input":"records","output":"records","roles":["filter"]}`,
		"minimal": `{"summary":"A minimal plugin"}`,
	}
	for name, description := range plugins {
		script := "#!/bin/sh\n[ \"$1\" = --describe ] || exit 2\nprintf '%s\\n' '" + description + "'\n"
		if err := os.WriteFile(filepath.Join(dir, "plugins", "report-"+name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	r := helpRunner{bin: bin, dir: dir}
	t.Run("redirected", func(t *testing.T) {
		// All built-in screens, including every nested action, with no plugins.
		commands := []string{
			"assemble", "completion", "config", "evidence", "finding", "help",
			"ls", "new", "page", "scope", "table", "validate", "version",
			"config get", "config set", "config unset",
			"evidence get", "evidence add", "evidence set", "evidence unset", "evidence remove", "evidence prune",
			"finding get", "finding add", "finding set", "finding unset", "finding remove", "finding table",
			"page get", "page add", "page set", "page unset", "page remove",
			"scope get", "scope add", "scope set", "scope unset", "scope remove", "scope match",
		}
		var got strings.Builder
		addHelpSnapshot(t, &got, "report --help", r.run(t, false, 0, false, "--help"))
		addHelpSnapshot(t, &got, "report --json --help", r.run(t, false, 0, false, "--json", "--help"))
		for _, command := range commands {
			args := append(strings.Fields(command), "--help")
			addHelpSnapshot(t, &got, "report "+command+" --help", r.run(t, false, 0, false, args...))
			args = append([]string{"help"}, strings.Fields(command)...)
			addHelpSnapshot(t, &got, "report help "+command, r.run(t, false, 0, false, args...))
		}
		addHelpSnapshot(t, &got, "report --help (plugins)", r.run(t, true, 0, false, "--help"))
		addHelpSnapshot(t, &got, "report help tag", r.run(t, true, 0, false, "help", "tag"))
		addHelpSnapshot(t, &got, "report help minimal", r.run(t, true, 0, false, "help", "minimal"))
		got.WriteString("=== end ===\n")
		checkHelpGolden(t, "redirected.txt", got.String())
	})

	t.Run("terminal", func(t *testing.T) {
		cases := []struct {
			name    string
			args    []string
			width   int
			color   bool
			plugins bool
		}{
			{"root narrow, no color", []string{"--help"}, 50, false, false},
			{"root, color", []string{"--help"}, 80, true, false},
			{"root wide, no color", []string{"--help"}, 120, false, false},
			{"finding add, color", []string{"finding", "add", "--help"}, 80, true, false},
			{"scope match, no color", []string{"scope", "match", "--help"}, 80, false, false},
			{"plugin help, color", []string{"help", "tag"}, 80, true, true},
			{"help list, no color", []string{"help"}, 120, false, false},
			{"help list, color", []string{"help"}, 80, true, false},
		}
		var got strings.Builder
		for _, tc := range cases {
			result := r.run(t, tc.plugins, tc.width, tc.color, tc.args...)
			if tc.color != hasSGRColor(result.stdout) {
				t.Fatalf("%s: color=%v, output %q", tc.name, tc.color, result.stdout)
			}
			// Record escape sequences visibly without discarding their bytes.
			result.stdout = strings.ReplaceAll(result.stdout, "\x1b", "<ESC>")
			addHelpSnapshot(t, &got, tc.name, result)
		}
		got.WriteString("=== end ===\n")
		checkHelpGolden(t, "terminal.txt", got.String())
	})

	t.Run("entry points", func(t *testing.T) {
		root := r.run(t, false, 0, false, "--help")
		assertSameHelp(t, root, r.run(t, false, 0, false, "-h"), []string{"-h"})
		alone := r.run(t, false, 0, false)
		if alone.code != 2 || alone.stdout != "" || alone.stderr != root.stdout {
			t.Fatalf("report with no arguments: exit %d, stdout %q, stderr %q", alone.code, alone.stdout, alone.stderr)
		}
		for _, command := range [][]string{{"finding"}, {"finding", "add"}, {"scope", "match"}} {
			want := r.run(t, false, 0, false, append([]string{"help"}, command...)...)
			args := append([]string{"--help"}, command...)
			assertSameHelp(t, want, r.run(t, false, 0, false, args...), args)
			want = r.run(t, false, 0, false, append(append([]string{}, command...), "--help")...)
			args = append(append([]string{}, command...), "-h")
			assertSameHelp(t, want, r.run(t, false, 0, false, args...), args)
		}
		want := r.run(t, true, 0, false, "help", "tag")
		for _, args := range [][]string{{"--help", "tag"}, {"-h", "tag"}, {"--report", ".", "--help", "tag"}} {
			assertSameHelp(t, want, r.run(t, true, 0, false, args...), args)
		}
	})
}

type helpRunner struct{ bin, dir string }

type helpResult struct {
	code           int
	stdout, stderr string
}

// /proc/self/cwd gives plugins an absolute, reproducible path in every child.
// A fresh environment prevents the developer's terminal or plugins changing it.
func (r helpRunner) run(t *testing.T, withPlugins bool, width int, color bool, args ...string) helpResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.bin, args...)
	cmd.Dir = r.dir
	path := "/proc/self/cwd/empty"
	if withPlugins {
		path = "/proc/self/cwd/plugins"
	}
	cmd.Env = []string{
		"PATH=" + path, "HOME=" + filepath.Join(r.dir, "home"),
		"XDG_CACHE_HOME=" + filepath.Join(r.dir, "cache"),
		"XDG_CONFIG_HOME=" + filepath.Join(r.dir, "config"),
		"LANG=C.UTF-8", "TERM=xterm-256color", "COLORTERM=truecolor", "GOMAXPROCS=1",
	}
	if !color {
		cmd.Env = append(cmd.Env, "NO_COLOR=1")
	}
	var out, errOut bytes.Buffer
	cmd.Stderr = &errOut
	var master, slave *os.File
	var ttyOutput chan ttyRead
	if width > 0 {
		master, slave = helpPTY(t, width)
		defer master.Close()
		cmd.Stdout = slave
		ttyOutput = make(chan ttyRead, 1)
		go func() {
			ttyOutput <- readHelpTerminal(master)
		}()
	} else {
		cmd.Stdout = &out
	}
	err := cmd.Run()
	if slave != nil {
		if closeErr := slave.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		read := <-ttyOutput
		// Linux PTY masters return EIO when the last slave closes.
		if read.err != nil && !errors.Is(read.err, syscall.EIO) {
			t.Fatalf("read terminal: %v", read.err)
		}
		// A terminal consumes capability queries; they are not screen content.
		out.Write(bytes.ReplaceAll(read.data, []byte(backgroundQuery), nil))
	}
	if ctx.Err() != nil {
		t.Fatalf("report %v timed out: %v", args, ctx.Err())
	}
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("run report %v: %v", args, err)
		}
		code = exit.ExitCode()
	}
	return helpResult{code, strings.ReplaceAll(out.String(), "\r\n", "\n"), errOut.String()}
}

type ttyRead struct {
	data []byte
	err  error
}

const backgroundQuery = "\x1b]11;?\a\x1b[c"

// Respond as a dark-background terminal when asked. Besides being realistic,
// this avoids the two-second timeout on a PTY without a terminal emulator.
func readHelpTerminal(master *os.File) ttyRead {
	var out bytes.Buffer
	var chunk [4096]byte
	replied := false
	for {
		n, err := master.Read(chunk[:])
		out.Write(chunk[:n])
		if !replied && bytes.Contains(out.Bytes(), []byte(backgroundQuery)) {
			_, writeErr := master.Write([]byte("\x1b]11;rgb:0000/0000/0000\x1b\\\x1b[?1;2c"))
			if writeErr != nil {
				return ttyRead{out.Bytes(), writeErr}
			}
			replied = true
		}
		if err != nil {
			return ttyRead{out.Bytes(), err}
		}
	}
}

// NO_COLOR permits attributes such as bold, but not SGR foreground/background
// colors. Other terminal control sequences are kept in the snapshot.
func hasSGRColor(s string) bool {
	re := regexp.MustCompile("\x1b\\[([0-9;]*)m")
	for _, match := range re.FindAllStringSubmatch(s, -1) {
		for _, field := range strings.Split(match[1], ";") {
			n, _ := strconv.Atoi(field)
			if n >= 30 && n <= 38 || n >= 40 && n <= 48 || n >= 90 && n <= 97 || n >= 100 && n <= 107 {
				return true
			}
		}
	}
	return false
}

// A real PTY exercises terminal detection, color and width, without a new
// test dependency or a shared service. Linux's winsize is four uint16s.
func helpPTY(t *testing.T, width int) (*os.File, *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	fail := func(err error) {
		master.Close()
		t.Fatal(err)
	}
	ioctl := func(request uintptr, ptr unsafe.Pointer) error {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), request, uintptr(ptr))
		if errno != 0 {
			return errno
		}
		return nil
	}
	var unlock, number uint32
	if err := ioctl(syscall.TIOCSPTLCK, unsafe.Pointer(&unlock)); err != nil {
		fail(err)
	}
	if err := ioctl(syscall.TIOCGPTN, unsafe.Pointer(&number)); err != nil {
		fail(err)
	}
	size := [4]uint16{24, uint16(width), 0, 0}
	if err := ioctl(syscall.TIOCSWINSZ, unsafe.Pointer(&size)); err != nil {
		fail(err)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		fail(err)
	}
	return master, slave
}

func addHelpSnapshot(t *testing.T, b *strings.Builder, name string, result helpResult) {
	t.Helper()
	if result.code != 0 || result.stderr != "" {
		t.Fatalf("%s: exit %d, stdout %q, stderr %q", name, result.code, result.stdout, result.stderr)
	}
	// Keep exact padding visible and safe from editors that remove trailing
	// whitespace. The marker is reserved so the representation is unambiguous.
	if strings.Contains(result.stdout, "<SP:") {
		t.Fatalf("%s: output contains the reserved snapshot marker", name)
	}
	lines := strings.Split(result.stdout, "\n")
	for i, line := range lines {
		trimmed := strings.TrimRight(line, " ")
		if n := len(line) - len(trimmed); n > 0 {
			lines[i] = fmt.Sprintf("%s<SP:%d>", trimmed, n)
		}
	}
	fmt.Fprintf(b, "=== %s ===\n%s", name, strings.Join(lines, "\n"))
}

func assertSameHelp(t *testing.T, want, got helpResult, args []string) {
	t.Helper()
	if got != want {
		t.Errorf("report %v: got %#v, want %#v", args, got, want)
	}
}

func checkHelpGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "help-appearance", name)
	if os.Getenv("UPDATE_REPORT_HELP_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		wantLines, gotLines := strings.Split(string(want), "\n"), strings.Split(got, "\n")
		for i := 0; i < min(len(wantLines), len(gotLines)); i++ {
			if wantLines[i] != gotLines[i] {
				t.Fatalf("%s differs at line %d:\nwant %q\n got %q", path, i+1, wantLines[i], gotLines[i])
			}
		}
		t.Fatalf("%s differs in length: want %d lines, got %d", path, len(wantLines), len(gotLines))
	}
}
