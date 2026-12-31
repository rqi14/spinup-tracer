# Development

## Build

You need Go (the version in `go.mod`), GNU tar, xz and `md5sum`. It works on Linux and in Git Bash on Windows. The program uses only Go's standard library. Commit your changes first: only what is committed goes into the package. The build downloads the newest Go and a tool that looks for known vulnerabilities.

```
./build.sh                      # makes the package (.txz) and spinuptracer.plg in dist/
VERSION=2026.12.19 ./build.sh   # with this version instead of today's date
SKIP_GO=1 ./build.sh            # without the program, only to test the packaging
```

`PLUGIN_URL` is the address from which the `.plg` downloads the package. The default is the GitHub release of that version in this repository. Set it if you host the two files elsewhere.

## Tests

```
go test ./...
php plugin/test_api.php         # which requests the page may send, and their parameters
php plugin/test_e2e.php         # passing requests on to the program, and what happens when it does not answer
node plugin/test_words.js         # the plain words for causes, and the common apps
bash plugin/test_wait.sh        # the command "spinuptracer wait"
bash plugin/test_rc.sh          # which settings restart the program (Linux)
bash plugin/test_plg.sh         # an update that fails, a program that does not stop (Linux)
```

The tracing tests use recorded events in `internal/trace/testdata/`, so they need neither Unraid nor root.

## Where things are

```
cmd/spinuptracerd/     start of the program, and how it gives up root
internal/trace/        reading the kernel's events, self-test
internal/attrib/       which program, container and file is behind an event
internal/helper/       the small process that keeps root, and what it may be asked
internal/monitor/      disks, wake-ups, statistics, suggestions, history, API
internal/appconf/      the schedules of apps such as Sonarr, if the user allows it
internal/httpd/        the small web server for the socket and the optional port
plugin/                plugin file, page, dashboard tile, widget, command, start and stop scripts, tests
docs/                  the user documentation, pictures, the Grafana dashboard
DESIGN.md              how it works and why
```

## Contribute

[Issues](https://github.com/rqi14/spinup-tracer/issues/new/choose) and pull requests are welcome. Please run the tests before you send a change.

Keep the program to a single timer and to the standard library: low overhead is a feature. If you change how a wake-up gets its cause, update [DESIGN.md](../DESIGN.md) as well.

## Test versions

The branch `test` holds one file, `spinuptracer.plg`, which is what people who try the next version install and update from:

```
https://raw.githubusercontent.com/rqi14/spinup-tracer/test/spinuptracer.plg
```

A test version is built from `dev` with `UPDATE_URL=https://raw.githubusercontent.com/rqi14/spinup-tracer/test`. Its package is a pre-release of its own, because published files cannot be replaced. With each finished version, its normal `.plg` goes into the branch too: that takes everybody back to the normal address.
