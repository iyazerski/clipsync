package main

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/iyazerski/clipsync/internal/client"
	"github.com/iyazerski/clipsync/internal/syncer"
)

type fakeDesktop struct {
	syncing bool
	report  syncer.Report
	devices func(client.Devices)
	left    config
	copied  string
	login   bool
	tray    bool

	inviting bool
	invited  func(inviteEvent)
	joining  string
	join     func(client.Pairing, error)
}

func (f *fakeDesktop) startSync(_ config, report syncer.Report, devices func(client.Devices)) (func(), error) {
	f.syncing, f.report, f.devices = true, report, devices
	return func() { f.syncing = false }, nil
}
func (f *fakeDesktop) leave(cfg config)             { f.left = cfg }
func (f *fakeDesktop) copySecret(text string)       { f.copied = text }
func (f *fakeDesktop) openAtLogin() bool            { return f.login }
func (f *fakeDesktop) setOpenAtLogin(on bool) error { f.login = on; return nil }
func (f *fakeDesktop) showTray(on bool)             { f.tray = on }
func (f *fakeDesktop) language() string             { return "" }
func (f *fakeDesktop) languages() []string          { return []string{"en"} }
func (f *fakeDesktop) setLanguage(string)           {}
func (f *fakeDesktop) checkUpdates(bool)            {}
func (f *fakeDesktop) installUpdate()               {}
func (f *fakeDesktop) restart()                     {}
func (f *fakeDesktop) openLogs()                    {}
func (f *fakeDesktop) changed()                     {}

func (f *fakeDesktop) invite(_ config, report func(inviteEvent)) func() {
	f.inviting, f.invited = true, report
	return func() { f.inviting = false }
}

func (f *fakeDesktop) joinCode(_, code string, done func(client.Pairing, error)) func() {
	f.joining, f.join = code, done
	return func() { f.joining = "" }
}

func newTester(t *testing.T, a *app) *ui.Tester {
	t.Helper()
	tt := ui.NewTesterWith(a.view, 460, 1000, ui.TesterOptions{Now: time.Now()})
	t.Cleanup(func() {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("untracked reads: %v", u)
		}
		if w := tt.OwnedWrites(); len(w) > 0 {
			t.Errorf("owned writes: %v", w)
		}
		if e := tt.StaticEffects(); len(e) > 0 {
			t.Errorf("static effects: %v", e)
		}
	})
	return tt
}

func start(t *testing.T, cfg config) (*app, *fakeDesktop, *ui.Tester) {
	t.Helper()
	sys := &fakeDesktop{}
	a := newApp(sys, filepath.Join(t.TempDir(), "config.json"), cfg, false)
	return a, sys, newTester(t, a)
}

func click(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
}

func TestFirstDevice(t *testing.T) {
	a, sys, tt := start(t, config{Relay: publicRelay})
	click(t, tt, "Set up my first device")

	saved, err := loadConfig(a.path)
	if err != nil || !saved.paired() || saved.Device == "" {
		t.Fatalf("saved %+v, %v", saved, err)
	}
	if !sys.syncing || !sys.login {
		t.Errorf("syncing %v, opens at login %v", sys.syncing, sys.login)
	}
	if !sys.inviting {
		t.Fatal("no code to add a device with")
	}
	sys.invited(inviteEvent{code: "42183059"})
	click(t, tt, "Computer")
	if !tt.HasText("42 183 059") {
		t.Errorf("code not shown; texts %q", tt.Texts())
	}
	// A wrong guess ends the code, and only the user makes the next.
	sys.invited(inviteEvent{wrong: true})
	tt.Frame()
	if sys.inviting || tt.HasText("42 183 059") {
		t.Errorf("still inviting after a wrong code; texts %q", tt.Texts())
	}
	click(t, tt, "New code")
	if !sys.inviting {
		t.Error("New code made no code")
	}
	sys.invited(inviteEvent{code: "42183059"})
	tt.Frame()
	click(t, tt, "Copy link")
	if sys.copied != saved.pairLink() || tt.HasText(saved.pairLink()) {
		t.Errorf("copied %q, link shown %v", sys.copied, tt.HasText(saved.pairLink()))
	}

	sys.report(syncer.Connected, nil)
	click(t, tt, "Done")
	if sys.inviting {
		t.Error("still inviting after Done")
	}
	if !tt.HasText("Syncing") {
		t.Errorf("texts %q", tt.Texts())
	}
	click(t, tt, "Pause")
	if sys.syncing || !tt.HasText("Paused") {
		t.Errorf("syncing %v after pausing, texts %q", sys.syncing, tt.Texts())
	}
}

func TestJoin(t *testing.T) {
	a, sys, tt := start(t, config{Relay: publicRelay})
	click(t, tt, "Join my other devices")
	click(t, tt, "Code or pairing link")
	tt.Type("not a code")
	click(t, tt, "Join")
	if a.cfg.Peek().paired() || !tt.HasText("Enter the code from your other device, such as 42 183 059, or paste its pairing link.") {
		t.Fatalf("paired %v, texts %q", a.cfg.Peek().paired(), tt.Texts())
	}

	tt.SetClipboard("42-183 059")
	click(t, tt, "Paste")
	click(t, tt, "Join")
	if sys.joining != "42183059" {
		t.Fatalf("joining with %q", sys.joining)
	}
	sys.join(client.Pairing{}, client.ErrWrongCode)
	tt.Frame()
	if a.cfg.Peek().paired() || !tt.HasText("That code didn't work. Check it, or get a new code on your other device.") {
		t.Fatalf("paired %v, texts %q", a.cfg.Peek().paired(), tt.Texts())
	}

	click(t, tt, "Join")
	other := config{Relay: "https://clip.example.com", Secret: client.RandomID(32)}
	sys.join(client.Pairing{Relay: other.Relay, Secret: other.Secret}, nil)
	tt.Frame()
	saved, err := loadConfig(a.path)
	if err != nil || saved.Relay != other.Relay || saved.Secret != other.Secret || !sys.syncing {
		t.Fatalf("saved %+v, %v, syncing %v", saved, err, sys.syncing)
	}

	click(t, tt, "Settings")
	click(t, tt, "Unpair…")
	click(t, tt, "Unpair")
	if saved, _ := loadConfig(a.path); saved.paired() || sys.syncing || !tt.HasText("Welcome to clipsync") {
		t.Errorf("saved %+v, syncing %v, texts %q", saved, sys.syncing, tt.Texts())
	}
}

func TestDeviceList(t *testing.T) {
	cfg := config{Relay: publicRelay, Secret: client.RandomID(32), Device: "mac-1"}
	a, sys, tt := start(t, cfg)
	if err := saveConfig(a.path, cfg); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Your other devices show up here once they connect. Update them if they don't.") {
		t.Errorf("texts %q", tt.Texts())
	}
	sys.devices(client.Devices{List: []client.Device{
		{ID: "phone-1", Name: "Pixel", Kind: "android", Online: true},
		{ID: "win-1", Name: "Desk", Kind: "windows", Seen: time.Now().Add(-75 * time.Hour)},
		{ID: "linux-1", Name: "ThinkPad", Kind: "linux", Online: true},
	}})
	tt.Frame()
	if !tt.HasText("Android") || !tt.HasText("Online") || !tt.HasText("Windows") || !tt.HasText("Linux") || !tt.HasText("Last seen 3 days ago") {
		t.Fatalf("texts %q", tt.Texts())
	}

	// Offline, this device can't tell who's online, but remembers who it saw.
	sys.report(syncer.Disconnected, nil)
	tt.Frame()
	if tt.HasText("Online") || !tt.HasText("Pixel") {
		t.Errorf("texts %q", tt.Texts())
	}
	restarted := newApp(&fakeDesktop{}, a.path, cfg, false)
	if tt := newTester(t, restarted); !tt.HasText("Pixel") || !tt.HasText("Desk") {
		t.Fatalf("forgot the devices on restart; texts %q", tt.Texts())
	}

	sys.devices(client.Devices{Left: []string{"win-1"}})
	tt = newTester(t, a)
	if tt.HasText("Desk") || !tt.HasText("Pixel") {
		t.Errorf("a device that unpaired is still listed; texts %q", tt.Texts())
	}

	click(t, tt, "Settings")
	click(t, tt, "Unpair…")
	click(t, tt, "Unpair")
	if sys.left.Device != "mac-1" || len(loadDevices(a.devicesPath)) != 0 {
		t.Errorf("left as %q, kept %v", sys.left.Device, loadDevices(a.devicesPath))
	}
}

func TestRemoveDevice(t *testing.T) {
	cfg := config{Relay: publicRelay, Secret: client.RandomID(32), Device: "mac-1"}
	a, sys, tt := start(t, cfg)
	sys.devices(client.Devices{List: []client.Device{
		{ID: "phone-1", Name: "Pixel", Kind: "android", Online: true},
		{ID: "win-1", Name: "Desk", Kind: "windows", Seen: time.Now()},
	}})
	tt.Frame()
	click(t, tt, "More")
	click(t, tt, "Remove…")
	click(t, tt, "Remove")

	saved, err := loadConfig(a.path)
	if err != nil || saved.Secret == cfg.Secret || !saved.paired() || saved.Device != "mac-1" {
		t.Fatalf("saved %+v, %v", saved, err)
	}
	if sys.left.Secret != cfg.Secret || !sys.syncing || !sys.inviting || sys.login {
		t.Errorf("left the old pairing %v, syncing %v, inviting %v, opens at login %v", sys.left.Secret == cfg.Secret, sys.syncing, sys.inviting, sys.login)
	}
	click(t, tt, "Done")
	if tt.HasText("Online") || !tt.HasText("Windows") || !tt.HasText("Add it again with a code") {
		t.Fatalf("texts %q", tt.Texts())
	}

	// A device that joins the new pairing is back to normal.
	sys.devices(client.Devices{List: []client.Device{{ID: "win-1", Name: "Desk", Kind: "windows", Online: true}}})
	tt.Frame()
	if !tt.HasText("Windows") || !tt.HasText("Online") {
		t.Errorf("texts %q", tt.Texts())
	}
}

func TestTraySwitchOnSaveFailure(t *testing.T) {
	cfg := config{Relay: publicRelay, Secret: client.RandomID(32), Device: "mac-1"}
	sys := &fakeDesktop{tray: true}
	a := newApp(sys, t.TempDir(), cfg, false)
	tt := newTester(t, a)
	click(t, tt, "Settings")
	label := "Show in notification area"
	if runtime.GOOS == "darwin" {
		label = "Show in menu bar"
	}
	click(t, tt, label)
	if !sys.tray || a.cfg.Peek().HideTray {
		t.Error("tray disabled despite failing to save settings")
	}
}

func TestSettings(t *testing.T) {
	cfg := config{Relay: publicRelay, Secret: client.RandomID(32), Device: "mac-1"}
	a, sys, tt := start(t, cfg)
	if err := saveConfig(a.path, cfg); err != nil {
		t.Fatal(err)
	}

	click(t, tt, "Settings")
	click(t, tt, "Open at login")
	if !sys.login {
		t.Error("Open at login switch did not enable login item")
	}

	click(t, tt, "Change")
	click(t, tt, "Relay address")
	tt.Type("https://clip.example.com")
	click(t, tt, "Save")
	if saved, err := loadConfig(a.path); err != nil || saved.Relay != "https://clip.example.com" {
		t.Fatalf("saved relay %+v, %v", saved, err)
	}
	if !tt.HasText("clip.example.com") || !tt.HasText("Relay token") {
		t.Errorf("settings didn't reflect custom relay; texts %q", tt.Texts())
	}

	click(t, tt, "Copy")
	if sys.copied == "" {
		t.Error("Copy did not copy secret token")
	}

	tt.SetLocale("de")
	if !tt.HasText("Einstellungen") || !tt.HasText("Bei der Anmeldung öffnen") {
		t.Errorf("locale switch did not update UI; texts %q", tt.Texts())
	}
}

func TestAddDialogClearsTitleBar(t *testing.T) {
	const barHeight = 50
	cfg := config{Relay: publicRelay, Secret: client.RandomID(32), Device: "mac-1"}
	_, sys, tt := start(t, cfg)
	tt.Resize(460, 480)
	tt.SetTitleBar(ui.TitleBar{Height: barHeight, Left: 72, Bottom: 32})

	click(t, tt, "Add device")
	sys.invited(inviteEvent{code: "98409632"})
	tt.Frame()

	check := func(name string, winH float32) {
		t.Helper()
		dlg, ok := tt.AccessByRole(ui.RoleDialog, "Add a device")
		if !ok {
			t.Fatalf("%s: add-device dialog not found", name)
		}
		if dlg.Bounds.Y < barHeight {
			t.Errorf("%s: dialog top %.1f overlaps title bar height %d", name, dlg.Bounds.Y, barHeight)
		}
		if dlg.Bounds.Y+dlg.Bounds.H > winH {
			t.Errorf("%s: dialog bottom %.1f exceeds window height %.1f", name, dlg.Bounds.Y+dlg.Bounds.H, winH)
		}
	}

	check("460x480 phone", 480)
	click(t, tt, "Computer")
	check("460x480 computer", 480)

	tt.Resize(420, 440)
	check("420x440 computer", 440)
	click(t, tt, "Phone")
	check("420x440 phone", 440)
}
