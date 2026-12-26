package shell

import "testing"

func TestQuotesKeepBackslashesAndSingleQuotes(t *testing.T) {
	cases := []struct{ in, posix, fish string }{
		{`/home/a b`, `'/home/a b'`, `'/home/a b'`},
		{`/it's`, `'/it'\''s'`, `'/it\'s'`},
		// In fish a backslash before a quote or a backslash still escapes it,
		// so a path ending in one would otherwise leave the quote open.
		{`/odd\`, `'/odd\'`, `'/odd\\'`},
		{`/a\'b`, `'/a\'\''b'`, `'/a\\\'b'`},
	}
	for _, c := range cases {
		if got := quotePOSIX(c.in); got != c.posix {
			t.Errorf("quotePOSIX(%q) = %s, want %s", c.in, got, c.posix)
		}
		if got := quoteFish(c.in); got != c.fish {
			t.Errorf("quoteFish(%q) = %s, want %s", c.in, got, c.fish)
		}
	}
}
