//go:build linux && !android

package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"

	"github.com/iyazerski/clipsync/internal/protocol"
)

const (
	xCurrentTime       = 0
	xAnyPropertyType   = 0
	xPropModeReplace   = 0
	xPropertyChangeMsk = 1 << 22
	xPropertyNotify    = 28
	xSelectionClear    = 29
	xSelectionRequest  = 30
	xSelectionNotify   = 31
	xPropertyNewValue  = 0

	xFixesSetSelectionOwnerNotifyMask = 1 << 0
	xFixesSelectionNotify             = 0

	x11IOTimeout = 2 * time.Second
)

// 64-bit Linux (LP64) Xlib event layouts.
type xEvent [24]int64

type xPropertyEvent struct {
	typ       int32
	_         int32
	serial    uint64
	sendEvent int32
	_         int32
	display   uintptr
	window    uint64
	atom      uint64
	time      uint64
	state     int32
	_         int32
}

type xSelectionClearEvent struct {
	typ       int32
	_         int32
	serial    uint64
	sendEvent int32
	_         int32
	display   uintptr
	window    uint64
	selection uint64
	time      uint64
}

type xSelectionRequestEvent struct {
	typ       int32
	_         int32
	serial    uint64
	sendEvent int32
	_         int32
	display   uintptr
	owner     uint64
	requestor uint64
	selection uint64
	target    uint64
	property  uint64
	time      uint64
}

type xSelectionEvent struct {
	typ       int32
	_         int32
	serial    uint64
	sendEvent int32
	_         int32
	display   uintptr
	requestor uint64
	selection uint64
	target    uint64
	property  uint64
	time      uint64
}

type xFixesSelectionNotifyEvent struct {
	typ                int32
	_                  int32
	serial             uint64
	sendEvent          int32
	_                  int32
	display            uintptr
	window             uint64
	subtype            int32
	_                  int32
	owner              uint64
	selection          uint64
	timestamp          uint64
	selectionTimestamp uint64
}

type x11Funcs struct {
	openDisplay            func(name *byte) uintptr
	closeDisplay           func(dpy uintptr) int32
	defaultRoot            func(dpy uintptr) uint64
	createSimpleWindow     func(dpy uintptr, parent uint64, x, y int32, width, height, borderWidth uint32, border, background uint64) uint64
	destroyWindow          func(dpy uintptr, w uint64) int32
	selectInput            func(dpy uintptr, w uint64, mask int64) int32
	internAtom             func(dpy uintptr, name *byte, onlyIfExists int32) uint64
	getSelectionOwner      func(dpy uintptr, selection uint64) uint64
	setSelectionOwner      func(dpy uintptr, selection, owner, time uint64) int32
	convertSelection       func(dpy uintptr, selection, target, property, requestor, time uint64) int32
	getWindowProperty      func(dpy uintptr, w, property uint64, longOffset, longLength int64, del int32, reqType uint64, actualType *uint64, actualFormat *int32, nitems, bytesAfter *uint64, prop *unsafe.Pointer) int32
	changeProperty         func(dpy uintptr, w, property, typ uint64, format, mode int32, data unsafe.Pointer, nelements int32) int32
	deleteProperty         func(dpy uintptr, w, property uint64) int32
	sendEvent              func(dpy uintptr, w uint64, propagate int32, mask int64, event unsafe.Pointer) int32
	connectionNumber       func(dpy uintptr) int32
	pending                func(dpy uintptr) int32
	nextEvent              func(dpy uintptr, event unsafe.Pointer) int32
	flush                  func(dpy uintptr) int32
	free                   func(p unsafe.Pointer) int32
	maxRequestSize         func(dpy uintptr) int64
	extendedMaxRequestSize func(dpy uintptr) int64

	fixesQueryExtension      func(dpy uintptr, eventBase, errorBase *int32) int32
	fixesSelectSelectionInpt func(dpy uintptr, win, selection, eventMask uint64)
}

func loadX11Funcs() (*x11Funcs, error) {
	lib, err := purego.Dlopen("libX11.so.6", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("loading libX11.so.6: %w", err)
	}
	f := &x11Funcs{}
	bind := func(dst any, sym string) error {
		addr, err := purego.Dlsym(lib, sym)
		if err != nil {
			return fmt.Errorf("binding %s: %w", sym, err)
		}
		purego.RegisterFunc(dst, addr)
		return nil
	}
	for _, entry := range []struct {
		dst any
		sym string
	}{
		{&f.openDisplay, "XOpenDisplay"},
		{&f.closeDisplay, "XCloseDisplay"},
		{&f.defaultRoot, "XDefaultRootWindow"},
		{&f.createSimpleWindow, "XCreateSimpleWindow"},
		{&f.destroyWindow, "XDestroyWindow"},
		{&f.selectInput, "XSelectInput"},
		{&f.internAtom, "XInternAtom"},
		{&f.getSelectionOwner, "XGetSelectionOwner"},
		{&f.setSelectionOwner, "XSetSelectionOwner"},
		{&f.convertSelection, "XConvertSelection"},
		{&f.getWindowProperty, "XGetWindowProperty"},
		{&f.changeProperty, "XChangeProperty"},
		{&f.deleteProperty, "XDeleteProperty"},
		{&f.sendEvent, "XSendEvent"},
		{&f.connectionNumber, "XConnectionNumber"},
		{&f.pending, "XPending"},
		{&f.nextEvent, "XNextEvent"},
		{&f.flush, "XFlush"},
		{&f.free, "XFree"},
		{&f.maxRequestSize, "XMaxRequestSize"},
	} {
		if err := bind(entry.dst, entry.sym); err != nil {
			return nil, err
		}
	}
	if addr, err := purego.Dlsym(lib, "XExtendedMaxRequestSize"); err == nil {
		purego.RegisterFunc(&f.extendedMaxRequestSize, addr)
	}

	if fixes, err := purego.Dlopen("libXfixes.so.3", purego.RTLD_LAZY|purego.RTLD_LOCAL); err == nil {
		qAddr, err1 := purego.Dlsym(fixes, "XFixesQueryExtension")
		sAddr, err2 := purego.Dlsym(fixes, "XFixesSelectSelectionInput")
		if err1 == nil && err2 == nil {
			purego.RegisterFunc(&f.fixesQueryExtension, qAddr)
			purego.RegisterFunc(&f.fixesSelectSelectionInpt, sAddr)
		}
	}
	return f, nil
}

type x11OpKind int

const (
	x11OpRead x11OpKind = iota
	x11OpWrite
	x11OpPollCount
	x11OpClose
)

type x11Op struct {
	kind  x11OpKind
	text  string
	reply chan x11Reply
}

type x11Reply struct {
	text  string
	count uint64
	err   error
}

type x11Pasteboard struct {
	fn *x11Funcs

	dpy           uintptr
	win           uint64
	xfixesOK      bool
	xfixesEvBase  int32
	maxWriteBytes int

	atomClipboard    uint64
	atomTargets      uint64
	atomTimestamp    uint64
	atomAtom         uint64
	atomINCR         uint64
	atomProp         uint64
	atomUTF8String   uint64
	atomTextPlainU8  uint64
	atomTextPlain    uint64
	atomString       uint64
	atomPasswordHint uint64
	atomPasswordMIME uint64

	ownSelection bool
	ownText      string
	ownTimestamp uint64
	lastOwner    uint64
	lastStamp    uint64

	changes atomic.Uint64

	ops   chan x11Op
	wakeR *os.File
	wakeW *os.File
	done  chan struct{}

	closeOnce sync.Once
}

func newX11Pasteboard() (*x11Pasteboard, error) {
	fn, err := loadX11Funcs()
	if err != nil {
		return nil, err
	}
	wakeR, wakeW, err := os.Pipe()
	if err != nil {
		return nil, err
	}

	b := &x11Pasteboard{
		fn:    fn,
		ops:   make(chan x11Op, 8),
		wakeR: wakeR,
		wakeW: wakeW,
		done:  make(chan struct{}),
	}

	ready := make(chan error, 1)
	go b.loop(ready)
	if err := <-ready; err != nil {
		<-b.done
		wakeR.Close()
		wakeW.Close()
		return nil, err
	}
	return b, nil
}

func (b *x11Pasteboard) intern(name string) uint64 {
	buf := append([]byte(name), 0)
	return b.fn.internAtom(b.dpy, &buf[0], 0)
}

func (b *x11Pasteboard) loop(ready chan<- error) {
	// Xlib Display connections are bound to their owner thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(b.done)

	dpy := b.fn.openDisplay(nil)
	if dpy == 0 {
		ready <- errors.New("could not open X11 display")
		return
	}
	b.dpy = dpy
	defer b.fn.closeDisplay(dpy)

	root := b.fn.defaultRoot(dpy)
	win := b.fn.createSimpleWindow(dpy, root, 0, 0, 1, 1, 0, 0, 0)
	if win == 0 {
		ready <- errors.New("could not create X11 clipboard window")
		return
	}
	b.win = win
	defer b.fn.destroyWindow(dpy, win)

	b.fn.selectInput(dpy, win, xPropertyChangeMsk)
	b.atomClipboard = b.intern("CLIPBOARD")
	b.atomTargets = b.intern("TARGETS")
	b.atomTimestamp = b.intern("TIMESTAMP")
	b.atomAtom = b.intern("ATOM")
	b.atomINCR = b.intern("INCR")
	b.atomProp = b.intern("CLIPSYNC_SELECTION")
	b.atomUTF8String = b.intern("UTF8_STRING")
	b.atomTextPlainU8 = b.intern("text/plain;charset=utf-8")
	b.atomTextPlain = b.intern("text/plain")
	b.atomString = b.intern("STRING")
	b.atomPasswordHint = b.intern("x-kde-passwordManagerHint")
	b.atomPasswordMIME = b.intern("text/x-kde-passwordManagerHint")

	maxUnits := b.fn.maxRequestSize(dpy)
	if b.fn.extendedMaxRequestSize != nil {
		if ext := b.fn.extendedMaxRequestSize(dpy); ext > maxUnits {
			maxUnits = ext
		}
	}
	// Reserve headroom for X11 ChangeProperty request headers.
	b.maxWriteBytes = max(int(maxUnits*4)-4096, 0)

	if b.fn.fixesQueryExtension != nil && b.fn.fixesSelectSelectionInpt != nil {
		var evBase, errBase int32
		if b.fn.fixesQueryExtension(dpy, &evBase, &errBase) != 0 {
			b.xfixesOK = true
			b.xfixesEvBase = evBase
			b.fn.fixesSelectSelectionInpt(dpy, win, b.atomClipboard, xFixesSetSelectionOwnerNotifyMask)
		}
	}
	b.fn.flush(dpy)
	ready <- nil

	xfd := b.fn.connectionNumber(dpy)
	wfd := int32(b.wakeR.Fd())
	fds := []unix.PollFd{
		{Fd: xfd, Events: unix.POLLIN},
		{Fd: wfd, Events: unix.POLLIN},
	}

	for {
		b.drainEvents()
		b.fn.flush(dpy)

		if b.drainOps() {
			return
		}
		b.fn.flush(dpy)

		if b.fn.pending(dpy) > 0 {
			continue
		}

		_, err := unix.Poll(fds, -1)
		if err != nil {
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			return
		}
		if fds[1].Revents&unix.POLLIN != 0 {
			var scratch [64]byte
			_, _ = b.wakeR.Read(scratch[:])
		}
		if fds[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
			return
		}
	}
}

func (b *x11Pasteboard) drainEvents() {
	for b.fn.pending(b.dpy) > 0 {
		var ev xEvent
		b.fn.nextEvent(b.dpy, unsafe.Pointer(&ev))
		b.handleEvent(&ev)
	}
}

func (b *x11Pasteboard) drainOps() (stop bool) {
	for {
		select {
		case op := <-b.ops:
			switch op.kind {
			case x11OpClose:
				op.reply <- x11Reply{}
				return true
			case x11OpRead:
				text, err := b.readSelection()
				op.reply <- x11Reply{text: text, err: err}
			case x11OpWrite:
				count, err := b.writeSelection(op.text)
				op.reply <- x11Reply{count: count, err: err}
			case x11OpPollCount:
				b.pollWithoutFixes()
				op.reply <- x11Reply{count: b.changes.Load()}
			}
		default:
			return false
		}
	}
}

func (b *x11Pasteboard) handleEvent(ev *xEvent) {
	typ := *(*int32)(unsafe.Pointer(ev))
	switch {
	case b.xfixesOK && typ == b.xfixesEvBase+xFixesSelectionNotify:
		fev := (*xFixesSelectionNotifyEvent)(unsafe.Pointer(ev))
		if fev.selection == b.atomClipboard {
			if fev.owner == b.win {
				b.ownTimestamp = fev.selectionTimestamp
			} else {
				b.changes.Add(1)
			}
		}
	case typ == xSelectionRequest:
		b.handleSelectionRequest((*xSelectionRequestEvent)(unsafe.Pointer(ev)))
	case typ == xSelectionClear:
		cev := (*xSelectionClearEvent)(unsafe.Pointer(ev))
		if cev.selection == b.atomClipboard {
			b.ownSelection = false
			b.ownText = ""
		}
	}
}

func (b *x11Pasteboard) handleSelectionRequest(req *xSelectionRequestEvent) {
	notify := xSelectionEvent{
		typ:       xSelectionNotify,
		display:   req.display,
		requestor: req.requestor,
		selection: req.selection,
		target:    req.target,
		property:  0,
		time:      req.time,
	}

	if b.ownSelection && req.selection == b.atomClipboard {
		prop := req.property
		if prop == 0 {
			prop = req.target
		}
		switch req.target {
		case b.atomTargets:
			targets := [...]uint64{
				b.atomTargets,
				b.atomTimestamp,
				b.atomUTF8String,
				b.atomTextPlainU8,
				b.atomTextPlain,
				b.atomString,
			}
			b.fn.changeProperty(b.dpy, req.requestor, prop, b.atomAtom, 32, xPropModeReplace, unsafe.Pointer(&targets[0]), int32(len(targets)))
			notify.property = prop
		case b.atomTimestamp:
			ts := b.ownTimestamp
			b.fn.changeProperty(b.dpy, req.requestor, prop, b.atomTimestamp, 32, xPropModeReplace, unsafe.Pointer(&ts), 1)
			notify.property = prop
		case b.atomUTF8String, b.atomTextPlainU8, b.atomTextPlain, b.atomString:
			data := []byte(b.ownText)
			if len(data) <= b.maxWriteBytes {
				var ptr unsafe.Pointer
				if len(data) > 0 {
					ptr = unsafe.Pointer(&data[0])
				}
				b.fn.changeProperty(b.dpy, req.requestor, prop, req.target, 8, xPropModeReplace, ptr, int32(len(data)))
				notify.property = prop
			}
		}
	}

	b.fn.sendEvent(b.dpy, req.requestor, 0, 0, unsafe.Pointer(&notify))
	b.fn.flush(b.dpy)
}

func (b *x11Pasteboard) writeSelection(text string) (uint64, error) {
	if len(text) > b.maxWriteBytes {
		return 0, fmt.Errorf("clip of %d bytes exceeds X11 request limit of %d bytes", len(text), b.maxWriteBytes)
	}
	b.ownText = text
	b.ownSelection = true
	b.ownTimestamp = xCurrentTime
	b.fn.setSelectionOwner(b.dpy, b.atomClipboard, b.win, xCurrentTime)
	b.fn.flush(b.dpy)
	if b.fn.getSelectionOwner(b.dpy, b.atomClipboard) != b.win {
		b.ownSelection = false
		b.ownText = ""
		return 0, errors.New("could not claim X11 CLIPBOARD ownership")
	}
	return b.changes.Add(1), nil
}

func (b *x11Pasteboard) readSelection() (string, error) {
	if b.ownSelection {
		return b.ownText, nil
	}
	if b.fn.getSelectionOwner(b.dpy, b.atomClipboard) == 0 {
		return "", nil
	}

	target := b.atomUTF8String
	targetMIME := "UTF8_STRING"

	// Inspect TARGETS first so password-manager copies are skipped and we
	// request a format the owner actually provides.
	if atoms, ok := b.readTargetAtoms(); ok {
		if slices.Contains(atoms, b.atomPasswordHint) || slices.Contains(atoms, b.atomPasswordMIME) {
			return "", nil
		}
		target, targetMIME = b.pickTextTarget(atoms)
		if target == 0 {
			return "", nil
		}
	}

	data, err := b.readSelectionBytes(target)
	if err != nil {
		return "", err
	}
	return decodeLinuxText(targetMIME, data), nil
}

func (b *x11Pasteboard) pickTextTarget(atoms []uint64) (uint64, string) {
	for _, candidate := range []struct {
		atom uint64
		mime string
	}{
		{b.atomUTF8String, "UTF8_STRING"},
		{b.atomTextPlainU8, "text/plain;charset=utf-8"},
		{b.atomTextPlain, "text/plain"},
		{b.atomString, "STRING"},
	} {
		if slices.Contains(atoms, candidate.atom) {
			return candidate.atom, candidate.mime
		}
	}
	return 0, ""
}

func (b *x11Pasteboard) readTargetAtoms() ([]uint64, bool) {
	b.fn.deleteProperty(b.dpy, b.win, b.atomProp)
	b.fn.convertSelection(b.dpy, b.atomClipboard, b.atomTargets, b.atomProp, b.win, xCurrentTime)
	b.fn.flush(b.dpy)

	sev, ok := b.waitSelectionNotify(b.atomTargets, time.Now().Add(x11IOTimeout))
	if !ok || sev.property == 0 {
		return nil, false
	}

	var actualType uint64
	var actualFormat int32
	var nitems, bytesAfter uint64
	var prop unsafe.Pointer
	b.fn.getWindowProperty(b.dpy, b.win, b.atomProp, 0, 1024, 1, xAnyPropertyType, &actualType, &actualFormat, &nitems, &bytesAfter, &prop)
	if prop == nil {
		return nil, false
	}
	defer b.fn.free(prop)
	if actualFormat != 32 || nitems == 0 {
		return nil, false
	}
	// On 64-bit Linux Xlib, format 32 properties are returned as unsigned long (uint64).
	src := unsafe.Slice((*uint64)(prop), int(nitems))
	atoms := make([]uint64, len(src))
	copy(atoms, src)
	return atoms, true
}

func (b *x11Pasteboard) readSelectionBytes(target uint64) ([]byte, error) {
	deadline := time.Now().Add(x11IOTimeout)
	b.fn.deleteProperty(b.dpy, b.win, b.atomProp)
	b.fn.convertSelection(b.dpy, b.atomClipboard, target, b.atomProp, b.win, xCurrentTime)
	b.fn.flush(b.dpy)

	sev, ok := b.waitSelectionNotify(target, deadline)
	if !ok {
		return nil, errors.New("timed out waiting for X11 selection owner")
	}
	if sev.property == 0 {
		return nil, nil
	}

	const maxRead = protocol.MaxText + 1
	var actualType uint64
	var actualFormat int32
	var nitems, bytesAfter uint64
	var prop unsafe.Pointer
	b.fn.getWindowProperty(b.dpy, b.win, b.atomProp, 0, int64((maxRead+3)/4), 1, xAnyPropertyType, &actualType, &actualFormat, &nitems, &bytesAfter, &prop)
	if actualType == b.atomINCR {
		if prop != nil {
			b.fn.free(prop)
		}
		return b.readINCR(maxRead, deadline)
	}
	if prop == nil {
		return nil, nil
	}
	defer b.fn.free(prop)
	if actualFormat != 8 || nitems == 0 {
		return nil, nil
	}
	n := min(int(nitems), maxRead)
	out := make([]byte, n)
	copy(out, unsafe.Slice((*byte)(prop), n))
	return out, nil
}

// readINCR collects chunks of an X11 INCR selection transfer until the owner
// writes an empty property, capping retained data at maxRead bytes.
func (b *x11Pasteboard) readINCR(maxRead int, deadline time.Time) ([]byte, error) {
	var out []byte
	for {
		if !b.waitPropertyNewValue(deadline) {
			return nil, errors.New("timed out during X11 INCR transfer")
		}
		var actualType uint64
		var actualFormat int32
		var nitems, bytesAfter uint64
		var prop unsafe.Pointer
		b.fn.getWindowProperty(b.dpy, b.win, b.atomProp, 0, int64((maxRead+3)/4), 1, xAnyPropertyType, &actualType, &actualFormat, &nitems, &bytesAfter, &prop)
		if prop != nil {
			if actualFormat == 8 && nitems > 0 && len(out) < maxRead {
				take := min(int(nitems), maxRead-len(out))
				out = append(out, unsafe.Slice((*byte)(prop), take)...)
			}
			b.fn.free(prop)
		}
		b.fn.flush(b.dpy)
		if nitems == 0 {
			return out, nil
		}
	}
}

func (b *x11Pasteboard) waitSelectionNotify(target uint64, deadline time.Time) (xSelectionEvent, bool) {
	for {
		ev, ok := b.nextEventUntil(deadline)
		if !ok {
			return xSelectionEvent{}, false
		}
		if *(*int32)(unsafe.Pointer(&ev)) == xSelectionNotify {
			sev := *(*xSelectionEvent)(unsafe.Pointer(&ev))
			if sev.selection == b.atomClipboard && sev.target == target {
				return sev, true
			}
		}
		b.handleEvent(&ev)
	}
}

func (b *x11Pasteboard) waitPropertyNewValue(deadline time.Time) bool {
	for {
		ev, ok := b.nextEventUntil(deadline)
		if !ok {
			return false
		}
		if *(*int32)(unsafe.Pointer(&ev)) == xPropertyNotify {
			pev := (*xPropertyEvent)(unsafe.Pointer(&ev))
			if pev.window == b.win && pev.atom == b.atomProp && pev.state == xPropertyNewValue {
				return true
			}
		}
		b.handleEvent(&ev)
	}
}

func (b *x11Pasteboard) nextEventUntil(deadline time.Time) (xEvent, bool) {
	fds := []unix.PollFd{{Fd: b.fn.connectionNumber(b.dpy), Events: unix.POLLIN}}
	for {
		if b.fn.pending(b.dpy) > 0 {
			var ev xEvent
			b.fn.nextEvent(b.dpy, unsafe.Pointer(&ev))
			return ev, true
		}
		rem := time.Until(deadline)
		if rem <= 0 {
			return xEvent{}, false
		}
		ms := int(rem.Milliseconds())
		if ms <= 0 {
			ms = 1
		}
		n, err := unix.Poll(fds, ms)
		if err != nil {
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			return xEvent{}, false
		}
		if n == 0 {
			return xEvent{}, false
		}
		if fds[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
			return xEvent{}, false
		}
	}
}

// pollWithoutFixes detects clipboard changes when libXfixes is unavailable by
// watching the CLIPBOARD owner window and its TIMESTAMP atom.
func (b *x11Pasteboard) pollWithoutFixes() {
	if b.ownSelection {
		return
	}
	owner := b.fn.getSelectionOwner(b.dpy, b.atomClipboard)
	var stamp uint64
	if owner != 0 {
		b.fn.deleteProperty(b.dpy, b.win, b.atomProp)
		b.fn.convertSelection(b.dpy, b.atomClipboard, b.atomTimestamp, b.atomProp, b.win, xCurrentTime)
		b.fn.flush(b.dpy)
		if sev, ok := b.waitSelectionNotify(b.atomTimestamp, time.Now().Add(200*time.Millisecond)); ok && sev.property != 0 {
			var actualType uint64
			var actualFormat int32
			var nitems, bytesAfter uint64
			var prop unsafe.Pointer
			b.fn.getWindowProperty(b.dpy, b.win, b.atomProp, 0, 1, 1, xAnyPropertyType, &actualType, &actualFormat, &nitems, &bytesAfter, &prop)
			if prop != nil {
				if actualFormat == 32 && nitems > 0 {
					stamp = *(*uint64)(prop)
				}
				b.fn.free(prop)
			}
		}
	}
	if owner != b.lastOwner || stamp != b.lastStamp {
		b.lastOwner, b.lastStamp = owner, stamp
		b.changes.Add(1)
	}
}

func (b *x11Pasteboard) sendOp(op x11Op) (x11Reply, error) {
	op.reply = make(chan x11Reply, 1)
	select {
	case b.ops <- op:
	case <-b.done:
		return x11Reply{}, errors.New("x11 clipboard closed")
	}
	_, _ = b.wakeW.Write([]byte{1})
	select {
	case res := <-op.reply:
		return res, res.err
	case <-b.done:
		return x11Reply{}, errors.New("x11 clipboard closed")
	}
}

func (b *x11Pasteboard) ChangeCount() uint64 {
	if b.xfixesOK {
		return b.changes.Load()
	}
	res, err := b.sendOp(x11Op{kind: x11OpPollCount})
	if err != nil {
		return b.changes.Load()
	}
	return res.count
}

func (b *x11Pasteboard) Read() (string, error) {
	res, err := b.sendOp(x11Op{kind: x11OpRead})
	return res.text, err
}

func (b *x11Pasteboard) Write(text string) (uint64, error) {
	res, err := b.sendOp(x11Op{kind: x11OpWrite, text: text})
	return res.count, err
}

func (b *x11Pasteboard) Close() error {
	b.closeOnce.Do(func() {
		_, _ = b.sendOp(x11Op{kind: x11OpClose})
		<-b.done
		_ = b.wakeR.Close()
		_ = b.wakeW.Close()
	})
	return nil
}
