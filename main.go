// Command dispra is the Dispra Cloud CLI, built for AI agents and people.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/PrethmHQ/dispra-cli/internal/agent"
	"github.com/PrethmHQ/dispra-cli/internal/api"
	"github.com/PrethmHQ/dispra-cli/internal/out"
)

var version = "dev" // set with -ldflags "-X main.version=..."

const defaultAPI = "https://api.dispralabs.com"

// Common holds the flags every subcommand accepts, before or after its name.
type Common struct{ JSON, Yes bool }

func commonFlags(fs *flag.FlagSet) *Common {
	c := &Common{}
	fs.BoolVar(&c.JSON, "json", false, "one JSON object per line on stdout")
	fs.BoolVar(&c.Yes, "yes", false, "answer confirmations (does not turn on agent mode)")
	return c
}

// Env is what subcommands (login, whoami, ...) get to work with.
type Env struct {
	Common
	P         out.Printer
	AgentMode bool
	AgentName string
	Client    func() (api.Client, error) // built from DISPRA_API_URL, with User-Agent set
}

func stdinIsTTY() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func run(args []string, stdout, stderr io.Writer) int {
	pre := flag.NewFlagSet("dispra", flag.ContinueOnError)
	pre.SetOutput(stderr)
	pc := commonFlags(pre)
	if err := pre.Parse(args); err != nil {
		return 2
	}
	if pre.NArg() == 0 {
		fmt.Fprintln(stderr, "usage: dispra [--json] [--yes] <command>\ncommands: version")
		return 1
	}
	name, rest := pre.Arg(0), pre.Args()[1:]
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	sc := commonFlags(fs)
	if err := fs.Parse(rest); err != nil {
		return 2
	}
	env := Env{Common: Common{JSON: pc.JSON || sc.JSON, Yes: pc.Yes || sc.Yes}}
	env.P = out.Printer{JSON: env.JSON, Out: stdout, Err: stderr}
	env.AgentMode, env.AgentName = agent.Detect(os.Getenv, stdinIsTTY())
	env.Client = func() (api.Client, error) {
		base := os.Getenv("DISPRA_API_URL")
		if base == "" {
			base = defaultAPI
		}
		c, err := api.New(base)
		c.UserAgent = fmt.Sprintf("dispra-cli/%s (agent=%s; skill=none)", version, env.AgentName)
		return c, err
	}

	switch name {
	case "version":
		env.P.Result(map[string]string{"version": version})
		return 0
	}
	return env.P.Refuse(out.Refusal{Status: "refused", Code: "unknown_command", Message: "unknown command: " + name})
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
