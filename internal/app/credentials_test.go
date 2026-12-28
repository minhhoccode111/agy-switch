package app

import "testing"

func TestParseCredential(t *testing.T) {
	raw := `{"token":{"access_token":"tok"},"auth_method":"consumer","id_token_email":"me@example.com","tier_display_name":"Google AI Pro"}`
	cred, err := ParseCredential(raw)
	if err != nil {
		t.Fatalf("ParseCredential: %v", err)
	}
	if cred.Email != "me@example.com" {
		t.Fatalf("Email = %q", cred.Email)
	}
	if cred.Tier != "Google AI Pro" {
		t.Fatalf("Tier = %q", cred.Tier)
	}
	if cred.Raw != raw {
		t.Fatalf("Raw was not preserved")
	}
}

func TestParseCredentialRejectsInvalidJSON(t *testing.T) {
	if _, err := ParseCredential("{not json"); err == nil {
		t.Fatal("expected error")
	}
}
