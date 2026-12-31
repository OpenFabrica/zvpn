package wire

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestLegacyFrameBoundary(t *testing.T) {
	golden, _ := hex.DecodeString("fefcefbec192a4d6123456780002000401020304")
	r := bytes.NewReader(append(bytes.Clone(golden), 0x99))
	f, err := ReadLegacy(oneByte{r})
	if err != nil || f.Session != 0x12345678 || f.Command != LegacyIP || !bytes.Equal(f.Payload, []byte{1, 2, 3, 4}) || r.Len() != 1 {
		t.Fatal("legacy frame boundary", err)
	}
	var out bytes.Buffer
	if err = WriteLegacy(&out, f.Session, f.Command, f.Payload); err != nil || !bytes.Equal(out.Bytes(), golden) {
		t.Fatal("legacy encoding", err)
	}
	for i := range len(golden) {
		if _, err = ReadLegacy(bytes.NewReader(golden[:i])); err == nil {
			t.Fatal("short frame accepted", i)
		}
	}
	golden[0] = 0
	if _, err = ReadLegacy(bytes.NewReader(golden)); err == nil {
		t.Fatal("unknown packet accepted")
	}
	if err = WriteLegacy(&out, 1, LegacyIP, make([]byte, 65536)); err == nil {
		t.Fatal("oversize payload accepted")
	}
}
