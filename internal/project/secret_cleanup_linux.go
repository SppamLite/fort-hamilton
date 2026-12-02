package project

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

var (
	generationPattern = regexp.MustCompile(`^[a-z2-7]{26}$`)
	secretIDPattern   = regexp.MustCompile(`^[0-9a-f]{25}$`)
)

func (p *LaunchPlan) clean(ctx context.Context, stagingFailed bool) error {
	prefix := p.scope + "-"
	filter := prefix
	if stagingFailed {
		filter += p.generation + "-"
	}
	out, err := p.command(ctx, "secret", "ls", "--noheading", "--filter", "name=^"+filter, "--format", "{{.ID}} {{.Name}}").Output()
	if err != nil {
		return ErrLaunchCleanup
	}
	var failed bool
	checked := make(map[string]bool)
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		id, name, ok := strings.Cut(line, " ")
		if !ok || !secretIDPattern.MatchString(id) || !strings.HasPrefix(name, filter) {
			failed = true
			continue
		}
		gen, index, ok := strings.Cut(strings.TrimPrefix(name, prefix), "-")
		i, indexErr := strconv.Atoi(index)
		if !ok || !generationPattern.MatchString(gen) || indexErr != nil || i < 1 || strconv.Itoa(i) != index {
			continue
		}
		if (gen == p.generation) != stagingFailed {
			continue
		}
		meta, err := p.command(ctx, "secret", "inspect", "--format", "{{json .Spec.Labels}}", id).Output()
		var labels map[string]string
		if err != nil || json.Unmarshal(meta, &labels) != nil {
			failed = true
			continue
		}
		if labels[scopeLabel] != p.scope || labels[generationLabel] != gen {
			continue
		}
		if !stagingFailed {
			if _, ok := checked[gen]; !ok {
				ids, err := p.command(ctx, "ps", "-aq", "--filter", "label="+generationLabel+"="+gen).Output()
				checked[gen] = err == nil && strings.TrimSpace(string(ids)) == ""
				failed = failed || err != nil
			}
			if !checked[gen] {
				continue
			}
		}
		if err := p.command(ctx, "secret", "rm", "--ignore", id).Run(); err != nil {
			failed = true
		}
	}
	if failed {
		return ErrLaunchCleanup
	}
	return nil
}
