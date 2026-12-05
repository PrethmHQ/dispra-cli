package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/DispraLabs/dispra-cli/internal/login"
)

func cmdWhoami(env Env, _ []string) int {
	c, s, _, exit, ok := session(env)
	if !ok {
		return exit
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return login.Whoami(ctx, env.P, c, s)
}
