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
