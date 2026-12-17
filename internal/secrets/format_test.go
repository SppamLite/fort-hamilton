package secrets

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestStrictFormat(t *testing.T) {
	key := testKey(t)
	data, o := fixture(t, key, Document{{"A", "v"}})
	if !bytes.HasSuffix(data, []byte("\n")) {
		t.Fatal("missing newline")
	}
	for _, tc := range [][2]string{
		{`"version": 1`, `"version": 1,"version": 1`},
		{`"version": 1`, `"version": 1.0`},
		{`"version": 1`, `"version": "1"`},
		{`"version": 1`, `"version": null`},
		{`"version": 1,`, ``},
		{`"version"`, `"Version"`},
		{`"version"`, `"\u0076ersion"`},
		{`"env"`, `"env": {}, "env"`},
		{`"env"`, `"other": {}, "env"`},
		{`"encryption"`, `"Encryption"`},
		{`"keyName"`, `"keyName":"demo", "keyName"`},
		{`"keyName"`, `"unknown":1,"keyName"`},
		{`"keyName"`, `"keyname"`},
		{`"demo"`, `"\ud800"`},
		{`"demo"`, `"../demo"`},
		{`"demo"`, `null`},
		{`"demo"`, "\"\xff\""},
		{`"A"`, `"A":"` + o.file.Env["A"] + `","A"`},
		{`"A"`, `"0A"`},
		{`"A"`, `"\u0041"`},
		{`"` + o.file.Env["A"] + `"`, `null`},
		{`"` + o.file.Env["A"] + `"`, `{}`},
		{o.file.Env["A"], `ENC[AA==]`},
		{o.file.Env["A"], `plaintext`},
		{o.file.MAC, strings.TrimSuffix(o.file.MAC, "=")},
		{o.file.MAC, strings.Repeat("A", 42) + "B="},
		{o.file.Encryption.WrappedKey, `!`},
		{o.file.Encryption.WrappedKey, base64.StdEncoding.EncodeToString(make([]byte, maxWrappedSize+1))},
		{o.file.Encryption.PublicKey, strings.ToUpper(o.file.Encryption.PublicKey)},
	} {
		bad := bytes.Replace(data, []byte(tc[0]), []byte(tc[1]), 1)
		if bytes.Equal(data, bad) {
			t.Fatalf("missing fixture field %.20s", tc[0])
		}
		if got, err := parse(bad); err == nil || got != nil {
			t.Errorf("accepted replacement %.24s", tc[1])
		}
	}
	for _, bad := range [][]byte{nil, []byte("[]"), data[:len(data)-2], append(bytes.Clone(data), []byte(` {}`)...), make([]byte, maxCiphertextSize+1)} {
		if got, err := parse(bad); err == nil || got != nil {
			t.Fatal("invalid framing")
		}
	}
	for _, env := range []ciphertexts{nil, {"A": "ENC[" + base64.StdEncoding.EncodeToString(make([]byte, maxValue+valueOverhead+1)) + "]"}} {
		if env == nil {
			env = make(ciphertexts)
			for _, row := range environment(maxEntries + 1) {
				env[row.Key] = o.file.Env["A"]
			}
		}
		e := *o.file
		e.Env = env
		bad, err := e.marshal()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parse(bad); err == nil {
			t.Fatal("oversized environment")
		}
	}
}

func FuzzDocument(f *testing.F) {
	key := testKey(f)
	data, _ := fixture(f, key, environment(2))
	f.Add(data)
	f.Add([]byte(`{"version":1,"env":null}`))
	f.Add([]byte("\xff"))
	f.Fuzz(func(t *testing.T, b []byte) {
		e, err := parse(b)
		if err != nil {
			if e != nil {
				t.Fatal("partial document")
			}
			return
		}
		canonical, err := e.marshal()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parse(canonical); err != nil {
			t.Fatal("canonical reparse")
		}
	})
}

func FuzzUnlock(f *testing.F) {
	key := testKey(f)
	data, o := fixture(f, key, environment(2))
	wrapped, _ := decode(o.file.Encryption.WrappedKey, maxWrappedSize)
	f.Add(data, wrapped)
	f.Add([]byte(`{}`), wrapped[:32])
	f.Fuzz(func(t *testing.T, b, raw []byte) {
		if len(raw) <= maxWrappedSize {
			m, err := unwrap(base64.StdEncoding.EncodeToString(raw), key)
			if (err != nil && m != nil) || (err == nil && len(m) != 32) {
				t.Fatal("partial master")
			}
			clear(m)
		}
		got, err := unlock(b, key)
		if err != nil {
			if got != nil {
				t.Fatal("partial plaintext")
			}
			return
		}
		defer got.clear()
		if got.rows.Validate() != nil {
			t.Fatal("unvalidated result")
		}
	})
}
