// Package app implements agy-switch's account management independently of CLI
// wiring and concrete OS adapters.
//
// Manager coordinates keyring.Store, session.Marker, and agy.Runner to save,
// switch, remove, log in, and check quota for saved agy profiles. Credentials
// are stored verbatim in the keyring; only display metadata is parsed here, and
// nothing sensitive is written to disk.
package app

import (
	"encoding/json"
	"fmt"
)

// Credential holds display metadata parsed from the credential JSON stored by
// agy in the keyring. Callers that need the exact credential keep the raw string
// because agy credentials contain additional fields that must be preserved
// verbatim across swaps and token refreshes.
//
// Fields:
//   - Email: id_token_email used to match the active login to a saved profile;
//     empty when agy omitted it.
//   - Tier: tier_display_name for display; empty when agy did not populate it
//     (for example older logins or plans without a display tier).
type Credential struct {
	Email string
	Tier  string
}

// credentialView is the minimal JSON shape ParseCredential needs; all other
// credential fields (tokens, auth_method, unified, ...) are intentionally
// ignored here because callers keep the raw JSON intact.
type credentialView struct {
	IDTokenEmail    string `json:"id_token_email"`
	TierDisplayName string `json:"tier_display_name"`
}

// ParseCredential extracts display metadata from a stored credential without
// modifying it. It returns an error wrapping the JSON decode failure when raw
// is not valid credential JSON; missing email/tier fields decode as empty
// strings rather than errors.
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
