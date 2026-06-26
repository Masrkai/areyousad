# Technology Stack and Integration Specifications

### Design Philosophy

The technology stack for this project is strictly curated to support a single-binary, ultra-lean deployment. Every component is chosen to minimize memory footprint, eliminate external runtime dependencies, and maximize native OS integration. The goal is to achieve enterprise-grade reliability with the resource footprint of a lightweight CLI utility.

### Core Technology Selection

#### 1. Core Language: Go (Golang)

* **Role:** The primary programming language for the application logic, scheduler, and network probers.
* **Justification:** Go is the ideal choice for a "lean and mean" architecture. It compiles directly into a single, static binary with zero runtime dependencies (no JVM, no Node modules). Its native concurrency model (Goroutines) perfectly suits the asynchronous, multi-target probing scheduler, while its minimal memory footprint ensures the application idles at roughly 5MB–15MB of RAM.

#### 2. Persistence Layer: Turso (Local Embedded)

* **Role:** The local database engine for storing historical logs, state snapshots, and configuration metadata.
* **Justification:** While standard SQLite is lightweight, Turso (utilizing its underlying libSQL engine) provides a modernized, highly optimized, SQLite-compatible alternative. It is specifically chosen because it requires zero server setup, operates as a single local file, and handles concurrent read/writes more gracefully than legacy SQLite. It is perfectly scaled for a local monitor writing a few rows per minute without the overhead of a full RDBMS.

#### 3. Configuration Management: TOML

* **Role:** The syntax and file format for the `config.toml` configuration file.
* **Justification:** TOML (Tom's Obvious, Minimal Language) is designed to be unambiguous and highly readable. It maps cleanly to Go structs, making parsing trivial and fast. It supports the application's core philosophy of "sensible defaults" by allowing users to write a minimal two-line configuration while still providing deep, structured nesting for advanced power-user features.

#### 4. Desktop Integration: `notify-send` (libnotify)

* **Role:** The external integration layer for dispatching real-time visual alerts to the user's desktop environment.
* **Justification:** To maintain a strictly headless core application while still providing desktop feedback, the system delegates UI rendering to the OS. By shelling out to `notify-send`, the application leverages the native Linux/Wayland notification daemons (such as Mako, Dunst, or SwayNC). This completely bypasses the need to link against heavy GUI libraries or implement fragmented, deprecated X11 system tray protocols, keeping the binary tiny and universally compatible with modern Wayland compositors.

### Stack Synergy Summary

| Component | Technology | Primary Benefit |
| :--- | :--- | :--- |
| **Execution** | Go | Single static binary, native async concurrency, ultra-low RAM. |
| **Storage** | Turso | Zero-config, single-file persistence, optimized for local I/O. |
| **Configuration**| TOML | Human-readable, strict typing, effortless parsing. |
| **UI / Alerts** | `notify-send` | Headless desktop integration, zero GUI dependencies, Wayland-native. |

By strictly adhering to this stack, the application remains a highly performant, easily distributable executable that can be deployed on anything from a resource-constrained Raspberry Pi to a high-end local server without modification.
