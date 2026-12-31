package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"zvpn/internal/tunnel"
)

// Deliberately separate from the live form. Passwords and codes must never
// reach JSON. Keychain entries have independent, identity-bound keys.
type preferences struct {
	Selected string
	Files    []string
	Settings map[string]tunnel.Settings
	Saved    map[string]bool

	ConnectedLayout connectedLayout
}

func loadPrefs(path string) (preferences, error) {
	var p preferences
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &p)
	} else if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if p.Settings == nil {
		p.Settings = map[string]tunnel.Settings{}
	}
	if p.Saved == nil {
		p.Saved = map[string]bool{}
	}
	return p, err
}

func (p preferences) save(path string) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".settings-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
