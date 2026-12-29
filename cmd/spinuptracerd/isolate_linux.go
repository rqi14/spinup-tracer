package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
)

// The worker's user. Not nobody: many containers run as that, and could then signal or trace the worker.
const workerID = 62619

const (
	prSetNoNewPrivs = 38
	helperFD        = 3 // the first of exec's extra files
)

// startWorker runs this program again as the worker, with one end of a socket pair.
func startWorker() (*exec.Cmd, *os.File, error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	ours, theirs := os.NewFile(uintptr(fds[0]), "worker"), os.NewFile(uintptr(fds[1]), "helper")
	defer theirs.Close()
	cmd := exec.Command("/proc/self/exe", "worker")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.ExtraFiles = []*os.File{theirs}
	if err := cmd.Start(); err != nil {
		ours.Close()
		return nil, nil, err
	}
	return cmd, ours, nil
}

func helperConn() *os.File {
	syscall.CloseOnExec(helperFD)
	return os.NewFile(helperFD, "helper")
}

// ownMounts gives the worker a view of the file system of its own, without the disks, and starts it again in it. It
// returns only on failure, or in the process started that way.
func ownMounts() error {
	if len(os.Args) > 2 && os.Args[2] == "mounts" {
		return nil
	}
	runtime.LockOSThread() // the new view belongs to this thread, and exec makes it the whole process
	if err := syscall.Unshare(syscall.CLONE_NEWNS); err != nil {
		return fmt.Errorf("unshare: %w", err)
	}
	// What the server unmounts later goes away here too; nothing done here shows outside.
	if err := syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_SLAVE, ""); err != nil {
		return fmt.Errorf("mount propagation: %w", err)
	}
	return syscall.Exec("/proc/self/exe", []string{os.Args[0], "worker", "mounts"}, os.Environ())
}

// kept from the worker's view: every disk and pool, the flash drive, and what is mounted from files on them.
var hiddenDirs = []string{"/mnt", "/boot", "/var/lib/docker", "/etc/libvirt", "/var/lib/libvirt", "/run/docker", "/var/run/docker"}

// File systems that are in memory or made up by the kernel. Any other mount (a USB disk, a network share, a ZFS dataset
// with a mount point of its own) goes too, wherever it is: Unraid does not pass unmounts on to other views, so a mount
// that stayed here would keep its disk busy after the server has unmounted it.
var memoryFS = map[string]bool{"rootfs": true, "ramfs": true, "tmpfs": true, "devtmpfs": true, "devpts": true, "mqueue": true,
	"hugetlbfs": true, "proc": true, "sysfs": true, "tracefs": true, "debugfs": true, "securityfs": true, "configfs": true,
	"cgroup": true, "cgroup2": true, "bpf": true, "pstore": true, "efivarfs": true, "fusectl": true, "nfsd": true, "rpc_pipefs": true, "binfmt_misc": true}

func under(dir string, tops ...string) bool {
	for _, t := range tops {
		if dir == t || strings.HasPrefix(dir, t+"/") {
			return true
		}
	}
	return false
}

type mount struct{ dir, fs string }

func (m mount) hide() bool {
	return under(m.dir, hiddenDirs...) || m.dir != "/" && !memoryFS[m.fs] && !under(m.dir, "/usr", "/lib", "/lib64")
}

// parseMounts reads mountinfo: the mount point is field 5, the type is the first field after the lone "-".
func parseMounts(info string) (out []mount) {
	oct := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	for _, l := range strings.Split(info, "\n") {
		pre, post, ok := strings.Cut(l, " - ")
		f, g := strings.Fields(pre), strings.Fields(post)
		if ok && len(f) > 4 && len(g) > 0 {
			out = append(out, mount{oct.Replace(f[4]), g[0]})
		}
	}
	return out
}

// hideDisks removes them from the view that ownMounts made.
func hideDisks() error {
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	ms := parseMounts(string(b))
	for i := len(ms) - 1; i >= 0; i-- { // the last mounted first
		if ms[i].hide() {
			_ = syscall.Unmount(ms[i].dir, syscall.MNT_DETACH) // checked below
		}
	}
	if b, err = os.ReadFile("/proc/self/mountinfo"); err != nil {
		return err
	}
	for _, m := range parseMounts(string(b)) {
		if m.hide() {
			return errors.New(m.dir + " is still mounted")
		}
	}
	return nil
}

// dropRoot gives up root for good, in every thread.
func dropRoot() error {
	if _, _, e := syscall.AllThreadsSyscall(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0); e != 0 {
		return fmt.Errorf("no_new_privs: %w", e)
	}
	if err := syscall.Setgroups(nil); err != nil {
		return fmt.Errorf("setgroups: %w", err)
	}
	if err := syscall.Setresgid(workerID, workerID, workerID); err != nil {
		return fmt.Errorf("setgid: %w", err)
	}
	if err := syscall.Setresuid(workerID, workerID, workerID); err != nil {
		return fmt.Errorf("setuid: %w", err)
	}
	// Trust the result, not the calls.
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return err
	}
	for _, want := range []string{"\nCapEff:\t0000000000000000\n", "\nCapPrm:\t0000000000000000\n", "\nNoNewPrivs:\t1\n"} {
		if !strings.Contains(string(b), want) {
			return errors.New("still privileged: no " + strings.TrimSpace(want))
		}
	}
	if syscall.Setuid(0) == nil {
		return errors.New("still privileged: could become root again")
	}
	return nil
}
