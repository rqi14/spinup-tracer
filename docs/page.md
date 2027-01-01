# The page and its settings

Open **Tools > Spinup Tracer**, or click the gear on the dashboard tile.

[Reading an entry](#reading-an-entry) · [What the words mean](#what-the-words-mean) · [Sections](#the-sections) · [Settings](#settings) · [ZFS](#zfs-experimental) · [If something does not work](#if-something-does-not-work) · [Good to know](#good-to-know)

At the top is how much your disks slept in the period chosen for the timeline, for example "89% asleep in the last 24 hours". It is the average of all disks. Once there are enough records, it also says whether that is more or less than in the 7 days before (or as many days as the timeline shows, if that is more): "4 points vs. the usual 85%". Below are links to the sections.

**Simple / Advanced** at the top changes how much you see. Your browser remembers it.

- **Simple** (at first): plain words for what each program does, and what you can do about it. Each entry begins with a name such as "Container jellyfin"; its technical details are folded.
- **Advanced**: each wake-up is one exact sentence with the program, what started it and the file. The details are open, the plain words are folded. You also see numbers such as the reads and writes of each wake-up and the processor use of Spinup Tracer.

Both show the same records. Nothing is recorded differently.

## Reading an entry

Click an entry in **Top causes** or **Recent wake-ups** to open it. In **Simple** it begins with plain words: what the program does, for example "Program: tar (packs files into one archive, or unpacks them)". If it is known what the program was doing and which setting changes that, **What you can do** names the setting. Otherwise there is no advice, because a guess would only mislead. The one exception: if files of containers or virtual machines are on a hard disk, it says how to move them. The exact commands, and what started them, are under **Technical details**. In **Advanced** it is the other way round: these are shown at once, and the explanation is folded under **In plain words**. You do not need those to find the cause, but they help if you ask somebody.

**Common applications** get an answer of their own: Plex, Jellyfin, Emby, Sonarr, Radarr, Lidarr, Bazarr, Prowlarr, Immich, Nextcloud, qBittorrent, Transmission, Deluge, SABnzbd, NZBGet, Syncthing, Tdarr, Unmanic, Duplicati, Frigate, Navidrome, Audiobookshelf, Komga, Kavita, PhotoPrism, Paperless-ngx, Scrutiny, Home Assistant, Netdata, LazyLibrarian, Calibre-Web, File Browser, FileBrowser Quantum, Resilio Sync, Tvheadend, JDownloader, Medusa, MeTube, HandBrake, Stash, Readarr, Whisparr, Sportarr, Tautulli, Unpackerr, cross-seed, qBit Manage, Media Preview Generator, Channels DVR, ErsatzTV, MiniDLNA, Roon, ZoneMinder, rTorrent, MinIO, Seafile, Kopia, Duplicacy, UrBackup, CrashPlan, Time Machine, Proxmox Backup Server, ClamAV, Telegraf, Dash., Beszel, Glances, smartctl exporter, DiskSpeed and Unraid Config Guardian. They are recognized by the name of the container, by their commands and by the files they use. For these the page tells apart, as far as the recorded command shows it, whether somebody was watching or the application was scanning, making preview pictures or checking files. Where a setting changes just that, it names the setting and what you lose by it. If the record does not show which it was, it says so and gives no advice. Some do everything in one process, for example qBittorrent, Syncthing and Komga: there the record cannot show more.

**Plugins, Unraid itself and other computers** are told apart in the same way where the command or the file shows it. Examples: Recycle Bin adding up sizes, the write test of Fix Common Problems, the scheduled check of File Integrity, the log of the syslog server, the Docker image on an array disk, the backup of a Windows or Mac computer on a share. A tool that asks Unraid for its list of disks, such as a dashboard or Home Assistant, appears as **Unraid API**: which tool it was cannot be seen from the server.

**When an application does its scheduled work** is not shown at first, because Spinup Tracer does not look into other programs. If you set **Read the schedules of your apps** to Yes in the settings, it reads them for Plex, Jellyfin, Sonarr, Radarr, Lidarr and Bazarr. The page then says for a wake-up which task ran at about that time, and under Top causes what is scheduled at the hours at which the application woke disks, for example "Scan Media Library" (daily at 03:15). For Plex and Bazarr only what is set can be read, not when a task really ran. Plex and Jellyfin only write down times that you changed: their default times cannot be shown. Times are those of the server. No key or password is needed. See [Settings](#settings).

Two examples, both made up:

### A media manager that looks through its library

> **Container media-manager**: kept disk1 awake for 24 h in the last 24 hours, 0 wake-ups, about every 20 minutes

**What it means.** The container looks through the folder with your films every 20 minutes. It reads very little. But disk1 only goes to sleep after 30 minutes without any use, and that moment never comes. There are 0 wake-ups because the disk never slept.

**What you can do.** Open the settings of the application in that container and look for a library scan, a refresh or a folder check that runs on a schedule. Let it run less often, for example once a night. Look again a day later: the hours should be lower.

### A photo album that wakes a disk at night

> **Container photo-album**: kept disk2 awake for 5 h in the last 7 days, 9 wake-ups, 7 of them between 03:00 and 04:00; last file `/mnt/disk2/photos/2024/IMG_0412.jpg`

**What it means.** Most wake-ups are at the same hour of the night. That looks like a job that runs by itself, for example a search for new photos. The other two were at other times: perhaps somebody opened the album. A disk that wakes when you look at your photos does what it should.

**What you can do.** Five hours in a week are not much, so you can leave it. If you want fewer wake-ups, look in the settings of the application for a job at that hour and start it at the same time as another job that uses disk2. If the application keeps its database or preview pictures on the array, move those to an SSD pool.

## What the words mean

A name always says first what it is, then which one. Advanced also shows the programs behind it.

| You see | It means |
|---|---|
| **Container** … | One of the applications on Unraid's Docker tab. Change it in the settings of that application. **Unnamed container** … was started without a name; you see the image it was made from. |
| **VM** … | A virtual machine. Which program inside it used the disk cannot be seen from outside. |
| **Plugin** … | A plugin on Unraid's Plugins tab. |
| **Script** … | A file with a list of commands, for example one of yours in User Scripts. |
| **Scheduled job** … | Something the server starts by itself at fixed times. |
| **SSH commands from** … | Somebody, or a program, logged in to the server over the network and ran commands. The address says from which computer. If one computer has several entries, the programs behind the name tell them apart. |
| **SMB access from** …, **NFS access from** … | A computer opened a shared folder of the server. Windows and Mac use SMB. |
| **Parity check**, **Disk rebuild**, **Parity sync** | Unraid reads or writes all disks of the array from beginning to end. |
| **Terminal commands** | Commands typed in a terminal of the server. |
| **Unraid web interface** | Something a page of Unraid did while it was open. |
| **Unraid user shares** | The part of Unraid behind /mnt/user. It is named when the program that asked for a file was not seen. |
| **Program** … | A program that runs on the server itself, outside of a container. |
| **Program that has ended** | It was over before its name could be read. |
| … **, probably** | A guess: it ran just before the disk started, but was not seen using it. |
| **Commands of an unknown script** | Simple steps such as copying, moving or deleting files. The script behind them is not known. |
| … **looked up** (after a file) | The program asked for this name. Whether it also read the file is not known. |
| … **in the command** (after a file) | The file was not seen. The name is from the command. |
| **The system itself** | Unraid looked something up or saved data, and no program was seen behind it. |
| **Cause unknown** | It could not be seen what woke the disk. |
| **parity** | The parity disk must be written each time something is written to an array disk. So the entry names what wrote to the other disk. |

## The sections

Click a heading to fold a section away. Your browser remembers it.

### Disks

A card for each disk that is awake: since when, how long nothing has used it, when it should go to sleep, and which program used it last. With more than 4 disks, those asleep share one line. Only hard disks are listed: those of the array and of hard disk pools.

The **Tracing** card appears when recording does not work or is paused. In **Advanced** it is always there and shows what Spinup Tracer itself costs: processor use as a share of one core, memory, and events that were lost. *Lag* is how old the newest event was when it was read.

### Timeline

One bar per disk, for 6 or 24 hours, 3, 7 or 30 days:

- **green**: asleep
- **orange**: awake. The stronger the colour, the more the disk was used. A pale part means that it was hardly used, but stayed awake. **Shade by use** switches this off.
- **red line**: a wake-up
- **orange stripes**: awake, but it was not recorded yet what used the disk
- **hatched**: not observed, because the plugin was not running.

Point at a part, or tap it, to see its times and what kept the disk awake at that moment. Click an awake part for the list. The strong line of an entry goes from its first use to the last, with the pauses between them if they were shorter than the spin-down delay.

### Recent wake-ups

One line per wake-up, the newest first. Choose a disk, or search the latest 500 by container, script or file. The cause appears about 20 seconds after the wake-up.

Sometimes a disk wakes up **without any read or write being seen**. The entry then says so. What can cause it:

- a tool that asks the disk for its status or temperature, such as Scrutiny or a Home Assistant integration
- the disk itself, which can start for its own reasons
- the USB or SAS controller it is connected to

To find out, switch off one of these tools at a time and see whether the wake-ups stop. The list also names programs that started just before. That is a hint, not proof.

### Top causes

What kept your disks awake in the last 24 hours, 3, 7 or 30 days, the most hours first. For each entry:

- a **bar** for the hours it kept disks awake
- **small columns** for the hours of the day at which it woke disks; point at one to see the hour
- **"3 guessed"** below the wake-ups if the disk started that often without a read or write being seen, and this ran just before
- **"used about every 20 minutes"** if it comes back at a regular interval. After a restart of the plugin it takes a few visits until this shows again.

The hours are the time a disk stayed awake because of it, not the time it was reading or writing. Each use counts with the spin-down delay after it. Two programs can keep a disk awake at the same time, so the hours of the entries overlap and do not add up to the total. An opened entry says how much more the disks could have slept without it, if that is a noticeable part. The hours of a disk that you set to never spin down are not counted, nor is the time of a pause.

"≈" means that part of the time is an estimate, because it is from before the plugin recorded this.

### Suggestions (experimental)

What could have let the disks sleep more in the last 14 days, with the downside of each change. The plugin never makes the change itself. It can suggest:

- to stop or change a program that keeps a disk awake for next to nothing
- to move files of containers or VMs from an array disk to an SSD pool
- to let a disk sleep that is set to never spin down
- to start two jobs at the same time
- to let a script wait until the disks are awake anyway, with [`spinuptracer wait`](command-line.md#let-a-script-wait)
- a longer spin-down delay, if a disk often wakes soon after it fell asleep

The page shows 3 at a time. Most need 3 to 5 days of records, the last one a week. The hours are a careful estimate, at the low end. A suggestion that you followed disappears within 4 days. **Hide** removes one in this browser.

"Nothing to suggest" does not mean that all is well, so look at Top causes too. Some things are never suggested: large scans, programs that come back only every few hours without a schedule on the server, and anything that a computer on your network does.

In **Advanced**, below is a list of the **jobs that woke disks**: those the server starts on a schedule, and those seen at the same time of day on 3 or more days.

**Ask an AI what to change** puts the records and a question into one text to paste into any AI chat. Look through the text first: it contains commands, file names, user names and addresses from your network, and not every password is recognized. If you have an AI agent that can log in to the server, **Copy instructions for an AI agent** is all it needs: it reads the records with the [command line](command-line.md).

### When disks are awake

For each disk that was awake in the last 7 days (the first 6, a link shows the others), 7 days with 24 squares each, one per hour. The stronger the square, the more of that hour the disk was awake. On the right are the share of the recorded time it was asleep and the number of wake-ups. A column of strong squares at the same hour points to a nightly job.

### SSD pool activity (Advanced)

What reads and writes your SSD pools right now, and how fast. It is measured only while the page is open and this section is not folded away. **Pause** freezes the list.

The speeds of the programs are estimates over all SSD pools together. Writes are counted when a program hands them over; the SSD gets them a little later. The work of a program that has just ended counts for the one that started it. This was checked on a btrfs pool only.

### Empty lists

If a list is empty, it says since when the plugin has been recording and that no disk woke up since. That can be good news.

## Settings

**Apply** saves and says "Saved".

**General**

| Setting | Meaning |
|---|---|
| Enable | Turns the recording on or off. |
| Data directory | Where the history is kept. The page shows where it is now. Leave it empty to use `appdata/spinuptracer` on the SSD pool of your `appdata` share, or on the first SSD pool if that share is on the array. |
| Read the schedules of your apps | No at first. With Yes, the page can say when Plex, Jellyfin, Sonarr, Radarr, Lidarr and Bazarr do their scheduled work. |

- Folders under `/mnt/user` and on array disks are refused, so that the plugin never wakes those disks.
- If there is no SSD pool, or your `appdata` share is on a hard disk pool, the history is kept in memory only. **It is then lost when the plugin restarts**: at an update, when the array stops, and when you change the data directory, the reading of schedules or the settings of the API.
- If you choose a folder on a hard disk pool yourself, starting and stopping the plugin can wake that pool.
- The schedules are read from the settings of these apps in their appdata folders, only if the folder is on an SSD pool, and only shortly after a container has used a disk. Those files also hold other settings, but only the names and times of the tasks are kept. Nothing is changed.
- Only root can read the history file. It can contain commands with private data. Known kinds of passwords are replaced by `***`, others are not.

**Dashboard tile**

| Setting | Meaning |
|---|---|
| Show the dashboard tile | Reload the dashboard after you change it. |
| Period on the dashboard | 24 hours, 3, 7 or 30 days. |
| Shade the dashboard by use | Paler where the disk was used less. |
| Rows | **Detailed**, **Compact** or **Automatic**: compact if there are more than 6 disks. |
| Disks on the dashboard | Untick those you do not want to see there. They are still recorded. |

**Other dashboards**: see [Homepage, Prometheus and Grafana](dashboards.md). The port and the key appear once it is on.

**Pause**: stops recording causes for 30 minutes or 2 hours, for example while you copy a lot of files yourself. Asleep and awake are still recorded. It goes on by itself afterwards.

**Diagnostic report**: see [below](#if-something-does-not-work).

## ZFS (experimental)

Without a setting, the program that reads from a sleeping ZFS disk is named, but not the file, and not the program that writes. An experimental setting adds the open file and the program that wrote.

**It was only tested in a virtual machine. If you use ZFS, please try it and [tell us how it went](https://github.com/rqi14/spinup-tracer/discussions), also when it works.**

It needs Unraid 7.4 (ZFS 2.4). Open the terminal with the `>_` button at the top right of Unraid's page, and paste these two lines. The first adds the setting to the settings file, the second restarts Spinup Tracer:

```
echo 'ZFS="enable"' >> /boot/config/plugins/spinuptracer/spinuptracer.cfg
/usr/local/emhttp/plugins/spinuptracer/scripts/rc.spinuptracer restart
```

To turn it off, do the same with `disable` instead of `enable`. Use the second line again after you made, imported or exported a pool, or replaced a dataset.

It cannot tell who started a scrub (the check of a whole pool), the name of a file that is closed already, or who wrote to a file that a program keeps mapped into its memory. Not tested: disks of the array, and access through user shares.

## If something does not work

If the plugin does not run, the page says why and shows its log. You get the same at any time in the settings: **Diagnostic report**, click **Show**, then **Copy report**. Look through it, then paste it into an [issue](https://github.com/rqi14/spinup-tracer/issues/new/choose). The log is kept in memory, so it is gone after a restart of the server.

If wake-ups are missing, add the numbers of the **Tracing** card (choose **Advanced**) and your Unraid version.

## Good to know

- **File names.** If the full path is not known, you may see only the end of it (`…/name`), the path from the command, or a number that the file system uses for the file. This happens with containers that see the disk under another path, and with files that were opened long before.
- **btrfs pools** of several disks: a wake-up can lack the file.
- **Computers on the network.** SMB shows the user and the computer if Samba, Unraid's SMB server, knows them. NFS shows the address. If you turn NFS on while the plugin runs, addresses appear after its next start.
- **Encrypted disks** (LUKS) have no special support.
- **Install without internet access on the server**: download both files of the [latest release](https://github.com/rqi14/spinup-tracer/releases/latest). Put the `.txz` file into `/boot/config/plugins/spinuptracer/` on the server. Then install the `.plg` file at **Plugins > Install Plugin** by its path.
