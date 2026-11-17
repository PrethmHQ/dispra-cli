package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestFlagsAfterSubcommand(t *testing.T) {
	for _, args := range [][]string{{"version", "--json"}, {"--json", "version"}} {
		var o, e bytes.Buffer
		if code := run(args, &o, &e); code != 0 {
			t.Fatalf("%v: exit %d", args, code)
		}
		if strings.TrimSpace(o.String()) != `{"version":"dev"}` {
			t.Errorf("%v: stdout %q", args, o.String())
		}
	}
}

func TestDevNullIsNotTTY(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if isTTY(f) {
		t.Error("/dev/null reported as terminal")
	}
}

func TestUsageErrors(t *testing.T) {
	var o, e bytes.Buffer
	if code := run([]string{"--json", "--bogus", "version"}, &o, &e); code != 1 || !strings.Contains(o.String(), `"code":"usage"`) {
		t.Errorf("code=%d out=%q", code, o.String())
	}
	if code := run([]string{"version", "-h"}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Errorf("-h exit %d", code)
	}
}
