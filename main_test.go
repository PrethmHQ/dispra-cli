package main

import (
	"bytes"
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
