package ui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func TestHuhPickerSelectsValue(t *testing.T) {
	var out bytes.Buffer
	p := HuhPicker{
		Accessible: true,
		In:         strings.NewReader("2\n"),
		Out:        &out,
	}
	got, err := p.Pick(context.Background(), "Choose account", []Option{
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

func TestHuhPickerAccessibleRepromptsOnInvalidInput(t *testing.T) {
	var out bytes.Buffer
	p := HuhPicker{
		Accessible: true,
		In:         strings.NewReader("0\nnope\n3\n1\n"),
		Out:        &out,
	}
	got, err := p.Pick(context.Background(), "Choose account", []Option{
		{Label: "personal", Value: "personal"},
		{Label: "work", Value: "work"},
	})
	if err != nil {
		t.Fatalf("Pick: %v", err)
	}
	if got != "personal" {
		t.Fatalf("Pick = %q, want %q", got, "personal")
	}
	if !strings.Contains(out.String(), "Invalid: must be a number between 1 and 2") {
		t.Fatalf("expected invalid-input notice in %q", out.String())
	}
}

func TestHuhPickerAccessibleEOFReturnsCancelled(t *testing.T) {
	var out bytes.Buffer
	p := HuhPicker{
		Accessible: true,
		In:         strings.NewReader(""),
		Out:        &out,
	}
	if _, err := p.Pick(context.Background(), "Choose account", []Option{
		{Label: "personal", Value: "personal"},
	}); !errors.Is(err, ErrCancelled) {
		t.Fatalf("Pick error = %v, want ErrCancelled", err)
	}
}

func TestHuhPickerAccessibleValidSelectionAtEOF(t *testing.T) {
	var out bytes.Buffer
	p := HuhPicker{
		Accessible: true,
		In:         strings.NewReader("1"),
		Out:        &out,
	}
	got, err := p.Pick(context.Background(), "Choose account", []Option{
		{Label: "personal", Value: "personal"},
	})
	if err != nil {
		t.Fatalf("Pick: %v", err)
	}
	if got != "personal" {
		t.Fatalf("Pick = %q, want %q", got, "personal")
	}
}

func TestHuhPickerAccessibleContextCancellation(t *testing.T) {
	pr, pw := io.Pipe()
	defer pw.Close()
	defer pr.Close()

	var out bytes.Buffer
	p := HuhPicker{
		Accessible: true,
		In:         pr,
		Out:        &out,
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)

	start := time.Now()
	_, err := p.Pick(ctx, "Choose account", []Option{
		{Label: "personal", Value: "personal"},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Pick error = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Pick took %v after cancellation", elapsed)
	}
}

func TestHuhPickerPreCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var out bytes.Buffer
	p := HuhPicker{
		Accessible: true,
		In:         strings.NewReader("1\n"),
		Out:        &out,
	}
	if _, err := p.Pick(ctx, "Choose account", []Option{
		{Label: "personal", Value: "personal"},
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Pick error = %v, want context.Canceled", err)
	}
}

func TestHuhPickerEmptyOptions(t *testing.T) {
	p := HuhPicker{Accessible: true}
	if _, err := p.Pick(context.Background(), "Choose account", nil); err == nil {
		t.Fatal("expected error for empty options")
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
