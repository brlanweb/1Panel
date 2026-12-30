// Package runtimesec holds the panel-independent parts of runtime security:
// Falco event parsing, host intrusion scanning and AI verdict validation.
package runtimesec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	SeverityCritical = "critical"
	SeverityHigh     = "high"
	SeverityMedium   = "medium"
	SeverityLow      = "low"

	maxEventBytes = 64 << 10
	maxTextRunes  = 1024
)

var ErrInvalidEvent = errors.New("invalid falco event")

type Event struct {
	Time          time.Time `json:"time"`
	Rule          string    `json:"rule"`
	Severity      string    `json:"severity"`
	Output        string    `json:"output"`
	Tags          []string  `json:"tags,omitempty"`
	ContainerID   string    `json:"containerId,omitempty"`
	ContainerName string    `json:"containerName,omitempty"`
	ProcessName   string    `json:"processName,omitempty"`
	CommandLine   string    `json:"commandLine,omitempty"`
	User          string    `json:"user,omitempty"`
	File          string    `json:"file,omitempty"`
	RemoteIP      string    `json:"remoteIp,omitempty"`
}

type rawEvent struct {
	Time         time.Time              `json:"time"`
	Rule         string                 `json:"rule"`
	Priority     string                 `json:"priority"`
	Output       string                 `json:"output"`
	Tags         []string               `json:"tags"`
	OutputFields map[string]interface{} `json:"output_fields"`
}

// ParseEvent decodes one line of Falco JSON output. Every string in it can be
// influenced by an attacker, so text is cleaned and bounded here.
func ParseEvent(line []byte) (Event, error) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 || len(line) > maxEventBytes {
		return Event{}, ErrInvalidEvent
	}
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.UseNumber()
	var raw rawEvent
	if err := decoder.Decode(&raw); err != nil {
		return Event{}, fmt.Errorf("%w: %v", ErrInvalidEvent, err)
	}
	if strings.TrimSpace(raw.Rule) == "" || raw.Time.IsZero() {
		return Event{}, ErrInvalidEvent
	}

	event := Event{
		Time:          raw.Time,
		Rule:          CleanText(raw.Rule),
		Severity:      severityFromPriority(raw.Priority),
		Output:        CleanText(raw.Output),
		ContainerID:   field(raw.OutputFields, "container.id"),
		ContainerName: field(raw.OutputFields, "container.name"),
		ProcessName:   field(raw.OutputFields, "proc.name"),
		CommandLine:   field(raw.OutputFields, "proc.cmdline"),
		User:          field(raw.OutputFields, "user.name"),
		File:          field(raw.OutputFields, "fd.name"),
		RemoteIP:      publicIP(remoteAddress(raw.OutputFields)),
	}
	if event.ContainerID == "host" {
		event.ContainerID, event.ContainerName = "", ""
	}
	for _, tag := range raw.Tags {
		if len(event.Tags) == 20 {
			break
		}
		event.Tags = append(event.Tags, CleanText(tag))
	}
	return event, nil
}

func field(fields map[string]interface{}, key string) string {
	switch value := fields[key].(type) {
	case string:
		if value == "<NA>" {
			return ""
		}
		return CleanText(value)
	case json.Number:
		return value.String()
	case bool:
		return strconv.FormatBool(value)
	default:
		return ""
	}
}

// remoteAddress picks the peer by connection direction. Falco's fd.rip is not
// usable here: it needs the host's interface list, which the monitoring
// container cannot see, so it may report the host's own address.
func remoteAddress(fields map[string]interface{}) string {
	switch field(fields, "evt.type") {
	case "connect":
		return field(fields, "fd.sip")
	case "accept", "accept4":
		return field(fields, "fd.cip")
	default:
		return ""
	}
}

func severityFromPriority(priority string) string {
	switch strings.ToLower(strings.TrimSpace(priority)) {
	case "emergency", "alert", "critical":
		return SeverityCritical
	case "error":
		return SeverityHigh
	case "warning":
		return SeverityMedium
	default:
		return SeverityLow
	}
}

func SeverityRank(severity string) int {
	switch severity {
	case SeverityCritical:
		return 4
	case SeverityHigh:
		return 3
	case SeverityMedium:
		return 2
	case SeverityLow:
		return 1
	default:
		return 0
	}
}

// publicIP returns the address only if blocking it cannot cut off the host's
// own loopback or private networks.
func publicIP(value string) string {
	addr, err := netip.ParseAddr(value)
	if err != nil {
		return ""
	}
	addr = addr.Unmap()
	if addr.Zone() != "" || !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return ""
	}
	return addr.String()
}

// CleanText drops control and invisible format characters and bounds length.
func CleanText(value string) string {
	var builder strings.Builder
	count := 0
	for _, r := range value {
		if count == maxTextRunes {
			builder.WriteString("...")
			break
		}
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			r = ' '
		}
		builder.WriteRune(r)
		count++
	}
	return strings.TrimSpace(builder.String())
}
