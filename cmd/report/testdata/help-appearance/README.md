# Help appearance snapshots

These snapshots capture the executable's existing output before the move to
shared CLI and terminal packages. `TestHelpAppearance` builds and invokes report
as a separate process; it does not call the command builders.

`redirected.txt` covers root help, every built-in command and action, plugin
discovery, plugin help and a plugin without usage. `terminal.txt` covers
representative screens, including the help list, in real Linux pseudo-terminals
at widths 50, 80 and 120, with and without color. The test checks alternate
help entry points and the no-argument exit code separately. Terminal escape
bytes are shown as `<ESC>` for readable diffs; PTY CRLFs are normalized to LF.
The PTY responds to the background-color query and excludes that non-printing
query from the snapshot, as a real terminal would.
On every line, `<SP:n>` represents exactly `n` trailing spaces so editors
cannot silently erase the layout.
Fixture plugins use `/proc/self/cwd` in PATH so their absolute paths are
reproducible. `NO_COLOR` retains non-color attributes such as bold.

Review any changes to the snapshots as changes to the user interface. Only
after an intentional appearance change is approved, regenerate with:

```sh
UPDATE_RPT_HELP_GOLDEN=1 go test -count=1 -run '^TestHelpAppearance$' ./cmd/report
```
