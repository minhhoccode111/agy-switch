package ui

import (
	"bytes"
	"strings"
	"testing"
)

func TestHuhPickerSelectsValue(t *testing.T) {
	var out bytes.Buffer
	p := HuhPicker{
		Accessible: true,
		In:         strings.NewReader("2\n"),
		Out:        &out,
	}
	got, err := p.Pick("Choose account", []Option{
		{Label: "personal — p@example.com", Value: "personal"},
		{Label: "work — w@example.com", Value: "work"},
	})
	if err != nil {
		t.Fatalf("Pick: %v", err)
	}
	if got != "work" {
		t.Fatalf("Pick = %q, want %q", got, "work")
	}
	text := out.String()
	if !strings.Contains(text, "personal — p@example.com") || !strings.Contains(text, "work — w@example.com") {
		t.Fatalf("output missing options: %q", text)
	}
}

func TestHuhPickerAccessibleMode(t *testing.T) {
	t.Setenv("AGY_SWITCH_ACCESSIBLE", "")
	if (HuhPicker{}).accessible() {
		t.Fatal("accessible mode should be off by default")
	}
	if !(HuhPicker{Accessible: true}).accessible() {
		t.Fatal("Accessible field should enable accessible mode")
	}
	for _, value := range []string{"1", "true", "TRUE"} {
		t.Setenv("AGY_SWITCH_ACCESSIBLE", value)
		if !(HuhPicker{}).accessible() {
			t.Fatalf("AGY_SWITCH_ACCESSIBLE=%q should enable accessible mode", value)
		}
	}
	for _, value := range []string{"0", "false", "bogus"} {
		t.Setenv("AGY_SWITCH_ACCESSIBLE", value)
		if (HuhPicker{}).accessible() {
			t.Fatalf("AGY_SWITCH_ACCESSIBLE=%q should not enable accessible mode", value)
		}
	}
}
