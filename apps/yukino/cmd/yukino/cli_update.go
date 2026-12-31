package main

import (
	"fmt"
	"strings"
)

const updateUsage = "Usage: yukino update [--tag <tag>]"

const updateHelp = updateUsage + `

Update Yukino from an npm dist-tag.

Options:
  --tag <tag>  npm dist-tag to check (default: latest)
  -h, --help   Show this help

Examples:
  yukino update
  yukino update --tag=canary`

func parseUpdateArgs(args []string) (tag *string, help bool, err error) {
	for i := 0; i < len(args); i++ {
		token := args[i]
		if token == "--" && i+1 == len(args) {
			break
		}
		if token == "--help" || token == "-h" {
			return nil, true, nil
		}
		if key, value, has := strings.Cut(token, "="); key == "--tag" {
			if !has && i+1 < len(args) {
				i++
				value = args[i]
			}
			if strings.TrimSpace(value) == "" {
				return nil, false, fmt.Errorf("Option '--tag' requires a non-empty value.\n%s", updateUsage)
			}
			tag = &value
			continue
		}
		problem := fmt.Sprintf("Unexpected argument '%s'.", token)
		if strings.HasPrefix(token, "-") {
			problem = fmt.Sprintf("Unknown option '%s'.", token)
		}
		return nil, false, fmt.Errorf("%s\n%s", problem, updateUsage)
	}
	return tag, false, nil
}
