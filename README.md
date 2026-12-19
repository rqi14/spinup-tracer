# Spinup Tracer

Spinup Tracer is an Unraid plugin that records when your spinning disks wake up and which process woke them.

Spinning array disks are supposed to sleep, but something keeps touching them: a container scanning a share, a backup job, a kernel thread flushing a write that another process started minutes earlier. The usual answer is to guess from timing. Spinup Tracer instead reads the kernel's own tracing events, so each wake-up is traced to a request that really reached the device, and to the process (and Docker container or VM) behind it.

It is one small static daemon on the host plus one page under **Tools**. It has a single purpose: observe and report. It never moves files and never reads from or writes to the disks it watches.

## What a wake record looks like

The page lists recent wake-ups, newest first. The examples below are made up, but show the shape of a record:

```
2026-12-19 03:12:07   disk2

  rsync in container "backup", started by /bin/sh /scripts/nightly.sh <- crond,
  read /mnt/user/photos/2024/trip/IMG_0412.jpg (5.0 MB) through the user share

  Who      rsync  [container: backup]   FUSE_LOOKUP x3  FUSE_READ x41  [R 5120 KB]
  Parents  /bin/sh /scripts/nightly.sh <- crond
  Files    /mnt/user/photos/2024/trip/IMG_0412.jpg
  Block    R 5120 KB   W 0 KB
```

The first line is a one-sentence summary; the chain of parent processes is what tells you which script or scheduled job ran the command.

A write that a kernel thread flushed later is attributed to whoever dirtied the disk first:

```
2026-12-19 03:20:44   parity

  Who          kworker  [kernel]   write-back
  Dirtied by   syncthing  [container: sync]   W 64 KB
```

A wake-up that involved no I/O (for example a SMART query sent to the drive) lists the programs started just before it instead, such as `smartctl`.

## How it works

Spinup Tracer creates its own tracefs instance and listens to a handful of kernel events: block-layer requests, XFS file and journal events, FUSE request start/end, and process exec.

- The trigger of a wake-up is the first request that was actually queued to the device (`block_bio_queue`), not a guess based on timing.
- Access through user shares goes through FUSE. Each FUSE request is matched to the client process by its request id, so directory and attribute reads (`LOOKUP`, `GETATTR`, `READDIR`) are attributed as well as file data.
- Processes that read `/mnt/diskN` directly are attributed from the block event itself.
- Writes are delayed: a process dirties the page cache and a kernel thread writes it out seconds later. The daemon remembers who dirtied each device and, when a kernel thread's write wakes a disk, looks back to list those processes (60 seconds by default).
- Process starts (`fork` and `exec`) are traced too, so the chain of parent processes is known even when the command that touched the disk (`find`, `stat`, `cat`) exited long before anyone could look at `/proc`.
- For directory and metadata access the name being looked up is recorded when the kernel had to read it from disk.
- When the process behind a wake-up is Samba (`smbd`), the user and machine are looked up with `smbstatus -p` once, while the wake-up record is finalized (never per event), so the record says `smbd for alice@laptop (192.0.2.7)`.
- A wake-up with no I/O at all lists the non-noise programs that were started around it.
- File paths are resolved only from files already open (looked up at the moment a sleeping disk is first touched, while the request is still waiting for the spin-up). The daemon never walks a disk to turn an inode number into a name; if there is no open file, the page shows the inode number.

[DESIGN.md](DESIGN.md) has the full correlation rules, the retention limits and the reasoning behind them.

## Requirements

- Unraid 7.1 or later, x86_64. Attribution of access through user shares needs the `fuse:fuse_request_send` and `fuse:fuse_request_end` tracepoints, which the 7.1 kernel provides. On older kernels the page says so; sleep/wake state and direct (`/mnt/diskN`) access are still recorded.
- XFS array disks and pools get file-level detail. Other file systems get block-level attribution only.
- A non-rotational pool (SSD or NVMe) for the history file is recommended; see [Settings](#settings).

## Install

**Plugins > Install Plugin**, paste this URL and install:

```
https://github.com/rqi14/spinup-tracer/releases/latest/download/spinuptracer.plg
```

Offline install: download `spinuptracer-<version>-x86_64-1.txz` and `spinuptracer.plg` from the release page, copy the `.txz` to `/boot/config/plugins/spinuptracer/` on the server, and install the `.plg` from **Plugins > Install Plugin** using its path. The plugin manager downloads the package only if the file is missing or its MD5 differs, so a copy placed beforehand is used as is.

Then open **Tools > Spinup Tracer**. Removing the plugin stops the daemon and keeps the settings file and the data directory.

## Usage

The page shows:

- one card per spinning disk (array disks and HDD pools): asleep or awake, since when, read and write counters;
- a **Tracing** card: whether tracing is working, the tracing lag, the event count and the daemon's own average CPU use;
- recent wake-ups with the responsible process, container or VM, and the files involved;
- the share of each day each disk spent asleep, with the number of wake-ups.

Terms:

- **Tracing lag** is how old the oldest unread trace event is. If events stop arriving promptly, the card says tracing is not working instead of showing empty records. The daemon also runs a self-test at start-up by writing a marker into the trace buffer and waiting to read it back.
- **Fuse tracepoints** are the kernel events that identify which process made a request through a user share. If the kernel lacks them, a banner appears and attribution through user shares is unavailable.

**Pause** (30 minutes or 2 hours) switches tracing off, for example while you deliberately scan a share. It always expires on its own (at most 12 hours). Sleep/wake state keeps being recorded while paused; wake-ups during a pause are marked as not attributed.

### Settings

Settings are on the page and saved to `/boot/config/plugins/spinuptracer/spinuptracer.cfg`:

| Key | Meaning |
|---|---|
| `SERVICE` | `enable` or `disable`. |
| `DATA_DIR` | Where the history (`state.json`) is kept. Empty means `appdata/spinuptracer` on the first non-rotational pool. Paths under `/mnt/user` or `/mnt/disk<N>` are refused, so the array disks are never touched. With no usable pool, history is kept in memory only. |

The state file is written hourly, and only if something changed. The daemon listens on a unix socket (`/var/run/spinuptracer.sock`, mode 0600) and has no TCP port; the web UI reaches it through a PHP relay that uses Unraid's login and CSRF protection.

## Overhead

The point of the tool is to let disks sleep, so it is built to cost very little.

- One timer. A single 2-second ticker drives sampling, draining the trace buffer, finishing wake records, pruning and saving. There are no per-event wake-ups and no blocking reads.
- Binary trace buffers. Events are decoded from the per-CPU binary buffers rather than the text pipe; field offsets are read from the kernel's `format` files at start.
- It never reads from or writes to array disks.

Measured on a 4-core Intel i3-9300T during video playback (about 5,700 trace events per second): the daemon used 0.67 % of one core and about 15 context switches per second.

| Scenario | CPU (share of one core) | Context switches per second |
|---|---|---|
| Video playback, about 5,700 events/s, i3-9300T | 0.67 % | about 15 |
| Idle array | not yet measured | not yet measured |

The page shows the daemon's own average CPU use on the Tracing card (`cpu_s` in `/api/state`), so you can check it on your hardware.

## Limitations

- No file-level events on ZFS or btrfs array disks. Block-layer and direct-access attribution still work.
- No special handling for LUKS.
- NFS clients are not identified: nfsd is a kernel thread and carries no client, so a remote NFS user shows up as the server-side thread. SMB clients are named (see How it works) when `smbstatus` can map the session.
- Some kernel-internal metadata I/O has no user process behind it, so a wake-up can be attributed to a kernel thread with nothing to link it to.
- Path names are best-effort: they exist only when the file was open in the FUSE server at the time. Otherwise you get an inode number.
- No dashboard tile, no translations, not listed in Community Apps, no CI yet.
- Tracing is on continuously (except while paused); arming it only while a disk is asleep is not implemented.

## Similar tools

Each of these has a different focus. This is a short comparison based on their public descriptions.

- **Unspin** is a hot-file tiering plugin, available in Community Apps, whose spin-up view also attributes wake-ups; it is fanotify-based. If you want to move files between tiers as well as see wakes, use it.
- **Spin Dashboard** is a Docker container that uses `fatrace`.
- **Disk Talkers** polls for open files and file activity.
- **File Activity** uses inotify and records file names.

What Spinup Tracer does differently:

- It works from the block layer and FUSE request ids, so it reports what actually reached the device, including bytes and whether it was file data or metadata.
- It names who dirtied a disk before a delayed kernel-thread write woke it.
- It lists the programs started around a wake-up that did no I/O.
- It keeps per-day sleep statistics.
- It does one thing and never moves or changes files.

## Building from source

Requirements: Go (the version in `go.mod`, currently 1.22), GNU tar, xz and `md5sum`. Works in Git Bash on Windows and on Linux. The daemon uses only the Go standard library.

```
./build.sh                      # dist/spinuptracer-<version>-x86_64-1.txz and dist/spinuptracer.plg
VERSION=2026.12.19 ./build.sh
SKIP_GO=1 ./build.sh            # package without the daemon binary (packaging tests only)
```

`PLUGIN_URL` is the base URL from which the `.plg` downloads the package; it defaults to this repository's latest GitHub release. Set it if you host the two files elsewhere.

Tests:

```
go test ./...
php plugin/test_api.php         # endpoint whitelist and parameter validation
php plugin/test_e2e.php         # relay and 502 behaviour against a fake daemon
```

The tracing tests run against recorded trace fixtures in `internal/trace/testdata/`, so they do not need Unraid or root.

## Project layout

```
cmd/spinuptracerd/        daemon entry point
internal/trace/        tracefs session, binary buffer decoding, self-test
internal/attrib/       correlation of events to processes, process/container lookup
internal/monitor/      disk list, sleep state, wake records, stats, persistence, HTTP API
plugin/                plg template, web page, PHP relay, rc script, event hooks, PHP tests
build.sh               builds the package and the plugin manifest
DESIGN.md              behaviour and rationale
```

## Contributing

Issues and pull requests are welcome. Before sending a change, run `go test ./...` and the two PHP tests. Please keep the daemon to a single timer and to the standard library: low overhead is a feature. If you change how events are attributed, update [DESIGN.md](DESIGN.md) as well.

If something is not captured on your system, an issue with the Tracing card values (lag, event count) and your Unraid version is the most useful starting point.

## License

MIT. See [LICENSE](LICENSE).
