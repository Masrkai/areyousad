# Technology Stack and Integration Specifications

### Design Philosophy

The technology stack for this project is strictly curated to support a single-binary, ultra-lean deployment. Every component is chosen to minimize memory footprint, eliminate external runtime dependencies, and maximize native OS integration. The goal is to achieve enterprise-grade reliability with the resource footprint of a lightweight CLI utility.

### Core Technology Selection

#### 1. Core Language: Go (Golang)

* **Role:** The primary programming language for the application logic, scheduler, and network probers.
* **Justification:** Go is the ideal choice for a "lean and mean" architecture. It compiles directly into a single, static binary with zero runtime dependencies (no JVM, no Node modules). Its native concurrency model (Goroutines) perfectly suits the asynchronous, multi-target probing scheduler, while its minimal memory footprint ensures the application idles at roughly 5MB–15MB of RAM.

#### 2. Persistence Layer: Pure-Go SQLite (`modernc.org/sqlite`)

* **Role:** The local database engine for storing historical logs, state snapshots, bandwidth samples, process events, and configuration metadata.
* **Justification:** Utilizing `modernc.org/sqlite` provides a 100% pure-Go SQLite driver with no CGO or external library dependencies (such as libSQL or Turso), preserving the single-binary static deploy target. WAL mode is enabled for concurrency, and background workers perform automated minute/hour rollups and retention cleanups.

#### 3. Bandwidth Monitoring: eBPF (TCX & fentry)

* **Role:** Kernel-level network interface and process socket tracking.
* **Justification:** Uses `cilium/ebpf` to attach to TCX (Traffic Control Express) ingress for per-interface RX/TX byte and packet counters, and `fentry` for `tcp_connect`/`tcp_close` process attribution.

#### 4. Configuration Management: TOML

* **Role:** The syntax and file format for the `config.toml` configuration file.
* **Justification:** TOML is designed to be unambiguous and highly readable, supporting global settings, anchors, bandwidth monitoring interfaces, targets, and alerts.

#### 5. Desktop Integration: `notify-send` (libnotify)

* **Role:** The external integration layer for dispatching real-time visual alerts to the user's desktop environment.
* **Justification:** Headless integration with native Linux/Wayland notification daemons, alongside real-time Waybar status output at `/tmp/areyousad_status.json`.

### Stack Synergy Summary

| Component | Technology | Primary Benefit |
| :--- | :--- | :--- |
| **Execution** | Go | Single static binary, native async concurrency, ultra-low RAM. |
| **Storage** | Pure-Go SQLite | Zero CGO, single-file persistence, automated rollups & retention. |
| **Bandwidth** | eBPF (TCX/fentry) | Kernel-level network and process traffic telemetry. |
| **Configuration**| TOML | Human-readable, strict typing, effortless parsing. |
| **UI / Alerts** | `notify-send` | Headless desktop integration, zero GUI dependencies, Wayland-native. |

By strictly adhering to this stack, the application remains a highly performant, easily distributable executable that can be deployed on anything from a resource-constrained Raspberry Pi to a high-end local server without modification.
