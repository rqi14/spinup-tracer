"""Prints the README of this branch. Usage: report.py downloads.csv releases.csv
downloads.csv has a line for every change of a count; releases.csv has version,published."""
import csv, sys
from datetime import datetime, timedelta


def when(s):
    return datetime.strptime(s[:16], "%Y-%m-%dT%H:%M")


def bar(n, top):
    return "█" * round(24 * n / max(top, 1)) or ("▏" if n else "")


def report(rows, releases):
    count, total, first = {}, {}, None   # total: package downloads at the end of each day
    for r in rows:
        count[r["release"], r["file"]] = int(r["downloads"])
        now = when(r["time"])
        s = sum(n for (_, f), n in count.items() if f == "txz")
        if first is None or now == first[0]:
            first = (now, s)
        total[now.date()] = s
    days, before, d = [], first[1], first[0].date()
    while d <= now.date():
        n = total.get(d, before)
        days.append((f"{d.day} {d:%b}", n - before))
        before, d = n, d + timedelta(days=1)
    days = days[-30:]
    versions = sorted((when(t), v) for v, t in releases if (v, "txz") in count)
    best = max(versions, key=lambda x: count[x[1], "txz"])[1]
    out = ["# Downloads", "", f"Last change: {now:%Y-%m-%d %H:%M} UTC", "",
           f"- **At least {count[best, 'txz']} servers**: a server downloads each version once, and {best} has the most downloads.",
           f"- **{before} package downloads** in total, new installs and updates. GitHub does not tell them apart.", ""]
    out += ["## Per day", "", "| Day (UTC) | Package downloads | |", "|---|--:|:--|"]
    top = max(n for _, n in days)
    out += [f"| {d} | {n} | {bar(n, top)} |" for d, n in reversed(days)]
    out += ["", f"Counted since {first[0]:%Y-%m-%d %H:%M} UTC. A download counts for the day on which the new number was read.", "",
            "## Per version", "",
            "| Version | Package downloads | | Per day while newest | Was the newest for | Published (UTC) | .plg downloads |",
            "|---|--:|:--|--:|--:|---|--:|"]
    ends = [t for t, _ in versions[1:]] + [now]
    for (t, v), end in reversed(list(zip(versions, ends))):
        h = max((end - t).total_seconds() / 3600, 0)
        n = count[v, "txz"]
        out.append(f"| {v[5:]} | {n} | {bar(n, count[best, 'txz'])} | {f'{n * 24 / h:.0f}' if h >= 24 else '–'} | "
                   f"{f'{h / 24:.1f} days' if h >= 24 else f'{h:.1f} h'} | {t:%m-%d %H:%M} | {count.get((v, 'plg'), 0)} |")
    out += ["", ".plg downloads are mostly update checks."]
    return "\n".join(out) + "\n"


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8", newline="\n")
    with open(sys.argv[1], newline="") as a, open(sys.argv[2], newline="") as b:
        sys.stdout.write(report(list(csv.DictReader(a)), list(csv.reader(b))))
