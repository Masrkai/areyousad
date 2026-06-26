
# Network Anchoring and False-Positive Mitigation

### Problem Statement

Relying on a single anchor target (e.g., `1.1.1.1`) introduces a single point of failure. If the anchor provider experiences a global outage, the monitoring system will falsely assume the local internet is down and suppress all valid target alerts.

### Solution: Diverse Anchor Targets & "Any-Success" Evaluation

To maintain a lightweight footprint while ensuring bulletproof reliability, the system utilizes **Anchor Diversity** combined with a concurrent **"Any-Success"** evaluation model.

#### Updated Configuration Schema

The anchor is configured as a list of targets spanning different Autonomous Systems (ASNs) to prevent correlated failures.

```toml
[anchor]
enabled = true

# Diverse, highly available DNS/Network endpoints.
# Default fallback: ["1.1.1.1", "8.8.8.8", "9.9.9.9"]
targets = [
    "1.1.1.1",       # Cloudflare
    "8.8.8.8",       # Google
    "9.9.9.9",       # Quad9
    "208.67.222.222"  # OpenDNS
]

timeout = 2 # Short timeout for anchor checks (seconds)
```

### Execution Logic: Concurrent "Any-Success" Model

To prevent latency, anchor checks are not executed sequentially.

1. **Concurrent Probing:** When triggered, the system fires lightweight network probes to all IPs in the `targets` list simultaneously.
2. **Timeout Enforcement:** The system waits for results up to the defined `timeout` limit.
3. **Evaluation:**
    * **If AT LEAST ONE succeeds:** Local network is deemed `UP`. The system proceeds to check actual targets.
    * **If ALL fail:** Local network is deemed `DOWN`. All target alerts are suppressed, and a warning (`[WARN] Local network unreachable. Anchor checks failed.`) is logged.

*Benefit:* If Cloudflare experiences an outage, `1.1.1.1` fails, but `8.8.8.8` succeeds. The system correctly identifies that local internet is functional and proceeds to monitor targets accurately.

### Lean Implementation Details

To keep the codebase lightweight (e.g., in Go, Rust, or async Python):

* **Avoid ICMP:** Standard `ping` (ICMP) often requires root/admin privileges.
* **Use TCP Connects:** Perform raw TCP connections to universally open ports (e.g., Port `53` for DNS or `443` for HTTPS).
  * *Go:* `net.DialTimeout("tcp", "8.8.8.8:53", 2*time.Second)`
  * *Rust:* `TcpStream::connect_timeout(&addr, Duration::from_secs(2))`
* **Zero Payload:** Merely opening the TCP socket and closing it proves IP reachability and routing functionality. This takes <50ms and consumes negligible CPU.

### Fallback Mechanism for Restricted Networks

In strict corporate networks or specific ISPs, direct IP access to public DNS resolvers on port 53 may be blocked.

* **Fallback Logic:** If TCP connects to all anchor IPs fail, the system attempts a standard OS-level DNS resolution (e.g., resolving `one.one.one.one`).
* **Final Evaluation:** If the OS DNS resolution succeeds, the local network is still deemed `UP`. Only if both the TCP connects and the OS DNS resolution fail is the local network deemed `DOWN`.
