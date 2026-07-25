<p align="center">
  <img src="./shared/areyousad.svg" alt="areyousad Logo" width="128">
</p>

# areyousad

A high-performance Bandwidth Counter and Down Detector written in Go, featuring eBPF-powered network interface and process socket monitoring, multi-target anchoring, and SQLite persistence.

## Features

- **Bandwidth Monitoring**: eBPF TCX (Traffic Control Express) hook for per-interface RX/TX bytes and packets, plus `fentry` tracing of `tcp_connect`/`tcp_close` for per-process attribution.
- **Down Detector**: HTTP / HTTPS / TCP probing with auto-detection of IP vs domain.
- **State Machine**: In-memory state machine with robust hysteresis (3 fails → DOWN, 2 successes → UP).
- **Network Anchoring**: Multiple anchor targets (e.g. 1.1.1.1, 8.8.8.8) to suppress false positives during local network outages.
- **Automated Rollups & Retention**: SQLite-backed storage using pure-Go `modernc.org/sqlite` with WAL mode, background aggregation (1-second raw samples rolling up to 1-minute and 1-hour intervals), and automatic retention cleanups (1h / 7d / 24h / 90d).
- **Desktop Notifications**: Native desktop alerts via `notify-send` (Wayland/X11 friendly).
- **Waybar Integration**: Real-time status JSON output at `/tmp/areyousad_status.json`.
- **Fancy TUI (`areyousad-tui`)**: Interactive terminal UI built with Bubble Tea and Lipgloss featuring real-time target status, bandwidth sparklines, auto-detected interface selection, and a scrollable, searchable process list with adjustable refresh (1-5s) and pause capabilities.

## TUI Usage (`areyousad-tui`)

The TUI runs as a separate standalone binary reading from the monitoring database:

```bash
make build-tui
./areyousad-tui -db monitor.db
```

### Keybindings

- `Tab`: Switch focus between panels (Targets, Bandwidth, Processes)
- `p`: Pause / resume live updates
- `+` / `-`: Increase / decrease refresh rate (1s to 5s)
- `i`: Open network interface selector (defaults to primary auto-detected)
- `/`: Filter / search active process list
- `q` / `Ctrl+C`: Quit TUI

## Planned: Systemd Monthly Network Usage Service

A future milestone is the introduction of `areyousad-user-usage.service` — a systemd user service that aggregates SQLite metrics to track monthly data usage per wireless network (SSID/BSSID) and ethernet interface, alerting users when approaching data caps.

## Build

Requires `clang` and kernel headers for eBPF compilation (`bpf2go`).

```bash
make generate  # generates eBPF Go bindings
make build     # builds ./areyousad
```

## Run

eBPF features require root privileges (`sudo` / `CAP_BPF`, `CAP_PERFMON`, `CAP_NET_ADMIN`).

```bash
sudo ./areyousad -config config.toml -db monitor.db
```

## Waybar integration

Add to `~/.config/waybar/config`:

```jsonc
"custom/areyousad": {
    "exec": "cat /tmp/areyousad_status.json",
    "interval": 2,
    "format": "{text}",
    "tooltip": "{tooltip}",
    "class": "custom-areyousad"
}
```

Optional styling in `style.css`:

```css
#custom-areyousad.down {
    color: #ff5555;
}
#custom-areyousad.up {
    color: #50fa7b;
}
```

## Configuration

See [`config.toml`](./config.toml) for the full schema and advanced settings (including anchor targets, bandwidth interfaces, and alert webhooks). The minimum required configuration:

```toml
[[targets]]
name = "Google"
target = "https://google.com"
```

## Testing

```bash
make tidy && make fmt && make vet && go test ./...
# BDD tests:
go test -v -run TestBDD ./internal/bdd/...
```

## License

MIT
