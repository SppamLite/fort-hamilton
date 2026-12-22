package packages

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"strings"
)

func compareGzip(artifact string, data []byte, want map[string][]byte) error {
	var size int64
	for _, contents := range want {
		size += int64(len(contents))
	}
	return readGzip(artifact, data, size, func(stream io.Reader) error {
		return compareTar(artifact, stream, want)
	})
}

func readGzip(artifact string, data []byte, size int64, inspect func(io.Reader) error) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%s: %w", artifact, err)
	}
	defer func() { _ = gz.Close() }()
	// Allow a MiB for tar headers, directories and padding beyond the expected files.
	stream := &io.LimitedReader{R: gz, N: size + 1<<20}
	if err := inspect(stream); err != nil {
		return err
	}
	// tar stops at its end marker before gzip checks the trailer.
	if _, err := io.Copy(io.Discard, stream); err != nil {
		return fmt.Errorf("%s: %w", artifact, err)
	}
	if stream.N == 0 {
		return fmt.Errorf("%s: oversized tar stream", artifact)
	}
	return nil
}

// Never extract package paths onto disk or stop at the first matching entry.
func compareTar(artifact string, stream io.Reader, want map[string][]byte) error {
	tr := tar.NewReader(stream)
	seen := make(map[string]bool)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("%s: %w", artifact, err)
		}
		name := strings.TrimPrefix(header.Name, "./")
		expected, required := want[name]
		if !required {
			continue
		}
		if seen[name] {
			return fmt.Errorf("%s: duplicate %s", artifact, name)
		}
		seen[name] = true
		if header.Typeflag != tar.TypeReg || header.Size != int64(len(expected)) {
			return fmt.Errorf("%s: wrong type or size for %s", artifact, name)
		}
		if (name == "fort" || name == "usr/bin/fort") && header.Mode != 0o755 {
			return fmt.Errorf("%s: expected mode 0755 for %s, got %04o", artifact, name, header.Mode)
		}
		// Portable archives retain the builder's identity. Native packages install as root.
		if name == "usr/bin/fort" && (header.Uid != 0 || header.Gid != 0 ||
			(header.Uname != "" && header.Uname != "root") || (header.Gname != "" && header.Gname != "root")) {
			return fmt.Errorf("%s: expected root:root ownership for %s", artifact, name)
		}
		actual, err := io.ReadAll(tr)
		if err != nil {
			return fmt.Errorf("%s: %s: %w", artifact, name, err)
		}
		if !bytes.Equal(actual, expected) {
			return fmt.Errorf("%s: %s differs from the original build", artifact, name)
		}
	}

	for name := range want {
		if !seen[name] {
			return fmt.Errorf("%s: missing %s", artifact, name)
		}
	}
	return nil
}
