package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/DispraLabs/dispra-cli/internal/login"
)

func cmdLogout(env Env, _ []string) int {
	c, s, dir, exit, ok := session(env)
	if !ok {
		return exit
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return login.Logout(ctx, env.P, c, s, dir)
}
