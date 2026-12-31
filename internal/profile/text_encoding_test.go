package profile

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestEditKeepsGB18030(t *testing.T) {
	text := "[GLOBAL]\r\niConnectionType = 1\r\nDescription = 旧值\r\nGatewayAddress = vpn.example.org\r\nGatewayPort = 443\r\n; 厂商说明\r\n"
	encoded, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "研发.ini")
	if err = os.WriteFile(path, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	if p := Read(path); p.Problem != "" || p.Description != "旧值" {
		t.Fatal(p)
	}
	editor, err := Edit(path)
	if err != nil {
		t.Fatal(err)
	}
	editor.Description = "研发网关"
	if err = editor.Save(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	want, _ := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(strings.Replace(text, "旧值", "研发网关", 1)))
	if saved, err := os.ReadFile(path); err != nil || !bytes.Equal(saved, want) {
		t.Fatalf("%q %v", saved, err)
	}
}
