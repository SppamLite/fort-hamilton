package packages

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"strings"
)

func checkControl(deb string, data []byte, version string) error {
	err := readGzip(deb, data, 0, func(stream io.Reader) error {
		tr := tar.NewReader(stream)
		var control []byte
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return err
			}
			if strings.TrimPrefix(h.Name, "./") != "control" {
				continue
			}
			if control != nil || h.Typeflag != tar.TypeReg {
				return errors.New("expected one regular control file")
			}
			control, err = io.ReadAll(tr)
			if err != nil {
				return err
			}
		}
		if len(control) == 0 {
			return errors.New("missing or empty control file")
		}
		return checkFields(string(control), version)
	})
	if err != nil {
		return fmt.Errorf("%s: control.tar.gz: %w", deb, err)
	}
	return nil
}

func checkFields(control, version string) error {
	// nFPM emits one stanza with single-line fields. A continuation could
	// change the meaning of a relationship such as Conflicts.
	fields := make(map[string]string)
	for line := range strings.SplitSeq(strings.TrimSuffix(control, "\n"), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || key == "" || strings.ContainsAny(key, " \t") {
			return fmt.Errorf("invalid control line %q", line)
		}
		key = strings.ToLower(key)
		if _, found := fields[key]; found {
			return fmt.Errorf("duplicate control field %s", key)
		}
		fields[key] = strings.TrimSpace(value)
	}
	for key, want := range map[string]string{
		"Package":      "fort-hamilton",
		"Version":      version,
		"Architecture": "amd64",
		"Section":      "utils",
		"Priority":     "optional",
		"Maintainer":   "SppamLite <116047754+SppamLite@users.noreply.github.com>",
		"Homepage":     "https://github.com/SppamLite/fort-hamilton",
		"Description":  "Local terminal editor for encrypted environments and launcher for rootless Podman applications",
		"Conflicts":    "fort-validator",
		"Replaces":     "",
	} {
		if got := fields[strings.ToLower(key)]; got != want {
			return fmt.Errorf("expected %s: %q, got %q", key, want, got)
		}
	}
	return nil
}
