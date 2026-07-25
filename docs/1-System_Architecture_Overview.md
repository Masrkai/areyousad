
# System Architecture: Lightweight Single-Node Down Detector

### Core Philosophy

This architecture is designed for ultra-lean, single-machine deployment. By eliminating enterprise cloud bloat (e.g., Kafka, Kubernetes, distributed consensus), the system targets a footprint of less than 20MB of RAM and near-zero CPU usage when idle. Heavy message brokers and stream processors are replaced with in-memory state management and asynchronous event loops.

### Core Components

#### 1. The Scheduler (Core Loop)

Instead of a distributed task queue, the system utilizes a highly concurrent, in-memory scheduler.

* **Mechanism:** A master loop spawns lightweight threads (e.g., Goroutines, Rust `tokio` tasks, or Python `asyncio` coroutines) for each target.
* **Implementation:** Leverages native asynchronous I/O. Scheduling logic resides entirely within the application memory, avoiding the overhead of external cron daemons.

#### 2. The Probers (Network Layer)

Executes the actual HTTP, TCP, and DNS health checks.

* **Mechanism:** Sends requests with strict, short timeouts (default: 3–5 seconds).
* **Implementation:** Reuses HTTP connections (Keep-Alive) to minimize TCP handshake overhead. All checks execute within a single memory space without spawning external processes.

#### 3. The Anchor (Local Sanity Filter)

Prevents false-positive alerts caused by local network interruptions (e.g., router reboots).

* **Mechanism:** A background process pings 100% reliable global anchors (e.g., `1.1.1.1`, `8.8.8.8`) every 10 seconds.
* **Logic:** If a target fails, the system checks the anchor. If the anchor also fails, the alert is suppressed, and a "Local Network Down" event is logged. If the anchor succeeds, the target is confirmed as genuinely down.

#### 4. The State Machine (In-Memory Brain)

Manages real-time state without requiring a database for transient data.

* **Mechanism:** A Hash Map/Dictionary tracks each target's state (`current_state`, `consecutive_failures`, `consecutive_successes`).
* **Hysteresis Logic:**
  * **UP to DOWN:** Requires 3 consecutive failures.
  * **DOWN to UP:** Requires 2 consecutive successes.
  * *Benefit:* Prevents "alert flapping" without complex algorithms.

#### 5. Bandwidth Monitor (Network & Process Telemetry)
* **Mechanism:** eBPF TCX ingress hooks for interface bytes/packets and `fentry` for `tcp_connect`/`tcp_close` process socket attribution.
* **Implementation:** `cilium/ebpf` ring buffers feeding asynchronous event processors.

#### 6. Storage (Persistence & Aggregation Layer)
Stores configurations and historical logs efficiently.
* **Implementation:** **Pure-Go SQLite (`modernc.org/sqlite`)**. Zero-setup local SQLite file with WAL mode enabled. Background aggregation workers perform 1-second raw to 1-minute and 1-hour rollups, alongside automated retention cleanups (1h / 7d / 24h / 90d).

#### 7. Alerting (Notification Layer)
* **Mechanism:** Fire-and-forget asynchronous webhooks and native desktop notifications via `notify-send`. Waybar status JSON written to `/tmp/areyousad_status.json`.

### Recommended Technology Stack

To achieve the smallest footprint and highest performance:

* **Language:** **Go**. Compiles to a static, single binary with zero runtime dependencies.
* **Database:** **Pure-Go SQLite** (`modernc.org/sqlite`) for zero-configuration local persistence without CGO.
* **Telemetry:** **eBPF** (TCX and fentry) for kernel-level network and process stats.
* **Configuration:** **TOML** for human-readable, easily parsed settings.

### Execution Flow Summary

1. Application initializes, parses `config.toml`, and loads targets into an in-memory map.
2. Background "Anchor" pings commence to verify local internet connectivity.
3. The asynchronous loop fires concurrent network requests to all targets at defined intervals.
4. Results update the in-memory State Machine (`consecutive_failures/successes`).
5. If a state flips (e.g., UP → DOWN), an asynchronous webhook is dispatched.
6. A background worker batches results and executes a single `INSERT` statement to Turso periodically (e.g., every minute) to minimize disk I/O.

***
