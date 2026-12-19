package main

// needsCLIConsole reports whether the invocation is a CLI subcommand that
// writes to standard output/error rather than launching the desktop GUI.
func needsCLIConsole(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "-h", "--help", "help", "-v", "--version", "version",
		"classify", "organize", "index", "search", "daemon", "connect":
		return true
	default:
		return false
	}
}
