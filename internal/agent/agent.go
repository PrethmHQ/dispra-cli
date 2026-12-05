// Package agent decides whether the CLI runs in agent mode (never prompts,
// never waits on a long poll).
package agent

// Detect reports agent mode and a name for the User-Agent ("none" when off).
func Detect(getenv func(string) string, stdinTTY bool) (on bool, name string) {
	switch {
	case getenv("CLAUDECODE") == "1":
		return true, "claude-code"
	case getenv("DCLOUD_AGENT") == "1", getenv("DISPRA_AGENT") == "1", !stdinTTY:
		return true, "none"
	}
	return false, "none"
}
