// Package api is the HTTP client for prethm-api. Success is {"data": ...};
// errors are {"error": {"code","message",...}} or, on the device poll
// endpoint, {"error": "authorization_pending"} (a plain string).
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	BaseURL   string
	UserAgent string
	HTTP      *http.Client
}

type Error struct {
	Status     int
	Code       string
	Message    string
	RetryAfter time.Duration
	Data       json.RawMessage // the "data" an error carries too (a stale plan's new plan, what an apply did before it failed)
}

func (e *Error) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("api error %d: %s", e.Status, e.Code)
	}
	return fmt.Sprintf("api error %d: %s: %s", e.Status, e.Code, e.Message)
}

// New refuses a non-https base unless the host is loopback.
func New(base string) (Client, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return Client{}, fmt.Errorf("invalid API URL %q", base)
	}
	if u.Scheme != "https" {
		h := u.Hostname()
		if u.Scheme != "http" || (h != "localhost" && !net.ParseIP(h).IsLoopback()) {
			return Client{}, fmt.Errorf("API URL must be https (http only for localhost): %q", base)
		}
	}
	return Client{BaseURL: strings.TrimRight(base, "/"), HTTP: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// Origin is scheme://lowercased-host, no path.
func Origin(base string) string {
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + strings.ToLower(u.Host)
}

// Do sends body as JSON (if non-nil), decodes the "data" payload into out (if
// non-nil), and returns *Error for non-2xx. bearer may be empty.
func (c Client) Do(ctx context.Context, method, path string, body, out any, bearer string) error {
	return c.DoHeader(ctx, method, path, body, out, bearer, nil)
}

// DoHeader is Do with extra request headers (Idempotency-Key).
func (c Client) DoHeader(ctx context.Context, method, path string, body, out any, bearer string, header http.Header) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return ErrorFrom(resp, raw)
	}
	if out == nil {
		return nil
	}
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return json.Unmarshal(env.Data, out)
}

// ErrorFrom reads an error answer: {"error": {"code","message"}, "data"?} or, on the device poll, {"error": "code"}.
func ErrorFrom(resp *http.Response, raw []byte) *Error {
	e := &Error{Status: resp.StatusCode}
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
		e.RetryAfter = time.Duration(s) * time.Second
	}
	var env struct {
		Error json.RawMessage `json:"error"`
		Data  json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &env) == nil && len(env.Error) > 0 {
		e.Data = env.Data
		var s string
		var obj struct{ Code, Message string }
		if json.Unmarshal(env.Error, &s) == nil {
			e.Code = s
		} else if json.Unmarshal(env.Error, &obj) == nil {
			e.Code, e.Message = obj.Code, obj.Message
		}
	}
	return e
}
