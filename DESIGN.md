# Spinup Tracer — design

An Unraid plugin that records when spinning disks wake up and which process woke them.
One static binary on the host, which runs as two processes, plus one page in the Unraid web UI and a tile on its dashboard.

## Why a plugin

- Reading tracefs needs the host. Doing it from Docker means a privileged container, a second container
  as a filtering proxy, an image that ships an interpreter, and an external reverse proxy for login.
  A plugin runs on the host and uses the web UI's own login and CSRF protection.
- Existing tools (checked 2026-12, from their READMEs, not their code):
  - Unspin: moves files that are used often to a faster pool (fanotify). Its "Disk Spin-ups" view names the program, container, VM or
    SMB client behind a spin-up, also through user shares. A different purpose; both can run on one server.
  - Spin Dashboard: a privileged Docker container using fatrace (fanotify). It ties a spin-up to the first file opened and who opened it,
    and ranks what keeps the disks awake, with the interval of each source.
  - Disk Talkers: polls `fuser` and the log of File Activity.
  - Disk Talkers (2026.11.22a, source read on 2027-01-01): fanotify (opened and changed files and folders), and every 5 s who
    has files open. History of spin-ups with the program and files at that time. No look-ups (stat), no difference between a read from memory and from
    the disk. Temperatures, energy estimate. Needs the Python 3 plugin.
  - File Activity v2 (2026.10.18, tried on 2027-01-01): file, process, path of the program and container. Through a user share it lists both shfs and
    the program. A list of accesses, without wake-ups, durations or patterns; kept in RAM. Its author stopped working on it in October 2026.
  What Spinup Tracer does: it works from the block layer and FUSE request ids, so it reports what really reached the device (bytes,
  metadata or file data), names who dirtied a disk before a kernel thread's write woke it, lists the programs started around a wake-up
  without I/O, and never moves files.
- Cost: needs the `fuse:fuse_request_send/end` tracepoints, so Unraid 7.1 is the oldest version the plugin installs on. Where they are
  missing, only state tracking and direct (non-user-share) access work, and the page says so.

## Pitfalls found with a first prototype, and what this design does instead

| Cause | Evidence | Fix |
|---|---|---|
| tracefs `buffer_percent` defaults to 50: `select()` on `trace_pipe` only returns once the ring buffer is half full, so events arrived 4–8 minutes late and the attribution window was empty when summarised 11 s after the wake | more than a third of wake records had no events at all; `per_cpu/*/stats` showed the oldest unread event 250–476 s old; seconds after setting it to 0 | Drain on a timer with non-blocking reads (see Power); start-up self-test via `trace_marker` |
| Only data FUSE opcodes were traced; wakes caused by LOOKUP / GETATTR / READDIR had no client | 30 s sample with all opcodes: 18190 requests, ~90% of them those three | Trace all opcodes |
| Client guessed by "nearest FUSE request within 10 ms" | background clients scoring hits, real ones scoring 0 | Exact match by request id |
| Writes are asynchronous: the process dirties the page cache, a kernel thread writes seconds later | most parity wakes empty or guessed | Remember who dirtied each device (`xfs_file_buffered_write`, `xfs_trans_commit`); look back when a kernel thread's write wakes a disk |
| Processes reading `/mnt/diskN` directly (no FUSE) were ignored | a nightly `rsync` on the disk path was never named | The block event carries the task id; if it is not a FUSE server thread, it is the culprit |

## Attribution

tracefs instance `spinuptracer`, `trace_clock=boot`. Block and xfs events are filtered in the kernel to the tracked devices:

- `block:block_bio_queue` — a bio really queued to the device. **This is what spins a disk up.**
- `xfs:xfs_file_buffered_read|write`, `xfs_file_direct_read|write` — file data, with inode
- `xfs:xfs_trans_commit` — metadata dirtied (the journal write follows later from a kernel thread)
- `fuse:fuse_request_send` (emitted in the client task) and `fuse:fuse_request_end` (emitted in the FUSE
  server thread that answered, e.g. an `shfs` thread); both carry `(connection, req)`
- `sched:sched_process_exec`
- Kernels from 6.12 to 6.17 (Unraid 7.1, 7.2) trace `fuse_request_send` before the request gets its number, so `req` is
  always 0 there. `fusePair` in `internal/trace` replaces it by the address of the request, taken by two kprobes in the same
  thread: on `fuse_dev_queue_req` right after the send event and on `fuse_request_end` right before the end event.
- `spinuptracerd:argv`, our own kprobe on `start_thread`: the first arguments of a program that starts. The exec event only
  has the file, `bash` for most scripts, and a short script is gone before the buffers are read. The kernel copies the
  arguments into the same buffer, so there is no extra wake-up. Slots after the last argument hold the environment and are
  never decoded. Kernels without kprobes: such scripts are known by their interpreter only.

Correlation (`internal/attrib`, streaming, raw events are not kept):

1. `FuseSend` → `sends[(conn, req)] = client task, opcode, time`.
2. A disk-side event (Block / Xfs*) emitted by task T:
   - T is a FUSE server thread (has emitted a `FuseEnd`, or is a thread of the host's `shfs`) → append to `pending[T]`;
   - T is a kernel thread → emit now, `via=kernel`;
   - otherwise → emit now, `via=direct`, the process is T.
3. `FuseEnd(conn, req)` emitted by T → everything in `pending[T]` belongs to the client in `sends[(conn, req)]`;
   emit as `via=fuse`, drop both entries.
4. Timeouts: `pending[T]` older than 120 s without a `FuseEnd` (one request can wake several disks in turn, 8–15 s each; a wake record stays open for it, up to 75 s after the flip) → emit
   `via=fuse` with unknown client; `sends` older than 120 s are dropped.
5. `Access.Disk=true` means a bio was queued; `Disk=false` means only cache/journal was dirtied (`XfsWrite`,
   `XfsMeta`) and is kept for the writeback look-back. Within one request, xfs file events and block events are
   merged: inode from the xfs event, bytes from the block events; block events without a file event are `Meta=true`.

Process info (`Resolver`): `/proc/<tid>/cmdline`, `/proc/<tid>/cgroup` (docker id → name via `docker.sock`
`GET /containers/json`, fetched only when an unknown id shows up; `machine-qemu…` → `vm:<name>`). Short-lived
processes are registered from exec events before they exit.
Inode → path: first from the files opened lately. A probe on `do_filp_open`, filtered to the mount points of the tracked disks, gives
their paths; the helper turns those into inode numbers with `openat2(O_PATH, RESOLVE_CACHED)` and `/proc/self/fdinfo`, which fails rather
than read a disk. Only done for accesses that go into a wake record (disk asleep, or up for less than 5 s). Otherwise from open file descriptors: `/proc/<server pid>/fd`, with the inode from `fdinfo` and the device from
the process's mount table. The files themselves are never stat'ed: a FUSE or network file system that does not answer would
hang the daemon, and the user share could wake another disk to answer. Otherwise the inode number is shown. Never `find` on a disk.

## ZFS (`internal/trace/zfs.go`, `internal/monitor/zfs.go`, experimental)

Off unless `ZFS="enable"` is in the settings file (`ST_ZFS=1`). Measured on a single disk, a mirror and a RAIDZ in virtual
machines: Unraid 7.4.1 (its own kernel 6.18.64 and OpenZFS 2.4.4) and another system with OpenZFS 2.4.1. Not tested: array disks (the md driver needs
a started array), access through user shares, other versions of Unraid, and disks that really sleep.

- The first read of an idle disk is queued by the thread that asked for the file (every `block_bio_queue` of small reads and listings, and
  all of a 100 MB read on a mirror and RAIDZ). Only behind a busy queue do threads of ZFS (`z_rd_int`) queue the rest, and then the disk
  is awake. So the program behind a read is known without any of this.
- What memory (the ARC) answers has neither a `zio_read` nor a block event, also while a scrub or another program reads the disk. So the program is never named for it.
- Writes reach the disk up to `zfs_txg_timeout` (5 s) later, always from threads of ZFS.

What it adds, with three kprobes on functions of the module that are not static (static ones may be stripped from its symbols):

- `zio_read`: which file. It runs in the reader's thread right before the block event, which gets the file number and the device number of
  the dataset. Alone it proves nothing: it also runs for blocks that are stored inside their pointer.
- `zfs_log_write` (with the file) and `dmu_tx_commit` (any change): who changed the pool, like the XFS events. They carry the device number of
  the root dataset, which every member of the pool has in its list. The look-back is `zfs_txg_timeout` + 3 s instead of 60 s: what was written
  before that is nearly always on the disk already. Reads by a kernel thread other than `txg_sync` are a scrub or read-ahead, not the saving of a change.

The dataset is known by its number in the pool, from `/proc/spl/kstat/zfs/<pool>/objset-*` and the mount table at start. ZFS refuses cached lookups
(`RESOLVE_CACHED`), so a file is only named while it is open, which it is while its disk spins up. The structures are read at fixed offsets; that is why they are only set for ZFS 2.4, which
they were checked with. Other versions still get the program behind a read.

ZFS often reads an object without a name first (metadata of its own). The record then says which inode that was and which file the same
process read next, without claiming that they are the same.

Not seen: writes through `mmap`, and who started a scrub (the kernel is named).

## Root cause, not just a process name

A wake caused by a script usually shows up as `find`, `stat` or `cat` — names that say nothing. Three additions aim at the actual cause:

- **Ancestry.** `sched_process_fork` and `sched_process_exec` feed a pid table (20k entries, 10 min), so `Proc.Parents`
  can be built even when the process and its parents have exited before the 2-second drain looks at `/proc`.
  Live ancestors are read from `/proc`; the walk stops before pid 1 and at a container runtime shim, after at most 8 ancestors.
- **SSH origin.** When an ancestor is an `sshd-session: user@tty` process, its socket inode (`/proc/<pid>/fd`, then its parent
  `[priv]` process) is looked up in `/proc/net/tcp` and `tcp6` for the remote address of the ESTABLISHED connection, cached
  per sshd pid for 10 minutes. It becomes `Proc.Remote` (`ssh root from 192.0.2.9`). No external command runs.
- **Computers on the network.** For `smbd` the helper asks `smbstatus -p` once, while the wake record is finished, never per event. NFS
  requests carry the address of the client (`sunrpc:svc_process`); the module has to be loaded when tracing starts.
- **Names.** `xfs:xfs_lookup` (dev-filtered, dcache misses only) gives the name being looked up; a metadata access carries the last one of its request.
- **Paths while the request is still blocked.** A file-data event on a device whose disk is asleep triggers the fd scan
  immediately: the request waits 8–15 s for the spin-up, so the file is still open. No fd scan happens for awake disks.

Each wake record also carries a one-sentence `summary` built from the trigger, its parents, the file or name, and (for
kernel write-back) the process that dirtied the disk.

## Wake events (`internal/monitor`)

- Disks come from `/var/local/emhttp/disks.ini`: every entry with `rotational="1"`, non-empty `device`, type not
  `Flash` (array disks and HDD pools). Device numbers: data disks use `deviceSb` (e.g. `md1p1`) via
  `/sys/class/block/<name>/dev`; pool disks use `device` and its partitions. Parity has no filesystem; its wakes
  are attributed from writes to **all array data disks**.
- Every 2 s: `spundown` from `disks.ini`, counters `rdevReads/rdevWrites` from `/proc/mdstat`. Never paused.
- `spundown` 1→0 creates a wake record. Attribution is summarised 20 s later (so `FuseEnd` has arrived):
  1. Take `Disk=true` accesses on the disk's devices in `[flip−45 s, flip+1 s]` (the disk was up by then: what comes later did not wake it). The earliest is the
     **trigger** and gives the wake time; the rest are grouped by process (count, bytes, opcodes, paths).
  2. Trigger is a kernel-thread write → also list `Disk=false` accesses (dirtiers) on those devices in
     `[trigger−DIRTY_LOOKBACK (60 s, env-tunable), trigger]`.
  3. No access seen, but the disk's counters moved (the md driver reads below the traced device): `/proc/mdstat` says whether a parity check or a rebuild is running (`array.go`); else (turbo write) → say so and name no program.
  4. No access at all (e.g. a SMART command) → list non-noise programs started in `[flip−30 s, flip+1 s]`.
- Kept in memory: 3 minutes of accesses (at most 100,000) and execs (at most 20,000); 5000 wake records and 40000 state transitions, capped by count, never by age.
- Stats per day (asleep/awake minutes, share, wake/sleep counts, longest sleep), day boundaries in host local time.
- **Who keeps a disk awake** (`uses.go`). Every access starts the spin-down delay again, so each disk has, per container, VM,
  plugin, script or program, a list of spans (first and last access; accesses closer together than the delay are one span). An entry's
  awake time is its spans, each extended by the delay, cut to the time the disk was really awake; `alone` is the part no other
  entry covers. A write counts when the program makes it, and again when a kernel thread writes it out. Recorded for every
  access, but one that repeats an access of the last half second is skipped: no allocation, 20 ns in the benchmark. Kept for 90 days in `state.json` (`uses`, `uses_from`).
- **How regularly it comes back** (`rhythm.go`): the beginnings of its latest 12 visits per disk, a visit being accesses less than a minute
  apart. From 7 visits on, the median distance is given if four fifths of them are near it. In memory only: after a restart it takes a few visits.
- Pause only switches tracing off (`tracing_on=0`); it always expires by itself (max 720 min). State sampling continues.

## Suggestions (`internal/monitor/advice.go`, `idle.go`, `trade.go`, experimental)

- Only pointed out, never applied: the plugin does not change the settings or files of others. Wrong advice is worse than none, so what is not known means silence, never zero.
- Nothing runs in the background: they are worked out from a copy of the history when the page or the command line asks, at most every 10 minutes. Up to ten are returned, as the page shows the first three that were not hidden. Order: `files`, `never`, then by hours of sleep per week plus half an hour per wake-up saved, `delay` last.
- What is recorded for them, besides uses and wake-ups:
  - `moved`: how much each disk read and wrote per 5 minutes, one byte (four steps per doubling), from `/sys/class/block/<dev>/stat`, whoever did it and also while it sleeps. One read per disk every 5 minutes, 30 days, about 12 KB per disk. Only 5 minutes watched from beginning to end count. It never makes the state file due for saving, so a crash can lose some.
  - `delays`: the spin-down delay of each disk and since when, as a history under two delays cannot be compared.
  - `about.app`: per program and disk, the share and the first and last time it was seen using `appdata`, `system` or `domains` on that disk itself. Paths are only looked up around a wake-up, and for all disks in the first 20 seconds of every 10 minutes: a disk that never sleeps would never get one. File systems without file events (ZFS) give no path, so this kind can miss something and never says that all is well.
- The window of a disk begins at the latest of 14 days ago, the first recorded use, its last delay change and the first `moved` value. Pauses and notes are cut out.
- Named are only containers, plugins, scripts and cron jobs, without the mover and Unraid's own three plugins; VMs only for their files.

**`idle`: kept awake for next to nothing**, per disk:

1. The time in which one program alone held the disk (`holdTimes`). The kernel counts as another user here: a program is not to blame for a disk that `docker.img` or ZFS keeps awake anyway.
2. Nothing is said when more than an hour and a tenth of the awake time has no recorded reason.
3. Every 5 minutes with 2 MB or more, or an unknown amount, are cut out, with one delay after them.
4. A program is considered if on most days it never left the disk alone for longer than 3 h 15 min (people sleep, programs do not), if a schedule of the server starts it more than once a day, or if the disk is parity and there is an SSD pool: every use of parity is a write, and a pool helps whoever is behind it.
5. When each of several programs would keep the disk awake without the others, the smallest set of up to four that explains 90 % is named as one suggestion, else nobody.
6. The saving is a lower bound: per day, the hours left minus one delay for a daily visit. Wake-ups count the pieces that fill a whole awake period, minus those that joined two periods: without a poller a disk can wake more often. It must come from at least 3 days, none of them above half, be spread over the time, go on in the last two days, and be 3 hours in total and per week.

With turbo write (`md_write_method` = 1) every write reads all data disks, so the uses of parity are added to those of each data disk. If the setting is not known, or parity has the longer delay (its uses are joined over that), data disks are left out.

**`files`**: containers and VMs that have such files on a disk (seen over 2 days or more, last within 3 days) and use it day and night are taken as one program and go through steps 1 to 3 and 6. The card names them all and promises no hours, because they may use other files there too.

**`never`**: array disks with their own setting "never", while the default is not and another array disk slept. The hours come from `moved` alone: every stretch without a single byte, minus one delay.

**`together`, `wait`**: a job is a program whose uses begin within the same 10 minutes of the day on at least 3 days, more than chance explains (Poisson, below 2 % after the correction for trying every window). A container also needs 5 runs, most of them within 3 minutes: somebody who watches a film every evening is no job.

- The disks of a job are the ones it was recorded to use in at least half of its runs, not the ones it woke: a disk that was awake already wakes for nobody, but would have to be awake if the job ran at another time.
- What a change saves is a replay: the recorded uses with the job moved, counting a wake-up whenever a disk is used after its spin-down delay has passed, over all disks. For `wait` the job moves to the first moment at which other programs hold all its disks awake, or by 20 hours. A disk is left out when the replay without a change does not come near the wake-ups that were really seen, and the saving must be at least twice that difference.

**`delay`** (`tradeDelay`): from the lengths of the recorded sleeps since the last change. At least a fifth of the wake-ups gone, for at most half an hour awake each, in both halves of the time, and at most half of the sleep lost.

**The list of jobs** matches wake-ups with the crontabs of the host (`cron.go`): cron runs `/bin/sh -c <command>`, which is among the recorded parents, so the command can be compared as it is; failing that, the script or plugin and the time must match one schedule only. Schedules that never woke a disk are not shown, nor are command lines, which can hold passwords. What no schedule explains (containers have their own) goes through the same test as above, on the wake-ups alone. Those are older than the recorded uses, so it needs no waiting, but it cannot name disks that were awake already; that is why it gives no advice.

**Tests.** `advice_scenarios_test.go` plays small servers to the daemon the way the trace and emhttp would, carries every suggestion out in a separate model and compares. `idle_test.go` checks the bounds on random histories, `TestAdviceComesTrue` the jobs against a model with a clock.

Known limits: scans of 2 MB or more in 5 minutes count as real use; a slow stream (speech at 32 kbit/s) counts as next to nothing; turbo write switched on by a plugin may not show in `var.ini`; `together` and `wait` are counted apart and can overlap; all computers on the network are one program and are never named.

## Power

The point of the tool is to let disks sleep; it must not cost noticeable power itself.

- **One wakeup every 2 s for the whole daemon.** A single ticker drives sampling, draining the trace buffer
  (non-blocking reads of the binary per-CPU `trace_pipe_raw` buffers until `EAGAIN`), finalising wakes, pruning, and saving. No blocking
  per-event reads: with all FUSE opcodes traced the host sees ~600 requests/s, and waking per event would keep a core out of deep idle.
  The ring buffer (4 MB per CPU) normally holds far more than 2 s of events. One process can fill it
  sooner, so an epoll on the buffers (`buffer_percent` = 25) wakes the daemon early; it costs nothing until then. In a test with
  150,000 events/s on one CPU this lost none, where the ticker alone lost a fifth. Lost events are logged with the time.
- **One page per CPU in memory.** `Drain` decodes and merges page by page, up to the moment it was called, so a burst costs
  no memory, and events of different CPUs stay in order between calls.
- **Binary, not text.** Reading the text `trace_pipe` cost 6.6 µs of kernel time per event on a 4-core i3-9300T
  (per-event merge across CPU buffers plus formatting): 7.6 % of a core at 8300 events/s. Decoding `trace_pipe_raw`
  pages in user space brought the same workload to 0.67 % (5700 events/s) and context switches from 180/s to 15/s.
  Field offsets and event ids are read from the kernel's `format` files at start, not hardcoded.
- Measured with version 2026.12.27b, not repeated since, on a 4-core i3-9300T in normal use (disks awake, load average about 6): 0.7 % of one
  core and 39 MB over 15 minutes at about 500 events/s, up to 61 MB while copying to the array; about 2 % during 20 seconds of three
  programs reading 4 KB at a time through a user share. The list of SSD pool activity, while open, added about 0.6 % with 500 processes.
- In-kernel filters keep block/xfs events to tracked devices only. Process lookups (`/proc`) happen only for tasks
  that end up in an emitted access or a non-noise exec, not for every FUSE request. docker.sock is queried only on an unknown container id.
- State file is written hourly only if something changed. By default it is on an SSD pool; if the user puts it on a hard disk pool, it is not saved while that pool sleeps. Starting and stopping the daemon still reads and writes it there.
- The page refreshes only while its tab is visible.
- `/api/state` reports the daemon's own CPU seconds (`cpu_s`) so the cost is visible. Target on a 4-core N-series
  box: under 0.5 % of one core when the array is idle (~600 FUSE requests/s); idle figure still to be measured.

## Persistence

`state.json`, top-level keys (`transitions`, `wakes`, `notes`, `wake_seq`, `last_seen`) and
unknown fields are preserved, so older state files keep loading (the page renders the older `attribution` shape too). Temp file + rename.
`DATA_DIR` default: `/mnt/<pool>/appdata/spinuptracer` on the non-rotational pool named in `/boot/config/shares/appdata.cfg`
(the first one if the share is on the array): a folder on another pool would end the share's exclusive access. History left on the first pool by older versions is moved. Paths under `/mnt/user` or
`/mnt/disk<N>` are refused (they can touch array disks). With no usable pool, state lives in memory only until the user sets a directory (the flash drive is not written to).

## Daemon and API

`spinuptracerd` — Go, standard library only, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64`. Runs as two processes (below), listens on the
unix socket `/var/run/spinuptracer.sock` (0600), no TCP by default. With `API=enable` the helper opens one port and hands it to the worker, which has no
network of its own; there only `GET /api/summary`, `/api/widget` and `/metrics` are answered, with the key (`httpd.ServeKeyed`, 8 connections at a time), and
without it the static files of the widget. The widget has its options and the key after the `#` of its address, so that they reach no server or log, and shares its drawing with the dashboard tile (`include/tile.js`). The Prometheus counters are kept in memory: the history is pruned, and a counter must not go down. The API is served by a ~100-line HTTP/1.0 handler
(`internal/httpd`) instead of `net/http`, and docker names are fetched with a raw request: dropping `net/http` made the binary much smaller.

The table below has the main endpoints; [docs/command-line.md](docs/command-line.md) has all of them with their parameters.

### Two processes

The started process is the helper: it keeps root, its pid is the one in the pid file, and it starts the same binary again
as the worker, joined by a socket pair (length-prefixed JSON, `internal/helper`).

- The helper mounts tracefs if it is not mounted yet. If the worker did, nobody outside could see the mount, and tracing
  could not be switched off after a stop.
- Worker start (`cmd/spinuptracerd/isolate_linux.go`): own process id, network, IPC and mount namespaces (everything it
  starts ends with it), only `PATH`, `TZ` and `ST_*` in the environment; opens the trace files and the API socket as
  root; self-test; detaches every mount that is not a memory or kernel file system (except `/usr`, `/lib`) and everything
  below `/mnt`, `/boot`, `/run` and docker's and libvirt's directories; then uid/gid 62619, no groups, no capabilities,
  `no_new_privs`, and checks the result in `/proc/self/status`. Not `nobody`: containers run as that user and could signal
  or trace the worker. The mounts have to go because a mount kept in this namespace keeps its disk busy after the server
  unmounts it, and Unraid's mounts do not propagate.
- Helper operations are fixed: path of an open file, inode numbers of cached files below `/mnt`, listed directory, SSH origin, docker names, `smbstatus`, I/O counters,
  schedules, those of apps (only if allowed, only on SSD pools, databases read as `nobody` and only while the app has them open; `internal/appconf`), load / save / set aside the history. None takes a command, or a path to read or write. At most 4 of a kind at a
  time (1 for the history, `smbstatus` and I/O counters) and 32 answers in all, until they are read; a panic in one is an error answer.
- Either process ends when the other does. The helper then removes the socket and the trace instance; if it was killed
  itself, the next start does.
- What is not possible on a system is left out, and `isolation` in `/api/state` says what (the page shows it).
- The history (`internal/monitor/store.go`): others can often write to appdata, so the directory must not be a link, only a
  regular file of a sane size is read, and nothing is written below `/mnt` when the pool is not mounted. If the history
  cannot be read or set aside, it is not overwritten either; `history_error` says why.

| | |
|---|---|
| `GET /api/state` | `{now, uptime_s, cpu_s, paused, paused_until, trace_ok, trace_lag_s, fuse_tracepoints, events, disks:{name:{state, since, reads, writes, type, delay_s, idle_s, last}}, wakes_total, history_dir, recorded_from}` |
| `GET /api/wakes?disk=&since=&limit=` | `{wakes:[...]}` newest first |
| `GET /api/wakes/<id>` | one record |
| `GET /api/stats?days=7` | `{stats:{disk:{date:{asleep_min, awake_min, asleep_pct, wakes, sleeps, longest_sleep_min}}}}` |
| `GET /api/notes` | |
| `POST /api/pause?minutes=N`, `POST /api/resume`, `POST /api/note?text=&minutes=` | |

Wake record: `{id, t, observed, disk, paused, reads, writes, had_io, note, expected, attribution}`, in answers also `shown`: `{who, summary, files}`, the words the page prints; with
`attribution = {trigger: Access|null, clients:[{proc, container, cmd, via, kernel, ops:{name:count}, n, read_kb, write_kb}], files:[{dev, ino, path, rw, n}], dirtiers:[same as clients], execs:[{exe, container, n}], block_kb:{R, W}}`
(`null` while paused). `clients` sorted trigger first, then by count.

## Plugin (`plugin/`)

- `spinuptracer.plg`: install/remove; package `spinuptracer-<version>.txz` unpacks to `/usr/local/emhttp/plugins/spinuptracer/` (binary included).
- `event/disks_mounted` restarts, `event/unmounting_disks` stops, via `scripts/rc.spinuptracer start|stop|restart|apply|status`
  (pid file, or the process list when it is gone; stops only its own binary, not one in a container). No watchdog loops.
- `SpinupTracer.page` under Tools: the only page, records and settings together, so the gear of the dashboard tile opens it too. What is on it
  is in [docs/page.md](docs/page.md). Simple and Advanced show the same records; what a browser hides stays in that browser.
- `SpinupTracer.Dashboard.page`: the tile; `include/timeline.js` and `include/tile.js` draw it, the page and the widget.
- `api.php`: relays the table above to the socket (path whitelist + parameter validation); POST protected by Unraid's `csrf_token`.
- Settings: `/boot/config/plugins/spinuptracer/spinuptracer.cfg`, defaults in `default.cfg`. Only `SERVICE`, `DATA_DIR`, `READ_APPS`, the API settings and `ZFS`
  (experimental, not on the page) restart the daemon; those of the tile do not.
- `build.sh`: compile, package, fill the checksum into the plg; output in `dist/`.

## Not doing (until someone needs it)

LUKS specifics,
translations, CI, arming tracing only while a disk is asleep.

## Work split

| Package | Content | Depends on |
|---|---|---|
| `internal/trace` | `ParseLine`; tracefs instance setup / filters / on-off / cleanup; non-blocking drain; self-test | `event.go` (fixed) |
| `internal/attrib` | `Correlator`; real `Resolver`; fd-based path lookup | `event.go`, `access.go` (fixed) |
| `internal/monitor` | disk list, sampling, wakes, stats, persistence, HTTP API | `access.go` |
| `plugin/`, `build.sh`, `README.md`, `docs/` | above | API table |
| `cmd/spinuptracerd` | wiring; install and measure on a real box | all |
