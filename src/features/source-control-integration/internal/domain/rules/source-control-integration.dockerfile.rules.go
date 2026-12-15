/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL DOCKERFILE PARSER RULES (V.3 role 05, SCI-DOCKERFILES)

 1. Role:
    - Pure, bounded Dockerfile summary: stage count, base images, and the final stage's EXPOSE, ENTRYPOINT, CMD, USER and WORKDIR; plus service-name suggestion.
 2. Invariants:
    - ENV, ARG, LABEL and the file body are never returned; every returned text is length bounded. Zero IO, zero inline comments below this header.
*/
package rules

import (
	"path"
	"strconv"
	"strings"
	"unicode"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

const (
	instrFrom       = "FROM"
	instrExpose     = "EXPOSE"
	instrEntrypoint = "ENTRYPOINT"
	instrCmd        = "CMD"
	instrUser       = "USER"
	instrWorkdir    = "WORKDIR"
	commentPrefix   = "#"
	continuation    = `\`
	flagPrefix      = "--"
	protoSeparator  = "/"
)

func SuggestServiceName(contextDir, repoName string) string {
	base := path.Base(contextDir)
	if contextDir == contracts.DockerfileRootDir || contextDir == "" {
		base = repoName
	}
	var b strings.Builder
	for _, r := range strings.ToLower(base) {
		if unicode.IsLower(r) && r < unicode.MaxASCII || unicode.IsDigit(r) && r < unicode.MaxASCII {
			b.WriteRune(r)
		} else if !strings.HasSuffix(b.String(), contracts.ServiceNameSeparator) {
			b.WriteString(contracts.ServiceNameSeparator)
		}
	}
	name := strings.Trim(b.String(), contracts.ServiceNameSeparator)
	return strings.TrimRight(truncateText(name, contracts.ServiceNameMaxLen), contracts.ServiceNameSeparator)
}

func truncateText(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit])
}

func dockerfileLogicalLines(text string) []string {
	var lines []string
	var current strings.Builder
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if strings.HasPrefix(line, commentPrefix) || (line == "" && current.Len() == 0) {
			continue
		}
		if strings.HasSuffix(line, continuation) {
			current.WriteString(strings.TrimSpace(strings.TrimSuffix(line, continuation)) + " ")
			continue
		}
		current.WriteString(line)
		lines = append(lines, strings.TrimSpace(current.String()))
		current.Reset()
	}
	if current.Len() > 0 {
		lines = append(lines, strings.TrimSpace(current.String()))
	}
	return lines
}

func ParseDockerfile(raw []byte) contracts.DockerfileDetail {
	detail := contracts.DockerfileDetail{BaseImages: []string{}, ExposedPorts: []int{}}
	text := string(raw)
	if len(text) > contracts.DockerfileMaxBytes {
		text, detail.Truncated = text[:contracts.DockerfileMaxBytes], true
	}
	for _, line := range dockerfileLogicalLines(text) {
		instr, rest := splitInstruction(line)
		applyInstruction(&detail, strings.ToUpper(instr), strings.TrimSpace(rest))
	}
	return detail
}

func splitInstruction(line string) (string, string) {
	parts := strings.SplitN(line, " ", 2)
	if len(parts) < 2 {
		return parts[0], ""
	}
	return parts[0], parts[1]
}

func applyInstruction(d *contracts.DockerfileDetail, instr, rest string) {
	switch instr {
	case instrFrom:
		startStage(d, rest)
	case instrExpose:
		d.ExposedPorts = appendPorts(d.ExposedPorts, rest)
	case instrEntrypoint:
		d.Entrypoint = truncateText(rest, contracts.DockerfileFieldMaxLen)
	case instrCmd:
		d.Cmd = truncateText(rest, contracts.DockerfileFieldMaxLen)
	case instrUser:
		d.User = truncateText(rest, contracts.DockerfileFieldMaxLen)
	case instrWorkdir:
		d.Workdir = truncateText(rest, contracts.DockerfileFieldMaxLen)
	}
}

func startStage(d *contracts.DockerfileDetail, rest string) {
	d.Stages++
	d.ExposedPorts, d.Entrypoint, d.Cmd, d.User, d.Workdir = []int{}, "", "", "", ""
	for _, tok := range strings.Fields(rest) {
		if !strings.HasPrefix(tok, flagPrefix) {
			d.BaseImages = append(d.BaseImages, truncateText(tok, contracts.DockerfileFieldMaxLen))
			return
		}
	}
}

func appendPorts(ports []int, rest string) []int {
	for _, tok := range strings.Fields(rest) {
		port, err := strconv.Atoi(strings.SplitN(tok, protoSeparator, 2)[0])
		if err == nil && port >= contracts.MinPortNumber && port <= contracts.MaxPortNumber && !containsPort(ports, port) {
			ports = append(ports, port)
		}
	}
	return ports
}

func containsPort(ports []int, port int) bool {
	for _, p := range ports {
		if p == port {
			return true
		}
	}
	return false
}
