package agent

import "testing"

func TestDetect(t *testing.T) {
	env := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }
	cases := []struct {
		name string
		env  map[string]string
		tty  bool
		on   bool
		who  string
	}{
		{"claudecode", map[string]string{"CLAUDECODE": "1"}, true, true, "claude-code"},
		{"dispra", map[string]string{"DISPRA_AGENT": "1"}, true, true, "unknown"},
		{"no tty", nil, false, true, "unknown"},
		{"human", nil, true, false, "none"},
		{"yes alone", map[string]string{"DISPRA_YES": "1"}, true, false, "none"},
	}
	for _, c := range cases {
		on, who := Detect(env(c.env), c.tty)
		if on != c.on || who != c.who {
			t.Errorf("%s: got %v %q want %v %q", c.name, on, who, c.on, c.who)
		}
	}
}
