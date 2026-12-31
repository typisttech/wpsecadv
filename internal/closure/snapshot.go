// Package closure stores WordPress.org plugin closure observations.
package closure

import (
	_ "embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/typisttech/wpsecadv/internal/composer"
)

const (
	Inventory = "https://wp-packages.org/api/packages/wp-plugin/closed"
	Source    = "https://api.wordpress.org/plugins/info/1.2/"
)

//go:embed snapshot.json
var embedded []byte

type Snapshot struct {
	Inventory  string                 `json:"inventory"`
	Source     string                 `json:"source"`
	Checked    time.Time              `json:"checked,omitzero"`
	Candidates int                    `json:"candidates"`
	Unknown    int                    `json:"unknown"`
	Excluded   int                    `json:"excluded"`
	Closed     map[string]Observation `json:"closed"`
}

type Observation struct {
	First      time.Time `json:"firstVerified"`
	Last       time.Time `json:"lastVerified"`
	Date       string    `json:"closedDate,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	ReasonText string    `json:"reasonText,omitempty"`
}

// Load validates the snapshot embedded at build time.
func Load() (map[string]bool, error) {
	s, err := Parse(embedded)
	if err != nil {
		return nil, err
	}
	closed := make(map[string]bool, len(s.Closed))
	for slug := range s.Closed {
		closed[slug] = true
	}
	return closed, nil
}

func Parse(data []byte) (Snapshot, error) {
	var s Snapshot
	if err := json.Unmarshal(data, &s, json.RejectUnknownMembers(true)); err != nil {
		return Snapshot{}, fmt.Errorf("decode closures: %w", err)
	}
	if s.Inventory != Inventory || s.Source != Source || s.Closed == nil {
		return Snapshot{}, errors.New("invalid closure snapshot or provenance")
	}
	if err := s.validate(); err != nil {
		return Snapshot{}, err
	}
	return s, nil
}

func (s Snapshot) validate() error {
	if s.Candidates < len(s.Closed) || s.Unknown < 0 || s.Excluded < 0 || s.Unknown > s.Candidates ||
		s.Checked.IsZero() != (s.Candidates == 0) {
		return errors.New("invalid closure coverage")
	}
	for slug, obs := range s.Closed {
		if !composer.ValidNameSegment(slug) || !obs.valid(s.Checked) {
			return fmt.Errorf("invalid closure for %q", slug)
		}
	}
	return nil
}

func (obs Observation) valid(checked time.Time) bool {
	if obs.Date != "" {
		if _, err := time.Parse(time.DateOnly, obs.Date); err != nil {
			return false
		}
	}
	return !obs.First.IsZero() && !obs.Last.Before(obs.First) && !obs.Last.After(checked)
}
