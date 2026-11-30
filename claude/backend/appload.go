package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// AppLoad frame: an 8-byte header packet (msg_type, length, little-endian on
// both rM2 and PC) followed by a separate contents packet. Contents are UTF-8
// strings; we always send JSON.
const (
	maxPacket            = 10485760
	msgSystemTerminate   = 0xFFFFFFFF
	msgSystemNewFrontend = 0xFFFFFFFE
	headerSize           = 8
)

type message struct {
	Type     uint32
	Contents string
}

type frontendConn struct {
	conn    net.Conn
	writeMu sync.Mutex
}

func dialFrontend(socketPath string) (*frontendConn, error) {
	conn, err := net.Dial("unixpacket", socketPath)
	if err != nil {
		return nil, fmt.Errorf("appload socket: %w", err)
	}
	return &frontendConn{conn: conn}, nil
}

func (f *frontendConn) read() (message, error) {
	header := make([]byte, headerSize)
	n, err := f.conn.Read(header)
	if err != nil {
		return message{}, err
	}
	if n != headerSize {
		return message{}, errors.New("appload: short header")
	}
	msg := message{Type: binary.LittleEndian.Uint32(header)}
	length := binary.LittleEndian.Uint32(header[4:])
	if length > maxPacket {
		return message{}, errors.New("appload: message too large")
	}
	if length == 0 {
		// AppLoad still sends the empty contents packet, and Go reports an
		// empty seqpacket read as io.EOF. A closed socket shows up at the next
		// header instead.
		if _, err := f.conn.Read(make([]byte, 1)); err != nil && err != io.EOF {
			return message{}, err
		}
		return msg, nil
	}
	body := make([]byte, length)
	n, err = f.conn.Read(body)
	if err != nil {
		return message{}, err
	}
	msg.Contents = string(body[:n])
	return msg, nil
}

// waitClosed reads and drops whatever still comes until AppLoad closes the
// socket (a read error, EOF included), or until limit passes. Nothing comes
// after the terminate message: AppLoad forgets the socket before closing it.
func (f *frontendConn) waitClosed(limit time.Duration) {
	_ = f.conn.SetReadDeadline(time.Now().Add(limit))
	buf := make([]byte, 512)
	for {
		if _, err := f.conn.Read(buf); err != nil {
			return
		}
	}
}

func (f *frontendConn) send(msgType uint32, contents string) error {
	if len(contents) > maxPacket {
		return errors.New("appload: message too large")
	}
	header := make([]byte, headerSize)
	binary.LittleEndian.PutUint32(header, msgType)
	binary.LittleEndian.PutUint32(header[4:], uint32(len(contents)))
	f.writeMu.Lock()
	defer f.writeMu.Unlock()
	if _, err := f.conn.Write(header); err != nil {
		return err
	}
	if len(contents) == 0 {
		return nil
	}
	_, err := f.conn.Write([]byte(contents))
	return err
}
