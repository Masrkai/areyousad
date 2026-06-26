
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

#### 5. Storage (Persistence Layer)

Stores configurations and historical logs efficiently.

* **Primary Implementation:** **Turso**. A single-file, zero-setup SQLite-compatible database requiring minimal RAM, optimized for local monitors writing a few rows per minute.
* **Alternative:** An in-memory Ring Buffer (circular array) retaining the last 1,000 checks, dumped to a flat JSON/CSV file upon graceful exit.

#### 6. Alerting (Notification Layer)

* **Mechanism:** Fire-and-forget asynchronous webhooks. When the state machine flips a target to DOWN, it triggers an HTTP POST to configured endpoints (Discord, Slack, Telegram, Email API).
* **Implementation:** Webhooks are fired asynchronously to ensure a slow external API does not block the internal monitoring loop.

### Recommended Technology Stack

To achieve the smallest footprint and highest performance:

* **Language:** **Go** or **Rust**. Both compile to static, single binaries with no runtime dependencies. A compiled binary will idle at 5MB–15MB RAM and ~0.1% CPU. *(Note: Python with `asyncio` is viable for rapid development but incurs a 50MB+ baseline RAM overhead).*
* **Database:** **Turso** (via standard library or lightweight wrapper) for zero-configuration local persistence.
* **Configuration:** **TOML** or **YAML** for human-readable, easily parsed settings.

### Execution Flow Summary

1. Application initializes, parses `config.toml`, and loads targets into an in-memory map.
2. Background "Anchor" pings commence to verify local internet connectivity.
3. The asynchronous loop fires concurrent network requests to all targets at defined intervals.
4. Results update the in-memory State Machine (`consecutive_failures/successes`).
5. If a state flips (e.g., UP → DOWN), an asynchronous webhook is dispatched.
6. A background worker batches results and executes a single `INSERT` statement to Turso periodically (e.g., every minute) to minimize disk I/O.

***
