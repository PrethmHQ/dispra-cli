package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/DispraLabs/dispra-cli/internal/api"
	"github.com/DispraLabs/dispra-cli/internal/creds"
	"github.com/DispraLabs/dispra-cli/internal/login"
	"github.com/DispraLabs/dispra-cli/internal/out"
)

// session builds the API client and credential store shared by login, whoami
// and logout. dir is <os.UserConfigDir()>/dcloud. ok is false when exit is
// the result to return.
func session(env Env) (c api.Client, s creds.Store, dir string, exit int, ok bool) {
	c, err := env.Client()
	if err != nil {
		return c, nil, "", env.P.Refuse(out.Refusal{Status: "refused", Code: "bad_api_url", Message: err.Error()}), false
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return c, nil, "", env.P.Refuse(out.Refusal{Status: "refused", Code: "no_config_dir", Message: err.Error()}), false
	}
	dir = filepath.Join(cfg, "dcloud")
	s, err = creds.Open(dir, creds.System)
	if err != nil {
		return c, nil, "", env.P.Refuse(out.Refusal{Status: "refused", Code: "store_failed", Message: err.Error()}), false
	}
	return c, s, dir, 0, true
}

func loginFlags(fs *flag.FlagSet) func(Env, []string) int {
	noBrowser := fs.Bool("no-browser", false, "print the link without opening a browser")
	wait := fs.Duration("wait", 90*time.Second, "agent mode: how long to poll a pending login")
	return func(env Env, _ []string) int { return cmdLogin(env, *noBrowser, *wait) }
}

func cmdLogin(env Env, noBrowser bool, wait time.Duration) int {
	c, s, dir, exit, ok := session(env)
	if !ok {
		return exit
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	host, _ := os.Hostname()
	return login.Run(ctx, env.P, c, s, login.Options{NoBrowser: noBrowser, DeviceName: host, ClientVersion: version,
		Agent: env.AgentMode, Wait: wait, Dir: dir})
}
