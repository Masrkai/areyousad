# Target Resolution: Handling IP Addresses and Domains Seamlessly

### Core Philosophy

To maintain a lightweight footprint, the system relies on the operating system's standard library for network operations. Custom DNS resolvers and TCP stacks are avoided. The application utilizes a unified prober that intelligently adapts its behavior based on whether the input is an IP address or a domain name.

### Technical Differences: IP vs. Domain

1. **DNS Resolution:** Domains require a DNS lookup to resolve to an IP. If the lookup fails, the target is considered down. IPs bypass this step.
2. **HTTP Headers & SNI:** Domains automatically populate the `Host` header and utilize Server Name Indication (SNI) for HTTPS. IPs do not inherently provide this context.
3. **TLS/SSL Certificates:** Domains possess valid SSL certificates. IP addresses typically do not, which triggers certificate mismatch errors in standard HTTP clients.

### Configuration Schema

The configuration is designed for auto-detection, minimizing user input.

```toml
# config.toml

[[targets]]
name = "Google DNS"
target = "8.8.8.8"
port = 53
protocol = "tcp"

[[targets]]
name = "My Website"
target = "gooogle.com"
protocol = "https"
# Optional: Force a specific host header when checking an IP
# force_host = "mysite.com"
```

### Unified Execution Flow

When the scheduler triggers a check, the prober executes the following sequence:

#### Step 1: Auto-Detection & Resolution

* The system parses the target string (e.g., using `net.ParseIP` in Go).
* **If it is a valid IP:** Skip DNS resolution. Proceed directly to connection.
* **If it is a Domain:** Trigger the standard OS DNS resolver (e.g., `net.LookupHost`).
  * *Optimization:* If the DNS lookup fails or times out, immediately mark the target as `DOWN` (capturing DNS-level outages instantly).

#### Step 2: Connection Establishment

* **TCP/UDP:** Connect directly to the resolved IP or raw IP.
* **HTTP/HTTPS:**
  * *Domain:* The standard HTTP client automatically handles the `Host` header and SNI.
  * *IP:* The client uses the IP in the `Host` header. If `force_host` is defined in the configuration, it is manually injected.

#### Step 3: TLS/SSL Handling

* If the protocol is HTTPS and the target is an IP, standard clients will fail due to certificate mismatches.
* *Solution:* The HTTP client is configured to bypass certificate verification (`InsecureSkipVerify = true` or equivalent) for IP targets. This verifies that the TLS handshake succeeds without enforcing domain matching.

### Execution Logic Summary

```text
START CHECK
  │
  ├─> Is target a valid IP?
  │     ├─ YES: Use IP directly. (If HTTPS, skip TLS cert verification).
  │     └─ NO:  Treat as Domain. Resolve via OS DNS.
  │             ├─ DNS Fails: Return "DOWN (DNS Error)"
  │             └─ DNS Succeeds: Use resolved IP. (Standard TLS verification).
  │
  ├─> Execute TCP/HTTP Request
  │
  └─> Evaluate State Machine (UP/DOWN)
```

By leveraging native OS network stacks, the application treats IPs and Domains uniformly as destination addresses, eliminating the need for complex routing rules or separate probing engines.
