# Command line and API

You do not need this page to use the plugin. It is for scripts, AI agents, and people who like the terminal.

The plugin installs the command `spinuptracer`. It prints the same records as the page. All times are those of the server.

```
spinuptracer culprits [--days 7] [--disk disk1]      # start here: what keeps the disks awake and wakes them
spinuptracer wakes [-n 20] [--since 24h] [--disk disk1] [-v]    # the latest wake-ups
spinuptracer wake <id> [-v]                          # one wake-up; -v: commands, what started them, files
spinuptracer timeline [--hours 24] [--disk disk1]    # when each disk was awake or asleep
spinuptracer stats [--days 7]                        # sleep and wake-ups per day
spinuptracer state                                   # the disks and the recording now
spinuptracer advice                                  # experimental: suggestions, each with its downside
spinuptracer wait <disk>... [--any] [--max 20h]      # experimental: see below
spinuptracer pause <minutes> | resume                # stop recording causes for a while, 720 minutes at most
spinuptracer note <minutes> <text...>                # mark the next minutes as expected; Top causes leaves them out
spinuptracer help
```

Add `--json` to a command that shows records to get JSON, a format for programs.

Exit status: 0 it worked, 1 the request was refused (the reason is printed), 2 the plugin is not running, 64 the command was typed wrongly.

## An example

The names are made up. `find` looks for files by name, `rsync` copies folders.

```
$ spinuptracer culprits --days 7
Container backup  kept awake 14.2h (9.6h alone)  woke 12x  disks: disk1=9 disk2=3  hours: 03(11) 04(1)  last: 2026-01-09 03:02:11  e.g. #418  programs: find, rsync
    11x  find in container "backup" ← /bin/sh /scripts/nightly.sh  [user-share]  e.g. #418
    1x  rsync in container "backup"  [write-back]  e.g. #402
Container torrent  kept awake 6.0h (5.1h alone)  woke 0x
```

The container `backup` kept disks awake for 14.2 hours, and for 9.6 of them nothing else used the disks. It woke disks 12 times, 11 of them between 3 and 4 o'clock (`03(11)`). `←` means "started by". `#418` is a number you can look up:

```
$ spinuptracer wake 418 -v
#418  2026-01-09 03:02:11  disk1  Container backup (program: find) | find in container "backup" listed /mnt/disk1/photos through the user share; started by /bin/sh /scripts/nightly.sh
    reads 12, writes 0
    trigger: pid 4121 find in container "backup" via fuse
    cmd: find /media -name Thumbs.db
    started by: /bin/sh /scripts/nightly.sh ← crond
    process: find in container "backup" via fuse, 311 requests, 0 KB read, 0 KB written
```

So a nightly script, started by the scheduler (`crond`), looked for files named `Thumbs.db`.

The word in brackets says how the program reached the disk:

| Word | Meaning |
|---|---|
| `user-share` | Through a user share (`/mnt/user/...`). |
| `direct` | On the disk itself (`/mnt/disk1/...`). |
| `write-back` | The program wrote earlier, and the system saved data to the disk later: probably the same data. |
| `kernel` | Only the system itself was seen. |
| `no-io` | No read or write was seen. The program named started just before: a guess. |
| `unseen` | The disk was used, but the program was not seen. |
| `array` | The array itself: a parity check, a rebuild. |
| `no-io/unknown` | No read or write was seen, and no program stood out. |
| `unattributed` | Recording was paused, or the record is an old one. |

## Let a script wait

Experimental. A script that is not urgent can wait until its disks are awake anyway, instead of waking them. Put this below `#!/bin/bash` and below all the lines at the top that begin with `#`, because User Scripts reads its settings from those:

```
spinuptracer wait disk2 --max 20h
```

- Name every disk that the script uses. It waits until all of them are awake at the same time, or with `--any` until one is.
- After `--max` (`90m`, `20h`, `2d`; 20 hours if you leave it out) the script goes on in any case. It is delayed, never skipped.
- If the plugin is not running, or does not know the disk, the script goes on at once with a warning.
- **Keep the script on the flash drive, as User Scripts does.** A script below `/mnt`, or one that works in a folder there, does not wait, because the array could not stop until it ends.
- **Let the script check that its folders are there before it does anything.** If the array is stopped meanwhile, it goes on waiting, and after the time is up it goes on even if the array is still stopped.
- It does not work inside a container.

It looks once a minute and does not touch a disk for that.

## API

The same data is available over a socket on the server, `/var/run/spinuptracer.sock`, which only root can use. For example with `curl`, a tool that sends web requests:

```
curl --unix-socket /var/run/spinuptracer.sock 'http://x/api/culprits?format=text'
```

The answer is JSON. Where `format` is listed, `format=text` gives short lines of text. Errors are always JSON. Parameters go into the address; request bodies are not accepted. Numbers in brackets are the defaults.

| Endpoint | Parameters | Returns |
|---|---|---|
| `GET /api/state` | `format` | Per disk: state, since when, `delay_s` (spin-down delay, 0 = never), and while awake `idle_s` and `last` (the program that used it last). Also the health and cost of the recording: `trace_ok`, `cpu_pct` (60 seconds, percent of one core), `rss_kb`, `events_per_s`, `lost_events`. `history_dir` (empty = in memory only) and `recorded_from`. |
| `GET /api/culprits` | `days` 1..90 (7), `disk`, `limit` 1..100 (20), `expected` 0/1, `format` | What kept the disks awake, most hours first; see below. |
| `GET /api/advice` | `format` | Experimental; see below. |
| `GET /api/wakes` | `disk`, `since` (unix seconds, or `90m`, `24h`, `7d`), `limit` 1..500 (100), `verbose` 0/1, `format` | Wake-ups, newest first. `verbose=1` adds the details to the text. |
| `GET /api/wakes/<id>` | `verbose`, `format` | One wake-up. |
| `GET /api/timeline` | `hours` 1..720 (24), `disk`, `format` | Per disk; see below. |
| `GET /api/holders` | `disk`, `hours` 1..720 (24) | Who kept one disk awake and when; see below. |
| `GET /api/stats` | `days` 1..90 (7), `format` | Per disk and day: minutes asleep and awake, share asleep of the observed time, wake-ups, longest sleep that began that day. |
| `GET /api/pool-io` | | SSD pools: bytes per second per device and per program. The first request starts the measurement (`ready` is false for a few seconds). It stops 10 seconds after the last request. |
| `GET /api/notes` | | Notes and pauses. |
| `GET /api/summary`, `/api/widget` | `hours` 1..720 (24) | Experimental, for [other dashboards](dashboards.md). |
| `GET /api/metrics` | | Experimental, for [Prometheus](dashboards.md#prometheus-and-grafana). |
| `POST /api/pause`, `/api/resume`, `/api/note` | `minutes` 1..720 (60, for a note 10); `text` 1..200 characters, for a note | Pause, resume, or mark the next minutes as expected. |

**`/api/culprits`**: one entry per container, VM, plugin, script or program (`type`, `name`, `who`, and `programs` where `who` does not name them).

- `kind` (see above), `cmd` (the command seen last), `runs` (what a script ran), `by` (what started it), `apps` (disk and share, if it uses files of containers or VMs there)
- `awake_h`: hours it held disks awake, all disks added up; `awake_per_disk`
- `alone_h`: of these, hours in which nothing else did
- `estimated`: part of it is from before the recording, so `awake_h` is a minimum and `alone_h` means nothing
- `uses`: separate periods of use; `every_s`: seconds between visits, if they are regular
- wake-ups: `count`, `per_disk`, `first`, `last`, `hours` (24 numbers, one per hour of the day), `example`, `remotes`, `parts` (the different ways, each with `who` and `kind`)
- for the whole answer: `awake_h` per disk, and `recorded_from`. Before that time, a wake-up counts as one spin-down delay.

Times covered by a note or a pause are left out unless `expected=1`.

**`/api/advice`**

- `advice`: up to ten suggestions, the most useful first: `id`, `kind` (`files`, `never`, `idle`, `together`, `wait`, `delay`), `text`, `how`, `lose` (the downside), `hours` (more sleep in the period, all disks added up; below 0 for less), `saves_per_week` (wake-ups; below 0 for more), `days`
- `note`: why there are none, or not more yet; `recorded_days` and `needed_days` for those about jobs
- `fixed`: jobs that woke disks (`at`, `who`, `woke` per disk, `days`, `last`; with `schedule` and `cron` if the server started them)

It is worked out at most every 10 minutes.

**`/api/timeline`**

- `segments`: `{t0,t1,state}` with `awake`, `asleep` or `unknown` (not observed). A restart of up to 15 seconds is not shown as a gap if the state is the same before and after.
- `wakes`: the wake-ups, with `who` and `summary`
- `busy` (array disks): `{from,step,pct}`, the percentage of each 5 minutes with reads or writes; `-1` = asleep or not known
- `slept_s`, `seen_s`: seconds asleep and seconds observed
- `usual`: share asleep in the 7 days before (or as long as `hours`, if that is more). Left out if less than 90% of that time was observed.

**`/api/holders`**

- `users`: `who`, `programs` (where `who` does not name them), `type`, `cmd` (the command), `runs` (what a script ran), `by` (what started it), `remotes` (computers it came from), `file` (used last), `spans` (first and last access of each period of use)
- `hold`: seconds an access keeps the disk awake; before `hold_since` it was `hold_was`
- `from`: nothing is known before; `never`: the disk is set to never spin down
