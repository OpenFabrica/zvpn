package profile

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func accessRules(t *testing.T, path string) string {
	t.Helper()
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return descriptor.String()
}

func TestSaveKeepsAccessRules(t *testing.T) {
	path := write(t, t.TempDir(), "vpn.ini", sample)
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	restricted, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		t.Fatal(err)
	}
	rules, _, err := restricted.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err = windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, rules, nil); err != nil {
		t.Fatal(err)
	}
	before := accessRules(t, path)
	editor, err := Edit(path)
	if err != nil {
		t.Fatal(err)
	}
	editor.Port = "8443"
	if err = editor.Save(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if after := accessRules(t, path); after != before {
		t.Fatalf("access rules changed from %s to %s", before, after)
	}
}

func TestEditAmbiguousGB18030(t *testing.T) {
	encode := func(description string) []byte {
		encoded, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("[GLOBAL]\r\niConnectionType = 1\r\nDescription = " + description + "\r\nGatewayAddress = vpn.example.org\r\n"))
		if err != nil {
			t.Fatal(err)
		}
		return encoded
	}
	path := filepath.Join(t.TempDir(), "vpn.ini")
	if err := os.WriteFile(path, encode("学校"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ current, next string }{{"学校", "研发"}, {"研发", "学校"}, {"学校", "campus"}, {"campus", "学校"}} {
		editor, err := Edit(path)
		if err != nil || editor.Description != step.current {
			t.Fatal(editor, err)
		}
		editor.Description = step.next
		if err = editor.Save(t.TempDir()); err != nil {
			t.Fatal(err)
		}
		if saved, err := os.ReadFile(path); err != nil || !bytes.Equal(saved, encode(step.next)) {
			t.Fatalf("%q %v", saved, err)
		}
	}
}
