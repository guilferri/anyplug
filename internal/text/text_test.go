package text

import "testing"

func TestTruncate(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"hello", 5, "hello"},
		{"hello", 3, "hel…"},
		{"olá mundo", 3, "olá…"},
		{"", 3, ""},
	}
	for _, c := range cases {
		if got := Truncate(c.in, c.n); got != c.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

func TestFirstLine(t *testing.T) {
	if got := FirstLine("  first\nsecond\n"); got != "first" {
		t.Errorf("FirstLine() = %q, want %q", got, "first")
	}
}

func TestSnippet(t *testing.T) {
	if got := Snippet([]byte("  {\"code\":\"err\"}  "), 300); got != `{"code":"err"}` {
		t.Errorf("Snippet() = %q", got)
	}
	if got := Snippet([]byte("abcdef"), 3); got != "abc…" {
		t.Errorf("Snippet() = %q, want %q", got, "abc…")
	}
}
