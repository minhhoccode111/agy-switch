package agy

import (
	"strings"
	"testing"
)

const sampleUsageJSON = `{
  "conversation_id": "",
  "status": "SUCCESS",
  "response": "Gemini Models\tWeekly Limit Remaining\t87%\t2027-01-03T05:30:51Z\n",
  "command": {
    "name": "usage",
    "data": {
      "groups": [
        {
          "name": "Gemini Models",
          "description": "Models within this group: Gemini Neon",
          "buckets": [
            {"id": "gemini-weekly", "name": "Weekly Limit Remaining", "window": "weekly", "remaining_fraction": 0.868955, "reset_time": "2027-01-03T05:30:51Z"},
            {"id": "gemini-5h", "name": "Five Hour Limit Remaining", "window": "5h", "remaining_fraction": 1}
          ]
        },
        {
          "name": "Claude and GPT models",
          "buckets": [
            {"id": "3p-weekly", "name": "Weekly Limit Remaining", "window": "weekly", "remaining_fraction": 1}
          ]
        }
      ]
    }
  }
}`

func TestParseUsageParsesGroupsAndBuckets(t *testing.T) {
	usage, err := ParseUsage([]byte(sampleUsageJSON))
	if err != nil {
		t.Fatalf("ParseUsage: %v", err)
	}
	if usage.Status != "SUCCESS" {
		t.Fatalf("Status = %q", usage.Status)
	}
	if len(usage.Groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(usage.Groups))
	}
	if usage.Groups[0].Name != "Gemini Models" {
		t.Fatalf("group name = %q", usage.Groups[0].Name)
	}
	if len(usage.Groups[0].Buckets) != 2 {
		t.Fatalf("buckets = %d, want 2", len(usage.Groups[0].Buckets))
	}
	b := usage.Groups[0].Buckets[0]
	if b.ID != "gemini-weekly" || b.Window != "weekly" || b.ResetTime != "2027-01-03T05:30:51Z" {
		t.Fatalf("bucket = %+v", b)
	}
	if b.RemainingFraction < 0.868 || b.RemainingFraction > 0.870 {
		t.Fatalf("RemainingFraction = %v", b.RemainingFraction)
	}
}

func TestParseUsageRejectsInvalidJSON(t *testing.T) {
	if _, err := ParseUsage([]byte("not json")); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseUsageRejectsNonSuccessStatus(t *testing.T) {
	_, err := ParseUsage([]byte(`{"status":"ERROR","response":"token expired"}`))
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "token expired") {
		t.Fatalf("error = %v, want response text included", err)
	}
}
