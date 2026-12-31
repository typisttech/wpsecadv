package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

type plugin struct {
	Slug    string         `json:"slug"`
	Error   jsontext.Value `json:"error"`
	Closed  jsontext.Value `json:"closed"`
	Version string         `json:"version"`
}

func (p plugin) closed() bool {
	var code string
	return string(p.Closed) == "true" && json.Unmarshal(p.Error, &code) == nil && code == "closed"
}

func (p plugin) open() bool {
	return p.Error == nil && p.Closed == nil && strings.TrimSpace(p.Version) != ""
}

// Only a matching, conclusive reply changes the plugin's membership.
func observe(closed map[string]bool, batch []string, body []byte, status int) (int, error) {
	var results map[string]jsontext.Value
	if err := json.Unmarshal(body, &results); err != nil {
		return 0, fmt.Errorf("decode WordPress.org batch: %w", err)
	}
	if len(results) == 0 {
		return 0, errors.New("empty WordPress.org batch")
	}
	unknown := len(batch)
	for _, slug := range batch {
		var p plugin
		if json.Unmarshal(results[slug], &p) != nil || p.Slug != slug {
			continue
		}
		switch {
		case p.closed():
			closed[slug] = true
		case status == http.StatusOK && p.open():
			delete(closed, slug)
		default:
			continue
		}
		unknown--
	}
	return unknown, nil
}
