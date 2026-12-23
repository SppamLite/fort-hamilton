package project

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"go.yaml.in/yaml/v4"
)

const (
	workingDirLabel    = "com.docker.compose.project.working_dir"
	dockerProjectLabel = "com.docker.compose.project"
	podmanServiceLabel = "io.podman.compose.service"
	replicaLabel       = "com.docker.compose.container-number"
	// Bound expansion of a small Compose document into individual names.
	maxContainers = 4096
)

type replica struct {
	service string
	number  string
}

func (cfg *composeConfig) planReplicas(name string, service *yaml.Node) error {
	if field(service, "name") != nil {
		return errors.New("use container_name instead of name")
	}
	deploy := field(service, "deploy")
	if deploy != nil && deploy.Kind != yaml.MappingNode {
		return errors.New("deploy must be a mapping")
	}
	if mode := field(deploy, "mode"); mode != nil && text(mode) != "replicated" {
		return errors.New("only replicated services are supported")
	}
	scale, replicas := field(service, "scale"), field(deploy, "replicas")
	count := 1
	if scale != nil || replicas != nil {
		if scale != nil && replicas != nil && scale.Value != replicas.Value {
			return errors.New("scale and deploy.replicas must agree")
		}
		value := replicas
		if value == nil {
			value = scale
		}
		n, err := strconv.Atoi(value.Value)
		if err != nil || n < 1 || strconv.Itoa(n) != value.Value {
			return errors.New("replica count must be a positive decimal integer")
		}
		count = n
		// 1.3.0 ignores scale. 1.6.0 ignores deploy.replicas without a mode.
		if deploy == nil {
			deploy = &yaml.Node{Kind: yaml.MappingNode}
			setField(service, "deploy", deploy)
		}
		setField(deploy, "mode", str("replicated"))
		setField(deploy, "replicas", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: value.Value})
	}
	if count > maxContainers-len(cfg.containers) {
		return fmt.Errorf("launch supports at most %d containers", maxContainers)
	}
	fixed := field(service, "container_name")
	if fixed != nil && (count != 1 || !aliasPattern.MatchString(text(fixed))) {
		return errors.New("container_name requires one replica and a literal name")
	}
	if fixed != nil {
		// Preserve names such as "on" through the provider's YAML 1.1 loader.
		setField(service, "container_name", str(text(fixed)))
	}
	for i := 1; i <= count; i++ {
		number := strconv.Itoa(i)
		container := cfg.project + "_" + name + "_" + number
		if fixed != nil {
			container = text(fixed)
		}
		if _, exists := cfg.containers[container]; exists {
			return fmt.Errorf("duplicate container name %q", container)
		}
		cfg.containers[container] = replica{service: name, number: number}
	}
	return nil
}

// A project filter would hide name collisions with unrelated or unlabelled containers.
func (p *LaunchPlan) checkDeployment(ctx context.Context, afterLaunch bool) error {
	ctx, cancel := context.WithTimeout(ctx, inspectionTimeout)
	defer cancel()
	out, err := p.command(ctx, "ps", "--all", "--no-trunc", "--format", "json").Output()
	var rows []containerRow
	if err != nil || json.Unmarshal(out, &rows) != nil || rows == nil {
		return preflightError(ctx, "could not verify the Podman container list")
	}
	seen := make(map[string]bool)
	ids := make(map[string]bool)
	for _, row := range rows {
		if len(row.Names) != 1 || row.Names[0] == "" || !fullContainerID(row.ID) {
			return errors.New("incomplete Podman container identity")
		}
		name := row.Names[0]
		want, expected := p.config.containers[name]
		labels := row.Labels
		if labels[composeProjectLabel] == p.Name() || labels[dockerProjectLabel] == p.Name() {
			if dir := labels[workingDirLabel]; dir != "" && dir != p.dir {
				return errors.New("the Compose project belongs to another directory; choose a distinct project name")
			}
			if scope := labels[scopeLabel]; scope != "" && scope != p.scope {
				return errors.New("the Compose project belongs to another Fort deployment")
			}
		}
		if !expected {
			if afterLaunch && (labels[composeProjectLabel] == p.Name() || labels[dockerProjectLabel] == p.Name()) {
				return errors.New("unexpected container in the Compose project")
			}
			continue
		}
		if seen[name] || ids[row.ID] || row.IsInfra || labels[composeProjectLabel] != p.Name() || labels[dockerProjectLabel] != p.Name() ||
			labels[serviceLabel] != want.service || labels[replicaLabel] != want.number {
			return fmt.Errorf("container name %q is not uniquely owned by the expected project and replica", name)
		}
		if service, present := labels[podmanServiceLabel]; present && service != want.service {
			return fmt.Errorf("container %q has conflicting service labels", name)
		}
		if afterLaunch && (row.State != "running" || labels[generationLabel] != p.generation || labels[scopeLabel] != p.scope) {
			return fmt.Errorf("container %q is not running the approved generation", name)
		}
		seen[name], ids[row.ID] = true, true
	}
	if afterLaunch && len(seen) != len(p.config.containers) {
		return fmt.Errorf("verified %d of %d expected containers", len(seen), len(p.config.containers))
	}
	return ctx.Err()
}
