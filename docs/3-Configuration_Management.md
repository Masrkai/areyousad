# Configuration Management and Schema Specification

### Design Philosophy

The configuration file adheres to a strict philosophy: **Sensible defaults for everything; explicit configuration only when necessary.** A basic setup requires only two lines, while advanced use cases (custom headers, specific API endpoints) are fully supported without compromising simplicity.

### Complete `config.toml` Schema

```toml
# ==============================================================================
# GLOBAL SETTINGS
# ==============================================================================
[global]
interval = 60      # Default time between checks (seconds). Default: 60
timeout = 5        # Default network timeout (seconds). Default: 5
log_level = "info" # Options: "info", "warn", "error", "debug". Default: "info"

# ==============================================================================
# LOCAL ANCHOR (False-Positive Filter)
# ==============================================================================
[anchor]
enabled = true
target = "1.1.1.1" # Default: Cloudflare DNS

# ==============================================================================
# TARGETS TO MONITOR
# ==============================================================================

# --- MINIMAL / REQUIRED EXAMPLE ---
[[targets]]
name = "Google Homepage"
target = "https://google.com"
# Protocol defaults to HTTPS, port to 443.

# --- ADVANCED EXAMPLE ---
[[targets]]
name = "My Backend API"
target = "api.mysite.com"
protocol = "https"       # Options: http, https, tcp. (Default: auto-detect)
port = 8443              # Override default port
interval = 30            # Override global interval for this target
timeout = 10             # Override global timeout

# HTTP Specifics (Ignored if protocol is tcp)
method = "POST"          # Default: GET
path = "/health"         # Appended to the target URL
expected_status = 200    # HTTP code indicating "UP". Default: 200
body_match = "status:ok" # Regex or string required in the response body

# Custom Headers
[targets.headers]
Authorization = "Bearer my_secret_token_123"
User-Agent = "LeanMonitor/1.0"

# --- TCP PORT CHECK EXAMPLE ---
[[targets]]
name = "Local Database"
target = "127.0.0.1"
protocol = "tcp"
port = 5432

# ==============================================================================
# ALERTING / NOTIFICATIONS
# ==============================================================================

# --- DISCORD / SLACK WEBHOOK ---
[[alerts]]
type = "webhook"
url = "https://discord.com/api/webhooks/12345/abcde"
cooldown = 300 # Throttle: Max 1 alert per target every X seconds. Default: 300

# --- TELEGRAM BOT ---
[[alerts]]
type = "telegram"
bot_token = "123456:ABC-DEF..."
chat_id = "-100123456789"
cooldown = 300

# --- SIMPLE EMAIL (via SMTP) ---
[[alerts]]
type = "email"
smtp_host = "smtp.gmail.com"
smtp_port = 587
username = "me@gmail.com"
password = "app_password"
to = "admin@mysite.com"
cooldown = 600
```

### Feature Categorization

#### 1. Required Fields (The Bare Minimum)

To maintain a lean parser, enforcement is minimal. The absolute requirements are:

* At least one `[[targets]]` block.
* The `name` and `target` fields within that block.
* *Auto-inference:* If only `target = "https://google.com"` is provided, the system infers Protocol (`https`), Port (`443`), Method (`GET`), and Expected Status (`200`).
* *Note on Alerts:* Alerts are technically optional for execution, but practically required for utility. If no `[[alerts]]` block is present, the application logs a startup warning and defaults to console logging.

#### 2. Advanced Features (Operational Power-Ups)

* **Target-Level Overrides (`interval`, `timeout`):** Allows granular control (e.g., checking a payment API every 15s, but a static blog every 5m) without running multiple instances.
* **`body_match` (Content Validation):** Ensures the service is functionally healthy, not just returning an `HTTP 200 OK` on a crashed application's error page.
* **`expected_status`:** Allows customization of success states (e.g., treating `301 Redirect` or `401 Unauthorized` as healthy).
* **Alert `cooldown`:** Prevents alert fatigue by throttling notifications for prolonged outages.
* **`[anchor]` Configuration:** Allows customization of the sanity-check IP for restricted network environments.

### Implementation Best Practices

1. **Fail Fast:** Parse and validate the TOML immediately on startup. Crash with a clear error message on syntax errors or missing required fields; do not start network loops before validation.
2. **No Hot-Reloading:** Avoid complex file-watcher logic. Configuration changes require a binary restart (or a `SIGHUP` signal handler in future iterations).
3. **Environment Variable Overrides:** Allow environment variables to override TOML values (e.g., `$DOWN_DETECTOR_DB_PASSWORD`). This ensures seamless integration with Docker and containerized environments without exposing secrets in configuration files.
