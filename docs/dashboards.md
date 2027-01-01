# Homepage, Prometheus, Grafana and other programs

Experimental: names and options may still change.

Turn on **API for Homepage, Grafana and others** in the settings of Spinup Tracer and click **Apply**. The port (8479) and a random key appear there.

**What others can see.** With the key: times, numbers, disk names and whether a disk is asleep. No names of programs, files or users. Nothing can be changed. Without the key there is only an empty page.

**Keep it inside your network.** The connection is not encrypted, so do not open the port to the internet. Whoever can open your Homepage can read the key in its page.

If your history is kept in memory only (see [Settings](page.md#settings)), it is lost when you change these settings, because the plugin restarts.

## Homepage: the timeline

For [Homepage](https://gethomepage.dev). The settings have a button that copies this for `services.yaml`, with your address and key filled in:

```yaml
- Unraid:
    - Disk sleep:
        icon: mdi-harddisk
        widget:
          type: iframe
          src: http://<server>:8479/widget#hours=24&theme=dark&key=<key>
          classes: h-60
```

`classes` sets the height (`h-40`, `h-60`, `h-96`, ...), and the bars grow to fill it. All other options go into the address after the `#`, joined with `&`:

| Option | Meaning |
|---|---|
| `key` | The API key. |
| `hours` | How far back, 1 to 720. Default 24. |
| `style` | `quiet` (default): a faint line, with colour only where the disk was awake. `wave`: the busier the disk, the higher. `tiles`: up to 32 tiles for equal parts of the time. `unraid`: like the tile on Unraid's dashboard, with one line per disk if there are more than 6 and `show` is not set. |
| `show` | What to show, separated by commas: `summary` (the numbers at the top), `disk` (state and sleep of each disk), `last` (its latest wake-up), `axis` (the times). Default: all but `last`; with `style=unraid` all. Empty (`show=`): names and bars only. |
| `disks` | Only these, for example `disks=disk1,disk2`. |
| `bar` | Height of the bars in pixels, 2 to 200. Default: what fits. |
| `size` | Size of the text in percent, 50 to 300. |
| `theme` | `dark` (default) or `light`: the colour of the text. |
| `color` | The colour of awake time: a name as for `color` in Homepage's `settings.yaml` (`slate`, `teal`, `violet`, ...). Default: the colour of the text. Not with `style=unraid`; use `awake` there. |
| `text`, `background`, `asleep`, `awake`, `wake` | Your own colours, as hex without `#`: `awake=38bdf8`. The background is transparent by default. `wake` is the mark of a wake-up in `style=unraid`. |
| `shade` | `0`: show only whether the disk was awake, not how much it was used. |

**If it stays empty:**

- Use the IP address of the server. For some names, such as all that end in `.dev` or `.app`, browsers insist on https, which this port does not speak.
- If you open Homepage itself over https, the browser refuses a page over http. Put the port behind your reverse proxy too.

## Homepage: numbers only

```yaml
- Unraid:
    - Disk sleep:
        icon: mdi-harddisk
        widget:
          type: customapi
          url: http://<server>:8479/api/summary
          refreshInterval: 60000
          headers:
            X-API-Key: <key>
          mappings:
            - field: asleep_pct
              label: Asleep (24 h)
              suffix: "%"
            - field: usual_pct
              label: Usual
              suffix: "%"
            - field: wakes
              label: Wake-ups
            - field: last_wake
              label: Last wake-up
              format: relativeDate
```

For one line per disk (`awake, slept 75%`), use this instead of `mappings` above:

```yaml
          display: dynamic-list
          mappings:
            items: disks
            name: name
            label: text
```

| Field | Meaning |
|---|---|
| `asleep_pct` | Share of the time that the disks slept, in the last 24 hours. For another period add `?hours=` (1 to 720) to the address. |
| `usual_pct`, `change_pp` | The same for the 7 days before (or as long as `hours`, if that is more), and the difference in percentage points. `null` if not known. |
| `wakes`, `last_wake` | Wake-ups in that time, and when the latest was. |
| `disks_asleep`, `disks_awake`, `disks_total` | Now. |
| `disks` | Per disk: `name`, `state`, `asleep_pct`, `slept_h`, `wakes`, `text`. |

## Prometheus and Grafana

```yaml
scrape_configs:
  - job_name: spinuptracer
    scrape_interval: 60s
    authorization:
      credentials: <key>
    static_configs:
      - targets: ["<server>:8479"]
```

In Grafana, import [grafana.json](grafana.json): when each disk was asleep, its sleep per day and its wake-ups.

| Metric | Meaning |
|---|---|
| `spinuptracer_disk_asleep` | 1 = asleep, 0 = awake |
| `spinuptracer_disk_asleep_seconds_total` | Time asleep |
| `spinuptracer_disk_observed_seconds_total` | Time observed |
| `spinuptracer_disk_used_seconds_total` | Time with reads or writes, array disks only |
| `spinuptracer_disk_wakeups_total` | Wake-ups |
| `spinuptracer_tracing_ok` | 1 = causes are being recorded |
| `spinuptracer_lost_events_total` | Events that were lost before they could be read |

The totals start at 0 when the plugin restarts.

## Anything else

Three addresses, for whatever can read one of them:

| Address | What it gives |
|---|---|
| `http://<server>:8479/api/summary` | The numbers as JSON, with the fields [above](#homepage-numbers-only). `?hours=` sets the period. |
| `http://<server>:8479/metrics` | The same kind of numbers in the format of Prometheus, see [Prometheus and Grafana](#prometheus-and-grafana). |
| `http://<server>:8479/widget#key=<key>` | The timeline as a web page, for an iframe. It takes the [options](#homepage-the-timeline) of the Homepage timeline. |

The first two need the key in a header, either `X-API-Key: <key>` or `Authorization: Bearer <key>`. To try it:

```bash
curl -H "X-API-Key: <key>" http://<server>:8479/api/summary
```

### Home Assistant

In `configuration.yaml`, then restart Home Assistant:

```yaml
rest:
  - resource: http://<server>:8479/api/summary
    headers:
      X-API-Key: <key>
    scan_interval: 60
    sensor:
      - name: Unraid disks asleep 24 h
        value_template: "{{ value_json.asleep_pct }}"
        unit_of_measurement: "%"
      - name: Unraid disks awake now
        value_template: "{{ value_json.disks_awake }}"
      - name: Unraid disk1
        value_template: "{{ (value_json.disks | selectattr('name', 'eq', 'disk1') | first).state }}"
```

For the timeline, add a Webpage card with the `/widget` address. If you open Home Assistant over https, that address needs https too: put the port behind your reverse proxy.
