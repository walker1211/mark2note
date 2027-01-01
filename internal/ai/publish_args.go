package ai

import (
	"strconv"
	"strings"
)

// PublishGenerationArgs replaces only the configured Codex model and effort
// for XHS metadata. Never mutate the shared flags used for deck generation.
func PublishGenerationArgs(command string, args []string, model, effort string) []string {
	if !isDirectCodexCommand(command) || (model == "" && effort == "") {
		return args
	}
	override := func(setting string) bool {
		key, _, ok := strings.Cut(setting, "=")
		return ok && ((model != "" && strings.TrimSpace(key) == "model") ||
			(effort != "" && strings.TrimSpace(key) == "model_reasoning_effort"))
	}
	out := make([]string, 0, len(args)+4)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case model != "" && (arg == "--model" || arg == "-m") && i+1 < len(args):
			i++
		case model != "" && (strings.HasPrefix(arg, "--model=") || (strings.HasPrefix(arg, "-m") && len(arg) > 2)):
		case (arg == "-c" || arg == "--config") && i+1 < len(args):
			i++
			if !override(args[i]) {
				out = append(out, arg, args[i])
			}
		case strings.HasPrefix(arg, "--config=") && override(strings.TrimPrefix(arg, "--config=")):
		case strings.HasPrefix(arg, "-c") && override(strings.TrimPrefix(strings.TrimPrefix(arg, "-c"), "=")):
		default:
			out = append(out, arg)
		}
	}
	if model != "" {
		out = append(out, "--model", model)
	}
	if effort != "" {
		out = append(out, "-c", "model_reasoning_effort="+strconv.Quote(effort))
	}
	return out
}
