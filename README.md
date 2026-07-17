<p align="center">
  <img src="./shared/areyousad.svg" alt="areyousad Logo" width="128">
</p>

# areyousad

A lightweight, single-node uptime monitor written in Go. Designed to run on
anything from a Raspberry Pi to a high-end server, idling at <20MB RAM.

## Features

- HTTP / HTTPS / TCP probing with auto-detection of IP vs domain
- In-memory state machine with hysteresis (3 fails → DOWN, 2 successes → UP)
- Diverse anchor targets ("any-success" model) to suppress false positives
  during local network outages
- Alerting via Discord/Slack webhooks, Telegram, and SMTP email
- Native desktop notifications via `notify-send` (Wayland-friendly)
- Waybar status JSON output at `/tmp/downdetector_status.json`
- Turso / libSQL local persistence with in-memory ring-buffer fallback
- Per-target overrides for interval, timeout, headers, body_match, etc.
- TOML config with environment variable overrides

## Build

```bash
# Requires libsql native library:
#   - Debian/Ubuntu: apt install -y libsql0  (or build from source)
#   - macOS: brew install libsql
make tidy
make build
```

If you do not have libsql installed, the binary will fall back to an
in-memory ring buffer at startup.

## Run

```bash
cp config.toml config.toml.local
# edit config.toml.local with your targets & alerts
./areyousad -config config.toml.local
```

## Waybar integration

Add to `~/.config/waybar/config`:

```jsonc
"custom/areyousad": {
    "exec": "cat /tmp/downdetector_status.json",
    "interval": 2,
    "format": "{text}",
    "tooltip": "{tooltip}",
    "class": "custom-areyousad"
}
```

Optional styling in `style.css`:

```css
#custom-areyousad.warning {
    color: #ff5555;
}
#custom-areyousad.good {
    color: #50fa7b;
}
```

## Configuration

See `config.toml` for the full schema. The minimum required config is:

```toml
[[targets]]
name   = "Google"
target = "https://google.com"
```

## Environment Variable Overrides

| Variable | Effect |
| --- | --- |
| `DOWN_DETECTOR_DB_PATH`    | Override `storage.path`    |
| `DOWN_DETECTOR_LOG_LEVEL`  | Override `global.log_level` |
| `DOWN_DETECTOR_INTERVAL`   | Override `global.interval`  |

## License

MIT
