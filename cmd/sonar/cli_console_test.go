package main

import "testing"

func TestNeedsCLIConsole(t *testing.T) {
	cliCases := [][]string{
		{"-h"}, {"--help"}, {"help"}, {"-v"}, {"--version"}, {"version"},
		{"classify", "x"}, {"organize", "x"}, {"index"},
		{"search", "--in", ".", "note"}, {"daemon", "--connect"},
		{"connect", "clients", "list"},
	}
	for _, args := range cliCases {
		if !needsCLIConsole(args) {
			t.Errorf("needsCLIConsole(%q) = false, want true", args)
		}
	}

	guiCases := [][]string{
		nil,
		{},
		{"/some/dir"},
		{"send", "--host", "nas", "a.txt"},
		{"--unknown-flag"},
	}
	for _, args := range guiCases {
		if needsCLIConsole(args) {
			t.Errorf("needsCLIConsole(%q) = true, want false", args)
		}
	}
}
