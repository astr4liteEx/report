package main

import "testing"

// TestEveryBuiltinHasHelpGroup keeps the task groups in report --help in step
// with the built-in command list, so a new command cannot appear only under
// the ungrouped fallback.
func TestEveryBuiltinHasHelpGroup(t *testing.T) {
	for _, name := range builtinNames {
		if group := builtinGroup(name); group == "" {
			t.Errorf("built-in %q has no help group", name)
		}
	}
}
