// Package release verifies the original Debian build before Cloudsmith promotion.
package release

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	finalTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	commitID = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func packageName(tag, channel, aptDeb string) (string, error) {
	if channel != "stable" {
		return "", errors.New("invalid CHANNEL: Cloudsmith has one stable repository. Omit CHANNEL or set it to stable")
	}
	if !finalTag.MatchString(tag) {
		return "", errors.New("set VERSION to a final release tag (vX.Y.Z). Release candidates stay on GitHub")
	}
	if aptDeb != "" {
		return "", errors.New("release verification downloads the published package. Do not set APT_DEB")
	}
	return "fort-hamilton_" + tag[1:] + "_amd64.deb", nil
}

// Only an explicit confirmation argument can request publication. An empty
// confirmation is a mistake, not a request for a preview.
func authorize(tag string, confirm *string, ci bool) error {
	if confirm == nil {
		return nil
	}
	if *confirm != tag {
		return errors.New("CONFIRM must exactly match VERSION to publish")
	}
	if ci {
		return errors.New("publication to Cloudsmith is local only, not available in CI")
	}
	return nil
}

func checkRelease(data []byte, tag, asset string) error {
	// Use the raw API fields. Missing or null flags must not decode as false.
	var r struct {
		Tag        string    `json:"tag_name"`
		Published  time.Time `json:"published_at"`
		Immutable  *bool     `json:"immutable"`
		Draft      *bool     `json:"draft"`
		Prerelease *bool     `json:"prerelease"`
		Assets     []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return fmt.Errorf("invalid GitHub release metadata: %w", err)
	}
	if r.Tag != tag || r.Published.IsZero() || r.Immutable == nil || !*r.Immutable ||
		r.Draft == nil || *r.Draft || r.Prerelease == nil || *r.Prerelease {
		return fmt.Errorf("expected an immutable release published as %s, not a draft or prerelease", tag)
	}
	var debs, manifests int
	for _, file := range r.Assets {
		switch {
		case file.Name == "":
			return errors.New("missing GitHub asset name")
		case file.Name == "SHA256SUMS":
			manifests++
		case file.Name == asset:
			debs++
		case strings.HasSuffix(file.Name, ".deb"):
			return fmt.Errorf("unexpected Debian asset %q", file.Name)
		}
	}
	if debs != 1 || manifests != 1 {
		return fmt.Errorf("expected exactly one %s and one SHA256SUMS on GitHub", asset)
	}
	return nil
}

func checkCommit(data []byte, local string) error {
	var remote struct {
		SHA string `json:"sha"`
	}
	if err := json.Unmarshal(data, &remote); err != nil {
		return fmt.Errorf("invalid GitHub commit metadata: %w", err)
	}
	if !commitID.MatchString(local) || remote.SHA != local {
		return fmt.Errorf("GitHub tag does not match local commit %s", local)
	}
	return nil
}

// Never use paths from the manifest to open files. Only the expected package
// needs a checksum here, but its entry must be unique and exact.
func checkManifest(data []byte, asset, digest string) error {
	count := 0
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.TrimPrefix(fields[1], "*") != asset {
			continue
		}
		if line != digest+"  "+asset {
			return fmt.Errorf("expected the exact checksum for %s in dist/SHA256SUMS", asset)
		}
		count++
	}
	if count != 1 {
		return fmt.Errorf("expected the exact checksum for %s once in dist/SHA256SUMS", asset)
	}
	return nil
}
