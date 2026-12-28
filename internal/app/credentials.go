// Package app contains the account switching logic independent of the CLI.
package app

import (
	"encoding/json"
	"fmt"
)

// Credential holds display metadata parsed from the credential JSON stored by
// agy in the keyring. Callers that need the exact credential keep the raw string.
type Credential struct {
	Email string
	Tier  string
}

type credentialView struct {
	IDTokenEmail    string `json:"id_token_email"`
	TierDisplayName string `json:"tier_display_name"`
}

// ParseCredential extracts display metadata from a stored credential.
func ParseCredential(raw string) (Credential, error) {
	var view credentialView
	if err := json.Unmarshal([]byte(raw), &view); err != nil {
		return Credential{}, fmt.Errorf("parse agy credential: %w", err)
	}
	return Credential{
		Email: view.IDTokenEmail,
		Tier:  view.TierDisplayName,
	}, nil
}
