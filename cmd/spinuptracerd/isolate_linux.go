package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

// The worker's user. Not nobody: many containers run as that, and could then signal or trace the worker.
const workerID = 62619

const (
	prSetNoNewPrivs = 38
	helperFD        = 3 // the first of exec's extra files
	apiFD           = 4 // the second, see openAPI
)

// startWorker runs this program again as the worker, with one end of a socket pair and the port for dashboards (or nil).
func startWorker(api *os.File) (*exec.Cmd, *os.File, error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	ours, theirs := os.NewFile(uintptr(fds[0]), "worker"), os.NewFile(uintptr(fds[1]), "helper")
	defer theirs.Close()
	// Whoever started this process may have left files open in it.
	names, _ := os.ReadDir("/proc/self/fd")
	for _, n := range names {
		if fd, err := strconv.Atoi(n.Name()); err == nil && fd > 2 {
			syscall.CloseOnExec(fd)
		}
	}
	env := []string{"ST_HELPER=" + strconv.Itoa(os.Getpid())}
	for _, v := range os.Environ() {
		if k, _, _ := strings.Cut(v, "="); k == "PATH" || k == "TZ" || strings.HasPrefix(k, "ST_") {
			env = append(env, v)
		}
	}
	// With process ids of its own, everything it ever starts ends with it. It has no use for a network.
	for _, flags := range []uintptr{syscall.CLONE_NEWPID | syscall.CLONE_NEWNET | syscall.CLONE_NEWIPC, 0} {
		cmd := exec.Command("/proc/self/exe", "worker")
		cmd.Args[0] = "spinuptracerd"
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		cmd.ExtraFiles = []*os.File{theirs}
		if api != nil {
			cmd.ExtraFiles = append(cmd.ExtraFiles, api)
		}
		cmd.Env, cmd.Dir = env, "/"
		if err != nil {
			cmd.Env = append(env, "ST_SHARED="+err.Error())
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: flags}
		if err = cmd.Start(); err == nil {
			return cmd, ours, nil
		}
	}
	ours.Close()
	return nil, nil, err
}

func helperConn() *os.File {
	syscall.CloseOnExec(helperFD)
	return os.NewFile(helperFD, "helper")
}

// apiListener takes over the port that the helper opened: the worker has no network to open one in.
func apiListener() (net.Listener, error) {
	f := os.NewFile(apiFD, "api")
	defer f.Close()
	return net.FileListener(f) // a copy, closed on exec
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

// kept from the worker's view: every disk and pool, the flash drive, what is mounted from files on them, and
// the sockets of other services.
var hiddenDirs = []string{"/mnt", "/boot", "/var/lib/docker", "/etc/libvirt", "/var/lib/libvirt", "/run", "/var/run"}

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
	left := ""
	for range 10 { // again when something else was mounted over it
		b, err := os.ReadFile("/proc/self/mountinfo")
		if err != nil {
			return err
		}
		left = ""
		ms := parseMounts(string(b))
		for i := len(ms) - 1; i >= 0; i-- { // the last mounted first
			if ms[i].hide() {
				left = ms[i].dir
				_ = syscall.Unmount(left, syscall.MNT_DETACH) // the next round looks
			}
		}
		if left == "" {
			return coverTmp()
		}
	}
	return errors.New(left + " is still visible")
}

// coverTmp puts an empty, read-only directory over those where anyone can leave files: root runs scripts from /tmp.
func coverTmp() error {
	for _, d := range []string{"/tmp", "/var/tmp", "/dev/shm"} {
		if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
			continue
		}
		if err := syscall.Mount("tmpfs", d, "tmpfs", syscall.MS_RDONLY|syscall.MS_NOSUID|syscall.MS_NODEV|syscall.MS_NOEXEC, "size=4k,mode=555"); err != nil {
			return fmt.Errorf("covering %s: %w", d, err)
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
