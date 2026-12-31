package wire

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

// The older protocol uses a 16-byte header on the network extension
// channel. Command numbers are a different namespace from v1.
const (
	LegacyIP        uint16 = 2
	LegacyVIP       uint16 = 3
	LegacyQuit      uint16 = 4
	LegacyDHCP      uint16 = 5
	LegacyACL       uint16 = 6
	LegacyAlive     uint16 = 7
	LegacyRevoked   uint16 = 8
	LegacyNoAddress uint16 = 9
)

var legacyMagic = [8]byte{0xfe, 0xfc, 0xef, 0xbe, 0xc1, 0x92, 0xa4, 0xd6}

type LegacyFrame struct {
	Session uint32
	Command uint16
	Payload []byte
}

func ReadLegacy(r io.Reader) (LegacyFrame, error) {
	var h [16]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return LegacyFrame{}, err
	}
	if !bytes.Equal(h[:8], legacyMagic[:]) {
		return LegacyFrame{}, errors.New("unexpected network extension header")
	}
	f := LegacyFrame{Session: binary.BigEndian.Uint32(h[8:]), Command: binary.BigEndian.Uint16(h[12:]), Payload: make([]byte, binary.BigEndian.Uint16(h[14:]))}
	_, err := io.ReadFull(r, f.Payload)
	return f, err
}

func WriteLegacy(w io.Writer, session uint32, command uint16, payload []byte) error {
	if len(payload) > MaxPayload {
		return errors.New("network extension frame too large")
	}
	b := make([]byte, 16+len(payload))
	defer clear(b)
	copy(b, legacyMagic[:])
	binary.BigEndian.PutUint32(b[8:], session)
	binary.BigEndian.PutUint16(b[12:], command)
	binary.BigEndian.PutUint16(b[14:], uint16(len(payload)))
	copy(b[16:], payload)
	return WriteAll(w, b)
}
