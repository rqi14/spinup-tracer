package monitor

import (
	"errors"
	"testing"
)

type badStore struct {
	load  error
	data  []byte
	saved int
}

func (s *badStore) Load() ([]byte, error) { return s.data, s.load }
func (s *badStore) Save([]byte) error     { s.saved++; return nil }
func (s *badStore) Corrupt() error        { return nil }

// A history that is there but cannot be read right now must not be replaced by an empty one.
func TestNoSaveAfterFailedLoad(t *testing.T) {
	s := &badStore{load: errors.New("busy")}
	m := New(Options{DataDir: "/x", Store: s, Defer: -1})
	if err := m.Save(); err == nil || s.saved != 0 {
		t.Error("saved over it", err)
	}
	s = &badStore{} // none yet
	m = New(Options{DataDir: "/x", Store: s, Defer: -1})
	if err := m.Save(); err != nil || s.saved != 1 {
		t.Error("not saved", err)
	}
	if ValidateDataDir("appdata/x") == nil {
		t.Error("a relative directory was taken")
	}
}
