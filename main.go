// Command dispra is the Dispra Cloud CLI, built for AI agents and people.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/term"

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

// isTTY: /dev/null is a character device but not a terminal, so use x/term.
func isTTY(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }

func stdinIsTTY() bool {
	return isTTY(os.Stdin)
}

func run(args []string, stdout, stderr io.Writer) int {
	pre := flag.NewFlagSet("dispra", flag.ContinueOnError)
	pre.SetOutput(stderr)
	pc := commonFlags(pre)
	if err := pre.Parse(args); err != nil {
		return parseFail(err, args, stdout, stderr)
	}
	if pre.NArg() == 0 {
		fmt.Fprintln(stderr, "usage: dispra [--json] [--yes] <command>\ncommands: login, whoami, logout, version")
		return 1
	}
	name, rest := pre.Arg(0), pre.Args()[1:]
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	sc := commonFlags(fs)
	var noBrowser bool
	wait := 90 * time.Second
	if name == "login" {
		fs.BoolVar(&noBrowser, "no-browser", false, "print the link without opening a browser")
		fs.DurationVar(&wait, "wait", wait, "agent mode: how long to poll a pending login")
	}
	if err := fs.Parse(rest); err != nil {
		return parseFail(err, append(append([]string{}, args...), rest...), stdout, stderr)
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
	case "login":
		return cmdLogin(env, noBrowser, wait)
	case "whoami":
		return cmdWhoami(env)
	case "logout":
		return cmdLogout(env)
	}
	return env.P.Refuse(out.Refusal{Status: "refused", Code: "unknown_command", Message: "unknown command: " + name})
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// parseFail: -h exits 0; any other flag error exits 1 (a JSON "usage" refusal with --json).
func parseFail(err error, args []string, stdout, stderr io.Writer) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	json := false
	for _, a := range args {
		if a == "--json" || a == "-json" {
			json = true
		}
	}
	p := out.Printer{JSON: json, Out: stdout, Err: stderr}
	return p.Refuse(out.Refusal{Status: "refused", Code: "usage", Message: err.Error()})
}
