package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientRefusesInsecureURL(t *testing.T) {
	if _, err := New("http://api.example.com"); err == nil {
		t.Error("http remote allowed")
	}
	for _, u := range []string{"http://localhost:8080", "http://127.0.0.1:1", "http://[::1]:1", "https://api.example.com"} {
		if _, err := New(u); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
}

func TestOriginNormalised(t *testing.T) {
	if got := Origin("https://API.dispralabs.com/v1"); got != "https://api.dispralabs.com" {
		t.Error(got)
	}
}

func TestClientSendsUserAgent(t *testing.T) {
	var ua, auth string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua, auth = r.UserAgent(), r.Header.Get("Authorization")
		w.Write([]byte(`{"data":{"n":7}}`))
	}))
	defer s.Close()
	c, _ := New(s.URL)
	c.UserAgent = "dispra-cli/dev (agent=none; skill=none)"
	var out struct{ N int }
	if err := c.Do(context.Background(), "GET", "/x", nil, &out, "tok"); err != nil {
		t.Fatal(err)
	}
	if ua != c.UserAgent || auth != "Bearer tok" || out.N != 7 {
		t.Errorf("ua=%q auth=%q out=%v", ua, auth, out)
	}
}

func TestClientParsesErrorEnvelope(t *testing.T) {
	cases := []struct {
		name, body, code, msg string
		status                int
		retry                 time.Duration
	}{
		{"object", `{"error":{"code":"rate_limited","message":"slow","request_id":"r"}}`, "rate_limited", "slow", 429, 3 * time.Second},
		{"string", `{"error":"authorization_pending"}`, "authorization_pending", "", 400, 0},
	}
	for _, c := range cases {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if c.retry > 0 {
				w.Header().Set("Retry-After", "3")
			}
			w.WriteHeader(c.status)
			w.Write([]byte(c.body))
		}))
		cl, _ := New(s.URL)
		err := cl.Do(context.Background(), "POST", "/x", map[string]string{"a": "b"}, nil, "")
		s.Close()
		var e *Error
		if !errors.As(err, &e) || e.Status != c.status || e.Code != c.code || e.Message != c.msg || e.RetryAfter != c.retry {
			t.Errorf("%s: %#v", c.name, err)
		}
	}
}

func TestClientDoesNotFollowRedirect(t *testing.T) {
	seen := make(chan struct{}, 1)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen <- struct{}{} }))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer source.Close()
	c, _ := New(source.URL)
	err := c.Do(context.Background(), "POST", "/", map[string]string{"refresh_token": "secret"}, nil, "token")
	var e *Error
	if !errors.As(err, &e) || e.Status != http.StatusTemporaryRedirect {
		t.Fatalf("got %v", err)
	}
	select {
	case <-seen:
		t.Fatal("redirect reached target")
	default:
	}
}
