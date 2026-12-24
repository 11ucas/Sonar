package policy

import (
	"fmt"
	"path"
	"strings"

	"github.com/11ucas/sonar/internal/config"
)

// CommandVerdict reports the outcome of evaluating a shell command against
// the execution policy. When NeedsConfirmation is true the caller should ask
// the user before executing; CheckCommand maps that to
// ErrCommandNeedsConfirmation.
type CommandVerdict struct {
	Allowed           bool
	NeedsConfirmation bool
	Category          string
	Reason            string
}

// CheckExecHost verifies that execution is enabled globally and that hostID
// was explicitly granted the "exec" permission.
func (g *Guard) CheckExecHost(hostID string) error {
	if g == nil {
		return ErrExecDisabled
	}
	hostID = strings.TrimSpace(hostID)
	g.mu.RLock()
	enabled := g.cfg.Enabled
	execEnabled := g.cfg.Exec.Enabled
	rule, ok := g.cfg.HostRule(hostID)
	g.mu.RUnlock()
	if !enabled || !execEnabled {
		return ErrExecDisabled
	}
	if hostID == "" || !ok || rule.Permission != config.PolicyHostPermExec {
		return ErrHostNotAllowed
	}
	return nil
}

// CheckCommand evaluates a shell command and returns nil only when it may run
// without confirmation. Dangerous commands return ErrDangerousCommand (block
// mode) or ErrCommandNeedsConfirmation (confirm mode).
func (g *Guard) CheckCommand(hostID, rawCommand string) error {
	verdict, err := g.EvaluateCommand(hostID, rawCommand)
	if err != nil {
		return err
	}
	if verdict.NeedsConfirmation {
		return ErrCommandNeedsConfirm
	}
	if !verdict.Allowed {
		return ErrCommandNotAllowed
	}
	return nil
}

// EvaluateCommand evaluates a shell command and returns a structured verdict.
// Hard denials return a non-nil error; a confirmation-required dangerous
// command returns a nil error with Verdict.NeedsConfirmation set.
func (g *Guard) EvaluateCommand(hostID, rawCommand string) (CommandVerdict, error) {
	if g == nil {
		return CommandVerdict{Category: "exec_disabled", Reason: ErrExecDisabled.Error()}, ErrExecDisabled
	}
	if err := g.CheckExecHost(hostID); err != nil {
		category := "host_not_allowed"
		if err == ErrExecDisabled {
			category = "exec_disabled"
		}
		return CommandVerdict{Category: category, Reason: err.Error()}, err
	}
	command := strings.TrimSpace(rawCommand)
	if command == "" || strings.ContainsRune(command, 0) {
		return CommandVerdict{Category: "invalid_command", Reason: ErrInvalidCommand.Error()}, ErrInvalidCommand
	}

	g.mu.RLock()
	execCfg := g.cfg.Exec
	execCfg.AllowedCommands = append([]string(nil), execCfg.AllowedCommands...)
	execCfg.DeniedPatterns = append([]string(nil), execCfg.DeniedPatterns...)
	goos := g.goos
	g.mu.RUnlock()

	analysis := analyzeShellCommand(command, execCfg, goos, 0)
	if analysis.err != nil {
		return CommandVerdict{
			Category: analysis.category,
			Reason:   analysis.reason,
		}, analysis.err
	}
	if analysis.dangerous {
		if execCfg.DangerousMode == config.ExecDangerousConfirm {
			return CommandVerdict{
				NeedsConfirmation: true,
				Category:          analysis.category,
				Reason:            analysis.reason,
			}, nil
		}
		return CommandVerdict{
			Category: analysis.category,
			Reason:   analysis.reason,
		}, ErrDangerousCommand
	}
	return CommandVerdict{Allowed: true}, nil
}

type commandAnalysis struct {
	dangerous bool
	category  string
	reason    string
	err       error
}

const maxCommandParseDepth = 4

func analyzeShellCommand(command string, execCfg config.ExecConfig, goos string, depth int) commandAnalysis {
	if depth > maxCommandParseDepth {
		return commandAnalysis{category: "invalid_command", reason: "command nesting is too deep", err: ErrInvalidCommand}
	}
	segments := splitShellSegments(command)
	if len(segments) == 0 {
		return commandAnalysis{category: "invalid_command", reason: ErrInvalidCommand.Error(), err: ErrInvalidCommand}
	}
	var danger commandAnalysis
	foundCommand := false
	for _, segment := range segments {
		fields, ok := shellFields(segment)
		if !ok {
			return commandAnalysis{category: "invalid_command", reason: "unterminated quote or escape", err: ErrInvalidCommand}
		}
		fields = stripEnvAssignments(fields)
		if len(fields) == 0 {
			continue
		}
		foundCommand = true
		executable := fields[0]
		base := commandBase(executable)
		args := fields[1:]

		if matched, pattern := matchDeniedPattern(execCfg.DeniedPatterns, base, executable, segment); matched {
			return commandAnalysis{
				category: "custom_denied",
				reason:   fmt.Sprintf("command matches denied pattern %q", pattern),
				err:      ErrCommandNotAllowed,
			}
		}
		if len(execCfg.AllowedCommands) > 0 && !matchesAllowedCommand(execCfg.AllowedCommands, base, executable, goos) {
			return commandAnalysis{
				category: "command_not_allowed",
				reason:   fmt.Sprintf("command %q is not in the allowlist", base),
				err:      ErrCommandNotAllowed,
			}
		}

		if category, reason := classifyDangerousCommand(base, args, segment, goos); category != "" {
			if !danger.dangerous {
				danger = commandAnalysis{dangerous: true, category: category, reason: reason}
			}
		}

		if nested, ok := nestedShellCommand(base, args); ok {
			nestedResult := analyzeShellCommand(nested, execCfg, goos, depth+1)
			if nestedResult.err != nil {
				return nestedResult
			}
			if nestedResult.dangerous && !danger.dangerous {
				danger = nestedResult
			}
		}
	}
	if !foundCommand {
		return commandAnalysis{category: "invalid_command", reason: ErrInvalidCommand.Error(), err: ErrInvalidCommand}
	}
	if danger.dangerous {
		return danger
	}
	return commandAnalysis{}
}

func commandBase(executable string) string {
	name := strings.ReplaceAll(strings.TrimSpace(executable), "\\", "/")
	if idx := strings.LastIndexByte(name, '/'); idx >= 0 {
		name = name[idx+1:]
	}
	return strings.ToLower(name)
}

func matchesAllowedCommand(patterns []string, base, executable, goos string) bool {
	candidates := []string{base, executable}
	if goos == "windows" {
		lowered := make([]string, len(candidates))
		for i, c := range candidates {
			lowered[i] = strings.ToLower(c)
		}
		candidates = lowered
	}
	for _, rawPattern := range patterns {
		pattern := strings.TrimSpace(rawPattern)
		if pattern == "" {
			continue
		}
		if goos == "windows" {
			pattern = strings.ToLower(pattern)
		}
		for _, candidate := range candidates {
			if ok, err := path.Match(pattern, candidate); err == nil && ok {
				return true
			}
		}
	}
	return false
}

func matchDeniedPattern(patterns []string, base, executable, segment string) (bool, string) {
	for _, rawPattern := range patterns {
		pattern := strings.TrimSpace(rawPattern)
		if pattern == "" {
			continue
		}
		for _, candidate := range []string{base, executable, strings.TrimSpace(segment)} {
			if matchCommandGlob(pattern, candidate) {
				return true, pattern
			}
		}
	}
	return false, ""
}

// matchCommandGlob matches a shell-style pattern where '*' also spans path
// separators (commands often contain URLs or filesystem paths). Character
// classes supported by path.Match are honored as a fallback.
func matchCommandGlob(pattern, candidate string) bool {
	if ok, err := path.Match(pattern, candidate); err == nil && ok {
		return true
	}
	return wildcardMatch(pattern, candidate)
}

// wildcardMatch matches '*' against any run of characters and '?' against one
// rune. It is used for whole-command patterns that may contain '/' or spaces.
func wildcardMatch(pattern, candidate string) bool {
	p := []rune(pattern)
	s := []rune(candidate)
	pi, si := 0, 0
	star, mark := -1, 0
	for si < len(s) {
		if pi < len(p) && (p[pi] == '?' || p[pi] == s[si]) {
			pi++
			si++
			continue
		}
		if pi < len(p) && p[pi] == '*' {
			star = pi
			mark = si
			pi++
			continue
		}
		if star >= 0 {
			pi = star + 1
			mark++
			si = mark
			continue
		}
		return false
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

func stripEnvAssignments(fields []string) []string {
	i := 0
	for i < len(fields) && isEnvAssignment(fields[i]) {
		i++
	}
	return fields[i:]
}

func isEnvAssignment(field string) bool {
	idx := strings.IndexByte(field, '=')
	if idx <= 0 {
		return false
	}
	name := field[:idx]
	for i, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

// splitShellSegments splits a command on shell control operators outside
// quotes: ; && || | & and newlines.
func splitShellSegments(command string) []string {
	var out []string
	var b strings.Builder
	var quote byte
	flush := func() {
		if seg := strings.TrimSpace(b.String()); seg != "" {
			out = append(out, seg)
		}
		b.Reset()
	}
	escaped := false
	for i := 0; i < len(command); i++ {
		c := command[i]
		if escaped {
			b.WriteByte(c)
			escaped = false
			continue
		}
		if c == '\\' && quote != '\'' {
			b.WriteByte(c)
			escaped = true
			continue
		}
		if quote != 0 {
			b.WriteByte(c)
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			b.WriteByte(c)
			continue
		}
		switch c {
		case ';', '\n', '\r':
			flush()
		case '&':
			if i+1 < len(command) && command[i+1] == '&' {
				i++
			}
			flush()
		case '|':
			if i+1 < len(command) && command[i+1] == '|' {
				i++
			}
			flush()
		default:
			b.WriteByte(c)
		}
	}
	flush()
	return out
}

// shellFields splits one command segment into words, honoring single/double
// quotes and backslash escapes. It returns ok=false for unterminated quoting.
func shellFields(segment string) ([]string, bool) {
	var fields []string
	var b strings.Builder
	var quote byte
	escaped := false
	inWord := false
	for i := 0; i < len(segment); i++ {
		c := segment[i]
		if escaped {
			b.WriteByte(c)
			escaped = false
			inWord = true
			continue
		}
		if quote == '\'' {
			if c == '\'' {
				quote = 0
			} else {
				b.WriteByte(c)
			}
			inWord = true
			continue
		}
		if quote == '"' {
			if c == '"' {
				quote = 0
			} else if c == '\\' {
				escaped = true
			} else {
				b.WriteByte(c)
			}
			inWord = true
			continue
		}
		switch c {
		case ' ', '\t', '\r', '\n':
			if inWord {
				fields = append(fields, b.String())
				b.Reset()
				inWord = false
			}
		case '\'', '"':
			quote = c
			inWord = true
		case '\\':
			escaped = true
			inWord = true
		default:
			b.WriteByte(c)
			inWord = true
		}
	}
	if escaped || quote != 0 {
		return nil, false
	}
	if inWord {
		fields = append(fields, b.String())
	}
	return fields, true
}

func nestedShellCommand(base string, args []string) (string, bool) {
	switch base {
	case "sh", "bash", "zsh", "dash", "ksh", "fish":
		for i, arg := range args {
			if arg == "-c" || arg == "--command" {
				if i+1 < len(args) {
					return args[i+1], true
				}
			}
			if strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(arg, "c") {
				if i+1 < len(args) {
					return args[i+1], true
				}
			}
		}
	case "powershell", "pwsh":
		for i, arg := range args {
			lower := strings.ToLower(arg)
			if lower == "-command" || lower == "-c" {
				if i+1 < len(args) {
					return strings.Join(args[i+1:], " "), true
				}
			}
		}
	case "cmd":
		for i, arg := range args {
			lower := strings.ToLower(arg)
			if lower == "/c" || lower == "/k" {
				if i+1 < len(args) {
					return strings.Join(args[i+1:], " "), true
				}
			}
		}
	}
	return "", false
}

func classifyDangerousCommand(base string, args []string, segment, goos string) (string, string) {
	trimmed := strings.TrimSpace(segment)
	if strings.Contains(trimmed, ":(){") || strings.Contains(trimmed, "(){ :|:&") {
		return "fork_bomb", "fork bomb pattern is blocked"
	}
	switch {
	case base == "rm":
		if hasShortFlag(args, 'r') || hasShortFlag(args, 'R') || hasLongFlag(args, "--recursive") {
			return "destructive_delete", "recursive delete (rm -r/-rf)"
		}
	case base == "dd":
		return "raw_disk_write", "raw disk/device write (dd)"
	case base == "mkfs" || strings.HasPrefix(base, "mkfs."):
		return "filesystem_format", "filesystem formatting (mkfs)"
	case base == "wipefs" || base == "fdisk" || base == "sfdisk" || base == "parted":
		return "disk_partition", "disk partition manipulation"
	case base == "shred":
		return "destructive_delete", "secure file overwrite (shred)"
	case base == "shutdown" || base == "reboot" || base == "halt" || base == "poweroff":
		return "system_power", "system power state change"
	case base == "init" && hasAnyArg(args, "0", "6"):
		return "system_power", "system runlevel change"
	case base == "chmod" && (hasShortFlag(args, 'R') || hasLongFlag(args, "--recursive")):
		return "recursive_permission_change", "recursive chmod"
	case base == "chown" && (hasShortFlag(args, 'R') || hasLongFlag(args, "--recursive")):
		return "recursive_permission_change", "recursive chown"
	case base == "sudo" || base == "su" || base == "doas":
		return "privilege_escalation", "privilege escalation command"
	case base == "killall" || base == "pkill":
		return "process_termination", "bulk process termination"
	case base == "format" || base == "diskpart":
		return "filesystem_format", "disk formatting command"
	case base == "del" || base == "erase":
		if hasAnyArgFold(args, "/s", "/q") {
			return "destructive_delete", "recursive/quiet Windows delete"
		}
	case base == "rd" || base == "rmdir":
		if goos == "windows" && hasAnyArgFold(args, "/s", "/q") {
			return "destructive_delete", "recursive Windows directory delete"
		}
	case base == "remove-item":
		for _, arg := range args {
			lower := strings.ToLower(arg)
			if lower == "-recurse" || lower == "-r" || lower == "-force" || lower == "-rf" {
				return "destructive_delete", "PowerShell recursive/force delete"
			}
		}
	case base == "restart-computer" || base == "stop-computer":
		return "system_power", "system power state change"
	case base == "git":
		if len(args) > 0 {
			switch strings.ToLower(args[0]) {
			case "reset":
				if hasAnyArg(args[1:], "--hard") {
					return "destructive_git", "git reset --hard discards working changes"
				}
			case "clean":
				if hasShortFlag(args[1:], 'f') || hasLongFlag(args[1:], "--force") {
					return "destructive_git", "git clean -f removes untracked files"
				}
			}
		}
	}
	return "", ""
}

func hasShortFlag(args []string, flags ...byte) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if len(arg) < 2 || arg[0] != '-' || strings.HasPrefix(arg, "--") {
			continue
		}
		for i := 1; i < len(arg); i++ {
			for _, flag := range flags {
				if arg[i] == flag {
					return true
				}
			}
		}
	}
	return false
}

func hasLongFlag(args []string, flag string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == flag {
			return true
		}
	}
	return false
}

func hasAnyArg(args []string, values ...string) bool {
	for _, arg := range args {
		for _, value := range values {
			if arg == value {
				return true
			}
		}
	}
	return false
}

func hasAnyArgFold(args []string, values ...string) bool {
	for _, arg := range args {
		for _, value := range values {
			if strings.EqualFold(arg, value) {
				return true
			}
		}
	}
	return false
}
