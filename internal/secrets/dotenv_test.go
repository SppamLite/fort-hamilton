package secrets

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func TestParseDotenvAssignments(t *testing.T) {
	input := " \t# leading comment\r\n\r\n" +
		"  export\tLAST = https://user@host:8443/a?x=y#frag \t# comment\r\n" +
		"_TOKEN9=A=b==\n" +
		"EMPTY=\nEMPTY_COMMENT= \t# comment\nEMPTY_SINGLE=''\nEMPTY_DOUBLE=\"\"\n" +
		"HASH=#value\nexport = named-export\nexported=not-a-prefix\n" +
		"SINGLE=' first # second\\n $USER ${HOME} $(cmd) `cmd`   last ' # comment\n" +
		"DOUBLE=\"  ~  \"\t# α\r\n" +
		"ESCAPES=" + `"\\\"\$USER\${HOME}\$(cmd)\` + "`" + ` $/% - dollar$"` + "\n" +
		"LITERAL=raw~[a]*{b,c}$%$"
	want := Document{
		{Key: "LAST", Value: "https://user@host:8443/a?x=y#frag"},
		{Key: "_TOKEN9", Value: "A=b=="},
		{Key: "EMPTY", Value: ""},
		{Key: "EMPTY_COMMENT", Value: ""},
		{Key: "EMPTY_SINGLE", Value: ""},
		{Key: "EMPTY_DOUBLE", Value: ""},
		{Key: "HASH", Value: "#value"},
		{Key: "export", Value: "named-export"},
		{Key: "exported", Value: "not-a-prefix"},
		{Key: "SINGLE", Value: " first # second\\n $USER ${HOME} $(cmd) `cmd`   last "},
		{Key: "DOUBLE", Value: "  ~  "},
		{Key: "ESCAPES", Value: "\\\"$USER${HOME}$(cmd)` $/% - dollar$"},
		{Key: "LITERAL", Value: "raw~[a]*{b,c}$%$"},
	}
	for _, wrap := range []func(io.Reader) io.Reader{iotest.OneByteReader, iotest.DataErrReader} {
		got, err := ParseDotenv(wrap(strings.NewReader(input)))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Fatal("assignment order or values not preserved")
		}
		if err := got.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestParseDotenvLiteralDollars(t *testing.T) {
	t.Setenv("NAME", "must-not-expand")
	for _, value := range []string{
		"$scrypt$ln=17,r=8,p=1$",
		"$2b$12$abc123",
		"prefix$NAME$_$2$*$@$#$?$-$$$!",
	} {
		for _, quote := range []string{"", `"`, "'"} {
			input := "DASHBOARD_PASSWORD_HASH=" + quote + value + quote
			got, err := ParseDotenv(strings.NewReader(input))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0] != (Entry{Key: "DASHBOARD_PASSWORD_HASH", Value: value}) {
				t.Fatal("dotenv import changed a literal dollar value")
			}
		}
	}
}

func TestParseDotenvEmpty(t *testing.T) {
	for _, input := range []string{"", " \t\r\n # comment\n# no final newline", "\t"} {
		got, err := ParseDotenv(strings.NewReader(input))
		if len(got) != 0 || err != nil {
			t.Fatalf("expected empty document, got %d entries and %v", len(got), err)
		}
	}
}

func TestParseDotenvSyntaxErrors(t *testing.T) {
	for _, tc := range []struct {
		name, input, reason string
		line                int
	}{
		{"key", "# comment\r\nsecret-key=secret-value", "invalid key", 2},
		{"missing equals", "export SECRET_KEY", "expected a key=value assignment", 1},
		{"shell statement", "source secret-file", "expected a key=value assignment", 1},
		{"shell command", "SECRET_KEY=value secret-command", "unexpected text after unquoted value", 1},
		{"operators", "SECRET_KEY=secret-value;cmd", "unsupported unquoted syntax", 1},
		{"redirection", "SECRET_KEY=secret-value>file", "unsupported unquoted syntax", 1},
		{"subshell", "SECRET_KEY=(secret-value)", "unsupported unquoted syntax", 1},
		{"tilde", "SECRET_KEY=~secret-user", "unquoted tilde expansion", 1},
		{"tilde after colon", "SECRET_KEY=path:~secret-user", "unquoted tilde expansion", 1},
		{"backslash", `SECRET_KEY=secret\value`, "unsupported unquoted syntax", 1},
		{"unquoted continuation", "SECRET_KEY=secret\\\nnext", "unsupported unquoted syntax", 1},
		{"quote in token", `SECRET_KEY=secret"-value"`, "unsupported unquoted syntax", 1},
		{"concatenated quotes", `SECRET_KEY='secret'"-value"`, "unexpected text after quoted value", 1},
		{"glued comment", `SECRET_KEY="secret"#comment`, "unexpected text after quoted value", 1},
		{"unquoted backtick", "SECRET_KEY=`secret-command`", "command substitution", 1},
		{"double-quoted backtick", "SECRET_KEY=\"`secret-command`\"", "command substitution", 1},
		{"unsupported escape", `SECRET_KEY="secret\q"`, "unsupported double-quoted escape", 1},
		{"escaped backslash before dollar", `SECRET_KEY="\\${NAME}"`, "dollar expansion", 1},
		{"quoted continuation", "SECRET_KEY=\"secret\\\r\nnext\"", "continuations are not supported", 1},
		{"unterminated escape", `SECRET_KEY="secret\`, "incomplete double-quoted escape", 1},
		{"unterminated quote", "# comment\r\nSECRET_KEY='secret\ncontinues", "unterminated quoted value", 2},
		{"single multiline", "SECRET_KEY='secret\nvalue'", "unterminated quoted value", 1},
		{"double multiline", "SECRET_KEY=\"secret\r\nvalue\"", "unterminated quoted value", 1},
		{"invalid UTF-8", "GOOD=value\nSECRET_KEY='secret\xff'", "invalid UTF-8", 2},
		{"unicode", "GOOD=value\nSECRET_KEY=secret-valueα", "printable ASCII", 2},
		{"quoted tab", "SECRET_KEY='secret\tvalue'", "printable ASCII", 1},
		{"DEL", "SECRET_KEY=\"secret\x7f\"", "printable ASCII", 1},
		{"control", "SECRET_KEY=secret\x1f", "printable ASCII", 1},
		{"NUL in comment", "GOOD=value\n# secret\x00", "NUL byte", 2},
		{"NUL in value", "SECRET_KEY=secret\x00", "NUL byte", 1},
		{"bare CR", "SECRET_KEY='secret\rvalue'", "bare carriage return", 1},
		{"trailing bare CR", "SECRET_KEY=value\r", "bare carriage return", 1},
		{"no BOM stripping", "\uFEFFSECRET_KEY=secret-value", "invalid key", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkDotenvError(t, strings.NewReader(tc.input), tc.line, tc.reason)
		})
	}
	for _, escape := range "abfnrtv" {
		checkDotenvError(t, strings.NewReader(`SECRET_KEY="secret\`+string(escape)+`"`), 1, "unsupported double-quoted escape")
	}
	for _, expression := range []string{"${NAME}", "$(cmd)", "$((1+1))", "$[1+1]"} {
		for _, quote := range []string{"", `"`} {
			checkDotenvError(t, strings.NewReader("SECRET_KEY="+quote+expression+quote), 1, "dollar expansion")
		}
	}
}

func TestParseDotenvDuplicateLine(t *testing.T) {
	input := "# comment\r\nSECRET_KEY='first'\r\n# line three\n\nexport SECRET_KEY=second"
	message := checkDotenvError(t, strings.NewReader(input), 5, "duplicate key")
	if want := "dotenv line 5: duplicate key (first assigned on line 2)"; message != want {
		t.Fatalf("duplicate error = %q, want %q", message, want)
	}
}

func TestParseDotenvLimits(t *testing.T) {
	const maxKey = 255
	key := strings.Repeat("K", maxKey)
	value := strings.Repeat("x", maxValue)
	got, err := ParseDotenv(strings.NewReader(key + "='" + value + "'"))
	if err != nil || len(got) != 1 || got[0].Key != key || got[0].Value != value {
		t.Fatalf("rejected exact key or value limit: %v", err)
	}
	checkDotenvError(t, strings.NewReader(key+"X=value"), 1, "invalid key")
	checkDotenvError(t, strings.NewReader("SECRET_KEY="+value+"x"), 1, "value exceeds 1 MiB")
	checkDotenvError(t, strings.NewReader("SECRET_KEY=\""+value+`\$"`), 1, "value exceeds 1 MiB")
	checkDotenvError(t, strings.NewReader("SECRET_KEY='"+value+"x'"), 1, "value exceeds 1 MiB")

	// Escapes count toward the value limit after decoding, not before.
	got, err = ParseDotenv(strings.NewReader(`SECRET_KEY="` + strings.Repeat(`\$`, maxValue) + `"`))
	if err != nil || len(got) != 1 || got[0].Value != strings.Repeat("$", maxValue) {
		t.Fatalf("rejected exact decoded value limit: %v", err)
	}

	var input strings.Builder
	input.WriteString("# header\n\n")
	for i := range maxEntries {
		fmt.Fprintf(&input, "KEY_%d=\n", i)
	}
	got, err = ParseDotenv(strings.NewReader(input.String()))
	if err != nil || len(got) != maxEntries {
		t.Fatalf("rejected exact entry limit: %v", err)
	}
	checkDotenvError(t, strings.NewReader(input.String()+"SECRET_KEY=value"), maxEntries+3, "environment exceeds 4096 entries")
}

func TestParseDotenvRawLimit(t *testing.T) {
	const prefix = "SECRET_KEY=value\r\n#"
	raw := prefix + strings.Repeat("x", maxDotenvSize-len(prefix))
	got, err := ParseDotenv(strings.NewReader(raw))
	if err != nil || len(got) != 1 {
		t.Fatalf("rejected exact input limit: %v", err)
	}
	remaining := strings.NewReader("xx")
	checkDotenvError(t, io.MultiReader(strings.NewReader(raw), remaining), 2, "input exceeds 8 MiB")
	if remaining.Len() != 1 {
		t.Fatal("read more than the one-byte limit probe")
	}
}

func TestParseDotenvReadErrorRedaction(t *testing.T) {
	cause := errors.New("sensitive-reader-detail")
	for _, input := range []string{"FIRST=value\nSECRET_KEY=secret-value", "FIRST=value\nSECRET_KEY='secret-value'"} {
		reader := io.MultiReader(strings.NewReader(input), iotest.ErrReader(cause))
		message := checkDotenvError(t, reader, 2, "could not read input")
		if message != "dotenv line 2: could not read input" {
			t.Fatal("reader error was exposed")
		}
	}
}

func checkDotenvError(t *testing.T, input io.Reader, line int, reason string) string {
	t.Helper()
	got, err := ParseDotenv(input)
	if got != nil || err == nil {
		t.Fatal("expected a redacted error and no partial document")
	}
	if errors.Unwrap(err) != nil {
		t.Fatal("error exposed an underlying cause")
	}
	message := err.Error()
	for _, marker := range []string{"SECRET_KEY", "secret-key", "secret-value", "sensitive-reader-detail"} {
		if strings.Contains(message, marker) {
			t.Fatal("error contained sensitive input")
		}
	}
	if !strings.HasPrefix(message, fmt.Sprintf("dotenv line %d: ", line)) || !strings.Contains(message, reason) {
		t.Fatalf("expected %q on line %d, got %q", reason, line, message)
	}
	return message
}
