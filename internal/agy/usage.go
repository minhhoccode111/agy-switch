// Package agy integrates with the external agy CLI.
//
// Runner is the command-execution seam (ExecRunner shells out; tests fake it);
// Usage and ParseUsage decode the JSON emitted by `agy --no-server usage
// --json` into group/bucket quota data. The rest of the application depends
// only on Runner so account logic never spawns processes directly.
package agy

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Usage is the quota report returned by `agy usage --json`.
//
// Fields:
//   - Status: envelope status; ParseUsage accepts only "SUCCESS".
//   - Response: raw response text from agy, usually empty on success; used as
//     error detail when Status is not SUCCESS.
//   - Groups: model groups in agy's order, each owning its quota buckets.
type Usage struct {
	Status   string
	Response string
	Groups   []UsageGroup
}

// UsageGroup is a group of models that share quota buckets (for example
// "Gemini Models" or "Claude and GPT models").
//
// Fields:
//   - Name: display name used as the GROUP column.
//   - Description: optional description copied from agy.
//   - Buckets: quota windows (weekly, 5h, ...) in agy's order.
type UsageGroup struct {
	Name        string
	Description string
	Buckets     []UsageBucket
}

// UsageBucket is one quota window within a group.
//
// Fields:
//   - ID: stable agy bucket identifier (for example "gemini-weekly").
//   - Name/Description: optional human labels copied from agy.
//   - Window: quota window label such as "weekly" or "5h".
//   - RemainingFraction: remaining quota as a fraction in [0,1]; display code
//     rounds RemainingFraction*100.
//   - ResetTime: raw RFC3339 timestamp from agy (usually UTC with "Z") or empty
//     when the window has no reset. JSON output preserves it verbatim while the
//     table renders it in local time.
type UsageBucket struct {
	ID                string
	Name              string
	Description       string
	Window            string
	RemainingFraction float64
	ResetTime         string
}

// usageEnvelope mirrors the nested JSON emitted by `agy usage --json`:
// {"status":"...","response":"...","command":{"data":{"groups":[...]}}}.
// It exists only for unmarshalling; unknown fields are ignored.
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

// ParseUsage parses the JSON emitted by `agy --no-server usage --json` and
// returns the quota report.
//
// It rejects malformed JSON and any envelope whose status is not exactly
// "SUCCESS"; non-success errors include agy's trimmed response, or "no details"
// when the response is blank. Groups and buckets keep agy's ordering, and
// individual bucket fields are copied without validation.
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
