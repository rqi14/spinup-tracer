"""Draws downloads.csv (see workflows/downloads.yml) as downloads.svg: all package downloads over time.
Usage: downloads_svg.py downloads.csv downloads.svg"""
import csv, sys
from datetime import datetime, timedelta, timezone

W, H, L, R, T, B = 760, 280, 56, 64, 84, 34   # size and margins of the plot


def read(path):
    """Total of all package (txz) downloads after each recorded time. A line in the file means: this count changed."""
    counts, points = {}, []
    with open(path, newline="") as f:
        for r in csv.DictReader(f):
            if r["file"] != "txz":
                continue
            counts[r["release"]] = int(r["downloads"])
            t = datetime.strptime(r["time"], "%Y-%m-%dT%H:%MZ").replace(tzinfo=timezone.utc)
            if points and points[-1][0] == t:
                points.pop()
            points.append((t, sum(counts.values())))
    first = min(counts)[:10]   # releases are named after their date
    return datetime.strptime(first, "%Y.%m.%d").replace(tzinfo=timezone.utc), points


def nice(top):
    """A round step that divides 0..top into 3 to 5 parts."""
    step = 1
    while True:
        for m in (1, 2, 5):
            if top / (step * m) <= 5:
                return step * m
        step *= 10


def draw(start, points):
    end, total = points[-1]
    step = nice(max(total, 1))
    top = step * -(-total // step) or step
    span = max((end - start).total_seconds(), 1)
    x = lambda t: L + (t - start).total_seconds() / span * (W - L - R)
    y = lambda n: H - B - n / top * (H - T - B)
    day = lambda t: f"{t.day} {t:%b}"
    line = lambda ps: " ".join(f"{x(t):.1f},{y(n):.1f}" for t, n in ps)
    o = [f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" width="{W}" height="{H}" role="img" '
         f'aria-label="{total:,} downloads until {day(end)} {end.year}">',
         "<style>text{font:12px system-ui,-apple-system,'Segoe UI',sans-serif;fill:#59636e}"
         ".bg{fill:#fff;stroke:#d1d9e0}.big{font-size:26px;font-weight:600;fill:#1f2328}.end{font-weight:600;fill:#1f2328}"
         ".grid{stroke:#d1d9e0}.line{fill:none;stroke:#2a6fdb;stroke-width:2;stroke-linejoin:round;stroke-linecap:round}"
         ".area{fill:#2a6fdb;opacity:.1}.dot{fill:#2a6fdb;stroke:#fff;stroke-width:2}"
         "@media(prefers-color-scheme:dark){text{fill:#9198a1}.bg{fill:#0d1117;stroke:#3d444d}.big,.end{fill:#f0f6fc}"
         ".grid{stroke:#3d444d}.line{stroke:#6ea8fe}.area{fill:#6ea8fe}.dot{fill:#6ea8fe;stroke:#0d1117}}</style>",
         f'<rect class="bg" x=".5" y=".5" width="{W-1}" height="{H-1}" rx="6"/>',
         f'<text class="big" x="20" y="40">{total:,} downloads</text>',
         f'<text x="20" y="60">New installs and updates together, until {day(end)} {end.year}, {end:%H:%M} UTC</text>']
    for n in range(0, top + 1, step):
        o.append(f'<line class="grid" x1="{L}" x2="{W-R}" y1="{y(n):.1f}" y2="{y(n):.1f}"/>'
                 f'<text x="{L-8}" y="{y(n)+4:.1f}" text-anchor="end">{n:,}</text>')
    days = max((end - start).days, 1)
    every = next((d for d in (1, 2, 7, 14, 30, 60, 90, 180, 365) if days / d <= 8), 730)
    t = start
    while t <= end:
        o.append(f'<text x="{x(t):.1f}" y="{H-12}" text-anchor="middle">{day(t)}</text>')
        t += timedelta(days=every)
    area = [(start, 0)] + points
    o.append(f'<polygon class="area" points="{line(area)} {x(end):.1f},{y(0):.1f}"/>')
    if points[0][0] > start:   # before the counts were recorded only the start is known
        o.append(f'<polyline class="line" stroke-dasharray="2 6" points="{line([(start, 0), points[0]])}"/>')
    o.append(f'<polyline class="line" points="{line(points)}"/>')
    o.append(f'<circle class="dot" cx="{x(end):.1f}" cy="{y(total):.1f}" r="5"/>'
             f'<text class="end" x="{x(end)+10:.1f}" y="{y(total)+4:.1f}">{total:,}</text></svg>')
    return "\n".join(o) + "\n"


if __name__ == "__main__":
    svg = draw(*read(sys.argv[1]))
    with open(sys.argv[2], "w", encoding="utf-8", newline="\n") as f:
        f.write(svg)
