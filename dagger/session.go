package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// reviewMeta is written to result.json inside the Review() output directory.
type reviewMeta struct {
	PackageName string `json:"package_name"`
	Risk        string `json:"risk"`
	Done        bool   `json:"done"`
}

type parsedStatus struct {
	CurrentPackage string
	Risk           string
	Done           bool
}

// parseStatus parses the output of dep_session.py status.
// The script may emit NEXT_ACTION lines or a JSON block; both are handled.
func parseStatus(raw string) (*parsedStatus, error) {
	if strings.Contains(raw, "SESSION_COMPLETE") {
		return &parsedStatus{Done: true, Risk: "LOW"}, nil
	}

	// Try JSON block (starts with '{').
	idx := strings.Index(raw, "{")
	if idx >= 0 {
		var s struct {
			NextAction     string `json:"next_action"`
			CurrentPackage string `json:"current_package"`
			Risk           string `json:"risk"`
		}
		if err := json.Unmarshal([]byte(raw[idx:]), &s); err == nil {
			risk := s.Risk
			if risk == "" {
				risk = "LOW"
			}
			return &parsedStatus{
				CurrentPackage: s.CurrentPackage,
				Risk:           risk,
				Done:           s.NextAction == "SESSION_COMPLETE",
			}, nil
		}
	}

	// Fallback: extract NEXT_ACTION from plain text output.
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "NEXT_ACTION:") {
			action := strings.TrimSpace(strings.TrimPrefix(line, "NEXT_ACTION:"))
			if action == "SESSION_COMPLETE" {
				return &parsedStatus{Done: true, Risk: "LOW"}, nil
			}
			// ANALYZE line: "NEXT_ACTION: ANALYZE <pkg> <version>"
			parts := strings.Fields(action)
			pkg := ""
			if len(parts) >= 2 {
				pkg = parts[1]
			}
			return &parsedStatus{CurrentPackage: pkg, Risk: "LOW", Done: false}, nil
		}
	}

	return nil, fmt.Errorf("cannot parse session status from: %q", truncate(raw, 200))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
