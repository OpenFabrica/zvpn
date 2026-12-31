package network

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
)

type SetupResult struct{ InterfaceName, Problem string }

func WriteFrame(w io.Writer, payload []byte) error {
	if len(payload) > math.MaxUint16 {
		return errors.New("frame too large")
	}
	frame := binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(payload)), uint16(len(payload)))
	_, err := w.Write(append(frame, payload...))
	return err
}

func ReadFrame(r io.Reader) ([]byte, error) {
	var size [2]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return nil, err
	}
	payload := make([]byte, binary.BigEndian.Uint16(size[:]))
	_, err := io.ReadFull(r, payload)
	return payload, err
}
