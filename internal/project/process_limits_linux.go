package project

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
	"golang.org/x/sys/unix"
)

const pointerBytes = strconv.IntSize / 8

// Linux MAX_ARG_STRLEN includes the terminating NUL.
func maxEntryBytes() int { return 32 * os.Getpagesize() }

// Linux bprm_stack_limits caps argv and envp at a quarter of the soft stack
// limit, with a 128 KiB floor and a ceiling of 3/4 of the kernel's 8 MiB cap.
func processBudget(stack uint64) int {
	return int(max(128<<10, min(stack/4, 6<<20))) - os.Getpagesize()
}

// Account for the Compose inputs we know before launch. Reserve one page in
// processBudget for the executable path and runtime additions. Image defaults
// and provider substitutions can still change the final process size.
func (p *servicePlan) measureProcess(service *yaml.Node) error {
	if env := field(service, "environment"); env != nil {
		for i := 0; i < len(env.Content); i++ {
			entry := env.Content[i].Value
			size := len(entry) + 1
			if env.Kind == yaml.MappingNode {
				i++
				size += 1 + len(env.Content[i].Value)
			} else if !strings.Contains(entry, "=") {
				size++ // A bare name may inherit a value.
			}
			if size > maxEntryBytes() {
				return errors.New("a Compose environment entry exceeds the Linux per-entry limit")
			}
			p.fixedBytes += size + pointerBytes
		}
	}
	for _, name := range []string{"entrypoint", "command"} {
		args := field(service, name)
		if args == nil {
			continue
		}
		if args.Kind == yaml.ScalarNode {
			// The provider splits the string into arguments.
			p.fixedBytes += len(args.Value) + 1 + pointerBytes
		}
		for _, arg := range args.Content {
			if len(arg.Value)+1 > maxEntryBytes() {
				return fmt.Errorf("a %s argument exceeds the Linux per-entry limit", name)
			}
			p.fixedBytes += len(arg.Value) + 1 + pointerBytes
		}
	}
	return nil
}

func (cfg *composeConfig) checkProcessLimits(values map[string]string) error {
	var stack unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_STACK, &stack); err != nil {
		return errors.New("could not determine the Linux process size limit")
	}
	budget := processBudget(stack.Cur)
	for name, service := range cfg.services {
		remaining := budget - service.fixedBytes
		for _, ref := range service.env {
			// Every target consumes a separate NAME=value string and pointer,
			// even when several targets share one staged Podman secret.
			size := len(ref.target) + 1 + len(values[ref.key]) + 1
			if size > maxEntryBytes() {
				return fmt.Errorf("service %q: environment target %q exceeds the Linux per-entry limit of %d bytes; use a mounted file", name, ref.target, maxEntryBytes())
			}
			remaining -= size + pointerBytes
		}
		if remaining < 0 {
			return fmt.Errorf("service %q exceeds the Linux argument and environment budget of %d bytes; use mounted files", name, budget)
		}
	}
	return nil
}
