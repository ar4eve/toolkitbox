package main

import (
	"fmt"
	"os"
	"strings"
)

const completionCommands = "audit doctor check explain catalog support-bundle history restore trust canonical skills completions demo help version"

const completionFlags = "--help --version --json --audit --health --strict --jsonl --demo --show-secrets " +
	"--doctor --check --project-dir --find-tool --registry-search --registry-install --stack-apply " +
	"--skills-outdated --sync-skills --sync-canonical --dry-run --project --tools --force " +
	"--profile-list --profile-set --profile-use --profile-delete --tool-filter --validate-canonical " +
	"--history --restore --trust --export-canonical --completions --workflow --github-latest"

func runCompletions(args []string) int {
	shell := ""
	if len(args) > 0 {
		shell = strings.ToLower(strings.TrimSpace(args[0]))
	}
	switch shell {
	case "bash":
		fmt.Printf(`_toolkitbox() {
    local cur="${COMP_WORDS[COMP_CWORD]}"
    COMPREPLY=( $(compgen -W "%s" -- "$cur") )
}
complete -F _toolkitbox toolkitbox
`, completionCommands+" "+completionFlags)
	case "zsh":
		fmt.Printf(`#compdef toolkitbox
_toolkitbox() {
    local -a words
    words=(%s)
    _values 'toolkitbox' $words
}
compdef _toolkitbox toolkitbox
`, strings.Join(strings.Fields(completionCommands+" "+completionFlags), " "))
	case "fish":
		fmt.Println("complete -c toolkitbox -f")
		for _, w := range strings.Fields(completionCommands) {
			fmt.Printf("complete -c toolkitbox -n '__fish_use_subcommand' -a '%s'\n", w)
		}
		for _, w := range strings.Fields(completionFlags) {
			name := strings.TrimPrefix(w, "--")
			fmt.Printf("complete -c toolkitbox -l '%s'\n", name)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: toolkitbox --completions bash|zsh|fish")
		return 2
	}
	return 0
}
