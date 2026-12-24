# KML Viewer

A single-binary, cross-platform KML viewer and point editor. It embeds its entire web UI (including Leaflet), so there is nothing to install besides the binary and no internet connection required when using a local map server such as [MapMyGo](https://github.com/skinnyrad/MapMyGo).

## Features

- **View KML** — loads standard KML point `Placemark`s, `Folder`s, `Style`/`StyleMap` references, inline styles, and `ExtendedData`. Handles `Point` and `MultiGeometry/Point`.
- **Edit existing points** — drag markers on the map or edit name, description, latitude, longitude, icon shape, color, scale, and label visibility in the side panel.
- **Add custom points** — choose an icon and color in the map toolbar, enable **+ Add point**, and click anywhere on the map. Nine marker shapes are built in: pin, circle, square, diamond, triangle, star, flag, home, cross.
- **Delete points** — via the Delete button or the Delete/Backspace key when a point is selected.
- **Picked Points (subset export)** — individually collect points of interest into a separate list and write just those points to a new `.kml` file, without modifying the loaded KML. Use the **+** button beside any row in the Points list, **+ Pick** in Selected Point, or **Pick filtered** to add all points matching the current filter. Picked points get a green check badge on the map. In the **Picked Points** panel you can remove individual points, clear the list, name the output KML, and **Export KML** (download) or **Save As...** (write to a path on the viewer's machine). The picked list persists in browser local storage.
- **Resizable panels** — drag either seam in the sidebar to adjust the vertical sizes of Points, Selected Point, and Picked Points; double-click a seam to even out the two adjacent panels.
- **Save / Export KML** — write back to the original file (`Save`), save to any path on the machine running the viewer (`Save As...`), or download a `.kml` file (`Export`). KML is written with per-point `Style`, `LabelStyle`, `ExtendedData`, and `Point/coordinates`.
- **Local map server support** — point the viewer at a local tile server, with a ready-made preset for MapMyGo (`http://127.0.0.1:3857/tiles/{z}/{x}/{y}.png`) and support for any XYZ tile URL template.

## Quick start

```sh
go build -o kmlviewer .
./kmlviewer                     # opens http://127.0.0.1:8080/ in your browser
./kmlviewer -file sample.kml    # load a KML file at startup
./kmlviewer -port 9000 -open=false
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `-host` | `127.0.0.1` | Interface to listen on |
| `-port` | `8080` | Port (`0` picks a free port) |
| `-open` | `true` | Open the UI in the default browser |
| `-file` | `""` | KML file to load on startup |

## Using with MapMyGo (local, offline maps)

[MapMyGo](https://github.com/skinnyrad/MapMyGo) serves raster PNG tiles from MBTiles and PMTiles files, including vector tile files rendered server-side, so it works directly as a Leaflet basemap:

```sh
# Start MapMyGo serving your local tile file
mapmygo serve alabama.mbtiles        # listens on http://127.0.0.1:3857/

# In another terminal, start KML Viewer
./kmlviewer -file mypoints.kml
```

In KML Viewer, click **Settings**, choose **MapMyGo local server (localhost:3857)**, and click **Apply**. You can also enter any other local tile URL template using `{z}`, `{x}`, and `{y}` placeholders, along with custom attribution and max zoom. Tile settings are saved in browser local storage.

By default the viewer uses OpenStreetMap online tiles, which require internet access.

## How files work

- **Open KML** uploads a `.kml` file from your computer (works from any browser).
- **Save As...** (top bar), **Save** on an unsaved document, and **Save As...** in **Picked Points** open a native OS Save dialog so you can browse to a folder instead of typing a path. The dialog runs on the machine hosting the KML Viewer process (normally the same machine as your browser). It uses `osascript` on macOS, PowerShell on Windows, and `zenity`/`kdialog` on Linux. If no GUI dialog is available, the app falls back to a typed-path dialog.
- **Open Path...** reads a file by typed path on the machine running the KML Viewer process.
- Changes are also autosaved to the server's in-memory document, so reloading the browser tab does not lose work. Use **Save**, **Save As...**, or **Export** to persist to disk.

## Cross-compiling

The project is pure Go (`CGO_ENABLED=0`) with embedded static assets, so one source tree builds for Linux, macOS, and Windows on amd64 and arm64.

Build all targets at once:

```sh
./scripts/build.sh
# or: make cross GOOS=windows GOARCH=amd64
```

Build a single target directly:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/kmlviewer_linux_arm64 .
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/kmlviewer_darwin_arm64 .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/kmlviewer_windows_amd64.exe .
```

The `.github/workflows/build.yml` workflow runs `go vet`, `go test`, and packages release archives for all six platforms.

## Project layout

| Path | Contents |
| --- | --- |
| `main.go` | CLI flags, HTTP listener, browser launch |
| `internal/kml/` | KML parsing and serialization |
| `internal/server/` | HTTP API and embedded web assets |
| `internal/server/web/` | Leaflet-based UI (`index.html`, `app.css`, `app.js`, `vendor/`) |
| `scripts/build.sh` | Cross-compilation script |
| `sample.kml` | Example KML with multiple marker styles |

Run `go vet ./... && go test ./...` to validate.
