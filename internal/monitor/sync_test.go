package monitor

import (
	"testing"

	"spinuptracer/internal/attrib"
)

// A snapshot and then a sync on a ZFS pool: the sync makes more changes, but it is not what there was to save.
func TestSyncIsNotTheWriter(t *testing.T) {
	at := func(comm string, n int) attrib.Access {
		return attrib.Access{Write: true, Meta: true, N: n, Proc: attrib.Proc{Comm: comm}}
	}
	if got := groupClients([]attrib.Access{at("sync", 5), at("zfs", 1)}, nil); len(got) != 2 || got[0].Proc != "zfs" {
		t.Fatalf("got %+v", got)
	}
	if got := groupClients([]attrib.Access{at("sync", 5)}, nil); len(got) != 1 {
		t.Fatalf("sync alone: %+v", got)
	}
}
