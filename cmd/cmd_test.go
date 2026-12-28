package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/minhhoccode111/agy-switch/internal/agy"
	"github.com/minhhoccode111/agy-switch/internal/app"
	"github.com/minhhoccode111/agy-switch/internal/ui"
)

type fakeService struct {
	current     app.Current
	currentErr  error
	profiles    []app.Profile
	profilesErr error

	saveCtx     context.Context
	saveName    string
	saveForce   bool
	saveProfile app.Profile
	saveErr     error

	useCtx     context.Context
	useName    string
	useProfile app.Profile
	useErr     error

	loginCtx       context.Context
	loginName      string
	loginNoBrowser bool
	loginForce     bool
	loginProfile   app.Profile
	loginErr       error

	removeName string
	removeErr  error

	usageCtx     context.Context
	usageName    string
	usageEntries []app.UsageEntry
	usageErr     error

	currentCalls int
	useCalls     int
	saveCalls    int
	loginCalls   int
	removeCalls  int
	usageCalls   int
}

func (f *fakeService) Current() (app.Current, error) {
	f.currentCalls++
	return f.current, f.currentErr
}

func (f *fakeService) ListProfiles() ([]app.Profile, error) {
	return f.profiles, f.profilesErr
}

func (f *fakeService) Save(ctx context.Context, name string, force bool) (app.Profile, error) {
	f.saveCalls++
	f.saveCtx = ctx
	f.saveName, f.saveForce = name, force
	return f.saveProfile, f.saveErr
}

func (f *fakeService) Use(ctx context.Context, name string) (app.Profile, error) {
	f.useCalls++
	f.useCtx = ctx
	f.useName = name
	return f.useProfile, f.useErr
}

func (f *fakeService) Login(ctx context.Context, name string, noBrowser, force bool) (app.Profile, error) {
	f.loginCalls++
	f.loginCtx = ctx
	f.loginName, f.loginNoBrowser, f.loginForce = name, noBrowser, force
	return f.loginProfile, f.loginErr
}

func (f *fakeService) Remove(name string) error {
	f.removeCalls++
	f.removeName = name
	return f.removeErr
}

func (f *fakeService) Usage(ctx context.Context, name string) ([]app.UsageEntry, error) {
	f.usageCalls++
	f.usageCtx = ctx
	f.usageName = name
	return f.usageEntries, f.usageErr
}

type fakePicker struct {
	calls   int
	ctx     context.Context
	title   string
	options []ui.Option
	chosen  string
	err     error
}

func (p *fakePicker) Pick(ctx context.Context, title string, options []ui.Option) (string, error) {
	p.calls++
	p.ctx = ctx
	p.title = title
	p.options = options
	if p.err != nil {
		return "", p.err
	}
	return p.chosen, nil
}

func runCmd(t *testing.T, svc *fakeService, picker *fakePicker, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	root := NewRootCmd(svc, picker, &out, "1.2.3")
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

func TestRootInteractiveSwitch(t *testing.T) {
	svc := &fakeService{
		current: app.Current{Email: "p@example.com", Tier: "Pro"},
		profiles: []app.Profile{
			{Name: "personal", Email: "p@example.com", Tier: "Pro"},
			{Name: "work", Email: "w@example.com", Tier: "Free"},
		},
		useProfile: app.Profile{Name: "work", Email: "w@example.com", Tier: "Free"},
	}
	picker := &fakePicker{chosen: "work"}

	out, err := runCmd(t, svc, picker)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if picker.calls != 1 || picker.title != "Switch agy account" {
		t.Fatalf("picker calls=%d title=%q", picker.calls, picker.title)
	}
	if len(picker.options) != 2 {
		t.Fatalf("options = %+v", picker.options)
	}
	if picker.options[0].Value != "personal" || !strings.Contains(picker.options[0].Label, "(active)") {
		t.Fatalf("option 0 = %+v", picker.options[0])
	}
	if picker.options[1].Value != "work" || strings.Contains(picker.options[1].Label, "(active)") {
		t.Fatalf("option 1 = %+v", picker.options[1])
	}
	if svc.useCalls != 1 || svc.useName != "work" {
		t.Fatalf("Use called %d times with %q", svc.useCalls, svc.useName)
	}
	if out != "Switched to work — w@example.com (Free)\n" {
		t.Fatalf("output = %q", out)
	}
}

func TestRootInteractiveCancelIsQuietSuccess(t *testing.T) {
	svc := &fakeService{profiles: []app.Profile{{Name: "work", Email: "w@example.com"}}}
	picker := &fakePicker{err: ui.ErrCancelled}

	out, err := runCmd(t, svc, picker)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if out != "" {
		t.Fatalf("output = %q, want empty", out)
	}
	if svc.useCalls != 0 {
		t.Fatalf("Use should not be called")
	}
}

func TestRootNoProfiles(t *testing.T) {
	svc := &fakeService{}
	picker := &fakePicker{}
	_, err := runCmd(t, svc, picker)
	if !errors.Is(err, app.ErrNoProfiles) {
		t.Fatalf("err = %v, want ErrNoProfiles", err)
	}
	if picker.calls != 0 {
		t.Fatalf("picker should not be called")
	}
}

func TestRootIgnoresNotSignedInWhenMarkingActive(t *testing.T) {
	svc := &fakeService{
		currentErr: app.ErrNotSignedIn,
		profiles:   []app.Profile{{Name: "work", Email: "w@example.com"}},
		useProfile: app.Profile{Name: "work", Email: "w@example.com"},
	}
	picker := &fakePicker{chosen: "work"}
	out, err := runCmd(t, svc, picker)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if strings.Contains(picker.options[0].Label, "(active)") {
		t.Fatalf("option marked active while signed out: %+v", picker.options[0])
	}
	if out != "Switched to work — w@example.com\n" {
		t.Fatalf("output = %q", out)
	}
}

func TestUseDirect(t *testing.T) {
	svc := &fakeService{useProfile: app.Profile{Name: "work", Email: "w@example.com", Tier: "Pro"}}
	picker := &fakePicker{}
	out, err := runCmd(t, svc, picker, "use", "work")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if picker.calls != 0 {
		t.Fatalf("picker should not be called")
	}
	if svc.useName != "work" {
		t.Fatalf("Use name = %q", svc.useName)
	}
	if out != "Switched to work — w@example.com (Pro)\n" {
		t.Fatalf("output = %q", out)
	}
}

func TestUseErrorPropagates(t *testing.T) {
	boom := errors.New("boom")
	svc := &fakeService{useErr: boom}
	_, err := runCmd(t, svc, &fakePicker{}, "use", "work")
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
}

func TestUseRejectsExtraArgs(t *testing.T) {
	svc := &fakeService{}
	_, err := runCmd(t, svc, &fakePicker{}, "use", "a", "b")
	if err == nil {
		t.Fatal("expected error")
	}
	if svc.useCalls != 0 {
		t.Fatalf("Use should not be called")
	}
}

func TestListShowsActiveMarker(t *testing.T) {
	svc := &fakeService{
		current: app.Current{Email: "p@example.com"},
		profiles: []app.Profile{
			{Name: "personal", Email: "p@example.com", Tier: "Pro"},
			{Name: "work", Email: "w@example.com", Tier: "Free"},
		},
	}
	out, err := runCmd(t, svc, &fakePicker{}, "list")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("output lines = %q", out)
	}
	if !strings.Contains(lines[0], "NAME") || !strings.Contains(lines[0], "EMAIL") || !strings.Contains(lines[0], "ACTIVE") {
		t.Fatalf("header = %q", lines[0])
	}
	if !strings.Contains(lines[1], "personal") || !strings.Contains(lines[1], "*") {
		t.Fatalf("active row = %q", lines[1])
	}
	if !strings.Contains(lines[2], "work") || strings.Contains(lines[2], "*") {
		t.Fatalf("inactive row = %q", lines[2])
	}
}

func TestListEmpty(t *testing.T) {
	svc := &fakeService{currentErr: app.ErrNotSignedIn}
	out, err := runCmd(t, svc, &fakePicker{}, "list")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if out != "No saved accounts. Save one with: agy-switch save <name>\n" {
		t.Fatalf("output = %q", out)
	}
}

func TestListCurrentErrorPropagates(t *testing.T) {
	boom := errors.New("dbus down")
	svc := &fakeService{profiles: []app.Profile{{Name: "a", Email: "a@example.com"}}, currentErr: boom}
	_, err := runCmd(t, svc, &fakePicker{}, "list")
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
}

func TestCurrentOutput(t *testing.T) {
	svc := &fakeService{current: app.Current{Email: "a@example.com", Tier: "Pro", ProfileName: "work"}}
	out, err := runCmd(t, svc, &fakePicker{}, "current")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	want := "Email:    a@example.com\nTier:     Pro\nSaved as: work\n"
	if out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}

func TestCurrentDefaults(t *testing.T) {
	svc := &fakeService{current: app.Current{Email: "a@example.com"}}
	out, err := runCmd(t, svc, &fakePicker{}, "current")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	want := "Email:    a@example.com\nTier:     -\nSaved as: (unsaved)\n"
	if out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}

func TestCurrentEmptyEmail(t *testing.T) {
	svc := &fakeService{current: app.Current{}}
	out, err := runCmd(t, svc, &fakePicker{}, "current")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	want := "Email:    -\nTier:     -\nSaved as: (unsaved)\n"
	if out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}

func TestCurrentErrorPropagates(t *testing.T) {
	svc := &fakeService{currentErr: app.ErrNotSignedIn}
	_, err := runCmd(t, svc, &fakePicker{}, "current")
	if !errors.Is(err, app.ErrNotSignedIn) {
		t.Fatalf("err = %v, want ErrNotSignedIn", err)
	}
}

func TestSavePassesForceFlag(t *testing.T) {
	svc := &fakeService{saveProfile: app.Profile{Name: "work", Email: "w@example.com", Tier: "Pro"}}
	out, err := runCmd(t, svc, &fakePicker{}, "save", "work", "--force")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if svc.saveCalls != 1 || svc.saveName != "work" || !svc.saveForce {
		t.Fatalf("Save call: calls=%d name=%q force=%v", svc.saveCalls, svc.saveName, svc.saveForce)
	}
	if out != "Saved work — w@example.com (Pro)\n" {
		t.Fatalf("output = %q", out)
	}
}

func TestSaveDefaultForceFalse(t *testing.T) {
	svc := &fakeService{saveProfile: app.Profile{Name: "work", Email: "w@example.com"}}
	_, err := runCmd(t, svc, &fakePicker{}, "save", "work")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if svc.saveForce {
		t.Fatal("force defaulted to true")
	}
}

func TestLoginPassesFlags(t *testing.T) {
	svc := &fakeService{loginProfile: app.Profile{Name: "work", Email: "w@example.com", Tier: "Pro"}}
	out, err := runCmd(t, svc, &fakePicker{}, "login", "work", "--no-browser", "--force")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if svc.loginName != "work" || !svc.loginNoBrowser || !svc.loginForce {
		t.Fatalf("Login call: %+v", svc)
	}
	if out != "Logged in as work — w@example.com (Pro)\n" {
		t.Fatalf("output = %q", out)
	}
}

func TestRemove(t *testing.T) {
	svc := &fakeService{}
	out, err := runCmd(t, svc, &fakePicker{}, "remove", "work")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if svc.removeName != "work" {
		t.Fatalf("Remove name = %q", svc.removeName)
	}
	if out != "Removed work\n" {
		t.Fatalf("output = %q", out)
	}
}

func TestRemoveAlias(t *testing.T) {
	svc := &fakeService{}
	out, err := runCmd(t, svc, &fakePicker{}, "rm", "work")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if svc.removeName != "work" {
		t.Fatalf("Remove name = %q", svc.removeName)
	}
	if out != "Removed work\n" {
		t.Fatalf("output = %q", out)
	}
}

func TestListAlias(t *testing.T) {
	svc := &fakeService{
		profiles: []app.Profile{{Name: "work", Email: "w@example.com", Tier: "Free"}},
	}
	out, err := runCmd(t, svc, &fakePicker{}, "ls")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "work") {
		t.Fatalf("output = %q", out)
	}
}

func TestUsageTable(t *testing.T) {
	oldLocal := time.Local
	time.Local = time.FixedZone("TEST", 7*60*60)
	defer func() { time.Local = oldLocal }()
	svc := &fakeService{
		usageEntries: []app.UsageEntry{
			{
				Name:   "personal",
				Email:  "p@example.com",
				Tier:   "Pro",
				Active: true,
				Usage: agy.Usage{
					Status: "SUCCESS",
					Groups: []agy.UsageGroup{
						{Name: "Gemini Models", Buckets: []agy.UsageBucket{
							{ID: "gemini-weekly", Window: "weekly", RemainingFraction: 0.868955, ResetTime: "2027-01-03T05:30:51Z"},
							{ID: "gemini-5h", Window: "5h", RemainingFraction: 1},
						}},
					},
				},
			},
			{Name: "work", Email: "w@example.com", Err: errors.New("token expired")},
		},
	}
	out, err := runCmd(t, svc, &fakePicker{}, "usage", "--all")
	if err == nil {
		t.Fatal("expected error for failed account")
	}
	if svc.usageName != "" || svc.currentCalls != 0 {
		t.Fatalf("Usage name = %q, Current calls = %d", svc.usageName, svc.currentCalls)
	}
	if !strings.Contains(err.Error(), "work") {
		t.Fatalf("error = %v, want account name", err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 4 {
		t.Fatalf("output lines = %q", out)
	}
	if !strings.Contains(lines[0], "ACCOUNT") || !strings.Contains(lines[0], "GROUP") || !strings.Contains(lines[0], "REMAINING") {
		t.Fatalf("header = %q", lines[0])
	}
	if !strings.Contains(lines[1], "personal") || !strings.Contains(lines[1], "weekly") || !strings.Contains(lines[1], "87%") || !strings.Contains(lines[1], "2027-01-03 12:30 TEST") {
		t.Fatalf("row 1 = %q", lines[1])
	}
	if !strings.Contains(lines[2], "personal") || !strings.Contains(lines[2], "5h") || !strings.Contains(lines[2], "100%") {
		t.Fatalf("row 2 = %q", lines[2])
	}
	if !strings.Contains(lines[3], "work") || !strings.Contains(lines[3], "token expired") {
		t.Fatalf("row 3 = %q", lines[3])
	}
}

func TestFormatResetLocalTime(t *testing.T) {
	oldLocal := time.Local
	time.Local = time.FixedZone("TEST", 7*60*60)
	defer func() { time.Local = oldLocal }()
	if got := formatReset("2027-01-03T05:30:51Z"); got != "2027-01-03 12:30 TEST" {
		t.Fatalf("formatReset = %q", got)
	}
	if got := formatReset(""); got != "-" {
		t.Fatalf("formatReset empty = %q", got)
	}
}

func TestUsageNamedArgumentAndJSON(t *testing.T) {
	svc := &fakeService{
		usageEntries: []app.UsageEntry{{
			Name:   "work",
			Email:  "w@example.com",
			Tier:   "Pro",
			Active: true,
			Usage: agy.Usage{
				Status: "SUCCESS",
				Groups: []agy.UsageGroup{{
					Name: "Gemini Models",
					Buckets: []agy.UsageBucket{{
						ID: "gemini-weekly", Name: "Weekly Limit Remaining", Window: "weekly", RemainingFraction: 0.5, ResetTime: "2027-01-03T05:30:51Z",
					}},
				}},
			},
		}},
	}
	out, err := runCmd(t, svc, &fakePicker{}, "usage", "work", "--json")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if svc.usageName != "work" {
		t.Fatalf("Usage name = %q", svc.usageName)
	}
	var decoded struct {
		Accounts []struct {
			Name   string `json:"name"`
			Email  string `json:"email"`
			Active bool   `json:"active"`
			Groups []struct {
				Name    string `json:"name"`
				Buckets []struct {
					ID                string  `json:"id"`
					Window            string  `json:"window"`
					RemainingPercent  int     `json:"remaining_percent"`
					RemainingFraction float64 `json:"remaining_fraction"`
					ResetTime         string  `json:"reset_time"`
				} `json:"buckets"`
			} `json:"groups"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("invalid JSON %q: %v", out, err)
	}
	if len(decoded.Accounts) != 1 {
		t.Fatalf("accounts = %+v", decoded.Accounts)
	}
	a := decoded.Accounts[0]
	if a.Name != "work" || a.Email != "w@example.com" || !a.Active {
		t.Fatalf("account = %+v", a)
	}
	b := a.Groups[0].Buckets[0]
	if b.ID != "gemini-weekly" || b.Window != "weekly" || b.RemainingPercent != 50 || b.ResetTime == "" {
		t.Fatalf("bucket = %+v", b)
	}
}

func TestCommandsPropagateContext(t *testing.T) {
	type ctxKey struct{}
	ctx := context.WithValue(context.Background(), ctxKey{}, "marker")
	svc := &fakeService{
		profiles:     []app.Profile{{Name: "work", Email: "w@example.com"}},
		saveProfile:  app.Profile{Name: "work", Email: "w@example.com"},
		useProfile:   app.Profile{Name: "work", Email: "w@example.com"},
		loginProfile: app.Profile{Name: "work", Email: "w@example.com"},
		usageEntries: []app.UsageEntry{{Name: "work", Email: "w@example.com"}},
	}

	var saveOut bytes.Buffer
	saveRoot := NewRootCmd(svc, &fakePicker{}, &saveOut, "1.2.3")
	saveRoot.SetArgs([]string{"save", "work"})
	if err := saveRoot.ExecuteContext(ctx); err != nil {
		t.Fatalf("save: %v", err)
	}
	if svc.saveCtx != ctx {
		t.Fatal("save command did not pass root context to service")
	}

	var useOut bytes.Buffer
	useRoot := NewRootCmd(svc, &fakePicker{}, &useOut, "1.2.3")
	useRoot.SetArgs([]string{"use", "work"})
	if err := useRoot.ExecuteContext(ctx); err != nil {
		t.Fatalf("use: %v", err)
	}
	if svc.useCtx != ctx {
		t.Fatal("use command did not pass root context to service")
	}

	svc.useCtx = nil
	picker := &fakePicker{chosen: "work"}
	var rootOut bytes.Buffer
	root := NewRootCmd(svc, picker, &rootOut, "1.2.3")
	if err := root.ExecuteContext(ctx); err != nil {
		t.Fatalf("interactive root: %v", err)
	}
	if picker.ctx != ctx {
		t.Fatal("interactive root did not pass root context to picker")
	}
	if svc.useCtx != ctx {
		t.Fatal("interactive root did not pass root context to service.Use")
	}

	var loginOut bytes.Buffer
	loginRoot := NewRootCmd(svc, &fakePicker{}, &loginOut, "1.2.3")
	loginRoot.SetArgs([]string{"login", "work"})
	if err := loginRoot.ExecuteContext(ctx); err != nil {
		t.Fatalf("login: %v", err)
	}
	if svc.loginCtx != ctx {
		t.Fatal("login command did not pass root context to service")
	}

	var usageOut bytes.Buffer
	usageRoot := NewRootCmd(svc, &fakePicker{}, &usageOut, "1.2.3")
	usageRoot.SetArgs([]string{"usage", "--all"})
	if err := usageRoot.ExecuteContext(ctx); err != nil {
		t.Fatalf("usage: %v", err)
	}
	if svc.usageCtx != ctx {
		t.Fatal("usage command did not pass root context to service")
	}
}

func TestUsageSetupErrorPropagates(t *testing.T) {
	boom := errors.New("dbus down")
	svc := &fakeService{usageErr: boom}
	_, err := runCmd(t, svc, &fakePicker{}, "usage", "--all")
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
}

func TestUsageDefaultsToCurrentProfile(t *testing.T) {
	svc := &fakeService{
		current:      app.Current{Email: "w@example.com", ProfileName: "work"},
		usageEntries: []app.UsageEntry{{Name: "work", Email: "w@example.com", Active: true}},
	}
	out, err := runCmd(t, svc, &fakePicker{}, "usage")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if svc.usageCalls != 1 || svc.usageName != "work" {
		t.Fatalf("Usage calls=%d name=%q", svc.usageCalls, svc.usageName)
	}
	if !strings.Contains(out, "work") {
		t.Fatalf("output = %q", out)
	}
}

func TestUsageAllFlag(t *testing.T) {
	for _, flag := range []string{"-a", "--all"} {
		t.Run(flag, func(t *testing.T) {
			svc := &fakeService{
				current: app.Current{Email: "p@example.com", ProfileName: "personal"},
				usageEntries: []app.UsageEntry{
					{Name: "personal", Email: "p@example.com"},
					{Name: "work", Email: "w@example.com"},
				},
			}
			out, err := runCmd(t, svc, &fakePicker{}, "usage", flag)
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if svc.usageCalls != 1 || svc.usageName != "" {
				t.Fatalf("Usage calls=%d name=%q", svc.usageCalls, svc.usageName)
			}
			if svc.currentCalls != 0 {
				t.Fatalf("Current calls = %d", svc.currentCalls)
			}
			if !strings.Contains(out, "personal") || !strings.Contains(out, "work") {
				t.Fatalf("output = %q", out)
			}
		})
	}
}

func TestUsageDefaultCurrentNotSignedIn(t *testing.T) {
	svc := &fakeService{currentErr: app.ErrNotSignedIn}
	_, err := runCmd(t, svc, &fakePicker{}, "usage")
	if !errors.Is(err, app.ErrNotSignedIn) {
		t.Fatalf("err = %v, want ErrNotSignedIn", err)
	}
	if !strings.Contains(err.Error(), "--all") {
		t.Fatalf("err = %v, want --all hint", err)
	}
	if svc.usageCalls != 0 {
		t.Fatalf("Usage calls = %d", svc.usageCalls)
	}
}

func TestUsageDefaultCurrentUnsaved(t *testing.T) {
	svc := &fakeService{current: app.Current{Email: "x@example.com"}}
	_, err := runCmd(t, svc, &fakePicker{}, "usage")
	if err == nil || !strings.Contains(err.Error(), "not saved") {
		t.Fatalf("err = %v, want not saved", err)
	}
	if svc.usageCalls != 0 {
		t.Fatalf("Usage calls = %d", svc.usageCalls)
	}
}

func TestUsageAllRejectsName(t *testing.T) {
	svc := &fakeService{}
	_, err := runCmd(t, svc, &fakePicker{}, "usage", "--all", "work")
	if err == nil || !strings.Contains(err.Error(), "cannot use --all") {
		t.Fatalf("err = %v, want --all conflict", err)
	}
	if svc.usageCalls != 0 {
		t.Fatalf("Usage calls = %d", svc.usageCalls)
	}
}

func TestUsageRejectsEmptyName(t *testing.T) {
	svc := &fakeService{}
	_, err := runCmd(t, svc, &fakePicker{}, "usage", "")
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("err = %v, want empty name error", err)
	}
	if svc.usageCalls != 0 {
		t.Fatalf("Usage calls = %d", svc.usageCalls)
	}
}

func TestUsageTableSanitizesMultilineCells(t *testing.T) {
	svc := &fakeService{
		usageEntries: []app.UsageEntry{
			{Name: "work", Email: "w@example.com", Err: errors.New("first line\nsecond\tcolumn")},
			{
				Name:  "personal",
				Email: "p@example.com",
				Usage: agy.Usage{
					Status: "SUCCESS",
					Groups: []agy.UsageGroup{{
						Name: "Gemini Models",
						Buckets: []agy.UsageBucket{{
							Window:            "weekly",
							RemainingFraction: 0.5,
							ResetTime:         "bad\nreset\tvalue",
						}},
					}},
				},
			},
		},
	}
	out, err := runCmd(t, svc, &fakePicker{}, "usage", "--all")
	if err == nil {
		t.Fatal("expected error for failed account")
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("output lines = %d, want 3:\n%s", len(lines), out)
	}
	if !strings.Contains(out, "first line second column") {
		t.Fatalf("error cell not sanitized: %q", out)
	}
	if !strings.Contains(out, "bad reset value") {
		t.Fatalf("reset cell not sanitized: %q", out)
	}
}

func TestVersion(t *testing.T) {
	svc := &fakeService{}
	out, err := runCmd(t, svc, &fakePicker{}, "version")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if out != "1.2.3\n" {
		t.Fatalf("output = %q", out)
	}
}

func TestVersionFlag(t *testing.T) {
	for _, flag := range []string{"-v", "--version"} {
		t.Run(flag, func(t *testing.T) {
			out, err := runCmd(t, &fakeService{}, &fakePicker{}, flag)
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if out != "1.2.3\n" {
				t.Fatalf("output = %q", out)
			}
		})
	}
}
