package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/minhhoccode111/agy-switch/internal/agy"
	"github.com/minhhoccode111/agy-switch/internal/keyring"
)

func credJSON(email, tier, token string) string {
	return fmt.Sprintf(`{"token":{"access_token":"%s","refresh_token":"r-%s"},"id_token_email":%q,"tier_display_name":%q}`, token, token, email, tier)
}

type fakeStore struct {
	data   map[string]map[string]string
	setErr func(service, user, secret string) error
}

func newFakeStore() *fakeStore {
	return &fakeStore{data: map[string]map[string]string{}}
}

func (s *fakeStore) Get(service, user string) (string, error) {
	if svc, ok := s.data[service]; ok {
		if v, ok := svc[user]; ok {
			return v, nil
		}
	}
	return "", keyring.ErrNotFound
}

func (s *fakeStore) Set(service, user, secret string) error {
	if s.setErr != nil {
		if err := s.setErr(service, user, secret); err != nil {
			return err
		}
	}
	if s.data[service] == nil {
		s.data[service] = map[string]string{}
	}
	s.data[service][user] = secret
	return nil
}

func (s *fakeStore) Delete(service, user string) error {
	if svc, ok := s.data[service]; ok {
		if _, ok := svc[user]; ok {
			delete(svc, user)
			return nil
		}
	}
	return keyring.ErrNotFound
}

func (s *fakeStore) ListUsers(service string) ([]string, error) {
	var users []string
	for u := range s.data[service] {
		users = append(users, u)
	}
	sort.Strings(users)
	return users, nil
}

type fakeRunner struct {
	store    *fakeStore
	logins   []bool
	logouts  int
	usages   int
	usageCtx context.Context
	loginFn  func(noBrowser bool) error
	logoutFn func() error
	usageFn  func() (agy.Usage, error)
}

func (r *fakeRunner) Login(_ context.Context, noBrowser bool) error {
	r.logins = append(r.logins, noBrowser)
	if r.loginFn != nil {
		return r.loginFn(noBrowser)
	}
	return nil
}

func (r *fakeRunner) Logout(_ context.Context) error {
	r.logouts++
	if r.logoutFn != nil {
		return r.logoutFn()
	}
	return nil
}

func (r *fakeRunner) Usage(ctx context.Context) (agy.Usage, error) {
	r.usages++
	r.usageCtx = ctx
	if r.usageFn != nil {
		return r.usageFn()
	}
	return agy.Usage{Status: "SUCCESS"}, nil
}

type fakeMarker struct {
	present    bool
	presentErr error
	createErr  error
	deleteErr  error
	creates    int
	deletes    int
}

func (m *fakeMarker) Present() (bool, error) {
	if m.presentErr != nil {
		return false, m.presentErr
	}
	return m.present, nil
}

func (m *fakeMarker) Create() error {
	m.creates++
	if m.createErr != nil {
		return m.createErr
	}
	m.present = true
	return nil
}

func (m *fakeMarker) Delete() error {
	m.deletes++
	if m.deleteErr != nil {
		return m.deleteErr
	}
	m.present = false
	return nil
}

type fakeLocker struct {
	locks     int
	unlocks   int
	held      bool
	lockErr   error
	unlockErr error
	onUnlock  func()
}

func (l *fakeLocker) Lock(ctx context.Context) (func() error, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if l.lockErr != nil {
		return nil, l.lockErr
	}
	l.locks++
	l.held = true
	return func() error {
		if l.onUnlock != nil {
			l.onUnlock()
		}
		l.unlocks++
		l.held = false
		return l.unlockErr
	}, nil
}

func newTestManagerWithLocker() (*Manager, *fakeStore, *fakeMarker, *fakeRunner, *fakeLocker) {
	store := newFakeStore()
	marker := &fakeMarker{present: true}
	runner := &fakeRunner{store: store}
	locker := &fakeLocker{}
	return New(store, marker, runner, locker), store, marker, runner, locker
}

func newTestManagerWithMarker() (*Manager, *fakeStore, *fakeMarker, *fakeRunner) {
	m, store, marker, runner, _ := newTestManagerWithLocker()
	return m, store, marker, runner
}

func newTestManager() (*Manager, *fakeStore, *fakeRunner) {
	m, store, _, runner := newTestManagerWithMarker()
	return m, store, runner
}

func TestCurrentNotSignedIn(t *testing.T) {
	m, _, _ := newTestManager()
	if _, err := m.Current(); !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("Current error = %v, want ErrNotSignedIn", err)
	}
}

func TestCurrentReturnsActiveProfileName(t *testing.T) {
	m, store, _ := newTestManager()
	store.Set(agyService, agyUser, credJSON("a@example.com", "Pro", "one"))
	store.Set(profileService, "work", credJSON("a@example.com", "Pro", "old"))

	cur, err := m.Current()
	if err != nil {
		t.Fatalf("Current: %v", err)
	}
	if cur.Email != "a@example.com" || cur.Tier != "Pro" || cur.ProfileName != "work" {
		t.Fatalf("Current = %+v", cur)
	}
}

func TestCurrentNotSignedInWhenMarkerMissing(t *testing.T) {
	m, store, marker, _ := newTestManagerWithMarker()
	store.Set(agyService, agyUser, credJSON("a@example.com", "Pro", "one"))
	marker.present = false
	if _, err := m.Current(); !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("Current error = %v, want ErrNotSignedIn", err)
	}
}

func TestCurrentWithoutSavedProfile(t *testing.T) {
	m, store, _ := newTestManager()
	store.Set(agyService, agyUser, credJSON("a@example.com", "Pro", "one"))

	cur, err := m.Current()
	if err != nil {
		t.Fatalf("Current: %v", err)
	}
	if cur.ProfileName != "" {
		t.Fatalf("ProfileName = %q, want empty", cur.ProfileName)
	}
}

func TestListProfilesSorted(t *testing.T) {
	m, store, _ := newTestManager()
	store.Set(profileService, "work", credJSON("w@example.com", "Pro", "w"))
	store.Set(profileService, "personal", credJSON("p@example.com", "Free", "p"))

	profiles, err := m.ListProfiles()
	if err != nil {
		t.Fatalf("ListProfiles: %v", err)
	}
	if len(profiles) != 2 {
		t.Fatalf("profiles = %d, want 2", len(profiles))
	}
	if profiles[0].Name != "personal" || profiles[1].Name != "work" {
		t.Fatalf("order = %q, %q", profiles[0].Name, profiles[1].Name)
	}
	if profiles[0].Email != "p@example.com" || profiles[0].Tier != "Free" {
		t.Fatalf("profile = %+v", profiles[0])
	}
}

func TestSaveNotSignedIn(t *testing.T) {
	m, _, _ := newTestManager()
	if _, err := m.Save(context.Background(), "work", false); !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("Save error = %v, want ErrNotSignedIn", err)
	}
}

func TestSaveStoresProfile(t *testing.T) {
	m, store, _ := newTestManager()
	raw := credJSON("a@example.com", "Pro", "one")
	store.Set(agyService, agyUser, raw)

	p, err := m.Save(context.Background(), "work", false)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if p.Name != "work" || p.Email != "a@example.com" || p.Tier != "Pro" {
		t.Fatalf("profile = %+v", p)
	}
	got, err := store.Get(profileService, "work")
	if err != nil || got != raw {
		t.Fatalf("stored secret = %q, %v; want raw credential", got, err)
	}
}

func TestSaveRefusesExistingWithoutForce(t *testing.T) {
	m, store, _ := newTestManager()
	store.Set(agyService, agyUser, credJSON("new@example.com", "Pro", "new"))
	store.Set(profileService, "work", credJSON("old@example.com", "Pro", "old"))

	if _, err := m.Save(context.Background(), "work", false); !errors.Is(err, ErrProfileExists) {
		t.Fatalf("Save error = %v, want ErrProfileExists", err)
	}
	got, _ := store.Get(profileService, "work")
	if !strings.Contains(got, "old@example.com") {
		t.Fatalf("existing profile was modified: %q", got)
	}

	if _, err := m.Save(context.Background(), "work", true); err != nil {
		t.Fatalf("Save --force: %v", err)
	}
	got, _ = store.Get(profileService, "work")
	if !strings.Contains(got, "new@example.com") {
		t.Fatalf("profile was not overwritten: %q", got)
	}
}

func TestSaveRejectsInvalidName(t *testing.T) {
	m, store, _ := newTestManager()
	store.Set(agyService, agyUser, credJSON("a@example.com", "Pro", "one"))
	for _, name := range []string{"", "bad name", "-dash", "semi;colon"} {
		if _, err := m.Save(context.Background(), name, false); err == nil {
			t.Fatalf("Save(%q) succeeded, want error", name)
		}
	}
}

func TestUseNotFound(t *testing.T) {
	m, _, _ := newTestManager()
	if _, err := m.Use(context.Background(), "missing"); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("Use error = %v, want ErrProfileNotFound", err)
	}
}

func TestUseSwapsCredentialAndSyncsCurrent(t *testing.T) {
	m, store, _ := newTestManager()
	currentFresh := credJSON("a@example.com", "Pro", "fresh")
	store.Set(agyService, agyUser, currentFresh)
	store.Set(profileService, "personal", credJSON("a@example.com", "Pro", "stale"))
	store.Set(profileService, "work", credJSON("b@example.com", "Pro", "work-token"))

	p, err := m.Use(context.Background(), "work")
	if err != nil {
		t.Fatalf("Use: %v", err)
	}
	if p.Name != "work" || p.Email != "b@example.com" {
		t.Fatalf("returned profile = %+v", p)
	}
	got, _ := store.Get(agyService, agyUser)
	if got != credJSON("b@example.com", "Pro", "work-token") {
		t.Fatalf("agy slot = %q, want work credential", got)
	}
	synced, _ := store.Get(profileService, "personal")
	if synced != currentFresh {
		t.Fatalf("personal profile = %q, want refreshed current credential", synced)
	}
}

func TestUseCreatesMarkerWhenSignedOut(t *testing.T) {
	m, store, marker, _ := newTestManagerWithMarker()
	marker.present = false
	store.Set(profileService, "work", credJSON("b@example.com", "Pro", "work-token"))

	if _, err := m.Use(context.Background(), "work"); err != nil {
		t.Fatalf("Use: %v", err)
	}
	if !marker.present || marker.creates == 0 {
		t.Fatalf("marker present=%v creates=%d, want created", marker.present, marker.creates)
	}
}

func TestUseAlreadyActiveUsesFreshCredential(t *testing.T) {
	m, store, _ := newTestManager()
	fresh := credJSON("a@example.com", "Pro", "fresh")
	store.Set(agyService, agyUser, fresh)
	store.Set(profileService, "personal", credJSON("a@example.com", "Pro", "stale"))

	if _, err := m.Use(context.Background(), "personal"); err != nil {
		t.Fatalf("Use: %v", err)
	}
	got, _ := store.Get(agyService, agyUser)
	if got != fresh {
		t.Fatalf("agy slot = %q, want fresh credential", got)
	}
	profile, _ := store.Get(profileService, "personal")
	if profile != fresh {
		t.Fatalf("profile = %q, want fresh credential", profile)
	}
}

func TestUseWhenSignedOut(t *testing.T) {
	m, store, _ := newTestManager()
	store.Set(profileService, "work", credJSON("b@example.com", "Pro", "work-token"))

	if _, err := m.Use(context.Background(), "work"); err != nil {
		t.Fatalf("Use: %v", err)
	}
	got, _ := store.Get(agyService, agyUser)
	if !strings.Contains(got, "work-token") {
		t.Fatalf("agy slot = %q, want work credential", got)
	}
}

func TestUseRollsBackCredentialWhenMarkerCreateFails(t *testing.T) {
	m, store, marker, _ := newTestManagerWithMarker()
	original := credJSON("a@example.com", "Pro", "orig")
	store.Set(agyService, agyUser, original)
	store.Set(profileService, "work", credJSON("b@example.com", "Pro", "work"))
	marker.createErr = errors.New("read-only")

	_, err := m.Use(context.Background(), "work")
	if err == nil || !strings.Contains(err.Error(), "enable agy session") {
		t.Fatalf("Use error = %v, want enable agy session", err)
	}
	got, getErr := store.Get(agyService, agyUser)
	if getErr != nil || got != original {
		t.Fatalf("agy slot = %q, %v; want restored original", got, getErr)
	}
}

func TestUseRollsBackCredentialWhenMarkerCreateFailsAndSignedOut(t *testing.T) {
	m, store, marker, _ := newTestManagerWithMarker()
	marker.present = false
	store.Set(profileService, "work", credJSON("b@example.com", "Pro", "work"))
	marker.createErr = errors.New("read-only")

	_, err := m.Use(context.Background(), "work")
	if err == nil || !strings.Contains(err.Error(), "enable agy session") {
		t.Fatalf("Use error = %v, want enable agy session", err)
	}
	if _, getErr := store.Get(agyService, agyUser); !errors.Is(getErr, keyring.ErrNotFound) {
		t.Fatalf("agy slot should be cleared, got err %v", getErr)
	}
}

func TestUseRollsBackCredentialPreservingInconsistentSlot(t *testing.T) {
	m, store, marker, _ := newTestManagerWithMarker()
	original := credJSON("a@example.com", "Pro", "orig")
	store.Set(agyService, agyUser, original)
	marker.present = false
	store.Set(profileService, "work", credJSON("b@example.com", "Pro", "work"))
	marker.createErr = errors.New("read-only")

	if _, err := m.Use(context.Background(), "work"); err == nil {
		t.Fatal("expected error")
	}
	got, getErr := store.Get(agyService, agyUser)
	if getErr != nil || got != original {
		t.Fatalf("agy slot = %q, %v; want original keyring value preserved", got, getErr)
	}
}

func TestUseJoinsMarkerAndRollbackErrors(t *testing.T) {
	m, store, marker, _ := newTestManagerWithMarker()
	original := credJSON("a@example.com", "Pro", "orig")
	store.Set(agyService, agyUser, original)
	store.Set(profileService, "work", credJSON("b@example.com", "Pro", "work"))
	markerErr := errors.New("marker denied")
	rollbackErr := errors.New("rollback denied")
	marker.createErr = markerErr
	store.setErr = func(service, _ string, secret string) error {
		if service == agyService && secret == original {
			return rollbackErr
		}
		return nil
	}

	_, err := m.Use(context.Background(), "work")
	if !errors.Is(err, markerErr) || !errors.Is(err, rollbackErr) {
		t.Fatalf("Use error = %v, want marker and rollback errors", err)
	}
}

func TestRemove(t *testing.T) {
	m, store, _ := newTestManager()
	store.Set(profileService, "work", credJSON("b@example.com", "Pro", "work-token"))

	if err := m.Remove("work"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := store.Get(profileService, "work"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("profile still present: %v", err)
	}
	if err := m.Remove("work"); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("Remove missing error = %v, want ErrProfileNotFound", err)
	}
}

func TestLoginRefusesExistingWithoutForceBeforeLoggingOut(t *testing.T) {
	m, store, runner := newTestManager()
	original := credJSON("old@example.com", "Pro", "old")
	store.Set(agyService, agyUser, original)
	store.Set(profileService, "work", credJSON("existing@example.com", "Pro", "existing"))

	if _, err := m.Login(context.Background(), "work", false, false); !errors.Is(err, ErrProfileExists) {
		t.Fatalf("Login error = %v, want ErrProfileExists", err)
	}
	if runner.logouts != 0 || len(runner.logins) != 0 {
		t.Fatalf("runner was called: logouts=%d logins=%v", runner.logouts, runner.logins)
	}
	if got, _ := store.Get(agyService, agyUser); got != original {
		t.Fatalf("current credential changed: %q", got)
	}
}

func TestLoginSuccessSavesProfile(t *testing.T) {
	m, store, runner := newTestManager()
	store.Set(agyService, agyUser, credJSON("old@example.com", "Pro", "old"))
	newRaw := credJSON("new@example.com", "Pro", "new")
	runner.logoutFn = func() error {
		return store.Delete(agyService, agyUser)
	}
	runner.loginFn = func(_ bool) error {
		return store.Set(agyService, agyUser, newRaw)
	}

	p, err := m.Login(context.Background(), "work", true, false)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if p.Name != "work" || p.Email != "new@example.com" {
		t.Fatalf("profile = %+v", p)
	}
	if runner.logouts != 1 || len(runner.logins) != 1 || !runner.logins[0] {
		t.Fatalf("runner calls: logouts=%d logins=%v", runner.logouts, runner.logins)
	}
	if got, _ := store.Get(profileService, "work"); got != newRaw {
		t.Fatalf("saved profile = %q, want new credential", got)
	}
	if got, _ := store.Get(agyService, agyUser); got != newRaw {
		t.Fatalf("agy slot = %q, want new credential", got)
	}
}

func TestLoginRestoresPreviousOnLoginFailure(t *testing.T) {
	m, store, runner := newTestManager()
	original := credJSON("old@example.com", "Pro", "old")
	store.Set(agyService, agyUser, original)
	loginErr := errors.New("oauth cancelled")
	runner.logoutFn = func() error { return store.Delete(agyService, agyUser) }
	runner.loginFn = func(_ bool) error { return loginErr }

	_, err := m.Login(context.Background(), "work", false, false)
	if !errors.Is(err, loginErr) {
		t.Fatalf("Login error = %v, want %v", err, loginErr)
	}
	if got, _ := store.Get(agyService, agyUser); got != original {
		t.Fatalf("agy slot = %q, want restored original", got)
	}
	if _, err := store.Get(profileService, "work"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("profile should not be saved: %v", err)
	}
}

func TestLoginRestoresPreviousWhenNoCredentialAppears(t *testing.T) {
	m, store, runner := newTestManager()
	original := credJSON("old@example.com", "Pro", "old")
	store.Set(agyService, agyUser, original)
	runner.logoutFn = func() error { return store.Delete(agyService, agyUser) }

	_, err := m.Login(context.Background(), "work", false, false)
	if err == nil {
		t.Fatal("expected error when login produced no credential")
	}
	if got, _ := store.Get(agyService, agyUser); got != original {
		t.Fatalf("agy slot = %q, want restored original", got)
	}
}

func TestLoginLogoutFailureAborts(t *testing.T) {
	m, store, runner := newTestManager()
	original := credJSON("old@example.com", "Pro", "old")
	store.Set(agyService, agyUser, original)
	logoutErr := errors.New("logout failed")
	runner.logoutFn = func() error { return logoutErr }

	_, err := m.Login(context.Background(), "work", false, false)
	if !errors.Is(err, logoutErr) {
		t.Fatalf("Login error = %v, want %v", err, logoutErr)
	}
	if len(runner.logins) != 0 {
		t.Fatalf("login should not run after logout failure")
	}
	if got, _ := store.Get(agyService, agyUser); got != original {
		t.Fatalf("agy slot changed: %q", got)
	}
}

func TestLoginRestoresMarkerOnFailure(t *testing.T) {
	m, store, marker, runner := newTestManagerWithMarker()
	original := credJSON("old@example.com", "Pro", "old")
	store.Set(agyService, agyUser, original)
	runner.logoutFn = func() error {
		marker.present = false
		return store.Delete(agyService, agyUser)
	}
	runner.loginFn = func(_ bool) error { return errors.New("failed") }

	if _, err := m.Login(context.Background(), "work", false, false); err == nil {
		t.Fatal("expected error")
	}
	if !marker.present {
		t.Fatal("marker was not restored")
	}
	if got, _ := store.Get(agyService, agyUser); got != original {
		t.Fatalf("agy slot = %q, want original", got)
	}
}

func TestLoginWithoutPreviousLeavesSignedOutOnFailure(t *testing.T) {
	m, store, marker, runner := newTestManagerWithMarker()
	marker.present = false
	runner.logoutFn = func() error {
		return store.Delete(agyService, agyUser)
	}
	runner.loginFn = func(_ bool) error { return errors.New("failed") }

	if _, err := m.Login(context.Background(), "work", false, false); err == nil {
		t.Fatal("expected error")
	}
	if _, err := store.Get(agyService, agyUser); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("agy slot should stay empty: %v", err)
	}
	if marker.present {
		t.Fatal("marker should remain absent")
	}
}

func TestLoginSuccessEnsuresMarker(t *testing.T) {
	m, store, marker, runner := newTestManagerWithMarker()
	marker.present = false
	runner.loginFn = func(_ bool) error {
		return store.Set(agyService, agyUser, credJSON("new@example.com", "Pro", "new"))
	}

	if _, err := m.Login(context.Background(), "work", false, false); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if !marker.present {
		t.Fatal("marker was not created after login")
	}
}

func TestLoginForceOverwritesProfile(t *testing.T) {
	m, store, runner := newTestManager()
	store.Set(profileService, "work", credJSON("old@example.com", "Pro", "old"))
	newRaw := credJSON("new@example.com", "Pro", "new")
	runner.logoutFn = func() error {
		_ = store.Delete(agyService, agyUser)
		return nil
	}
	runner.loginFn = func(_ bool) error {
		return store.Set(agyService, agyUser, newRaw)
	}

	if _, err := m.Login(context.Background(), "work", false, true); err != nil {
		t.Fatalf("Login --force: %v", err)
	}
	if got, _ := store.Get(profileService, "work"); got != newRaw {
		t.Fatalf("profile = %q, want new", got)
	}
}

func TestUsageNoProfiles(t *testing.T) {
	m, _, _ := newTestManager()
	if _, err := m.Usage(context.Background(), ""); !errors.Is(err, ErrNoProfiles) {
		t.Fatalf("Usage error = %v, want ErrNoProfiles", err)
	}
}

func TestUsageUnknownProfile(t *testing.T) {
	m, _, _ := newTestManager()
	if _, err := m.Usage(context.Background(), "missing"); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("Usage error = %v, want ErrProfileNotFound", err)
	}
}

func TestUsageChecksAllProfilesAndRestoresCurrent(t *testing.T) {
	m, store, runner := newTestManager()
	original := credJSON("active@example.com", "Pro", "active")
	store.Set(agyService, agyUser, original)
	store.Set(profileService, "personal", credJSON("active@example.com", "Pro", "active"))
	store.Set(profileService, "work", credJSON("work@example.com", "Pro", "work"))

	var seen []string
	runner.usageFn = func() (agy.Usage, error) {
		got, _ := store.Get(agyService, agyUser)
		seen = append(seen, got)
		return agy.Usage{Status: "SUCCESS", Groups: []agy.UsageGroup{{Name: "G"}}}, nil
	}

	entries, err := m.Usage(context.Background(), "")
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	if entries[0].Name != "personal" || entries[1].Name != "work" {
		t.Fatalf("order = %q, %q", entries[0].Name, entries[1].Name)
	}
	if !entries[0].Active || entries[1].Active {
		t.Fatalf("active flags = %v, %v", entries[0].Active, entries[1].Active)
	}
	if len(seen) != 2 || !strings.Contains(seen[0], "active") || !strings.Contains(seen[1], "work") {
		t.Fatalf("credentials used during usage = %v", seen)
	}
	if got, _ := store.Get(agyService, agyUser); got != original {
		t.Fatalf("agy slot = %q, want original restored", got)
	}
}

func TestUsageNamedProfileOnly(t *testing.T) {
	m, store, runner := newTestManager()
	original := credJSON("active@example.com", "Pro", "active")
	store.Set(agyService, agyUser, original)
	store.Set(profileService, "personal", credJSON("active@example.com", "Pro", "active"))
	store.Set(profileService, "work", credJSON("work@example.com", "Pro", "work"))

	entries, err := m.Usage(context.Background(), "work")
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if len(entries) != 1 || entries[0].Name != "work" {
		t.Fatalf("entries = %+v", entries)
	}
	if runner.usages != 1 {
		t.Fatalf("usages = %d, want 1", runner.usages)
	}
	if got, _ := store.Get(agyService, agyUser); got != original {
		t.Fatalf("agy slot = %q, want original restored", got)
	}
}

func TestUsageSyncsRefreshedTokenBackToProfile(t *testing.T) {
	m, store, runner := newTestManager()
	store.Set(profileService, "work", credJSON("work@example.com", "Pro", "old"))
	refreshed := credJSON("work@example.com", "Pro", "refreshed")
	runner.usageFn = func() (agy.Usage, error) {
		if err := store.Set(agyService, agyUser, refreshed); err != nil {
			return agy.Usage{}, err
		}
		return agy.Usage{Status: "SUCCESS"}, nil
	}

	if _, err := m.Usage(context.Background(), "work"); err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if got, _ := store.Get(profileService, "work"); got != refreshed {
		t.Fatalf("profile = %q, want refreshed credential", got)
	}
	if _, err := store.Get(agyService, agyUser); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("agy slot should be deleted when initially signed out: %v", err)
	}
}

func TestUsageRestoresRefreshedTokenForActiveAccount(t *testing.T) {
	m, store, runner := newTestManager()
	original := credJSON("active@example.com", "Pro", "old")
	refreshed := credJSON("active@example.com", "Pro", "refreshed")
	store.Set(agyService, agyUser, original)
	store.Set(profileService, "personal", original)
	runner.usageFn = func() (agy.Usage, error) {
		if err := store.Set(agyService, agyUser, refreshed); err != nil {
			return agy.Usage{}, err
		}
		return agy.Usage{Status: "SUCCESS"}, nil
	}

	if _, err := m.Usage(context.Background(), ""); err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if got, _ := store.Get(profileService, "personal"); got != refreshed {
		t.Fatalf("profile = %q, want refreshed", got)
	}
	if got, _ := store.Get(agyService, agyUser); got != refreshed {
		t.Fatalf("agy slot = %q, want refreshed credential for active account", got)
	}
}

func TestUsageTemporarilyCreatesMarkerAndRestoresAbsence(t *testing.T) {
	m, store, marker, runner := newTestManagerWithMarker()
	marker.present = false
	store.Set(profileService, "work", credJSON("work@example.com", "Pro", "work"))
	runner.usageFn = func() (agy.Usage, error) {
		if !marker.present {
			return agy.Usage{}, errors.New("marker missing during usage")
		}
		return agy.Usage{Status: "SUCCESS"}, nil
	}

	entries, err := m.Usage(context.Background(), "work")
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if entries[0].Err != nil {
		t.Fatalf("usage entry error: %v", entries[0].Err)
	}
	if marker.present {
		t.Fatal("marker should be deleted after restoring signed-out state")
	}
	if _, err := store.Get(agyService, agyUser); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("agy slot should be absent: %v", err)
	}
}

func TestUsagePreservesInconsistentKeyringWithoutMarker(t *testing.T) {
	m, store, marker, runner := newTestManagerWithMarker()
	original := credJSON("active@example.com", "Pro", "active")
	store.Set(agyService, agyUser, original)
	marker.present = false
	store.Set(profileService, "work", credJSON("work@example.com", "Pro", "work"))
	runner.usageFn = func() (agy.Usage, error) {
		if !marker.present {
			return agy.Usage{}, errors.New("marker missing during usage")
		}
		return agy.Usage{Status: "SUCCESS"}, nil
	}

	entries, err := m.Usage(context.Background(), "")
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if entries[0].Active {
		t.Fatal("account must not be marked active when marker was missing")
	}
	if got, _ := store.Get(agyService, agyUser); got != original {
		t.Fatalf("agy slot = %q, want original keyring value preserved", got)
	}
	if marker.present {
		t.Fatal("marker should remain absent")
	}
}

func TestUsageContinuesAfterOneAccountFails(t *testing.T) {
	m, store, runner := newTestManager()
	store.Set(profileService, "a", credJSON("a@example.com", "Pro", "a"))
	store.Set(profileService, "b", credJSON("b@example.com", "Pro", "b"))
	call := 0
	runner.usageFn = func() (agy.Usage, error) {
		call++
		if call == 1 {
			return agy.Usage{}, errors.New("token expired")
		}
		return agy.Usage{Status: "SUCCESS"}, nil
	}

	entries, err := m.Usage(context.Background(), "")
	if err != nil {
		t.Fatalf("Usage returned setup error: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	if entries[0].Err == nil || entries[1].Err != nil {
		t.Fatalf("entry errors = %v, %v", entries[0].Err, entries[1].Err)
	}
}

func TestUsageStopsAndRestoresWhenContextCancelled(t *testing.T) {
	m, store, runner := newTestManager()
	original := credJSON("active@example.com", "Pro", "active")
	store.Set(agyService, agyUser, original)
	store.Set(profileService, "personal", credJSON("active@example.com", "Pro", "active"))
	store.Set(profileService, "work", credJSON("work@example.com", "Pro", "work"))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runner.usageFn = func() (agy.Usage, error) {
		cancel()
		return agy.Usage{Status: "SUCCESS"}, nil
	}

	entries, err := m.Usage(ctx, "")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Usage error = %v, want context.Canceled", err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if runner.usages != 1 {
		t.Fatalf("usages = %d, want 1 (stop after cancellation)", runner.usages)
	}
	if runner.usageCtx != ctx {
		t.Fatal("Usage did not pass the caller context to the runner")
	}
	if got, _ := store.Get(agyService, agyUser); got != original {
		t.Fatalf("agy slot = %q, want original restored", got)
	}
}

func TestUsageDoesNotMutateWhenContextAlreadyCancelled(t *testing.T) {
	m, store, runner := newTestManager()
	original := credJSON("active@example.com", "Pro", "active")
	store.Set(agyService, agyUser, original)
	store.Set(profileService, "work", credJSON("work@example.com", "Pro", "work"))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := m.Usage(ctx, "")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Usage error = %v, want context.Canceled", err)
	}
	if runner.usages != 0 {
		t.Fatalf("usages = %d, want 0", runner.usages)
	}
	if got, _ := store.Get(agyService, agyUser); got != original {
		t.Fatalf("agy slot = %q, want original", got)
	}
}

func TestUsageEmptyEmailNotMarkedActive(t *testing.T) {
	m, store, runner := newTestManager()
	original := credJSON("", "Pro", "live-empty")
	saved := credJSON("", "Pro", "saved-empty")
	refreshed := credJSON("", "Pro", "refreshed-empty")
	store.Set(agyService, agyUser, original)
	store.Set(profileService, "mystery", saved)
	runner.usageFn = func() (agy.Usage, error) {
		if err := store.Set(agyService, agyUser, refreshed); err != nil {
			return agy.Usage{}, err
		}
		return agy.Usage{Status: "SUCCESS"}, nil
	}

	entries, err := m.Usage(context.Background(), "")
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if entries[0].Active {
		t.Fatal("empty id_token_email must not be marked Active")
	}
	if got, _ := store.Get(agyService, agyUser); got != original {
		t.Fatalf("agy slot = %q, want original preserved", got)
	}
}

func TestUsageIgnoresCorruptedRefreshedCredential(t *testing.T) {
	t.Run("usage succeeds", func(t *testing.T) {
		m, store, runner := newTestManager()
		original := credJSON("work@example.com", "Pro", "good")
		store.Set(agyService, agyUser, original)
		store.Set(profileService, "work", original)
		runner.usageFn = func() (agy.Usage, error) {
			_ = store.Set(agyService, agyUser, "{corrupted")
			return agy.Usage{Status: "SUCCESS"}, nil
		}

		entries, err := m.Usage(context.Background(), "work")
		if err != nil {
			t.Fatalf("Usage: %v", err)
		}
		if entries[0].Err == nil || !strings.Contains(entries[0].Err.Error(), "read refreshed credential") {
			t.Fatalf("entry.Err = %v, want refreshed credential parse error", entries[0].Err)
		}
		if got, _ := store.Get(profileService, "work"); got != original {
			t.Fatalf("saved profile corrupted: %q", got)
		}
		if got, _ := store.Get(agyService, agyUser); got != original {
			t.Fatalf("restored live slot corrupted: %q", got)
		}
	})

	t.Run("usage fails", func(t *testing.T) {
		m, store, runner := newTestManager()
		original := credJSON("work@example.com", "Pro", "good")
		store.Set(profileService, "work", original)
		usageErr := errors.New("agy crashed")
		runner.usageFn = func() (agy.Usage, error) {
			_ = store.Set(agyService, agyUser, "{corrupted")
			return agy.Usage{}, usageErr
		}

		entries, err := m.Usage(context.Background(), "work")
		if err != nil {
			t.Fatalf("Usage: %v", err)
		}
		if !errors.Is(entries[0].Err, usageErr) {
			t.Fatalf("entry.Err = %v, want %v", entries[0].Err, usageErr)
		}
		if got, _ := store.Get(profileService, "work"); got != original {
			t.Fatalf("saved profile corrupted: %q", got)
		}
	})
}

func TestUsageSyncsRefreshedTokenAcrossDuplicateEmailProfiles(t *testing.T) {
	m, store, runner := newTestManager()
	stale := credJSON("same@example.com", "Pro", "stale")
	refreshed := credJSON("same@example.com", "Pro", "refreshed")
	store.Set(profileService, "alias-a", stale)
	store.Set(profileService, "alias-b", stale)

	var seen []string
	runner.usageFn = func() (agy.Usage, error) {
		got, _ := store.Get(agyService, agyUser)
		seen = append(seen, got)
		if len(seen) == 1 {
			_ = store.Set(agyService, agyUser, refreshed)
		}
		return agy.Usage{Status: "SUCCESS"}, nil
	}

	entries, err := m.Usage(context.Background(), "")
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if len(entries) != 2 || entries[0].Err != nil || entries[1].Err != nil {
		t.Fatalf("entries = %+v", entries)
	}
	if len(seen) != 2 || seen[1] != refreshed {
		t.Fatalf("second profile used stale token: seen = %v", seen)
	}
	if got, _ := store.Get(profileService, "alias-a"); got != refreshed {
		t.Fatalf("alias-a = %q, want refreshed", got)
	}
	if got, _ := store.Get(profileService, "alias-b"); got != refreshed {
		t.Fatalf("alias-b = %q, want refreshed", got)
	}
}

func TestUsageRestoreFailureJoinsErrors(t *testing.T) {
	m, store, marker, runner := newTestManagerWithMarker()
	original := credJSON("active@example.com", "Pro", "active")
	work := credJSON("work@example.com", "Pro", "work")
	store.Set(agyService, agyUser, original)
	store.Set(profileService, "work", work)

	restoreCredErr := errors.New("keyring write denied")
	restoreMarkerErr := errors.New("marker chmod denied")
	runner.usageFn = func() (agy.Usage, error) {
		marker.createErr = restoreMarkerErr
		store.setErr = func(service, _ string, secret string) error {
			if service == agyService && secret == original {
				return restoreCredErr
			}
			return nil
		}
		return agy.Usage{Status: "SUCCESS"}, nil
	}

	_, err := m.Usage(context.Background(), "work")
	if !errors.Is(err, restoreCredErr) || !errors.Is(err, restoreMarkerErr) {
		t.Fatalf("Usage error = %v, want both restore errors", err)
	}
}

func TestLoginSyncsCurrentProfileBeforeLogout(t *testing.T) {
	m, store, runner := newTestManager()
	fresh := credJSON("old@example.com", "Pro", "fresh")
	newRaw := credJSON("new@example.com", "Pro", "new")
	store.Set(agyService, agyUser, fresh)
	store.Set(profileService, "personal", credJSON("old@example.com", "Pro", "stale"))

	runner.logoutFn = func() error {
		synced, _ := store.Get(profileService, "personal")
		if synced != fresh {
			return fmt.Errorf("personal not synced before logout: %q", synced)
		}
		return store.Delete(agyService, agyUser)
	}
	runner.loginFn = func(_ bool) error {
		return store.Set(agyService, agyUser, newRaw)
	}

	if _, err := m.Login(context.Background(), "work", false, false); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if got, _ := store.Get(profileService, "personal"); got != fresh {
		t.Fatalf("personal = %q, want fresh", got)
	}
}

func TestLoginContinuesWhenPreLogoutSyncFails(t *testing.T) {
	m, store, runner := newTestManager()
	newRaw := credJSON("new@example.com", "Pro", "new")
	store.Set(agyService, agyUser, "{corrupted")
	store.Set(profileService, "broken", "{also-corrupted")

	runner.logoutFn = func() error {
		return store.Delete(agyService, agyUser)
	}
	runner.loginFn = func(_ bool) error {
		return store.Set(agyService, agyUser, newRaw)
	}

	p, err := m.Login(context.Background(), "work", false, false)
	if err != nil {
		t.Fatalf("Login blocked by corrupt pre-logout state: %v", err)
	}
	if p.Email != "new@example.com" {
		t.Fatalf("profile = %+v, want new@example.com", p)
	}
	if got, _ := store.Get(profileService, "work"); got != newRaw {
		t.Fatalf("saved profile = %q, want new credential", got)
	}
}

func TestLoginRestoresPreviousOnPartialLogoutFailure(t *testing.T) {
	m, store, marker, runner := newTestManagerWithMarker()
	original := credJSON("old@example.com", "Pro", "old")
	store.Set(agyService, agyUser, original)
	logoutErr := errors.New("logout interrupted")
	runner.logoutFn = func() error {
		marker.present = false
		_ = store.Delete(agyService, agyUser)
		return logoutErr
	}

	_, err := m.Login(context.Background(), "work", false, false)
	if !errors.Is(err, logoutErr) {
		t.Fatalf("Login error = %v, want %v", err, logoutErr)
	}
	if !marker.present {
		t.Fatal("marker was not restored after partial logout failure")
	}
	if got, _ := store.Get(agyService, agyUser); got != original {
		t.Fatalf("agy slot = %q, want original restored", got)
	}
}

func TestManagerLocksMutatingOperations(t *testing.T) {
	m, store, _, runner, locker := newTestManagerWithLocker()
	original := credJSON("a@example.com", "Pro", "orig")
	store.Set(agyService, agyUser, original)
	store.Set(profileService, "work", original)

	restoredBeforeUnlock := false
	locker.onUnlock = func() {
		if got, err := store.Get(agyService, agyUser); err == nil && got == original {
			restoredBeforeUnlock = true
		}
	}
	runner.logoutFn = func() error { return store.Delete(agyService, agyUser) }
	runner.loginFn = func(_ bool) error { return store.Set(agyService, agyUser, original) }
	runner.usageFn = func() (agy.Usage, error) {
		if !locker.held {
			return agy.Usage{}, errors.New("lock not held during usage")
		}
		return agy.Usage{Status: "SUCCESS"}, nil
	}

	if _, err := m.Save(context.Background(), "copy", false); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := m.Use(context.Background(), "work"); err != nil {
		t.Fatalf("Use: %v", err)
	}
	if _, err := m.Login(context.Background(), "relogin", false, false); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if entries, err := m.Usage(context.Background(), "work"); err != nil || entries[0].Err != nil {
		t.Fatalf("Usage: entries=%+v err=%v", entries, err)
	}
	if locker.locks != 4 || locker.unlocks != 4 || locker.held {
		t.Fatalf("lock counts = %d/%d held=%v, want 4/4 false", locker.locks, locker.unlocks, locker.held)
	}
	if !restoredBeforeUnlock {
		t.Fatal("Usage did not restore live credential before unlocking")
	}

	lockErr := errors.New("lock unavailable")
	locker.lockErr = lockErr
	if _, err := m.Save(context.Background(), "blocked", false); !errors.Is(err, lockErr) {
		t.Fatalf("Save lockErr = %v, want %v", err, lockErr)
	}
	if _, err := m.Use(context.Background(), "work"); !errors.Is(err, lockErr) {
		t.Fatalf("Use lockErr = %v, want %v", err, lockErr)
	}
	if _, err := m.Login(context.Background(), "blocked", false, false); !errors.Is(err, lockErr) {
		t.Fatalf("Login lockErr = %v, want %v", err, lockErr)
	}
	if _, err := m.Usage(context.Background(), "work"); !errors.Is(err, lockErr) {
		t.Fatalf("Usage lockErr = %v, want %v", err, lockErr)
	}
	if _, err := store.Get(profileService, "blocked"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("Save mutated keyring despite lock error: %v", err)
	}
}
