package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"

	"github.com/minhhoccode111/agy-switch/internal/agy"
	"github.com/minhhoccode111/agy-switch/internal/keyring"
)

// Account management — overview.
//
// Manager is the state machine of agy-switch. agy itself has exactly one local
// login at a time, stored in the OS keyring under `service=gemini`,
// `username=antigravity-unified`, plus an empty marker file
// `~/.gemini/antigravity-unified-session`. agy-switch keeps independent copies
// of that credential in the same keyring under `service=agy-switch`,
// `username=<profile>` and swaps copies into the live slot on demand.
//
// Object graph:
//
//	keyring.Store    secret backend keyed by (service, username)
//	app.Manager      operations over the live slot and saved profiles
//	session.Marker   presence of agy's "signed in" marker file
//	agy.Runner       executes agy login/logout/usage
//	Profile          saved profile metadata + raw credential JSON
//
// Live-login invariant: a usable agy session requires both the live keyring
// credential and the marker file. Operations that replace the live credential
// snapshot both first and restore them on failure or cancellation. Usage
// performs sequential swaps because agy reads a single slot.
//
// Profile matching: profiles are matched to the active login by the
// credential's id_token_email (Current, active flags, refreshed-token sync). A
// profile name is validated by validateName before any keyring write.
//
// Flow (usage): snapshot live slot → sync refreshed active token into matching
// profiles → choose targets (one name or all profiles) → for each target swap
// credential into live slot, run `agy --no-server usage --json`, persist any
// token refresh back to the profile → always restore the original live slot and
// marker state. See Manager.Usage for the ordered contract and error handling.
//
// Design reference: README.md ("How it works").

// Keyring coordinates used by agy and agy-switch.
//
// agyService/agyUser is agy's single live login slot; profileService holds
// agy-switch's saved copies keyed by profile name.
const (
	agyService     = "gemini"
	agyUser        = "antigravity-unified"
	profileService = "agy-switch"
)

var (
	// ErrNotSignedIn means either the session marker or the live keyring
	// credential is missing, so agy has no usable signed-in account.
	ErrNotSignedIn = errors.New("not signed in to agy")
	// ErrProfileNotFound means no saved profile has the requested name;
	// getProfile and Remove wrap it with the profile name.
	ErrProfileNotFound = errors.New("saved account not found")
	// ErrProfileExists means a saved profile already uses the requested name and
	// force was not set; Save and Login wrap it with overwrite guidance.
	ErrProfileExists = errors.New("saved account already exists")
	// ErrNoProfiles means there are no saved profiles to operate on (interactive
	// switch or usage for all profiles).
	ErrNoProfiles = errors.New("no saved accounts; save one with: agy-switch save <name>")
)

// validName restricts profile names to a non-empty ASCII identifier beginning
// with a letter or digit so names are safe as keyring usernames and CLI
// arguments; dots, underscores, and hyphens are allowed after the first
// character.
var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Profile is a saved agy account together with its exact keyring credential.
//
// Fields:
//   - Name: validated profile name used as the keyring username under
//     profileService.
//   - Email: credential id_token_email; empty when agy omitted it.
//   - Tier: credential tier_display_name for display; empty when absent.
//   - raw: exact credential JSON stored in the keyring for this profile; kept
//     unexported so callers cannot accidentally log or persist tokens.
type Profile struct {
	Name  string
	Email string
	Tier  string
	raw   string
}

// Current describes the account agy currently uses.
//
// Fields:
//   - Email: live credential's id_token_email, empty if unknown.
//   - Tier: live credential's tier_display_name, empty if absent.
//   - ProfileName: first saved profile whose Email matches, empty if unsaved.
type Current struct {
	Email       string
	Tier        string
	ProfileName string
}

// Marker abstracts the session marker file agy requires alongside its keyring
// credential. Present==false makes the live login unusable even if a keyring
// secret exists (see Manager.getCurrentRaw).
type Marker interface {
	// Present reports whether the marker exists; an error means presence could
	// not be determined and callers must not assume signed out.
	Present() (bool, error)
	// Create ensures the marker exists with private permissions.
	Create() error
	// Delete removes the marker; a missing marker is not an error.
	Delete() error
}

// UsageEntry is the quota result (or error) for one saved account.
//
// Fields:
//   - Name/Email/Tier: profile identity copied before the swap so later errors
//     can still report which account failed.
//   - Active: true when this profile's email matched the login active before
//     Usage started and both live credential and marker were present.
//   - Usage: parsed quota report; meaningful only when Err is nil.
//   - Err: per-account failure (credential swap, agy usage invocation, token
//     sync). One account's failure does not abort the remaining targets.
type UsageEntry struct {
	Name   string
	Email  string
	Tier   string
	Active bool
	Usage  agy.Usage
	Err    error
}

// Manager implements account management on top of a keyring, a session marker,
// and an agy runner. It does not synchronize concurrent access: the CLI uses
// one Manager in one process and never mutates the live keyring slot
// concurrently.
//
// Fields:
//   - store: secret backend; keyring.SystemStore in production, in-memory fake
//     in tests.
//   - marker: agy session marker; session.FileMarker in production.
//   - runner: executes agy commands; agy.ExecRunner in production.
type Manager struct {
	store  keyring.Store
	marker Marker
	runner agy.Runner
}

// New creates a Manager from its adapters. All three dependencies must be
// non-nil; Manager does not own or close them.
func New(store keyring.Store, marker Marker, runner agy.Runner) *Manager {
	return &Manager{store: store, marker: marker, runner: runner}
}

// validateName checks name against validName and returns a descriptive error;
// it is called before keyring writes in Save and Login.
func validateName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("invalid account name %q: use letters, digits, '.', '_' or '-' (starting with a letter or digit)", name)
	}
	return nil
}

// getCurrentRaw returns the raw live agy credential only if both the marker and
// keyring secret exist. A missing marker or keyring entry maps to
// ErrNotSignedIn in either order; marker and keyring read failures are wrapped
// with context so callers can distinguish an unavailable keyring from a
// signed-out state.
func (m *Manager) getCurrentRaw() (string, error) {
	present, err := m.marker.Present()
	if err != nil {
		return "", fmt.Errorf("check agy session: %w", err)
	}
	if !present {
		return "", ErrNotSignedIn
	}
	raw, err := m.store.Get(agyService, agyUser)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNotSignedIn
	}
	if err != nil {
		return "", fmt.Errorf("read agy credential: %w", err)
	}
	return raw, nil
}

// getProfile reads and parses one saved profile. A missing keyring entry wraps
// ErrProfileNotFound with the profile name; keyring and credential parse
// failures are wrapped with the profile name for context.
func (m *Manager) getProfile(name string) (Profile, error) {
	raw, err := m.store.Get(profileService, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return Profile{}, fmt.Errorf("%w: %s", ErrProfileNotFound, name)
	}
	if err != nil {
		return Profile{}, fmt.Errorf("read saved account %q: %w", name, err)
	}
	cred, err := ParseCredential(raw)
	if err != nil {
		return Profile{}, fmt.Errorf("saved account %q: %w", name, err)
	}
	return Profile{Name: name, Email: cred.Email, Tier: cred.Tier, raw: raw}, nil
}

// ListProfiles returns all saved profiles sorted by name. Names are read from
// keyring.ListUsers then each profile is loaded with getProfile; entries deleted
// between the listing and read are skipped instead of failing the whole list.
// Any other store or parse error aborts the listing.
func (m *Manager) ListProfiles() ([]Profile, error) {
	names, err := m.store.ListUsers(profileService)
	if err != nil {
		return nil, fmt.Errorf("list saved accounts: %w", err)
	}
	sort.Strings(names)
	profiles := make([]Profile, 0, len(names))
	for _, name := range names {
		p, err := m.getProfile(name)
		if errors.Is(err, ErrProfileNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		profiles = append(profiles, p)
	}
	return profiles, nil
}

// Current returns the signed-in agy account and any matching saved profile. It
// requires both the marker and live keyring credential (ErrNotSignedIn
// otherwise), parses the live credential for display metadata, then picks the
// first saved profile (sorted by name) with the same email. An empty credential
// email suppresses matching and returns ProfileName empty without listing
// profiles; ListProfiles errors propagate.
func (m *Manager) Current() (Current, error) {
	raw, err := m.getCurrentRaw()
	if err != nil {
		return Current{}, err
	}
	cred, err := ParseCredential(raw)
	if err != nil {
		return Current{}, err
	}
	cur := Current{Email: cred.Email, Tier: cred.Tier}
	if cred.Email == "" {
		return cur, nil
	}
	profiles, err := m.ListProfiles()
	if err != nil {
		return Current{}, err
	}
	for _, p := range profiles {
		if p.Email == cred.Email {
			cur.ProfileName = p.Name
			break
		}
	}
	return cur, nil
}

// Save snapshots the currently signed-in account under name.
//
// It validates name, requires a live login (ErrNotSignedIn from getCurrentRaw),
// refuses to replace an existing profile unless force is set (wrapping
// ErrProfileExists), parses the credential for metadata, and writes the exact
// live secret under profileService/name. The live slot and marker are not
// modified.
func (m *Manager) Save(name string, force bool) (Profile, error) {
	if err := validateName(name); err != nil {
		return Profile{}, err
	}
	raw, err := m.getCurrentRaw()
	if err != nil {
		return Profile{}, err
	}
	if _, err := m.store.Get(profileService, name); err == nil && !force {
		return Profile{}, fmt.Errorf("%w: %s (use --force to overwrite)", ErrProfileExists, name)
	} else if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return Profile{}, fmt.Errorf("check saved account %q: %w", name, err)
	}
	cred, err := ParseCredential(raw)
	if err != nil {
		return Profile{}, err
	}
	if err := m.store.Set(profileService, name, raw); err != nil {
		return Profile{}, fmt.Errorf("save account %q: %w", name, err)
	}
	return Profile{Name: name, Email: cred.Email, Tier: cred.Tier, raw: raw}, nil
}

// syncProfileByRaw copies raw into every saved profile with the same email,
// preserving tokens refreshed by agy during normal use. Profiles with a
// different email, or whose stored raw value already matches, are left alone;
// credentials without an email cannot be matched and make the call a no-op.
// The first keyring write error aborts with the profile name; ListProfiles and
// parse errors also propagate.
func (m *Manager) syncProfileByRaw(raw string) error {
	cred, err := ParseCredential(raw)
	if err != nil {
		return err
	}
	if cred.Email == "" {
		return nil
	}
	profiles, err := m.ListProfiles()
	if err != nil {
		return err
	}
	for _, p := range profiles {
		if p.Email != cred.Email || p.raw == raw {
			continue
		}
		if err := m.store.Set(profileService, p.Name, raw); err != nil {
			return fmt.Errorf("update saved account %q: %w", p.Name, err)
		}
	}
	return nil
}

// Use switches agy to the saved account name.
//
// Flow:
//  1. Verify the target profile exists (ErrProfileNotFound otherwise).
//  2. If currently signed in, sync refreshed live tokens into matching saved
//     profiles; a signed-out or inconsistent marker state is allowed, other
//     errors abort before mutation.
//  3. Snapshot the live keyring secret (hadPrev) and marker presence; read
//     failures abort without changing anything.
//  4. Write the target raw credential into agy's live keyring slot.
//  5. Create the session marker. If Create fails, restore the previous live
//     secret (or delete it when none existed) and remove the marker when it was
//     absent before; the enabling error is joined with any rollback errors.
//
// The live slot write and marker creation are not atomic across a process kill;
// within normal error returns the snapshot is restored.
func (m *Manager) Use(name string) (Profile, error) {
	if _, err := m.getProfile(name); err != nil {
		return Profile{}, err
	}
	raw, err := m.getCurrentRaw()
	if err == nil {
		if err := m.syncProfileByRaw(raw); err != nil {
			return Profile{}, err
		}
	} else if !errors.Is(err, ErrNotSignedIn) {
		return Profile{}, err
	}

	target, err := m.getProfile(name)
	if err != nil {
		return Profile{}, err
	}

	prevRaw, prevErr := m.store.Get(agyService, agyUser)
	hadPrev := prevErr == nil
	if prevErr != nil && !errors.Is(prevErr, keyring.ErrNotFound) {
		return Profile{}, fmt.Errorf("read agy credential: %w", prevErr)
	}
	markerPresent, err := m.marker.Present()
	if err != nil {
		return Profile{}, fmt.Errorf("check agy session: %w", err)
	}

	if err := m.store.Set(agyService, agyUser, target.raw); err != nil {
		return Profile{}, fmt.Errorf("switch agy account: %w", err)
	}
	if err := m.marker.Create(); err != nil {
		base := fmt.Errorf("enable agy session: %w", err)
		var rollbackErrs []error
		if hadPrev {
			if rerr := m.store.Set(agyService, agyUser, prevRaw); rerr != nil {
				rollbackErrs = append(rollbackErrs, fmt.Errorf("restore previous agy credential: %w", rerr))
			}
		} else if derr := m.store.Delete(agyService, agyUser); derr != nil && !errors.Is(derr, keyring.ErrNotFound) {
			rollbackErrs = append(rollbackErrs, fmt.Errorf("clear agy credential: %w", derr))
		}
		if !markerPresent {
			if derr := m.marker.Delete(); derr != nil {
				rollbackErrs = append(rollbackErrs, fmt.Errorf("clear agy session: %w", derr))
			}
		}
		return Profile{}, errors.Join(append([]error{base}, rollbackErrs...)...)
	}
	return target, nil
}

// Remove deletes a saved account without touching the live agy slot or marker.
// A missing profile wraps ErrProfileNotFound with the name; keyring failures
// are wrapped for context.
func (m *Manager) Remove(name string) error {
	err := m.store.Delete(profileService, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("%w: %s", ErrProfileNotFound, name)
	}
	if err != nil {
		return fmt.Errorf("remove saved account %q: %w", name, err)
	}
	return nil
}

// restoreLogin restores the live agy credential and marker to a snapshot taken
// before a login attempt. When hadBackup is false it deletes any partial
// credential created during the attempt (ignoring ErrNotFound); when hadMarker
// is false it deletes the marker. Both halves always run so one failure does
// not skip the other, and all failures are returned joined.
func (m *Manager) restoreLogin(hadBackup bool, backup string, hadMarker bool) error {
	var errs []error
	if hadBackup {
		if err := m.store.Set(agyService, agyUser, backup); err != nil {
			errs = append(errs, fmt.Errorf("restore previous agy login: %w", err))
		}
	} else {
		err := m.store.Delete(agyService, agyUser)
		if err != nil && !errors.Is(err, keyring.ErrNotFound) {
			errs = append(errs, fmt.Errorf("clear incomplete agy login: %w", err))
		}
	}
	if hadMarker {
		if err := m.marker.Create(); err != nil {
			errs = append(errs, fmt.Errorf("restore agy session: %w", err))
		}
	} else {
		if err := m.marker.Delete(); err != nil {
			errs = append(errs, fmt.Errorf("clear agy session: %w", err))
		}
	}
	return errors.Join(errs...)
}

// Login signs in through agy and saves the resulting account under name.
//
// Flow:
//  1. Validate name and check whether the profile exists; an existing profile
//     without force fails with ErrProfileExists before agy is touched.
//  2. Snapshot the live keyring secret and marker presence for rollback.
//  3. Run agy logout, then agy login (passing noBrowser). A logout failure
//     aborts without login and without restore; a login failure restores the
//     snapshot (join errors) and returns the login error.
//  4. Read and parse the new live credential; missing or unreadable credentials
//     restore the snapshot and fail.
//  5. Create the session marker; failure restores the snapshot and fails.
//  6. Save the new raw credential under the profile name. If this final save
//     fails, the new agy login is left active (login already succeeded) and the
//     save error is returned; earlier rollback snapshots are not applied.
//
// The returned Profile holds display metadata; raw is kept internal.
func (m *Manager) Login(ctx context.Context, name string, noBrowser, force bool) (Profile, error) {
	if err := validateName(name); err != nil {
		return Profile{}, err
	}
	if _, err := m.store.Get(profileService, name); err == nil && !force {
		return Profile{}, fmt.Errorf("%w: %s (use --force to overwrite)", ErrProfileExists, name)
	} else if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return Profile{}, fmt.Errorf("check saved account %q: %w", name, err)
	}

	backup, backupErr := m.store.Get(agyService, agyUser)
	hadBackup := backupErr == nil
	if backupErr != nil && !errors.Is(backupErr, keyring.ErrNotFound) {
		return Profile{}, fmt.Errorf("read agy credential: %w", backupErr)
	}
	markerPresent, err := m.marker.Present()
	if err != nil {
		return Profile{}, fmt.Errorf("check agy session: %w", err)
	}

	if err := m.runner.Logout(ctx); err != nil {
		return Profile{}, err
	}
	if err := m.runner.Login(ctx, noBrowser); err != nil {
		if rerr := m.restoreLogin(hadBackup, backup, markerPresent); rerr != nil {
			return Profile{}, errors.Join(err, rerr)
		}
		return Profile{}, err
	}

	raw, err := m.store.Get(agyService, agyUser)
	if err != nil {
		base := fmt.Errorf("login did not produce a saved credential: %w", err)
		if rerr := m.restoreLogin(hadBackup, backup, markerPresent); rerr != nil {
			return Profile{}, errors.Join(base, rerr)
		}
		return Profile{}, base
	}
	cred, err := ParseCredential(raw)
	if err != nil {
		base := fmt.Errorf("login produced an unreadable credential: %w", err)
		if rerr := m.restoreLogin(hadBackup, backup, markerPresent); rerr != nil {
			return Profile{}, errors.Join(base, rerr)
		}
		return Profile{}, base
	}
	if err := m.marker.Create(); err != nil {
		base := fmt.Errorf("enable agy session: %w", err)
		if rerr := m.restoreLogin(hadBackup, backup, markerPresent); rerr != nil {
			return Profile{}, errors.Join(base, rerr)
		}
		return Profile{}, base
	}
	if err := m.store.Set(profileService, name, raw); err != nil {
		return Profile{}, fmt.Errorf("save account %q: %w", name, err)
	}
	return Profile{Name: name, Email: cred.Email, Tier: cred.Tier, raw: raw}, nil
}

// Usage checks quota for one saved account, or all of them when name is empty.
// The originally active agy credential and marker state are always restored
// before return, including on context cancellation.
//
// Flow:
//  1. Return immediately if ctx is already canceled, before touching any
//     credential.
//  2. Snapshot the live keyring secret (hadKeyring; ErrNotFound means absent,
//     other errors abort) and marker presence (hadMarker); signedIn is both.
//  3. When signed in, parse the active email and sync refreshed live tokens
//     into matching saved profiles.
//  4. Choose targets: name != "" loads that one profile (ErrProfileNotFound
//     otherwise); name == "" lists every saved profile (ErrNoProfiles if none).
//  5. Install a deferred restore: re-write the original live secret (or delete
//     the slot if none existed) and recreate (or delete) the marker according
//     to the snapshot. restoreRaw follows a refreshed token for the active
//     profile. Restore failures are joined into the named error; all restore
//     steps run even if one fails.
//  6. Ensure the marker exists so agy considers the temporary login signed in.
//  7. For each target in order: honor ctx cancellation; build an entry; swap
//     the target credential into the live slot (swap failure is recorded on the
//     entry and continues); call runner.Usage(ctx); read back the live slot and
//     if agy refreshed it, save it back to the profile and update restoreRaw
//     when this is the active profile; append the entry; stop if ctx was
//     canceled after the call. Per-account failures do not abort remaining
//     targets except cancellation.
//  8. Return the collected entries; setup errors and cancellation are returned
//     directly (partial entries may accompany cancellation), while per-account
//     failures live in UsageEntry.Err.
func (m *Manager) Usage(ctx context.Context, name string) (entries []UsageEntry, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	origRaw, origErr := m.store.Get(agyService, agyUser)
	hadKeyring := origErr == nil
	if origErr != nil && !errors.Is(origErr, keyring.ErrNotFound) {
		return nil, fmt.Errorf("read agy credential: %w", origErr)
	}
	markerPresent, err := m.marker.Present()
	if err != nil {
		return nil, fmt.Errorf("check agy session: %w", err)
	}
	hadMarker := markerPresent
	signedIn := hadKeyring && hadMarker

	var origEmail string
	if signedIn {
		cred, err := ParseCredential(origRaw)
		if err != nil {
			return nil, err
		}
		origEmail = cred.Email
		if err := m.syncProfileByRaw(origRaw); err != nil {
			return nil, err
		}
	}

	var targets []Profile
	if name != "" {
		p, err := m.getProfile(name)
		if err != nil {
			return nil, err
		}
		targets = []Profile{p}
	} else {
		profiles, err := m.ListProfiles()
		if err != nil {
			return nil, err
		}
		if len(profiles) == 0 {
			return nil, ErrNoProfiles
		}
		targets = profiles
	}

	restoreRaw := origRaw
	defer func() {
		var restoreErrs []error
		if hadKeyring {
			if err := m.store.Set(agyService, agyUser, restoreRaw); err != nil {
				restoreErrs = append(restoreErrs, fmt.Errorf("restore agy credential: %w", err))
			}
		} else {
			err := m.store.Delete(agyService, agyUser)
			if err != nil && !errors.Is(err, keyring.ErrNotFound) {
				restoreErrs = append(restoreErrs, fmt.Errorf("clear temporary agy credential: %w", err))
			}
		}
		if hadMarker {
			if err := m.marker.Create(); err != nil {
				restoreErrs = append(restoreErrs, fmt.Errorf("restore agy session: %w", err))
			}
		} else {
			if err := m.marker.Delete(); err != nil {
				restoreErrs = append(restoreErrs, fmt.Errorf("clear temporary agy session: %w", err))
			}
		}
		if len(restoreErrs) > 0 {
			rerr := fmt.Errorf("restore agy login: %w", errors.Join(restoreErrs...))
			if err != nil {
				err = errors.Join(err, rerr)
			} else {
				err = rerr
			}
		}
	}()

	if err := m.marker.Create(); err != nil {
		return nil, fmt.Errorf("enable agy session: %w", err)
	}

	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return entries, err
		}
		entry := UsageEntry{
			Name:   target.Name,
			Email:  target.Email,
			Tier:   target.Tier,
			Active: signedIn && target.Email == origEmail,
		}
		if err := m.store.Set(agyService, agyUser, target.raw); err != nil {
			entry.Err = fmt.Errorf("switch agy to %s: %w", target.Name, err)
			entries = append(entries, entry)
			continue
		}
		usage, uerr := m.runner.Usage(ctx)
		entry.Usage = usage
		entry.Err = uerr

		updatedRaw, rerr := m.store.Get(agyService, agyUser)
		if rerr == nil {
			if updatedRaw != target.raw {
				if serr := m.store.Set(profileService, target.Name, updatedRaw); serr != nil {
					entry.Err = errors.Join(entry.Err, fmt.Errorf("update saved account %q: %w", target.Name, serr))
				}
				if entry.Active {
					restoreRaw = updatedRaw
				}
			}
		} else if uerr == nil {
			entry.Err = fmt.Errorf("read credential after usage for %s: %w", target.Name, rerr)
		}
		entries = append(entries, entry)
		if err := ctx.Err(); err != nil {
			return entries, err
		}
	}
	return entries, nil
}
