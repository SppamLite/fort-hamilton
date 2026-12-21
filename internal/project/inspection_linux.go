package project

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"time"
)

const (
	composeProjectLabel = "io.podman.compose.project"
	inspectionTimeout   = 15 * time.Second
)

// Inspection queries a launched project's containers in the local rootless store.
type Inspection struct {
	dir, scope, podman string
	env                []string
}

// Container is a project container returned by Inspection.Containers.
type Container struct {
	Name  string
	State string

	id         string
	inspection *Inspection
}

// PrepareInspection resolves the project scope without reading compose.yaml,
// requiring .fort.json, checking for a Compose provider, or running Podman.
func PrepareInspection(local Project) (*Inspection, error) {
	if local.Compose.Status != FileRegular || !filepath.IsAbs(local.Compose.Path) {
		return nil, errors.New("inspection needs a regular compose.yaml in the current directory")
	}
	if !filepath.IsAbs(local.Podman) {
		return nil, errors.New("inspection needs Podman on an absolute PATH entry")
	}
	path, scope, err := resolveComposeScope(local.Compose.Path)
	if err != nil {
		return nil, err
	}
	if inspectFile(path, false).Status != FileRegular {
		return nil, errors.New("the Compose file must be regular")
	}
	env, _ := localPodmanEnv()
	return &Inspection{dir: filepath.Dir(path), scope: scope, podman: local.Podman, env: env}, nil
}

// Name is the Compose project name used at launch.
func (p *Inspection) Name() string { return p.scope }

type containerRow struct {
	ID      string
	Names   []string
	State   string
	Labels  map[string]string
	IsInfra bool
}

// Containers lists this project's service containers, including stopped ones.
func (p *Inspection) Containers(ctx context.Context) ([]Container, error) {
	ctx, cancel := context.WithTimeout(ctx, inspectionTimeout)
	defer cancel()
	if err := checkRootlessStore(ctx, p.podman, p.dir, p.env, "inspection"); err != nil {
		return nil, err
	}
	out, err := localPodmanCommand(ctx, p.podman, p.dir, p.env, "ps", "--all", "--filter",
		"label="+composeProjectLabel+"="+p.scope, "--format", "json").Output()
	if err != nil {
		return nil, preflightError(ctx, "could not list project containers")
	}
	var rows []containerRow
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, errors.New("could not decode the Podman container list")
	}
	containers := make([]Container, 0, len(rows))
	for _, row := range rows {
		if row.IsInfra || row.Labels[composeProjectLabel] != p.scope || !fullContainerID(row.ID) ||
			len(row.Names) == 0 || row.Names[0] == "" {
			continue
		}
		containers = append(containers, Container{Name: row.Names[0], State: row.State, id: row.ID, inspection: p})
	}
	slices.SortStableFunc(containers, func(a, b Container) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.id, b.id))
	})
	return containers, nil
}

// Logs writes the last 100 log lines of a container from this inspection and,
// if follow is set, streams new lines until Podman exits or ctx is canceled.
func (p *Inspection) Logs(ctx context.Context, selected Container, follow bool, stdout io.Writer) error {
	if selected.inspection != p || !fullContainerID(selected.id) {
		return errors.New("select a container from this project's list")
	}
	check, cancel := context.WithTimeout(ctx, inspectionTimeout)
	err := checkRootlessStore(check, p.podman, p.dir, p.env, "inspection")
	cancel()
	if err != nil {
		return err
	}

	args := []string{"logs", "--tail", "100"}
	if follow {
		args = append(args, "--follow")
	}
	cmd := localPodmanCommand(ctx, p.podman, p.dir, p.env, append(args, selected.id)...)
	if stdout != nil {
		// Podman mixes application stderr with its own diagnostics. Forward both
		// streams without guessing which lines to drop; returned errors omit diagnostics.
		// A shared comparable writer lets os/exec merge the streams into one pipe.
		output := &struct{ io.Writer }{stdout}
		cmd.Stdout, cmd.Stderr = output, output
	}
	if err := cmd.Run(); err != nil {
		return preflightError(ctx, "could not read project container logs")
	}
	return nil
}

func fullContainerID(id string) bool {
	if len(id) != 64 {
		return false
	}
	for i := range len(id) {
		c := id[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
