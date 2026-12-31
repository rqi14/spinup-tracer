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
