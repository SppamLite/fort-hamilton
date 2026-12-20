package release

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type build struct {
	path   string
	digest string
	sums   []byte
}

func readRegular(path string) ([]byte, error) {
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	name := filepath.Base(path)
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, fmt.Errorf("expected a nonempty regular file: %s", path)
	}
	return dir.ReadFile(name)
}

func digest(path string) (string, error) {
	data, err := readRegular(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func original(asset string) (build, error) {
	path := filepath.Join("dist", asset)
	hash, err := digest(path)
	if err != nil {
		return build{}, fmt.Errorf("expected the original package. Do not rebuild for promotion: %w", err)
	}
	sums, err := readRegular("dist/SHA256SUMS")
	if err != nil {
		return build{}, fmt.Errorf("expected the original checksum file. Do not rebuild for promotion: %w", err)
	}
	if err := checkManifest(sums, asset, hash); err != nil {
		return build{}, err
	}
	return build{path: path, digest: hash, sums: sums}, nil
}

func (b build) recheck() error {
	sums, err := readRegular("dist/SHA256SUMS")
	if err != nil {
		return err
	}
	if !bytes.Equal(sums, b.sums) {
		return errors.New("local SHA256SUMS changed during verification")
	}
	hash, err := digest(b.path)
	if err != nil {
		return err
	}
	if hash != b.digest {
		return fmt.Errorf("local package changed during verification: %s", b.path)
	}
	return nil
}

// Verify compares the build with GitHub and optionally a separate download
// from Cloudsmith. It never runs the Cloudsmith CLI.
func Verify(ctx context.Context, cloudsmithDeb string) error {
	_, err := verify(ctx, os.Getenv("VERSION"), cloudsmithDeb)
	return err
}

func verify(ctx context.Context, tag, cloudsmithDeb string) (build, error) {
	channel, set := os.LookupEnv("CHANNEL")
	if !set {
		channel = "stable"
	}
	asset, err := packageName(tag, channel, os.Getenv("APT_DEB"))
	if err != nil {
		return build{}, err
	}
	b, err := original(asset)
	if err != nil {
		return build{}, err
	}
	commit, err := localCommit(ctx, tag)
	if err != nil {
		return build{}, err
	}
	if err := githubMetadata(ctx, tag, asset, commit); err != nil {
		return build{}, err
	}
	dir, err := os.MkdirTemp("", "fort-apt.*")
	if err != nil {
		return build{}, err
	}
	var log strings.Builder
	fmt.Fprintf(&log, "%s %s stable\nLocal: %s  %s\n", tag, commit, b.digest, asset)
	githubDeb := filepath.Join(dir, asset)
	err = download(ctx, tag, asset, dir)
	if err == nil {
		err = b.compare(dir, githubDeb, cloudsmithDeb, &log)
	}
	if err == nil {
		err = b.recheck()
	}
	if err != nil {
		// Keep only the failed public downloads and their digests for investigation.
		fmt.Fprintf(&log, "Failed: %v\n", err)
		if hash, hashErr := digest(githubDeb); hashErr == nil {
			fmt.Fprintf(&log, "GitHub SHA256 on cleanup: %s\n", hash)
		}
		logErr := os.WriteFile(filepath.Join(dir, "integrity.log"), []byte(log.String()), 0o600)
		return build{}, fmt.Errorf("treat files in %s as untrusted: %w", dir, errors.Join(err, logErr))
	}
	if err := os.RemoveAll(dir); err != nil {
		return build{}, err
	}
	fmt.Print(log.String())
	return b, nil
}

func (b build) compare(dir, githubDeb, cloudsmithDeb string, log *strings.Builder) error {
	sums, err := readRegular(filepath.Join(dir, "SHA256SUMS"))
	if err != nil {
		return err
	}
	if !bytes.Equal(b.sums, sums) {
		return errors.New("GitHub and local SHA256SUMS differ")
	}
	if err := b.comparePackage("GitHub", githubDeb, log); err != nil {
		return err
	}
	if cloudsmithDeb != "" {
		return b.comparePackage("Cloudsmith", cloudsmithDeb, log)
	}
	return nil
}

func (b build) comparePackage(source, path string, log *strings.Builder) error {
	hash, err := digest(path)
	if err != nil {
		return fmt.Errorf("%s package: %w", source, err)
	}
	fmt.Fprintf(log, "%s SHA256: %s\n", source, hash)
	if hash != b.digest {
		return fmt.Errorf("%s package SHA256 mismatch: expected %s, got %s", source, b.digest, hash)
	}
	return nil
}
