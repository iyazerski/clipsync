package main

import (
	"errors"
	"log"
	"maps"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skip2/go-qrcode"

	"github.com/iyazerski/clipsync/desktop/locales"
	"github.com/iyazerski/clipsync/internal/client"
	"github.com/iyazerski/clipsync/internal/syncer"
)

type page int

const (
	pageWelcome page = iota
	pageJoin
	// pageReady follows setting up the first device, to add the others.
	pageReady
	pageDevices
	pageSettings
)

type syncState int

const (
	syncPaused syncState = iota
	syncConnecting
	syncConnected
	syncOffline
	syncRefused
	// syncBroken means this computer's clipboard can't be used.
	syncBroken
)

// desktop is what the app needs from the system around it.
type desktop interface {
	// startSync syncs cfg's pairing until stop is called. report and devices
	// run on the main thread.
	startSync(cfg config, report syncer.Report, devices func(client.Devices)) (stop func(), err error)
	// leave tells the other devices of cfg's pairing that this one unpaired.
	leave(cfg config)
	// copySecret puts text on the clipboard marked as private, so that
	// clipboard managers and clipsync itself leave it alone.
	copySecret(text string)
	openAtLogin() bool
	setOpenAtLogin(on bool) error
	showTray(on bool)
	// language is the language the user chose, "" while the app follows the system's.
	language() string
	// languages are the languages clipsync is written in.
	languages() []string
	setLanguage(tag string)
	// checkUpdates, installUpdate and restart move app.updates along, on the main thread.
	checkUpdates(manual bool)
	installUpdate()
	restart()
	openLogs()
	// changed tells the system UI, as the tray, that the app's state changed.
	changed()
	// invite lets other devices join cfg's pairing by code, one after another,
	// until stop is called or a device tries a wrong code. report runs on the
	// main thread, unless stop was called.
	invite(cfg config, report func(inviteEvent)) (stop func())
	// joinCode pairs with the device that shows code. done runs on the main
	// thread, unless stop was called.
	joinCode(relay, code string, done func(client.Pairing, error)) (stop func())
}

// inviteEvent is news of the invitations: a new code, or what became of the last.
type inviteEvent struct {
	code   string
	joined bool
	wrong  bool
	// wrong and err end the invitations.
	err error
}

type codeNotice int

const (
	codeNoNotice codeNotice = iota
	codeJoined
	// codeWrong and codeFailed stop the invitations until the user asks for a
	// new code, so that nobody can keep guessing.
	codeWrong
	codeFailed
)

type joinError int

const (
	joinNoError joinError = iota
	joinInvalid
	joinWrongCode
	joinCodeGone
	joinOffline
)

type updateStage int

const (
	updateIdle updateStage = iota
	updateChecking
	updateCurrent
	updateAvailable
	updateInstalling
	// updateReady means the new version runs once the app restarts.
	updateReady
	updateFailed
)

type updates struct {
	enabled bool
	stage   updateStage
	version string
}

type toastMsg struct {
	seq  int
	text string
}

// app is the state of the window and the tray. It's read and changed on the main thread.
type app struct {
	sys      desktop
	path     string
	cfg      *ui.Signal[config]
	computer string
	page     *ui.Signal[page]

	sync     *ui.Signal[syncState]
	stopSync func()
	// syncs counts the syncs started, to tell a stopped one's late reports apart.
	syncs    int
	lastSync *ui.Signal[time.Time]

	devicesPath string
	known       map[string]knownDevice
	// online holds the devices that the relay last said were connected.
	online map[string]bool
	others *ui.Signal[[]listedDevice]

	link     *ui.Signal[string]
	joining  *ui.Signal[bool]
	stopJoin func()
	joinErr  *ui.Signal[joinError]

	// code is what other devices can join with, "" while one is being made.
	code       *ui.Signal[string]
	codeNotice *ui.Signal[codeNotice]
	stopInvite func()

	toast *ui.Signal[toastMsg]

	relayOpen   *ui.Signal[bool]
	relayDraft  *ui.Signal[string]
	relayFailed *ui.Signal[bool]

	adding   *ui.Signal[bool]
	addTab   *ui.Signal[int]
	showLink *ui.Signal[bool]
	qr       *ui.Signal[[][]bool]

	unpairing *ui.Signal[bool]
	// removing is the device that the user may remove, while asked.
	removing     *ui.Signal[listedDevice]
	askingRemove *ui.Signal[bool]
	updates      *ui.Signal[updates]
}

func newApp(sys desktop, path string, cfg config, paused bool) *app {
	a := &app{
		sys:          sys,
		path:         path,
		cfg:          ui.NewSignal(cfg),
		computer:     computerName(),
		page:         ui.NewSignal(pageWelcome),
		sync:         ui.NewSignal(syncPaused),
		lastSync:     ui.NewSignal(time.Time{}),
		devicesPath:  devicesPath(path),
		others:       ui.NewSignalFunc([]listedDevice(nil), slices.Equal),
		link:         ui.NewSignal(""),
		joining:      ui.NewSignal(false),
		joinErr:      ui.NewSignal(joinNoError),
		code:         ui.NewSignal(""),
		codeNotice:   ui.NewSignal(codeNoNotice),
		toast:        ui.NewSignal(toastMsg{}),
		relayOpen:    ui.NewSignal(false),
		relayDraft:   ui.NewSignal(""),
		relayFailed:  ui.NewSignal(false),
		adding:       ui.NewSignal(false),
		addTab:       ui.NewSignal(0),
		showLink:     ui.NewSignal(false),
		qr:           ui.NewSignalFunc([][]bool(nil), nil),
		unpairing:    ui.NewSignal(false),
		removing:     ui.NewSignal(listedDevice{}),
		askingRemove: ui.NewSignal(false),
		updates:      ui.NewSignal(updates{}),
	}
	a.known = loadDevices(a.devicesPath)
	a.refreshDevices()
	if cfg.paired() {
		a.page.Set(pageDevices)
		a.pairingChanged()
		if !paused {
			a.resume()
		}
	}
	return a
}

func (a *app) notify(text string) {
	a.toast.Update(func(t toastMsg) toastMsg { return toastMsg{seq: t.seq + 1, text: text} })
}

func (a *app) toastIf(err error) {
	if err != nil {
		a.notify(locales.SaveFailed())
	}
}

func (a *app) setUpdates(fn func(*updates)) {
	u := a.updates.Peek()
	fn(&u)
	a.updates.Set(u)
}

func (a *app) save() error {
	if err := saveConfig(a.path, a.cfg.Peek()); err != nil {
		log.Printf("saving settings: %v", err)
		return err
	}
	return nil
}

func (a *app) pairingChanged() {
	a.showLink.Set(false)
	var bitmap [][]bool
	if q, err := qrcode.New(a.cfg.Peek().pairLink(), qrcode.Low); err == nil {
		q.DisableBorder = true
		bitmap = q.Bitmap()
	}
	a.qr.Set(bitmap)
}

// pair starts syncing with a new pairing, then shows next.
func (a *app) pair(relay, secret string, next page) error {
	syncing := a.stopSync != nil
	a.pause()
	previous := a.cfg.Peek()
	cfg := previous
	cfg.Relay, cfg.Secret = relay, secret
	if cfg.Device == "" {
		prefix := "mac"
		if runtime.GOOS == "windows" {
			prefix = "win"
		}
		cfg.Device = prefix + "-" + client.RandomID(9)
	}
	a.cfg.Set(cfg)
	if err := a.save(); err != nil {
		a.cfg.Set(previous)
		if syncing {
			a.resume()
		}
		return err
	}
	// Only the first pairing, as removing a device makes a new one too.
	if !previous.paired() {
		if err := a.sys.setOpenAtLogin(true); err != nil {
			log.Printf("opening at login: %v", err)
		}
	}
	a.lastSync.Set(time.Time{})
	a.pairingChanged()
	a.closeInvite()
	a.forgetDevices()
	a.page.Set(next)
	a.resume()
	return nil
}

func (a *app) setUpFirst() error {
	return a.pair(a.cfg.Peek().Relay, client.RandomID(32), pageReady)
}

// removeDevice moves this computer to a new pairing, which the device can't
// join, as it knows the old secret but not the new one. The other devices
// stay listed, to be added again with a code.
func (a *app) removeDevice(id string) error {
	previous, kept := a.cfg.Peek(), maps.Clone(a.known)
	delete(kept, id)
	if err := a.pair(previous.Relay, client.RandomID(32), pageDevices); err != nil {
		return err
	}
	a.sys.leave(previous)
	for id, d := range kept {
		d.Pending = true
		kept[id] = d
	}
	a.known = kept
	saveDevices(a.devicesPath, a.known)
	a.refreshDevices()
	a.notify(locales.Removed(a.removing.Peek().Name))
	a.adding.Set(true)
	return nil
}

// join pairs with what the user entered: a pairing link, at once, or a code,
// through the relay.
func (a *app) join() error {
	if a.stopJoin != nil {
		return nil
	}
	a.joinErr.Set(joinNoError)
	raw := a.link.Peek()
	if relay, secret, err := parsePairLink(raw); err == nil {
		return a.joined(relay, secret)
	}
	code, ok := client.ParseCode(raw)
	if !ok {
		a.joinErr.Set(joinInvalid)
		return nil
	}
	a.joining.Set(true)
	a.stopJoin = a.sys.joinCode(a.cfg.Peek().Relay, code, func(p client.Pairing, err error) {
		a.joining.Set(false)
		a.stopJoin = nil
		switch {
		case err == nil:
			if err := a.joined(p.Relay, p.Secret); err != nil {
				a.notify(locales.SaveFailed())
			}
		case errors.Is(err, client.ErrWrongCode):
			a.joinErr.Set(joinWrongCode)
		case errors.Is(err, client.ErrCodeGone):
			a.joinErr.Set(joinCodeGone)
		default:
			log.Printf("joining: %v", err)
			a.joinErr.Set(joinOffline)
		}
	})
	return nil
}

func (a *app) cancelJoin() {
	if a.stopJoin != nil {
		a.stopJoin()
	}
	a.joining.Set(false)
	a.stopJoin = nil
}

func (a *app) joined(relay, secret string) error {
	if err := a.pair(relay, secret, pageDevices); err != nil {
		return err
	}
	a.link.Set("")
	a.notify(locales.Joined())
	return nil
}

// openInvite makes a new code, and another after each device that joins.
func (a *app) openInvite() {
	a.closeInvite()
	a.stopInvite = a.sys.invite(a.cfg.Peek(), func(e inviteEvent) {
		switch {
		case e.err != nil:
			log.Printf("making a code: %v", e.err)
			a.closeInvite()
			a.codeNotice.Set(codeFailed)
		case e.wrong:
			a.closeInvite()
			a.codeNotice.Set(codeWrong)
		case e.joined:
			a.code.Set("")
			a.codeNotice.Set(codeJoined)
		default:
			a.code.Set(e.code)
		}
	})
}

// hidden ends what only makes sense while the window shows, so that no code
// stays open behind it.
func (a *app) hidden() {
	a.adding.Set(false)
	a.closeInvite()
}

func (a *app) closeInvite() {
	if a.stopInvite != nil {
		a.stopInvite()
	}
	a.stopInvite = nil
	a.code.Set("")
	a.codeNotice.Set(codeNoNotice)
}

func (a *app) unpair() error {
	previous := a.cfg.Peek()
	cfg := previous
	cfg.Secret = ""
	if err := saveConfig(a.path, cfg); err != nil {
		log.Printf("saving settings: %v", err)
		return err
	}
	a.sys.leave(previous)
	a.cfg.Set(cfg)
	a.lastSync.Set(time.Time{})
	a.page.Set(pageWelcome)
	a.adding.Set(false)
	a.qr.Set(nil)
	a.closeInvite()
	a.pause()
	a.forgetDevices()
	return nil
}

// setRelay switches to another relay, keeping the secret.
func (a *app) setRelay(raw string) error {
	relay, err := client.NormalizeRelay(raw)
	if err != nil {
		a.relayFailed.Set(true)
		return nil
	}
	a.relayOpen.Set(false)
	a.relayFailed.Set(false)
	previous := a.cfg.Peek()
	if relay == previous.Relay {
		return nil
	}
	cfg := previous
	cfg.Relay = relay
	a.cfg.Set(cfg)
	if cfg.paired() {
		if err := a.save(); err != nil {
			a.cfg.Set(previous)
			return err
		}
		a.pairingChanged()
		a.closeInvite()
		if a.sync.Peek() != syncPaused {
			a.pause()
			a.resume()
		}
	}
	return nil
}

func (a *app) pause() {
	if a.stopSync != nil {
		a.stopSync()
		a.stopSync = nil
	}
	a.lostTouch()
	a.sync.Set(syncPaused)
	a.sys.changed()
}

func (a *app) resume() {
	if a.stopSync != nil {
		return
	}
	a.syncs++
	syncs := a.syncs
	current := func() bool { return a.syncs == syncs && a.stopSync != nil }
	stop, err := a.sys.startSync(a.cfg.Peek(), func(e syncer.Event, err error) {
		if current() {
			a.report(e, err)
		}
	}, func(news client.Devices) {
		if current() {
			a.devicesNews(news)
		}
	})
	if err != nil {
		log.Printf("can't sync: %v", err)
		a.sync.Set(syncBroken)
	} else {
		a.sync.Set(syncConnecting)
		a.stopSync = stop
	}
	a.sys.changed()
}

func (a *app) report(e syncer.Event, err error) {
	switch e {
	case syncer.Connected:
		a.sync.Set(syncConnected)
	case syncer.Disconnected:
		a.lostTouch()
		if errors.Is(err, client.ErrRefused) {
			a.sync.Set(syncRefused)
		} else {
			a.sync.Set(syncOffline)
		}
	case syncer.Sent, syncer.Received:
		a.lastSync.Set(time.Now())
	}
	a.sys.changed()
}
