/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER MONITORING RULES (V.3 role 05)

 1. Role:
    - Validates integrations and checks, plans changes from discovered applications and builds the allowlisted docker commands.
*/
package rules

import (
	"net"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
)

var (
	imagePattern     = regexp.MustCompile(`^[a-z0-9][A-Za-z0-9._/:-]*(@sha256:[0-9a-f]{64})?$`)
	mountPattern     = regexp.MustCompile(`^/[A-Za-z0-9._/-]*$`)
	containerPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
)

// Host paths that hand a container control of the server; the run directories are listed because they hold the docker socket.
var (
	forbiddenTrees = []string{"/etc", "/proc", "/sys", "/root"}
	dockerSockets  = []string{"/var/run/docker.sock", "/run/docker.sock"}
)

// shortcut: judges the path as written; a symlink on the server is not followed.
func forbiddenSource(source string) bool {
	p := path.Clean(source)
	if p == "/" {
		return true
	}
	for _, tree := range forbiddenTrees {
		if p == tree || strings.HasPrefix(p, tree+"/") {
			return true
		}
	}
	return slices.ContainsFunc(dockerSockets, func(socket string) bool {
		return p == socket || strings.HasPrefix(socket, p+"/")
	})
}

// Mounts refuses relative paths and host paths that would give a container control of the server.
func Mounts(mounts []contracts.Mount) error {
	for _, m := range mounts {
		if !mountPattern.MatchString(m.Source) || !mountPattern.MatchString(m.Target) {
			return invalid("spec.mounts", "must be absolute paths")
		}
		if forbiddenSource(m.Source) {
			return invalid("spec.mounts", "must not expose the docker socket, /, /etc, /proc, /sys or /root")
		}
	}
	return nil
}

// pinned refuses an image that would silently follow "latest".
func pinned(image string) bool {
	if !imagePattern.MatchString(image) || strings.HasSuffix(image, ":latest") {
		return false
	}
	return strings.Contains(image, "@sha256:") || strings.Contains(image[strings.LastIndex(image, "/")+1:], ":")
}

func Spec(s contracts.Spec) error {
	switch {
	case !pinned(s.Image):
		return invalid("spec.image", "must be an image reference with a tag other than latest, or a digest")
	case s.Container != "":
		return invalid("spec.container", "is set only by registering an existing container")
	case (s.HostPort == 0) != (s.ContainerPort == 0):
		return invalid("spec.hostPort", "and containerPort are sent together")
	case s.HostPort != 0 && (!validPort(s.HostPort) || !validPort(s.ContainerPort)):
		return invalid("spec.hostPort", "and containerPort must be between 1 and 65535")
	}
	return Mounts(s.Mounts)
}

func Integration(name string, r contracts.SaveIntegrationRequest) error {
	if err := ServerName(name); err != nil {
		return err
	}
	if r.Kind != contracts.KindAgent && r.Kind != contracts.KindCollector {
		return invalid("kind", "must be agent or collector")
	}
	if strings.TrimSpace(r.Monitors) == "" {
		return invalid("monitors", "names an application, or host")
	}
	return Spec(r.Spec)
}

func Adoption(name, container string) error {
	if err := ServerName(name); err != nil {
		return err
	}
	if !containerPattern.MatchString(container) {
		return invalid("container", "must be a container name")
	}
	return nil
}

func Check(r contracts.SaveCheckRequest) error {
	switch r.Type {
	case contracts.CheckHTTP:
		u, err := url.Parse(r.Target)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return invalid("target", "must be an http or https URL without credentials")
		}
	case contracts.CheckTCP:
		if host, port, err := net.SplitHostPort(r.Target); err != nil || !validHost(host) || port == "" {
			return invalid("target", "must be host:port")
		}
	default:
		return invalid("type", "must be http or tcp")
	}
	if r.PeriodSeconds <= 0 || r.TimeoutSeconds <= 0 || r.TimeoutSeconds > r.PeriodSeconds || r.FailureThreshold <= 0 || r.SuccessThreshold <= 0 {
		return invalid("periodSeconds", "timeoutSeconds and the thresholds must be positive, the timeout within the period")
	}
	return nil
}

func sameSpec(a, b contracts.Spec) bool {
	return a.Image == b.Image && a.ContainerPort == b.ContainerPort && a.HostPort == b.HostPort &&
		slices.Equal(a.Arguments, b.Arguments) && slices.Equal(a.Mounts, b.Mounts)
}

// PlanItems proposes the integrations that match something discovered; the rest become warnings.
func PlanItems(apps []contracts.Application, integrations []contracts.Integration, installed []contracts.Component) ([]contracts.PlanItem, []string) {
	items, warnings := []contracts.PlanItem{}, []string{}
	covered := map[string]bool{}
	for _, in := range integrations {
		matched := in.Monitors == contracts.MonitorsHost
		for _, app := range apps {
			if app.Name == in.Monitors || strings.Contains(app.Technology, in.Monitors) {
				matched, covered[app.ID] = true, true
			}
		}
		if !matched {
			continue
		}
		item := contracts.PlanItem{Action: contracts.ActionInstall, Name: in.Name, Kind: in.Kind, Monitors: in.Monitors, Spec: in.Spec, State: contracts.ItemPending}
		if i := slices.IndexFunc(installed, func(c contracts.Component) bool { return c.Name == in.Name }); i >= 0 {
			if installed[i].Spec.Container != "" || sameSpec(installed[i].Spec, in.Spec) {
				continue
			}
			item.Action, item.Previous = contracts.ActionReplace, &installed[i].Spec
		}
		items = append(items, item)
	}
	for _, app := range apps {
		if !covered[app.ID] {
			warnings = append(warnings, "no integration is configured for "+app.Name)
		}
	}
	return items, warnings
}

// Inverse undoes the finished items, newest first; a restart and an adopted container cannot be undone.
func Inverse(items []contracts.PlanItem) []contracts.PlanItem {
	out := []contracts.PlanItem{}
	for i := len(items) - 1; i >= 0; i-- {
		item := items[i]
		if item.State != contracts.ItemDone || item.Action == contracts.ActionRestart || item.Spec.Container != "" {
			continue
		}
		switch item.Action {
		case contracts.ActionInstall:
			item.Action = contracts.ActionRemove
		case contracts.ActionRemove:
			item.Action, item.Spec = contracts.ActionInstall, *item.Previous
		case contracts.ActionReplace:
			replaced := item.Spec
			item.Spec, item.Previous = *item.Previous, &replaced
		}
		item.State = contracts.ItemPending
		out = append(out, item)
	}
	return out
}

func ComponentContainer(name string, spec contracts.Spec) string {
	if spec.Container != "" {
		return spec.Container
	}
	return contracts.ContainerPrefix + name
}

func runCommand(label string, item contracts.PlanItem) []string {
	argv := []string{"docker", "run", "-d", "--restart", "unless-stopped", "--name", ComponentContainer(item.Name, item.Spec), "--label", "idp.plan=" + label}
	if item.Spec.HostPort != 0 {
		argv = append(argv, "-p", strconv.Itoa(item.Spec.HostPort)+":"+strconv.Itoa(item.Spec.ContainerPort))
	}
	for _, m := range item.Spec.Mounts {
		argv = append(argv, "-v", m.Source+":"+m.Target+":ro")
	}
	return append(append(argv, item.Spec.Image), item.Spec.Arguments...)
}

// InspectCommand reads whether a container runs and which plan run started it.
func InspectCommand(container string) []string {
	return []string{"docker", "inspect", "-f", `{{.State.Running}} {{index .Config.Labels "idp.plan"}}`, container}
}

// ForgetOnly is the removal of a container the user started: only the record goes.
func ForgetOnly(item contracts.PlanItem) bool {
	return item.Action == contracts.ActionRemove && item.Spec.Container != ""
}

// PlanCommands is the complete allowlist of what a plan item may change.
func PlanCommands(label string, item contracts.PlanItem) [][]string {
	name := ComponentContainer(item.Name, item.Spec)
	remove := []string{"docker", "rm", "-f", name}
	switch {
	case ForgetOnly(item):
		return nil
	case item.Action == contracts.ActionInstall:
		return [][]string{runCommand(label, item)}
	case item.Action == contracts.ActionReplace:
		return [][]string{remove, runCommand(label, item)}
	case item.Action == contracts.ActionRestart:
		return [][]string{{"docker", "restart", name}}
	}
	return [][]string{remove}
}

// NeedsFreePort reports whether an item takes a host port that nothing of its own holds yet.
func NeedsFreePort(item contracts.PlanItem) bool {
	switch {
	case item.Spec.HostPort == 0:
		return false
	case item.Action == contracts.ActionInstall:
		return true
	}
	return item.Action == contracts.ActionReplace && (item.Previous == nil || item.Previous.HostPort != item.Spec.HostPort)
}

type Observed int

const (
	ObservedUnknown Observed = iota
	ObservedRunning
	ObservedStopped
	ObservedGone
)

// Observe reads the answer to InspectCommand; only docker saying so makes a container gone.
func Observe(output string, failed bool) (Observed, string) {
	if failed {
		said := strings.ToLower(output)
		if strings.Contains(said, "no such object") || strings.Contains(said, "no such container") {
			return ObservedGone, ""
		}
		return ObservedUnknown, ""
	}
	running, label, _ := strings.Cut(strings.TrimSpace(output), " ")
	switch running {
	case "true":
		return ObservedRunning, label
	case "false":
		return ObservedStopped, label
	}
	return ObservedUnknown, ""
}

// Outcome is what an item did: whether it finished, what to record and whether to restart the previous one.
type Outcome struct {
	Done, Save, Forget, Restore, Absent bool
}

func Judge(item contracts.PlanItem, label string, seen Observed, seenLabel string, commandFailed bool) Outcome {
	ours := seenLabel == label
	up := seen == ObservedRunning && ours
	switch item.Action {
	case contracts.ActionRemove:
		return Outcome{Done: seen == ObservedGone, Forget: seen == ObservedGone}
	case contracts.ActionRestart:
		return Outcome{Done: seen == ObservedRunning && !commandFailed}
	case contracts.ActionReplace:
		return Outcome{Done: up, Save: up, Restore: seen == ObservedGone || seen == ObservedStopped, Absent: seen == ObservedGone}
	}
	// An install that may have left a container stays recorded, so that it can be removed.
	return Outcome{Done: up, Save: up || seen == ObservedUnknown || (seen == ObservedStopped && ours)}
}
