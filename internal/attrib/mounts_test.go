package attrib

import "testing"

func TestOnDev(t *testing.T) {
	r := NewProcResolver(t.TempDir(), "")
	r.SetMounts(map[uint32]string{9: "/mnt/disk2"})
	for _, tc := range []struct {
		d, dev uint32
		target string
		want   bool
	}{
		{45, 9, "/mnt/disk2/sub/a", true}, // btrfs: any subvolume below the mount point
		{45, 9, "/mnt/disk2", true},
		{45, 9, "/mnt/disk20/a", false},
		{9, 9, "/mnt/cache/a", false},
		{8, 8, "/anywhere", true}, // others: the device number decides
		{45, 8, "/anywhere", false},
	} {
		if got := onDev(tc.d, tc.dev, tc.target, r.mounts[tc.dev]); got != tc.want {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
}
