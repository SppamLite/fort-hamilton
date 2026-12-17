package identity

import (
	"strings"
	"testing"
)

func TestValidateName(t *testing.T) {
	for _, name := range []string{"a", "Z", "0", "-", "_", ".hidden", "v1.2_3-test", strings.Repeat("a", 128)} {
		if err := ValidateName(name); err != nil {
			t.Errorf("rejected valid name %q: %v", name, err)
		}
	}
	for _, name := range []string{"", ".", "..", "../key", "AGE-SECRET-KEY-", "a/b", `a\b`, "a b", "a\n", "a\x00", "\x1b[31m", "a\x7f", "a\u202e", "é", "\xff", strings.Repeat("a", 129)} {
		if err := ValidateName(name); err == nil {
			t.Errorf("accepted invalid name %q", name)
		}
	}
}

func TestDefaultName(t *testing.T) {
	for path, want := range map[string]string{
		"": "", "/": "", "/tmp/invalid name": "", "/tmp/bad\x1b": "",
		"/tmp/bath-beach/": "bath-beach", "parent/App_2.0": "App_2.0",
	} {
		if got := DefaultName(path); got != want {
			t.Errorf("DefaultName(%q) = %q, want %q", path, got, want)
		}
	}
}

func FuzzValidateName(f *testing.F) {
	for _, seed := range []string{"a", ".", "..", "A_2.0-b", "../file", "\x1b[2J", "\xff", strings.Repeat("a", 128), strings.Repeat("a", 129)} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, name string) {
		const allowed = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_."
		valid := len(name) >= 1 && len(name) <= 128 && name != "." && name != ".." && strings.Trim(name, allowed) == "" && !strings.Contains(strings.ToUpper(name), "AGE-SECRET-KEY-")
		if (ValidateName(name) == nil) != valid {
			t.Fatal("key name validation disagrees with the allowed alphabet or length")
		}
	})
}
