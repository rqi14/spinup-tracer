package main

import "testing"

func TestHide(t *testing.T) {
	const info = `1 1 0:2 / / rw - rootfs rootfs rw
2 1 0:3 / /usr rw - squashfs /dev/loop0 ro
3 1 0:4 / /usr rw - overlay overlay rw
4 1 0:5 / /var/log rw - tmpfs tmpfs rw
5 1 0:6 / /mnt rw shared:1 - rootfs rootfs rw
6 5 9:1 / /mnt/disk1 rw shared:2 - xfs /dev/md1p1 rw
7 1 8:1 / /boot rw - vfat /dev/sda1 rw
8 1 8:9 / /root/my\040usb rw - ext4 /dev/sdz1 rw
9 1 0:9 / /srv/nas rw - nfs4 192.0.2.1:/x rw
10 1 0:7 / /mntx rw - tmpfs tmpfs rw
11 1 0:8 / /sys/kernel/tracing rw - tracefs nodev rw
`
	want := map[string]bool{"/mnt": true, "/mnt/disk1": true, "/boot": true, "/root/my usb": true, "/srv/nas": true}
	ms := parseMounts(info)
	if len(ms) != 11 {
		t.Fatalf("%d mounts", len(ms))
	}
	for _, m := range ms {
		if m.hide() != want[m.dir] {
			t.Errorf("%s (%s): hide = %v", m.dir, m.fs, m.hide())
		}
	}
}
