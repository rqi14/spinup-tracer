package monitor

import (
	"testing"

	"spinuptracer/internal/attrib"
)

// Seen on a real box: Unraid itself runs smartctl and bursts of hdparm around every spin-up, which made a
// user script's one-off smartctl look like background and pushed it off the list.
func TestRankExecsSeparatesUserScriptFromUnraidPolls(t *testing.T) {
	m := New(Options{Clock: func() float64 { return 1000 }})
	add := func(t float64, exe string, parents ...string) {
		m.execs = append(m.execs, attrib.ExecRec{T: t, Exe: exe, Proc: attrib.Proc{Parents: parents}})
	}
	for i := 0; i < 5; i++ { // Unraid's SMART reads after the previous spin-up, outside the window
		add(900+float64(i), "/usr/sbin/smartctl", "/usr/libexec/unraid/emhttpd")
	}
	for i := 0; i < 20; i++ { // sdspin poll burst inside the window
		add(980+float64(i)/2, "/usr/sbin/hdparm", "/usr/local/sbin/sdspin", "/usr/libexec/unraid/emhttpd")
	}
	for i := 0; i < 6; i++ {
		add(981+float64(i), "/usr/bin/ffprobe", "/usr/bin/jellyfin")
	}
	add(989, "/usr/sbin/smartctl", "/bin/bash /boot/scripts/health-check.sh")
	got := m.rankExecs(970, 1000)
	if len(got) == 0 || got[0].Exe != "smartctl" || got[0].Background || got[0].Parents[0] != "/bin/bash /boot/scripts/health-check.sh" {
		t.Fatalf("first = %+v, want the script's smartctl", got)
	}
	for _, e := range got {
		if e.Exe == "hdparm" && !e.Background {
			t.Errorf("hdparm run by emhttpd must be background: %+v", e)
		}
	}
}
