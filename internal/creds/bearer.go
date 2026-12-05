package creds

import (
	"context"
	"errors"
	"time"

	"github.com/DispraLabs/dispra-cli/internal/api"
)

const refreshWindow = 60 * time.Second

// Tokens is the server's token payload (login and refresh).
type Tokens struct {
	AccessToken  string         `json:"access_token"`
	RefreshToken string         `json:"refresh_token"`
	ExpiresAt    time.Time      `json:"expires_at"`
	User         map[string]any `json:"user"`
	Workspace    map[string]any `json:"workspace"`
}

// Credential turns tokens into the stored form; the org is the workspace id.
func (t Tokens) Credential() Credential {
	org, _ := t.Workspace["id"].(string)
	return Credential{RefreshToken: t.RefreshToken, AccessToken: t.AccessToken, AccessExpiresAt: t.ExpiresAt, OrgID: org}
}

func fresh(c Credential) bool {
	return c.AccessToken != "" && time.Until(c.AccessExpiresAt) > refreshWindow
}

// locker is implemented by the file-backed store; other stores need no lock.
type locker interface {
	Lock(ctx context.Context) (func(), error)
}

// Bearer returns a usable access token: the cached one if it has more than
// 60 s left, else a refreshed one. ErrLoginRequired when there is no
// credential or the refresh token is rejected.
func Bearer(ctx context.Context, s Store, c api.Client) (string, error) {
	cr, err := s.Load(api.Origin(c.BaseURL))
	if errors.Is(err, ErrNotFound) {
		return "", ErrLoginRequired
	}
	if err != nil {
		return "", err
	}
	if fresh(cr) {
		return cr.AccessToken, nil
	}
	return Refresh(ctx, s, c, cr.AccessToken)
}

// Refresh replaces a rejected access token (pass "" if none). Under the lock
// it reloads the credential first: if another process already refreshed, that
// token is returned and the server is not called. A 401 on the refresh deletes
// the credential and returns ErrLoginRequired.
func Refresh(ctx context.Context, s Store, c api.Client, rejected string) (string, error) {
	origin := api.Origin(c.BaseURL)
	if l, ok := s.(locker); ok {
		unlock, err := l.Lock(ctx)
		if err != nil {
			return "", err
		}
		defer unlock()
	}
	cr, err := s.Load(origin)
	if errors.Is(err, ErrNotFound) {
		return "", ErrLoginRequired
	}
	if err != nil {
		return "", err
	}
	if fresh(cr) && cr.AccessToken != rejected {
		return cr.AccessToken, nil
	}
	var t Tokens
	err = c.Do(ctx, "POST", "/v1/auth/refresh", map[string]string{"refresh_token": cr.RefreshToken}, &t, "")
	var ae *api.Error
	if errors.As(err, &ae) && ae.Status == 401 {
		if derr := s.Delete(origin); derr != nil {
			return "", derr
		}
		return "", ErrLoginRequired
	}
	if err != nil {
		return "", err
	}
	nc := t.Credential()
	if nc.OrgID == "" {
		nc.OrgID = cr.OrgID
	}
	if err := s.Save(origin, nc); err != nil {
		return "", err
	}
	return nc.AccessToken, nil
}
