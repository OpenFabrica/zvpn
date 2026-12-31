package network

import (
	"bytes"
	"errors"
	"io"
	"math"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	var stream bytes.Buffer
	for _, size := range []int{0, 1, 1400, math.MaxUint16} {
		if err := WriteFrame(&stream, bytes.Repeat([]byte{7}, size)); err != nil {
			t.Fatal(err)
		}
	}
	for _, size := range []int{0, 1, 1400, math.MaxUint16} {
		if payload, err := ReadFrame(&stream); err != nil || !bytes.Equal(payload, bytes.Repeat([]byte{7}, size)) {
			t.Fatal(size, len(payload), err)
		}
	}
	if WriteFrame(&stream, make([]byte, math.MaxUint16+1)) == nil {
		t.Fatal("oversized frame accepted")
	}
	if _, err := ReadFrame(bytes.NewReader([]byte{0, 5, 1})); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("truncated frame accepted", err)
	}
}
