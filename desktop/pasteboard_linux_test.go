//go:build linux && !android

package main

import (
	"encoding/binary"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// fakeWaylandCompositor speaks enough of the Wayland wire protocol over a real
// Unix socket to exercise waylandPasteboard end to end.
type fakeWaylandCompositor struct {
	t        *testing.T
	ln       *net.UnixListener
	sockPath string
	globals  []struct {
		name  uint32
		iface string
		ver   uint32
	}

	mu        sync.Mutex
	conn      *net.UnixConn
	deviceID  uint32
	nextOffer uint32
	offers    map[uint32]map[string][]byte
	destroyed map[uint32]bool
	selection uint32 // active client source ID

	gotSelection chan uint32
	gotDestroy   chan uint32
	done         chan struct{}
}

func startFakeWayland(t *testing.T, managerIface string) *fakeWaylandCompositor {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "wayland-test")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	c := &fakeWaylandCompositor{
		t:            t,
		ln:           ln,
		sockPath:     sock,
		nextOffer:    0xff000001,
		offers:       make(map[uint32]map[string][]byte),
		destroyed:    make(map[uint32]bool),
		gotSelection: make(chan uint32, 8),
		gotDestroy:   make(chan uint32, 16),
		done:         make(chan struct{}),
	}
	c.globals = append(c.globals, struct {
		name  uint32
		iface string
		ver   uint32
	}{1, "wl_seat", 1})
	if managerIface != "" {
		c.globals = append(c.globals, struct {
			name  uint32
			iface string
			ver   uint32
		}{2, managerIface, 1})
	}

	go c.serve()
	t.Cleanup(func() {
		_ = ln.Close()
		c.mu.Lock()
		if c.conn != nil {
			_ = c.conn.Close()
		}
		c.mu.Unlock()
		<-c.done
	})
	return c
}

func (c *fakeWaylandCompositor) serve() {
	defer close(c.done)
	conn, err := c.ln.AcceptUnix()
	if err != nil {
		return
	}
	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()
	defer conn.Close()

	reader := &wlReader{conn: conn}
	defer reader.closeFDs()

	var regID, mgrID, devID uint32
	sources := make(map[uint32][]string)

	for {
		msg, err := reader.next()
		if err != nil {
			return
		}
		switch msg.objID {
		case wlDisplayID:
			switch msg.opcode {
			case wlDisplayReqSync:
				cbID, _ := wlReadUint32(msg.payload, 0)
				c.send(wlMarshal(cbID, wlCallbackEvDone, wlUint32(0)), nil)
				c.send(wlMarshal(wlDisplayID, wlDisplayEvDeleteID, wlUint32(cbID)), nil)
			case wlDisplayReqGetRegistry:
				regID, _ = wlReadUint32(msg.payload, 0)
				for _, g := range c.globals {
					var p []byte
					p = binary.LittleEndian.AppendUint32(p, g.name)
					p = wlAppendString(p, g.iface)
					p = binary.LittleEndian.AppendUint32(p, g.ver)
					c.send(wlMarshal(regID, wlRegistryEvGlobal, p), nil)
				}
			}
		case regID:
			if msg.opcode == wlRegistryReqBind {
				_, iface, _, ok := parseWLGlobal(msg.payload)
				if !ok {
					continue
				}
				// Re-parse to get newID after version.
				_, off, _ := wlReadString(msg.payload, 4)
				newID, _ := wlReadUint32(msg.payload, off+4)
				if iface == wlExtDataControlManager || iface == wlWlrDataControlManager {
					mgrID = newID
				}
			}
		case mgrID:
			switch msg.opcode {
			case wlDataMgrReqCreateSource:
				srcID, _ := wlReadUint32(msg.payload, 0)
				sources[srcID] = nil
			case wlDataMgrReqGetDevice:
				devID, _ = wlReadUint32(msg.payload, 0)
				c.mu.Lock()
				c.deviceID = devID
				c.mu.Unlock()
			}
		case devID:
			if msg.opcode == wlDataDevReqSetSelection {
				srcID, _ := wlReadUint32(msg.payload, 0)
				c.mu.Lock()
				prev := c.selection
				c.selection = srcID
				c.mu.Unlock()
				if prev != 0 && prev != srcID {
					c.send(wlMarshal(prev, wlDataSrcEvCancel, nil), nil)
				}
				// Mirror what real compositors do: advertise the new selection back.
				c.pushOffer(false, map[string][]byte{"text/plain;charset=utf-8": nil})
				c.gotSelection <- srcID
			}
		default:
			c.mu.Lock()
			offer, isOffer := c.offers[msg.objID]
			c.mu.Unlock()
			if isOffer {
				switch msg.opcode {
				case wlDataOfferReqReceive:
					mime, _, _ := wlReadString(msg.payload, 0)
					fd, ok := reader.popFD()
					if !ok {
						continue
					}
					data := offer[mime]
					go func(fd int, data []byte) {
						f := os.NewFile(uintptr(fd), "fake-offer")
						_, _ = f.Write(data)
						_ = f.Close()
					}(fd, data)
				case wlDataOfferReqDestroy:
					c.mu.Lock()
					delete(c.offers, msg.objID)
					c.destroyed[msg.objID] = true
					c.mu.Unlock()
					c.gotDestroy <- msg.objID
				}
				continue
			}
			if _, isSrc := sources[msg.objID]; isSrc {
				switch msg.opcode {
				case wlDataSrcReqOffer:
					mime, _, _ := wlReadString(msg.payload, 0)
					sources[msg.objID] = append(sources[msg.objID], mime)
				case wlDataSrcReqDestroy:
					delete(sources, msg.objID)
					c.send(wlMarshal(wlDisplayID, wlDisplayEvDeleteID, wlUint32(msg.objID)), nil)
				}
			}
		}
	}
}

func (c *fakeWaylandCompositor) send(data []byte, fds []int) {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return
	}
	var oob []byte
	if len(fds) > 0 {
		oob = syscall.UnixRights(fds...)
	}
	_, _, _ = conn.WriteMsgUnix(data, oob, nil)
}

func (c *fakeWaylandCompositor) pushOffer(primary bool, data map[string][]byte) uint32 {
	c.mu.Lock()
	offerID := c.nextOffer
	c.nextOffer++
	devID := c.deviceID
	c.offers[offerID] = data
	c.mu.Unlock()

	var batch []byte
	batch = append(batch, wlMarshal(devID, wlDataDevEvDataOffer, wlUint32(offerID))...)
	for mime := range data {
		batch = append(batch, wlMarshal(offerID, wlDataOfferEvOffer, wlAppendString(nil, mime))...)
	}
	ev := uint16(wlDataDevEvSelection)
	if primary {
		ev = wlDataDevEvPrimary
	}
	batch = append(batch, wlMarshal(devID, ev, wlUint32(offerID))...)
	c.send(batch, nil)
	return offerID
}

func (c *fakeWaylandCompositor) cancelSource(srcID uint32) {
	c.send(wlMarshal(srcID, wlDataSrcEvCancel, nil), nil)
}

func (c *fakeWaylandCompositor) requestPaste(srcID uint32, mime string) (string, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return "", err
	}
	defer r.Close()

	c.send(wlMarshal(srcID, wlDataSrcEvSend, wlAppendString(nil, mime)), []int{int(w.Fd())})
	_ = w.Close()

	got, err := io.ReadAll(r)
	return string(got), err
}

func waitChange(t *testing.T, board *waylandPasteboard, after uint64) uint64 {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if n := board.ChangeCount(); n > after {
			return n
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("ChangeCount stayed at %d", board.ChangeCount())
	return 0
}

func TestWaylandPasteboardExtDataControl(t *testing.T) {
	comp := startFakeWayland(t, wlExtDataControlManager)
	board, err := newWaylandPasteboard(comp.sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer board.Close()

	// Foreign UTF-8 selection.
	c0 := board.ChangeCount()
	comp.pushOffer(false, map[string][]byte{
		"text/plain;charset=utf-8": []byte("hello from wayland 🌍"),
		"text/plain":               []byte("fallback"),
	})
	c1 := waitChange(t, board, c0)
	text, err := board.Read()
	if err != nil || text != "hello from wayland 🌍" {
		t.Fatalf("Read() = %q, %v; want hello from wayland 🌍", text, err)
	}

	// Password manager copy must be skipped.
	comp.pushOffer(false, map[string][]byte{
		"x-kde-passwordManagerHint": []byte("secret"),
		"text/plain;charset=utf-8":  []byte("super-secret-password"),
	})
	c2 := waitChange(t, board, c1)
	text, err = board.Read()
	if err != nil || text != "" {
		t.Fatalf("concealed Read() = %q, %v; want empty", text, err)
	}

	// Primary selection must be ignored and destroyed.
	primID := comp.pushOffer(true, map[string][]byte{"text/plain": []byte("middle click")})
	select {
	case id := <-comp.gotDestroy:
		if id != primID {
			// Earlier selection offers may also be destroyed; drain until primID.
			found := false
			for range 5 {
				select {
				case id = <-comp.gotDestroy:
					if id == primID {
						found = true
					}
				case <-time.After(time.Second):
				}
				if found {
					break
				}
			}
			if !found {
				t.Fatalf("primary selection offer %d was not destroyed", primID)
			}
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for primary offer destroy")
	}
	if board.ChangeCount() != c2 {
		t.Fatalf("primary selection bumped ChangeCount from %d to %d", c2, board.ChangeCount())
	}

	// Write a clip from clipsync and verify another Wayland client can paste it.
	count, err := board.Write("from clipsync")
	if err != nil {
		t.Fatal(err)
	}
	if count <= c2 {
		t.Fatalf("Write count %d <= previous %d", count, c2)
	}
	var srcID uint32
	select {
	case srcID = <-comp.gotSelection:
	case <-time.After(time.Second):
		t.Fatal("compositor did not receive set_selection")
	}
	pasted, err := comp.requestPaste(srcID, "text/plain;charset=utf-8")
	if err != nil || pasted != "from clipsync" {
		t.Fatalf("pasted = %q, %v; want from clipsync", pasted, err)
	}

	// Reading while we still own the selection returns our own text directly.
	if own, err := board.Read(); err != nil || own != "from clipsync" {
		t.Fatalf("own Read() = %q, %v; want from clipsync", own, err)
	}

	// Multi-buffer (>64 KiB pipe capacity) write and paste must not deadlock.
	big := strings.Repeat("abcdefghij", 10*1024)
	if _, err := board.Write(big); err != nil {
		t.Fatal(err)
	}
	select {
	case srcID = <-comp.gotSelection:
	case <-time.After(time.Second):
		t.Fatal("compositor did not receive big set_selection")
	}
	pasted, err = comp.requestPaste(srcID, "text/plain;charset=utf-8")
	if err != nil || pasted != big {
		t.Fatalf("big paste len=%d err=%v, want len=%d", len(pasted), err, len(big))
	}
	count = board.ChangeCount()

	// Another app takes ownership with ISO-8859-1 STRING.
	comp.cancelSource(srcID)
	comp.pushOffer(false, map[string][]byte{"STRING": {'c', 'a', 'f', 0xe9}})
	waitChange(t, board, count)
	text, err = board.Read()
	if err != nil || text != "café" {
		t.Fatalf("STRING Read() = %q, %v; want café", text, err)
	}
}

func TestWaylandPasteboardWlrFallback(t *testing.T) {
	comp := startFakeWayland(t, wlWlrDataControlManager)
	board, err := newWaylandPasteboard(comp.sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer board.Close()

	c0 := board.ChangeCount()
	comp.pushOffer(false, map[string][]byte{"UTF8_STRING": []byte("sway clip")})
	waitChange(t, board, c0)
	text, err := board.Read()
	if err != nil || text != "sway clip" {
		t.Fatalf("Read() = %q, %v; want sway clip", text, err)
	}
}

func TestWaylandPasteboardUnsupportedCompositor(t *testing.T) {
	comp := startFakeWayland(t, "")
	board, err := newWaylandPasteboard(comp.sockPath)
	if err == nil {
		_ = board.Close()
		t.Fatal("expected error for compositor without data-control protocol")
	}
	if !strings.Contains(err.Error(), "ext-data-control-v1") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestX11EventLayout(t *testing.T) {
	if unsafe.Sizeof(xEvent{}) != 192 {
		t.Fatalf("xEvent size = %d, want 192", unsafe.Sizeof(xEvent{}))
	}
	var req xSelectionRequestEvent
	if unsafe.Offsetof(req.requestor) != 40 || unsafe.Offsetof(req.selection) != 48 ||
		unsafe.Offsetof(req.target) != 56 || unsafe.Offsetof(req.property) != 64 || unsafe.Offsetof(req.time) != 72 {
		t.Fatalf("unexpected xSelectionRequestEvent offsets: req=%d sel=%d tgt=%d prop=%d time=%d",
			unsafe.Offsetof(req.requestor), unsafe.Offsetof(req.selection),
			unsafe.Offsetof(req.target), unsafe.Offsetof(req.property), unsafe.Offsetof(req.time))
	}
	var sev xSelectionEvent
	if unsafe.Offsetof(sev.requestor) != 32 || unsafe.Offsetof(sev.selection) != 40 ||
		unsafe.Offsetof(sev.target) != 48 || unsafe.Offsetof(sev.property) != 56 || unsafe.Offsetof(sev.time) != 64 {
		t.Fatalf("unexpected xSelectionEvent offsets")
	}
	var pev xPropertyEvent
	if unsafe.Offsetof(pev.window) != 32 || unsafe.Offsetof(pev.atom) != 40 || unsafe.Offsetof(pev.state) != 56 {
		t.Fatalf("unexpected xPropertyEvent offsets")
	}
	var fev xFixesSelectionNotifyEvent
	if unsafe.Offsetof(fev.window) != 32 || unsafe.Offsetof(fev.subtype) != 40 ||
		unsafe.Offsetof(fev.owner) != 48 || unsafe.Offsetof(fev.selection) != 56 || unsafe.Offsetof(fev.selectionTimestamp) != 72 {
		t.Fatalf("unexpected xFixesSelectionNotifyEvent offsets")
	}
}

func TestX11Pasteboard(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("DISPLAY not set")
	}
	xclip, err := exec.LookPath("xclip")
	if err != nil {
		t.Skip("xclip not installed")
	}

	board, err := newX11Pasteboard()
	if err != nil {
		t.Fatal(err)
	}
	defer board.Close()

	// Copy from an external X11 client and read it.
	c0 := board.ChangeCount()
	cmd := exec.Command(xclip, "-selection", "clipboard", "-in")
	cmd.Stdin = strings.NewReader("hello from x11 🌍")
	if err := cmd.Run(); err != nil {
		t.Fatalf("xclip -in: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for board.ChangeCount() == c0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if board.ChangeCount() == c0 {
		t.Fatal("X11 ChangeCount did not increment after xclip copy")
	}
	got, err := board.Read()
	if err != nil || got != "hello from x11 🌍" {
		t.Fatalf("X11 Read() = %q, %v; want hello from x11 🌍", got, err)
	}

	// Write from clipsync and paste from an external X11 client.
	c1, err := board.Write("from clipsync x11")
	if err != nil {
		t.Fatal(err)
	}
	if c1 <= c0 {
		t.Fatalf("X11 Write count %d <= %d", c1, c0)
	}
	out, err := exec.Command(xclip, "-selection", "clipboard", "-out").Output()
	if err != nil || string(out) != "from clipsync x11" {
		t.Fatalf("xclip -out = %q, %v; want from clipsync x11", string(out), err)
	}

	// Large clip (>64 KiB, exercises INCR when the owner chunks transfers).
	big := strings.Repeat("0123456789abcdef", 8*1024)
	bigCmd := exec.Command(xclip, "-selection", "clipboard", "-in")
	bigCmd.Stdin = strings.NewReader(big)
	if err := bigCmd.Run(); err != nil {
		t.Fatalf("xclip big -in: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for board.ChangeCount() == c1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	got, err = board.Read()
	if err != nil || got != big {
		t.Fatalf("X11 big Read() len=%d err=%v; want len=%d", len(got), err, len(big))
	}
	c1 = board.ChangeCount()

	// Concealed copy must be skipped.
	concealed := exec.Command(xclip, "-selection", "clipboard", "-target", "x-kde-passwordManagerHint", "-in")
	concealed.Stdin = strings.NewReader("secret")
	if err := concealed.Run(); err != nil {
		t.Fatalf("xclip concealed: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for board.ChangeCount() == c1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	got, err = board.Read()
	if err != nil || got != "" {
		t.Fatalf("X11 concealed Read() = %q, %v; want empty", got, err)
	}
}

func TestReadPrettyHostname(t *testing.T) {
	path := filepath.Join(t.TempDir(), "machine-info")
	if err := os.WriteFile(path, []byte("ICON_NAME=computer-laptop\nPRETTY_HOSTNAME=\"Work ThinkPad\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readPrettyHostname(path); got != "Work ThinkPad" {
		t.Fatalf("readPrettyHostname = %q, want Work ThinkPad", got)
	}
	if got := readPrettyHostname(filepath.Join(t.TempDir(), "missing")); got != "" {
		t.Fatalf("missing file returned %q", got)
	}
}
