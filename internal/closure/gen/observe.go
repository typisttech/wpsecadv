package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/typisttech/wpsecadv/internal/closure"
)

type plugin struct {
	Slug    string         `json:"slug"`
	Error   jsontext.Value `json:"error"`
	Closed  jsontext.Value `json:"closed"`
	Version string         `json:"version"`
	Date    jsontext.Value `json:"closed_date"`
	Reason  jsontext.Value `json:"reason"`
	Text    jsontext.Value `json:"reason_text"`
}

// Optional closure metadata can be false while the reason is under embargo.
func optional(value jsontext.Value) string {
	var s string
	if json.Unmarshal(value, &s) != nil {
		return ""
	}
	return s
}

func observe(s *closure.Snapshot, batch []string, body []byte, status int) error {
	var results map[string]jsontext.Value
	if err := json.Unmarshal(body, &results); err != nil {
		return fmt.Errorf("decode WordPress.org batch: %w", err)
	}
	if len(results) == 0 {
		return errors.New("empty WordPress.org batch")
	}
	for _, slug := range batch {
		var p plugin
		if json.Unmarshal(results[slug], &p) != nil || p.Slug != slug {
			s.Unknown++
			continue
		}
		switch {
		case p.closed():
			s.Closed[slug] = p.observation(s.Closed[slug], s.Checked)
		case status == http.StatusOK && p.open():
			delete(s.Closed, slug)
		default:
			s.Unknown++
		}
	}
	return nil
}

func (p plugin) open() bool {
	return p.Error == nil && p.Closed == nil && strings.TrimSpace(p.Version) != ""
}

func (p plugin) observation(previous closure.Observation, now time.Time) closure.Observation {
	first := previous.First
	if first.IsZero() {
		first = now
	}
	date := optional(p.Date)
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		date = ""
	}
	return closure.Observation{
		First:      first,
		Last:       now,
		Date:       date,
		Reason:     optional(p.Reason),
		ReasonText: optional(p.Text),
	}
}

func (p plugin) closed() bool {
	return optional(p.Error) == "closed" && string(p.Closed) == "true"
}
