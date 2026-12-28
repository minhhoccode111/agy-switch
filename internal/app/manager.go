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

const (
	agyService     = "gemini"
	agyUser        = "antigravity-unified"
	profileService = "agy-switch"
)

var (
	// ErrNotSignedIn means agy has no credential in the keyring.
	ErrNotSignedIn = errors.New("not signed in to agy")
	// ErrProfileNotFound means no saved account has that name.
	ErrProfileNotFound = errors.New("saved account not found")
	// ErrProfileExists means a saved account already uses that name.
	ErrProfileExists = errors.New("saved account already exists")
	// ErrNoProfiles means there are no saved accounts to operate on.
	ErrNoProfiles = errors.New("no saved accounts; save one with: agy-switch save <name>")
)

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Profile is a saved account. raw is the exact credential JSON.
type Profile struct {
	Name  string
	Email string
	Tier  string
	raw   string
}

// Current describes the account agy currently uses.
type Current struct {
	Email       string
	Tier        string
	ProfileName string
}

// Marker is the session file agy requires alongside its keyring credential.
type Marker interface {
	Present() (bool, error)
	Create() error
	Delete() error
}

// UsageEntry is the quota result (or error) for one saved account.
type UsageEntry struct {
	Name   string
	Email  string
	Tier   string
	Active bool
	Usage  agy.Usage
	Err    error
}

// Manager implements account management on top of a keyring and agy runner.
type Manager struct {
	store  keyring.Store
	marker Marker
	runner agy.Runner
}

// New creates a Manager.
func New(store keyring.Store, marker Marker, runner agy.Runner) *Manager {
	return &Manager{store: store, marker: marker, runner: runner}
}

func validateName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("invalid account name %q: use letters, digits, '.', '_' or '-' (starting with a letter or digit)", name)
	}
	return nil
}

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

// ListProfiles returns saved accounts sorted by name.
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

// Current returns the signed-in agy account and any matching saved profile.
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
// preserving tokens refreshed by agy during normal use.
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

// Remove deletes a saved account.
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
// If login fails, the previous agy credential is restored.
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

// Usage checks quota for one saved account, or all of them when name is
// empty. The originally active agy credential is always restored.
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
