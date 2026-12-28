// Package agy talks to the agy CLI.
package agy

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Usage is the quota report returned by `agy usage --json`.
type Usage struct {
	Status   string
	Response string
	Groups   []UsageGroup
}

// UsageGroup is a group of models that share quota buckets.
type UsageGroup struct {
	Name        string
	Description string
	Buckets     []UsageBucket
}

// UsageBucket is one quota window within a group.
type UsageBucket struct {
	ID                string
	Name              string
	Description       string
	Window            string
	RemainingFraction float64
	ResetTime         string
}

type usageEnvelope struct {
	Status   string `json:"status"`
	Response string `json:"response"`
	Command  struct {
		Data struct {
			Groups []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Buckets     []struct {
					ID                string  `json:"id"`
					Name              string  `json:"name"`
					Description       string  `json:"description"`
					Window            string  `json:"window"`
					RemainingFraction float64 `json:"remaining_fraction"`
					ResetTime         string  `json:"reset_time"`
				} `json:"buckets"`
			} `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

// ParseUsage parses the JSON emitted by `agy usage --json`.
func ParseUsage(data []byte) (Usage, error) {
	var env usageEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return Usage{}, fmt.Errorf("parse agy usage output: %w", err)
	}
	if env.Status != "SUCCESS" {
		msg := strings.TrimSpace(env.Response)
		if msg == "" {
			msg = "no details"
		}
		return Usage{}, fmt.Errorf("agy usage failed (status %q): %s", env.Status, msg)
	}

	usage := Usage{Status: env.Status, Response: env.Response}
	for _, g := range env.Command.Data.Groups {
		group := UsageGroup{Name: g.Name, Description: g.Description}
		for _, b := range g.Buckets {
			group.Buckets = append(group.Buckets, UsageBucket{
				ID:                b.ID,
				Name:              b.Name,
				Description:       b.Description,
				Window:            b.Window,
				RemainingFraction: b.RemainingFraction,
				ResetTime:         b.ResetTime,
			})
		}
		usage.Groups = append(usage.Groups, group)
	}
	return usage, nil
}
