//go:build linux && !android

package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/iyazerski/clipsync/internal/protocol"
)

const (
	wlDisplayID = 1

	// wl_display opcodes
	wlDisplayReqSync        = 0
	wlDisplayReqGetRegistry = 1
	wlDisplayEvError        = 0
	wlDisplayEvDeleteID     = 1

	// wl_registry opcodes
	wlRegistryReqBind   = 0
	wlRegistryEvGlobal  = 0
	wlRegistryEvRemoved = 1

	// wl_callback opcodes
	wlCallbackEvDone = 0

	// ext_data_control_manager_v1 and zwlr_data_control_manager_v1 share identical opcodes.
	wlDataMgrReqCreateSource = 0
	wlDataMgrReqGetDevice    = 1
	wlDataMgrReqDestroy      = 2

	// ext_data_control_device_v1 and zwlr_data_control_device_v1 share identical opcodes.
	wlDataDevReqSetSelection = 0
	wlDataDevReqDestroy      = 1
	wlDataDevEvDataOffer     = 0
	wlDataDevEvSelection     = 1
	wlDataDevEvFinished      = 2
	wlDataDevEvPrimary       = 3

	// ext_data_control_source_v1 and zwlr_data_control_source_v1 share identical opcodes.
	wlDataSrcReqOffer   = 0
	wlDataSrcReqDestroy = 1
	wlDataSrcEvSend     = 0
	wlDataSrcEvCancel   = 1

	// ext_data_control_offer_v1 and zwlr_data_control_offer_v1 share identical opcodes.
	wlDataOfferReqReceive = 0
	wlDataOfferReqDestroy = 1
	wlDataOfferEvOffer    = 0

	wlExtDataControlManager = "ext_data_control_manager_v1"
	wlWlrDataControlManager = "zwlr_data_control_manager_v1"

	wlIOTimeout = 2 * time.Second
)

type waylandGlobal struct {
	name    uint32
	version uint32
}

type waylandPasteboard struct {
	conn *net.UnixConn

	// writeMu serializes writes to conn. Lock order is always mu -> writeMu.
	writeMu sync.Mutex

	mu             sync.Mutex
	closed         bool
	closeErr       error
	nextID         uint32
	freeIDs        []uint32
	managerID      uint32
	deviceID       uint32
	callbacks      map[uint32]chan struct{}
	pendingOffers  map[uint32][]string
	selectionOffer uint32
	selectionMimes []string
	sources        map[uint32]string
	ownSource      uint32
	ownText        string

	changes atomic.Uint64
	done    chan struct{}
	sendWG  sync.WaitGroup
}

func newWaylandPasteboard(socketPath string) (*waylandPasteboard, error) {
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: socketPath, Net: "unix"})
	if err != nil {
		return nil, err
	}

	b := &waylandPasteboard{
		conn:          conn,
		nextID:        2, // 1 is wl_display
		callbacks:     make(map[uint32]chan struct{}),
		pendingOffers: make(map[uint32][]string),
		sources:       make(map[uint32]string),
		done:          make(chan struct{}),
	}

	reader := &wlReader{conn: conn}
	if err := b.handshake(reader); err != nil {
		reader.closeFDs()
		conn.Close()
		return nil, err
	}

	go b.readLoop(reader)
	return b, nil
}

func (b *waylandPasteboard) handshake(reader *wlReader) error {
	if err := b.conn.SetDeadline(time.Now().Add(wlIOTimeout)); err != nil {
		return err
	}
	defer b.conn.SetDeadline(time.Time{})

	regID := b.allocIDLocked()
	syncID := b.allocIDLocked()

	var batch []byte
	batch = append(batch, wlMarshal(wlDisplayID, wlDisplayReqGetRegistry, wlUint32(regID))...)
	batch = append(batch, wlMarshal(wlDisplayID, wlDisplayReqSync, wlUint32(syncID))...)
	if err := b.sendRaw(batch, nil); err != nil {
		return err
	}

	var seat, extMgr, wlrMgr *waylandGlobal

	for {
		msg, err := reader.next()
		if err != nil {
			return fmt.Errorf("reading Wayland globals: %w", err)
		}
		if msg.objID == wlDisplayID && msg.opcode == wlDisplayEvError {
			return parseWLError(msg.payload)
		}
		if msg.objID == wlDisplayID && msg.opcode == wlDisplayEvDeleteID {
			if id, ok := wlReadUint32(msg.payload, 0); ok {
				b.freeIDLocked(id)
			}
			continue
		}
		if msg.objID == regID && msg.opcode == wlRegistryEvGlobal {
			name, iface, ver, ok := parseWLGlobal(msg.payload)
			if !ok {
				continue
			}
			switch iface {
			case "wl_seat":
				if seat == nil {
					seat = &waylandGlobal{name: name, version: ver}
				}
			case wlExtDataControlManager:
				extMgr = &waylandGlobal{name: name, version: ver}
			case wlWlrDataControlManager:
				wlrMgr = &waylandGlobal{name: name, version: ver}
			}
			continue
		}
		if msg.objID == syncID && msg.opcode == wlCallbackEvDone {
			break
		}
	}

	var mgr *waylandGlobal
	var mgrIface string
	switch {
	case extMgr != nil:
		mgr, mgrIface = extMgr, wlExtDataControlManager
	case wlrMgr != nil:
		mgr, mgrIface = wlrMgr, wlWlrDataControlManager
	default:
		return errors.New("compositor does not support ext-data-control-v1 or zwlr-data-control-v1")
	}
	if seat == nil {
		return errors.New("compositor advertised no wl_seat")
	}

	seatID := b.allocIDLocked()
	b.managerID = b.allocIDLocked()
	b.deviceID = b.allocIDLocked()
	initSyncID := b.allocIDLocked()

	batch = batch[:0]
	batch = append(batch, wlMarshalBind(regID, seat.name, "wl_seat", 1, seatID)...)
	batch = append(batch, wlMarshalBind(regID, mgr.name, mgrIface, 1, b.managerID)...)
	var devPayload []byte
	devPayload = binary.LittleEndian.AppendUint32(devPayload, b.deviceID)
	devPayload = binary.LittleEndian.AppendUint32(devPayload, seatID)
	batch = append(batch, wlMarshal(b.managerID, wlDataMgrReqGetDevice, devPayload)...)
	batch = append(batch, wlMarshal(wlDisplayID, wlDisplayReqSync, wlUint32(initSyncID))...)
	if err := b.sendRaw(batch, nil); err != nil {
		return err
	}

	// Wait for the initial selection offer to arrive before returning.
	for {
		msg, err := reader.next()
		if err != nil {
			return fmt.Errorf("initializing Wayland data device: %w", err)
		}
		if msg.objID == initSyncID && msg.opcode == wlCallbackEvDone {
			break
		}
		if err := b.handleEvent(msg, reader); err != nil {
			return err
		}
	}
	return nil
}

func (b *waylandPasteboard) readLoop(reader *wlReader) {
	defer close(b.done)
	defer reader.closeFDs()

	for {
		msg, err := reader.next()
		if err != nil {
			b.fail(err)
			return
		}
		if err := b.handleEvent(msg, reader); err != nil {
			b.fail(err)
			return
		}
	}
}

func (b *waylandPasteboard) handleEvent(msg wlMessage, reader *wlReader) error {
	switch msg.objID {
	case wlDisplayID:
		switch msg.opcode {
		case wlDisplayEvError:
			return parseWLError(msg.payload)
		case wlDisplayEvDeleteID:
			if id, ok := wlReadUint32(msg.payload, 0); ok {
				b.mu.Lock()
				b.freeIDLocked(id)
				b.mu.Unlock()
			}
		}
		return nil

	case b.deviceID:
		switch msg.opcode {
		case wlDataDevEvDataOffer:
			if offerID, ok := wlReadUint32(msg.payload, 0); ok {
				b.mu.Lock()
				b.pendingOffers[offerID] = nil
				b.mu.Unlock()
			}
		case wlDataDevEvSelection:
			offerID, ok := wlReadUint32(msg.payload, 0)
			if !ok {
				return nil
			}
			b.mu.Lock()
			if b.selectionOffer != 0 {
				_ = b.sendRaw(wlMarshal(b.selectionOffer, wlDataOfferReqDestroy, nil), nil)
			}
			if offerID != 0 {
				b.selectionOffer = offerID
				b.selectionMimes = b.pendingOffers[offerID]
				delete(b.pendingOffers, offerID)
			} else {
				b.selectionOffer = 0
				b.selectionMimes = nil
			}
			b.mu.Unlock()
			b.changes.Add(1)
		case wlDataDevEvPrimary:
			offerID, ok := wlReadUint32(msg.payload, 0)
			if !ok || offerID == 0 {
				return nil
			}
			b.mu.Lock()
			delete(b.pendingOffers, offerID)
			_ = b.sendRaw(wlMarshal(offerID, wlDataOfferReqDestroy, nil), nil)
			b.mu.Unlock()
		case wlDataDevEvFinished:
			return errors.New("Wayland data device finished")
		}
		return nil
	}

	// Check callback, pending offer, or active source.
	b.mu.Lock()
	if ch, ok := b.callbacks[msg.objID]; ok && msg.opcode == wlCallbackEvDone {
		delete(b.callbacks, msg.objID)
		b.mu.Unlock()
		close(ch)
		return nil
	}
	if _, ok := b.pendingOffers[msg.objID]; ok && msg.opcode == wlDataOfferEvOffer {
		if mime, _, ok := wlReadString(msg.payload, 0); ok {
			b.pendingOffers[msg.objID] = append(b.pendingOffers[msg.objID], mime)
		}
		b.mu.Unlock()
		return nil
	}
	if text, ok := b.sources[msg.objID]; ok {
		switch msg.opcode {
		case wlDataSrcEvSend:
			b.mu.Unlock()
			fd, hasFD := reader.popFD()
			if !hasFD {
				return errors.New("missing file descriptor for Wayland data_source.send")
			}
			b.sendWG.Go(func() { writeToWaylandFD(fd, text) })
			return nil
		case wlDataSrcEvCancel:
			delete(b.sources, msg.objID)
			if b.ownSource == msg.objID {
				b.ownSource = 0
				b.ownText = ""
			}
			_ = b.sendRaw(wlMarshal(msg.objID, wlDataSrcReqDestroy, nil), nil)
			b.mu.Unlock()
			return nil
		}
	}
	b.mu.Unlock()
	return nil
}

func writeToWaylandFD(fd int, text string) {
	if err := unix.SetNonblock(fd, true); err != nil {
		_ = syscall.Close(fd)
		return
	}
	f := os.NewFile(uintptr(fd), "wl-send")
	defer f.Close()
	_ = f.SetWriteDeadline(time.Now().Add(wlIOTimeout))
	_, _ = io.WriteString(f, text)
}

func (b *waylandPasteboard) ChangeCount() uint64 {
	return b.changes.Load()
}

func (b *waylandPasteboard) Read() (string, error) {
	b.mu.Lock()
	if b.closed {
		err := b.closeErr
		b.mu.Unlock()
		return "", fmt.Errorf("wayland clipboard closed: %w", err)
	}
	if b.ownSource != 0 {
		text := b.ownText
		b.mu.Unlock()
		return text, nil
	}
	if b.selectionOffer == 0 {
		b.mu.Unlock()
		return "", nil
	}
	if hasConcealedMIME(b.selectionMimes) {
		b.mu.Unlock()
		return "", nil
	}
	mime := preferredTextMIME(b.selectionMimes)
	if mime == "" {
		b.mu.Unlock()
		return "", nil
	}

	r, wfd, err := newReceivePipe()
	if err != nil {
		b.mu.Unlock()
		return "", err
	}

	// Send offer.receive while holding b.mu so selectionOffer cannot be destroyed first.
	msg := wlMarshal(b.selectionOffer, wlDataOfferReqReceive, wlAppendString(nil, mime))
	sendErr := b.sendRaw(msg, []int{wfd})
	_ = syscall.Close(wfd)
	b.mu.Unlock()

	defer r.Close()
	if sendErr != nil {
		return "", sendErr
	}

	_ = r.SetReadDeadline(time.Now().Add(wlIOTimeout))
	data, err := io.ReadAll(io.LimitReader(r, protocol.MaxText+1))
	if err != nil {
		return "", fmt.Errorf("reading Wayland clipboard: %w", err)
	}
	return decodeLinuxText(mime, data), nil
}

func (b *waylandPasteboard) Write(text string) (uint64, error) {
	b.mu.Lock()
	if b.closed {
		err := b.closeErr
		b.mu.Unlock()
		return 0, fmt.Errorf("wayland clipboard closed: %w", err)
	}

	sourceID := b.allocIDLocked()
	cbID := b.allocIDLocked()
	cbDone := make(chan struct{})
	b.sources[sourceID] = text
	b.ownSource = sourceID
	b.ownText = text
	b.callbacks[cbID] = cbDone

	var batch []byte
	batch = append(batch, wlMarshal(b.managerID, wlDataMgrReqCreateSource, wlUint32(sourceID))...)
	for _, mime := range linuxTextMIMEs {
		batch = append(batch, wlMarshal(sourceID, wlDataSrcReqOffer, wlAppendString(nil, mime))...)
	}
	batch = append(batch, wlMarshal(b.deviceID, wlDataDevReqSetSelection, wlUint32(sourceID))...)
	batch = append(batch, wlMarshal(wlDisplayID, wlDisplayReqSync, wlUint32(cbID))...)
	err := b.sendRaw(batch, nil)
	b.mu.Unlock()
	if err != nil {
		b.mu.Lock()
		delete(b.sources, sourceID)
		delete(b.callbacks, cbID)
		if b.ownSource == sourceID {
			b.ownSource = 0
			b.ownText = ""
		}
		b.mu.Unlock()
		return 0, err
	}

	timer := time.NewTimer(wlIOTimeout)
	defer timer.Stop()
	select {
	case <-cbDone:
		b.mu.Lock()
		closed, closeErr := b.closed, b.closeErr
		b.mu.Unlock()
		if closed {
			return 0, fmt.Errorf("wayland clipboard closed: %w", closeErr)
		}
		return b.ChangeCount(), nil
	case <-b.done:
		return 0, errors.New("wayland clipboard connection closed")
	case <-timer.C:
		return 0, errors.New("timed out writing Wayland clipboard")
	}
}

func (b *waylandPasteboard) Close() error {
	b.fail(errors.New("closed"))
	<-b.done
	b.sendWG.Wait()
	return nil
}

func (b *waylandPasteboard) fail(err error) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	b.closeErr = err
	for id, ch := range b.callbacks {
		delete(b.callbacks, id)
		close(ch)
	}
	b.mu.Unlock()
	_ = b.conn.Close()
}

func (b *waylandPasteboard) allocIDLocked() uint32 {
	if n := len(b.freeIDs); n > 0 {
		id := b.freeIDs[n-1]
		b.freeIDs = b.freeIDs[:n-1]
		return id
	}
	id := b.nextID
	b.nextID++
	return id
}

func (b *waylandPasteboard) freeIDLocked(id uint32) {
	b.freeIDs = append(b.freeIDs, id)
}

func (b *waylandPasteboard) sendRaw(data []byte, fds []int) error {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()

	var oob []byte
	if len(fds) > 0 {
		oob = syscall.UnixRights(fds...)
	}
	for len(data) > 0 {
		n, _, err := b.conn.WriteMsgUnix(data, oob, nil)
		if err != nil {
			return err
		}
		data = data[n:]
		oob = nil
	}
	return nil
}

// newReceivePipe opens a pipe whose read end is non-blocking (so Go's netpoller
// enforces ReadDeadline) and whose write end is a plain CLOEXEC fd for the
// foreign Wayland client.
func newReceivePipe() (*os.File, int, error) {
	var fds [2]int
	if err := unix.Pipe2(fds[:], unix.O_CLOEXEC); err != nil {
		return nil, -1, err
	}
	if err := unix.SetNonblock(fds[0], true); err != nil {
		_ = syscall.Close(fds[0])
		_ = syscall.Close(fds[1])
		return nil, -1, err
	}
	return os.NewFile(uintptr(fds[0]), "wl-recv"), fds[1], nil
}

type wlMessage struct {
	objID   uint32
	opcode  uint16
	payload []byte
}

type wlReader struct {
	conn *net.UnixConn
	buf  []byte
	fds  []int
}

func (r *wlReader) next() (wlMessage, error) {
	var tmp [4096]byte
	var oob [256]byte

	for {
		if len(r.buf) >= 8 {
			objID := binary.LittleEndian.Uint32(r.buf[0:4])
			word := binary.LittleEndian.Uint32(r.buf[4:8])
			size := int(word >> 16)
			opcode := uint16(word & 0xffff)
			if size < 8 || size%4 != 0 {
				return wlMessage{}, fmt.Errorf("invalid Wayland message size %d", size)
			}
			if len(r.buf) >= size {
				payload := make([]byte, size-8)
				copy(payload, r.buf[8:size])
				r.buf = append(r.buf[:0], r.buf[size:]...)
				return wlMessage{objID: objID, opcode: opcode, payload: payload}, nil
			}
		}

		n, oobn, _, _, err := r.conn.ReadMsgUnix(tmp[:], oob[:])
		if oobn > 0 {
			scms, parseErr := syscall.ParseSocketControlMessage(oob[:oobn])
			if parseErr == nil {
				for i := range scms {
					if got, rightsErr := syscall.ParseUnixRights(&scms[i]); rightsErr == nil {
						r.fds = append(r.fds, got...)
					}
				}
			}
		}
		if n > 0 {
			r.buf = append(r.buf, tmp[:n]...)
		}
		if err != nil {
			return wlMessage{}, err
		}
		if n == 0 && oobn == 0 {
			return wlMessage{}, io.EOF
		}
	}
}

func (r *wlReader) popFD() (int, bool) {
	if len(r.fds) == 0 {
		return -1, false
	}
	fd := r.fds[0]
	r.fds = r.fds[1:]
	return fd, true
}

func (r *wlReader) closeFDs() {
	for _, fd := range r.fds {
		_ = syscall.Close(fd)
	}
	r.fds = nil
}

func wlMarshal(objID uint32, opcode uint16, payload []byte) []byte {
	size := 8 + len(payload)
	msg := make([]byte, size)
	binary.LittleEndian.PutUint32(msg[0:4], objID)
	binary.LittleEndian.PutUint32(msg[4:8], (uint32(size)<<16)|uint32(opcode))
	copy(msg[8:], payload)
	return msg
}

func wlMarshalBind(regID, name uint32, iface string, version, newID uint32) []byte {
	var p []byte
	p = binary.LittleEndian.AppendUint32(p, name)
	p = wlAppendString(p, iface)
	p = binary.LittleEndian.AppendUint32(p, version)
	p = binary.LittleEndian.AppendUint32(p, newID)
	return wlMarshal(regID, wlRegistryReqBind, p)
}

func wlUint32(v uint32) []byte {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	return b[:]
}

func wlAppendString(dst []byte, s string) []byte {
	n := len(s) + 1
	dst = binary.LittleEndian.AppendUint32(dst, uint32(n))
	dst = append(dst, s...)
	dst = append(dst, 0)
	for pad := (4 - (n % 4)) % 4; pad > 0; pad-- {
		dst = append(dst, 0)
	}
	return dst
}

func wlReadUint32(p []byte, off int) (uint32, bool) {
	if off+4 > len(p) {
		return 0, false
	}
	return binary.LittleEndian.Uint32(p[off : off+4]), true
}

func wlReadString(p []byte, off int) (string, int, bool) {
	n, ok := wlReadUint32(p, off)
	if !ok {
		return "", 0, false
	}
	off += 4
	if n == 0 {
		return "", off, true
	}
	padded := int((n + 3) &^ 3)
	if off+padded > len(p) {
		return "", 0, false
	}
	return string(p[off : off+int(n)-1]), off + padded, true
}

func parseWLGlobal(p []byte) (name uint32, iface string, ver uint32, ok bool) {
	name, ok = wlReadUint32(p, 0)
	if !ok {
		return 0, "", 0, false
	}
	iface, off, ok := wlReadString(p, 4)
	if !ok {
		return 0, "", 0, false
	}
	ver, ok = wlReadUint32(p, off)
	return name, iface, ver, ok
}

func parseWLError(p []byte) error {
	objID, _ := wlReadUint32(p, 0)
	code, _ := wlReadUint32(p, 4)
	msg, _, _ := wlReadString(p, 8)
	log.Printf("wayland protocol error on object %d (code %d): %s", objID, code, msg)
	return fmt.Errorf("wayland protocol error (object %d, code %d): %s", objID, code, msg)
}
