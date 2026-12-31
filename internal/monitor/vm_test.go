package monitor

import (
	"testing"

	"spinuptracer/internal/attrib"
)

// A VM is one cause, however its name was learned: from qemu, from the cgroup, or by an earlier version.
func TestVMNamesAreOne(t *testing.T) {
	group := func(name string) string {
		return groupKey(cause{kind: "direct", name: "qemu", container: "vm:" + name}.group())
	}
	k := group("My Test-VM 11")
	if group("MyTest-VM11") != k || groupLabel(k) != "VM My Test-VM 11" {
		t.Errorf("%q %q %q", k, group("MyTest-VM11"), groupLabel(k))
	}
	if k := group("\u6d4b\u8bd5"); groupLabel(k) != "VM \u6d4b\u8bd5" {
		t.Error(k)
	}
	by := map[string][]span{"vm:MyTest-VM11": {{5, 6}}, k: {{1, 2}}}
	if moveVMs(by); len(by) != 1 || len(by[k]) != 2 || by[k][0][0] != 1 {
		t.Error(by)
	}
	at := &Attribution{Trigger: &attrib.Access{Via: "direct"}, Clients: []Client{{Proc: "CPU 0/KVM", Container: "vm:w"}, {Proc: "CPU 1/KVM", Container: "vm:w"}}}
	at.Trigger.Proc.Comm, at.Trigger.Proc.Container = "CPU 0/KVM", "vm:w"
	if n := others(at); n != 0 {
		t.Error(n)
	}
}

// Most reads of a VM come without the name of the file; that its disk is on the array is seen all the same.
func TestVMDiskOnArray(t *testing.T) {
	e := newEnv(t, "")
	e.asleepAll()
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	for i := range 40 {
		a := attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Via: "direct", Proc: attrib.Proc{PID: 5, Comm: "qemu", Container: "vm:w"}}
		if i == 0 {
			a.Path = "/mnt/disk1/domains/w/vdisk1.img"
		}
		e.m.OnAccess(a)
		e.c.t += 120
	}
	if c := e.m.Causes(1, "", 5, false).Culprits; len(c) == 0 || c[0].Type != "vm" || c[0].Apps["disk1"] != "domains" {
		t.Errorf("%+v", c)
	}
}
