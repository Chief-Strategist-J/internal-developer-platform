/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER LOG COMMANDS AND PARSING (V.3 role 05)

 1. Role:
    - Read-only commands that copy new log lines from a server, and how their output becomes stored lines.
*/
package rules

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
)

var logTimeLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999-0700"}

// Stopped containers too: a crashed one holds the lines that say why.
func ContainerList() []string { return []string{"docker", "ps", "--all", "--format", "{{.Names}}"} }

// The scripts send at most $0 bytes of one output stream and keep the command's exit status. A container's two
// streams are read apart because each is in time order and the two merged are not, so a cut would lose lines.
const (
	stdoutScript = `exec 3>&1; code=$({ { "$@" 3>&- 4>&- 2>/dev/null; echo $? >&4; } | head -c "$0" >&3; } 4>&1); exit "$code"`
	stderrScript = `exec 3>&1; code=$({ { "$@" 3>&- 4>&- 2>&1 >/dev/null; echo $? >&4; } | head -c "$0" >&3; } 4>&1); exit "$code"`
)

func bounded(script string, maxBytes int, argv ...string) []string {
	return append([]string{"sh", "-c", script, strconv.Itoa(maxBytes)}, argv...)
}

// Both commands start one stored microsecond after the last line, so a line that fills a whole answer is not read forever.
// shortcut: more than tail new lines between two passes skips the oldest; raise log_tail_lines for busier containers.
func DockerLogs(stream contracts.LogStream, after time.Time, maxBytes, tail int) []string {
	script := stdoutScript
	if stream.Stderr {
		script = stderrScript
	}
	return bounded(script, maxBytes, "docker", "logs", "--timestamps", "--tail", strconv.Itoa(tail), "--since", after.Add(time.Microsecond).UTC().Format(time.RFC3339Nano), stream.Source)
}

func JournalLogs(after time.Time, maxBytes int) []string {
	from := after.Add(time.Microsecond)
	return bounded(stdoutScript, maxBytes, "journalctl", "--quiet", "--no-pager", "--utc", "--output=short-iso-precise", fmt.Sprintf("--since=@%d.%06d", from.Unix(), from.Nanosecond()/1000))
}

// ParseChunk is ParseLogs for an answer that may be cut. The unfinished line and the lines of the last instant are left
// for the next read, unless nothing else is new: then they are kept as they are, so reading always moves on.
func ParseChunk(source, output string, since time.Time, cut bool) []contracts.LogLine {
	if !cut {
		return ParseLogs(source, output, since)
	}
	lines := ParseLogs(source, output[:strings.LastIndexByte(output, '\n')+1], since)
	if len(lines) == 0 {
		return ParseLogs(source, output, since)
	}
	n := len(lines)
	for n > 0 && lines[n-1].At.Equal(lines[len(lines)-1].At) {
		n--
	}
	if n == 0 {
		return lines
	}
	return lines[:n]
}

// DrainLogs reads the streams in turns until no answer is cut; after holds where each one continues.
func DrainLogs(after map[contracts.LogStream]time.Time, read func(contracts.LogStream, time.Time) (string, bool, error), keep func([]contracts.LogLine) error) error {
	queue := slices.SortedFunc(maps.Keys(after), func(a, b contracts.LogStream) int { return strings.Compare(a.Source, b.Source) })
	var failed []error
	for len(queue) > 0 {
		stream := queue[0]
		queue = queue[1:]
		out, cut, err := read(stream, after[stream])
		if err != nil {
			failed = append(failed, err)
			continue
		}
		lines := ParseChunk(stream.Source, out, after[stream], cut)
		if len(lines) == 0 {
			continue
		}
		for i := range lines {
			lines[i].Stderr = stream.Stderr
		}
		if err = keep(lines); err != nil {
			return err
		}
		after[stream] = lines[len(lines)-1].At
		if cut {
			queue = append(queue, stream)
		}
	}
	return errors.Join(failed...)
}

// ParseLogs keeps the lines stamped after since, oldest first, with secrets removed and times cut to what the database stores.
func ParseLogs(source, output string, since time.Time) []contracts.LogLine {
	var out []contracts.LogLine
	for _, raw := range strings.Split(output, "\n") {
		stamp, text, ok := strings.Cut(strings.TrimRight(raw, "\r"), " ")
		if !ok {
			continue
		}
		for _, layout := range logTimeLayouts {
			at, err := time.Parse(layout, stamp)
			if err != nil {
				continue
			}
			if at = at.UTC().Truncate(time.Microsecond); at.After(since) {
				line := Redact(strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", ""), "?"))
				out = append(out, contracts.LogLine{Source: source, At: at, Line: line})
			}
			break
		}
	}
	slices.SortStableFunc(out, func(a, b contracts.LogLine) int { return a.At.Compare(b.At) })
	return out
}

// LogActivities turns hourly counts, ordered by source, into one row per source with an entry for every hour of [since, now].
func LogActivities(hours []contracts.LogHour, since, now time.Time) []contracts.LogActivity {
	first := since.UTC().Truncate(time.Hour)
	size := int(now.UTC().Sub(first)/time.Hour) + 1
	out := []contracts.LogActivity{}
	for _, h := range hours {
		i := int(h.Hour.Sub(first) / time.Hour)
		if i < 0 || i >= size {
			continue
		}
		if len(out) == 0 || out[len(out)-1].Source != h.Source {
			out = append(out, contracts.LogActivity{Source: h.Source, Hourly: make([]int, size)})
		}
		a := &out[len(out)-1]
		a.Hourly[i], a.Lines, a.Errors = h.Lines, a.Lines+h.Lines, a.Errors+h.Errors
	}
	return out
}
