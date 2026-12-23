package project

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

const (
	scopeLabel      = "io.fort-hamilton.scope"
	generationLabel = "io.fort-hamilton.generation"
	serviceLabel    = "com.docker.compose.service"

	// This literal is part of existing compose.yaml files, not a choice of file format.
	secretSelector = "x-fort-sops" //nolint:gosec // G101: existing public Compose extension name, not a credential.
)

var (
	aliasPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	keyPattern   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	imagePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]*$`)
)

type binding struct {
	key  string
	name string
}

type envSecret struct {
	key, target string
}

// SecretReview describes a managed secret's selector and literal destination.
type SecretReview struct {
	Key, Alias, Type, Target string
}

type servicePlan struct {
	image      string
	secrets    []SecretReview
	options    []string // Native Podman --secret options, never values.
	env        []envSecret
	fixedBytes int // Known Compose environment and argument sizes, including pointers.
}

type composeConfig struct {
	project    string
	yaml       []byte
	images     []string
	bindings   []binding
	services   map[string]servicePlan
	containers map[string]replica
}

func rewriteCompose(data []byte, scope, generation string) (composeConfig, error) {
	return rewriteWithImages(data, scope, generation, composeNames{directory: scope}, nil)
}

type composeNames struct {
	directory, environment string
}

var invalidProjectChar = regexp.MustCompile(`[^-_a-z0-9]`)

// Predict the provider's names for preflight, without overriding Compose with -p.
func (n composeNames) project(top *yaml.Node) (string, error) {
	name := n.environment
	if node := field(top, "name"); node != nil {
		// 1.3 prefers the file and 1.6 prefers the environment.
		if name != "" && name != text(node) {
			return "", errors.New("COMPOSE_PROJECT_NAME and the Compose name must agree")
		}
		name = text(node)
		setField(top, "name", str(name))
	} else if name == "" {
		if strings.Contains(n.directory, "$") {
			return "", errors.New("set a literal Compose name for a directory containing $")
		}
		name = invalidProjectChar.ReplaceAllString(strings.ToLower(n.directory), "")
	}
	if name == "" || invalidProjectChar.MatchString(name) || name[0] == '-' || name[0] == '_' {
		return "", errors.New("use a literal Compose project name with lowercase letters, digits, hyphens or underscores, starting with a letter or digit")
	}
	return name, nil
}

func rewriteWithImages(data []byte, scope, generation string, names composeNames, resolve func([]string) (map[string]string, error)) (composeConfig, error) {
	prefix := scope + "-" + generation + "-"
	var root yaml.Node
	if err := yaml.Load(data, &root); err != nil || root.Kind != yaml.DocumentNode || len(root.Content) != 1 {
		return composeConfig{}, errors.New("expected one valid Compose YAML document")
	}
	top := root.Content[0]
	if top.Kind != yaml.MappingNode || !literalMappings(top) {
		return composeConfig{}, errors.New("the Compose file needs literal, unique mapping keys without aliases, merges, or custom tags")
	}
	if field(top, "include") != nil {
		return composeConfig{}, errors.New("this launch mode does not support Compose include")
	}
	if field(top, "x-podman.in_pod") != nil || field(field(top, "x-podman"), "in_pod") != nil {
		return composeConfig{}, errors.New("launch requires services without a shared pod; omit the in_pod setting")
	}
	settings := field(top, "x-podman")
	if field(settings, "name_separator_compat") != nil || field(settings, "docker_compose_compat") != nil {
		return composeConfig{}, errors.New("launch requires the default Compose container name separator")
	}
	decl := field(top, "secrets")
	managed := make(map[string]binding)
	if decl != nil {
		if decl.Kind != yaml.MappingNode {
			return composeConfig{}, errors.New("top-level secrets must be a mapping")
		}
		for i := 0; i < len(decl.Content); i += 2 {
			alias, spec := decl.Content[i].Value, decl.Content[i+1]
			opt := field(spec, secretSelector)
			if opt == nil {
				continue
			}
			if !aliasPattern.MatchString(alias) || len(spec.Content) != 2 || !keyPattern.MatchString(text(opt)) {
				return composeConfig{}, errors.New("a Fort secret needs a literal alias and only a variable selector from the encrypted document")
			}
			managed[alias] = binding{key: text(opt), name: fmt.Sprintf("%s%d", prefix, len(managed)+1)}
		}
	}

	services := field(top, "services")
	if services == nil || services.Kind != yaml.MappingNode || len(services.Content) == 0 {
		return composeConfig{}, errors.New("expected a nonempty services mapping")
	}
	project, err := names.project(top)
	if err != nil {
		return composeConfig{}, err
	}
	cfg := composeConfig{project: project, services: make(map[string]servicePlan), containers: make(map[string]replica)}
	used, images := make(map[string]bool), make(map[string]bool)
	for i := 0; i < len(services.Content); i += 2 {
		name, service := text(services.Content[i]), services.Content[i+1]
		if !aliasPattern.MatchString(name) || len(name) > 247 {
			return composeConfig{}, errors.New("each service needs a literal name of at most 247 bytes")
		}
		image := text(field(service, "image"))
		if !imagePattern.MatchString(image) || field(service, "build") != nil || field(service, "extends") != nil || field(service, "profiles") != nil {
			return composeConfig{}, errors.New("each service needs a literal pre-pulled image, without build, extends, or profiles")
		}
		setField(service, "image", str(image))
		setField(service, "pull_policy", str("never"))
		images[image] = true
		plan := servicePlan{image: image}
		if err := plan.rewriteReferences(service, managed, used); err != nil {
			return composeConfig{}, fmt.Errorf("service %q: %w", name, err)
		}
		if err := plan.measureProcess(service); err != nil {
			return composeConfig{}, fmt.Errorf("service %q: %w", name, err)
		}
		cfg.services[name] = plan
		if err := cfg.planReplicas(name, service); err != nil {
			return composeConfig{}, fmt.Errorf("service %q: %w", name, err)
		}
		if err := addLaunchLabels(service, scope, generation); err != nil {
			return composeConfig{}, err
		}
	}
	if len(used) == 0 {
		return composeConfig{}, errors.New("no service opts into a Fort-managed secret")
	}

	for i := 0; i < len(decl.Content); i += 2 {
		alias := decl.Content[i].Value
		b, ok := managed[alias]
		if !ok {
			if strings.HasPrefix(alias, prefix) {
				return composeConfig{}, errors.New("a Compose secret uses a name reserved for this Fort generation")
			}
			continue
		}
		if used[alias] {
			cfg.bindings = append(cfg.bindings, b)
		}
		decl.Content = slices.Delete(decl.Content, i, i+2)
		i -= 2
	}
	for image := range images {
		cfg.images = append(cfg.images, image)
	}
	slices.Sort(cfg.images)
	// Validate the entire definition before running any Podman command.
	if resolve != nil {
		ids, err := resolve(cfg.images)
		if err != nil {
			return composeConfig{}, err
		}
		for i := 1; i < len(services.Content); i += 2 {
			image := field(services.Content[i], "image")
			image.Value = ids[image.Value]
		}
	}
	cfg.yaml, err = yaml.Dump(top, yaml.WithV3Defaults())
	if err != nil {
		return composeConfig{}, errors.New("could not prepare the Compose definition")
	}
	return cfg, nil
}

func (plan *servicePlan) rewriteReferences(service *yaml.Node, managed map[string]binding, used map[string]bool) error {
	if field(service, "env_file") != nil {
		return errors.New("remove env_file because Compose can expose its values in command arguments")
	}
	refs := field(service, "secrets")
	if refs == nil {
		return nil
	}
	if refs.Kind != yaml.SequenceNode {
		return errors.New("service secrets must be a sequence")
	}
	unmanaged := refs.Content[:0]
	targets := make(map[string]bool)
	for _, ref := range refs.Content {
		source := ref
		if ref.Kind == yaml.MappingNode {
			source = field(ref, "source")
		}
		alias := text(source)
		if !aliasPattern.MatchString(alias) {
			return errors.New("services need literal secret sources")
		}
		b, ok := managed[alias]
		if !ok {
			unmanaged = append(unmanaged, ref)
			continue
		}
		target := text(field(ref, "target"))
		kind := field(ref, "type")
		isEnv := text(kind) == "env"
		if !aliasPattern.MatchString(target) || (isEnv && !keyPattern.MatchString(target)) ||
			(kind != nil && text(kind) != "mount" && !isEnv) {
			return fmt.Errorf("managed secret %q needs a literal filename or an env variable as its target", alias)
		}
		for i := 0; i < len(ref.Content); i += 2 {
			switch ref.Content[i].Value {
			case "source", "target", "type":
			default:
				return fmt.Errorf("managed secret %q supports only source, target, and type", alias)
			}
		}
		mode := "mount"
		if isEnv {
			plan.env = append(plan.env, envSecret{key: b.key, target: target})
			mode = "env"
		}
		slot := mode + ":" + target
		if targets[slot] {
			return errors.New("a service has duplicate Fort secret targets")
		}
		targets[slot] = true
		plan.secrets = append(plan.secrets, SecretReview{Key: b.key, Alias: alias, Type: mode, Target: target})
		plan.options = append(plan.options, b.name+",type="+mode+",target="+target)
		used[alias] = true
	}
	if len(plan.env) > 0 {
		if err := checkEnvironment(field(service, "environment"), targets); err != nil {
			return err
		}
	}
	if len(plan.options) != 0 {
		for _, ref := range unmanaged {
			if err := checkUnmanagedTarget(ref, targets); err != nil {
				return err
			}
		}
	}
	refs.Content = unmanaged
	return nil
}

func checkEnvironment(env *yaml.Node, targets map[string]bool) error {
	if env == nil || env.ShortTag() == "!!null" {
		return nil
	}
	if env.Kind != yaml.MappingNode && env.Kind != yaml.SequenceNode {
		return errors.New("use an environment mapping or list with literal variable names")
	}
	for i, entry := range env.Content {
		if env.Kind == yaml.MappingNode && i%2 != 0 {
			continue
		}
		key := text(entry)
		if env.Kind == yaml.SequenceNode {
			key, _, _ = strings.Cut(key, "=")
		}
		if key == "" || strings.TrimSpace(key) != key || strings.ContainsAny(key, "=$*\x00\r\n") {
			return errors.New("use literal variable names in environment alongside Fort env secrets")
		}
		if targets["env:"+key] {
			return fmt.Errorf("remove %q from environment because a Fort secret supplies it", key)
		}
	}
	return nil
}

// Check after collecting all managed targets so the order of references is irrelevant.
func checkUnmanagedTarget(ref *yaml.Node, targets map[string]bool) error {
	target := text(ref)
	if ref.Kind == yaml.MappingNode {
		target = text(field(ref, "source"))
		if explicit := field(ref, "target"); explicit != nil {
			target = text(explicit)
		}
	}
	kind := field(ref, "type")
	if target == "" || strings.ContainsAny(target, "$,\x00") || (kind != nil && text(kind) != "mount" && text(kind) != "env") {
		return errors.New("use literal secret targets and types alongside Fort secrets")
	}
	slot := "env:" + target
	if text(kind) != "env" {
		if !path.IsAbs(target) {
			target = path.Join("/run/secrets", target)
		}
		slot = "mount:" + strings.TrimPrefix(path.Clean(target), "/run/secrets/")
	}
	if targets[slot] {
		return errors.New("a Compose secret and a Fort secret share the same target")
	}
	return nil
}

func addLaunchLabels(service *yaml.Node, scope, generation string) error {
	labels := field(service, "labels")
	if labels == nil {
		labels = &yaml.Node{Kind: yaml.MappingNode}
		setField(service, "labels", labels)
	}
	if labels.Kind != yaml.MappingNode && labels.Kind != yaml.SequenceNode {
		return errors.New("service labels must be a mapping or list")
	}
	for i, label := range labels.Content {
		if labels.Kind == yaml.MappingNode && i%2 != 0 {
			continue
		}
		key, _, _ := strings.Cut(text(label), "=")
		switch key {
		case scopeLabel, workingDirLabel, generationLabel, serviceLabel, composeProjectLabel, dockerProjectLabel, replicaLabel, podmanServiceLabel:
			return errors.New("the Fort scope and generation labels and Compose project, working directory, replica and service labels are reserved")
		}
		if key == "" || strings.Contains(key, "$") {
			return errors.New("service labels need literal keys")
		}
	}
	if labels.Kind == yaml.MappingNode {
		setField(labels, scopeLabel, str(scope))
		setField(labels, generationLabel, str(generation))
	} else {
		labels.Content = append(labels.Content, str(scopeLabel+"="+scope), str(generationLabel+"="+generation))
	}
	return nil
}

func literalMappings(n *yaml.Node) bool {
	if n.Anchor != "" || n.Kind == yaml.AliasNode || (n.Tag != "" && !strings.HasPrefix(n.Tag, "!!")) {
		return false
	}
	if n.Kind == yaml.MappingNode {
		seen := make(map[string]bool)
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.ShortTag() != "!!str" || strings.Contains(k.Value, "$") || seen[k.Value] {
				return false
			}
			seen[k.Value] = true
			// Keep YAML 1.1 loaders from treating literal keys like 'on' as booleans.
			k.Style = yaml.DoubleQuotedStyle
		}
	}
	for _, child := range n.Content {
		if !literalMappings(child) {
			return false
		}
	}
	return true
}

func field(n *yaml.Node, key string) *yaml.Node {
	if n != nil && n.Kind == yaml.MappingNode {
		for i := 0; i < len(n.Content); i += 2 {
			if n.Content[i].Value == key {
				return n.Content[i+1]
			}
		}
	}
	return nil
}

func setField(n *yaml.Node, key string, value *yaml.Node) {
	if old := field(n, key); old != nil {
		*old = *value
		return
	}
	n.Content = append(n.Content, str(key), value)
}

func text(n *yaml.Node) string {
	if n != nil && n.Kind == yaml.ScalarNode && n.ShortTag() == "!!str" {
		return n.Value
	}
	return ""
}

func str(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Style: yaml.DoubleQuotedStyle, Value: value, Tag: "!!str"}
}
