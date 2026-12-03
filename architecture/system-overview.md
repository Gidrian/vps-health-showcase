# System overview

VPS Health is a modular program on one host, plus a phone. It is not a fleet control plane. The host already had Prometheus, node_exporter, and nginx request timing. The agent adds container metrics, optional Coolify metadata, synthetic probes, and an authenticated API. The phone is a reader.

This description matches the implementation reviewed on 6 November 2026. It uses the names of components, not the addresses of a particular machine.

## Components

**Android client.** Kotlin and Jetpack Compose. It stores one or more server profiles and an active profile. Each profile has a host, a port, a certificate pin, and a device credential. Polling is tied to the visible screen: loaders run while the UI is started, and a refresh joins an in-flight request instead of overlapping it. A response for a range the user has already left is dropped. On failure, the previous payload remains, with an error flag. The last payload is also written to a local cache and shown with its age if the phone opens offline.

**API process.** The only listener the phone can reach. It terminates TLS, checks the device credential, and runs a fixed set of PromQL against Prometheus on loopback. It evaluates insight rules and stores findings and devices in its own SQLite file. It asks the collector for inventory and deployment events over a Unix socket. It has no Docker socket and no shell.

**Collector process.** Reads cgroup v2 and selected procfs files, talks to the Docker Engine API with a short GET-only client, optionally polls Coolify, runs probes, and remembers deployment events in a second SQLite file. It serves a Prometheus text exposition on a loopback port and two read endpoints on a Unix socket. A scrape of the exposition does not collect; collection happens on the agent's own interval and the scrape reads memory.

**Prometheus.** Already installed on the kind of host this was built for (2.45 in the project notes). It scrapes node_exporter, the nginx timing job, itself, and the collector's exporter. Optional recording rules precompute a few host ratios and the request-duration quantiles. The API reads retention from Prometheus flags and will not pretend a 30-day range exists when the oldest sample is newer than that.

**Existing host exporters.** node_exporter for CPU, memory, pressure, disk, network, and vmstat. The nginx timing pipeline for real requests. The agent does not tail nginx logs.

**Coolify, optional.** Read-only HTTP API on loopback. If it is down, unconfigured, or rejects the token, container metrics and probes continue. The UI shows the Coolify source as unavailable.

**Synthetic probes, optional.** HTTP GET against a server-side list. Results become gauges on the exporter (`up`, duration, status, TLS expiry).

## Why two processes

Docker's socket can start containers and mount the host. Putting that socket in the same process as the public API would mean a bug in request handling sits next to root. The split is enforced three times:

- Different Unix users. The collector is the one in the `docker` group. The API user is not.
- Different listeners. The collector's metrics port must be loopback. The API must be a Tailscale address or loopback, unless the operator sets an explicit override acknowledgement that the code treats as a deliberate exception.
- A narrow internal API. The collector socket serves inventory and deployments. There is no generic proxy to Docker.

systemd adds a second fence around the API: deny all addresses, then allow loopback and the Tailscale prefixes. That fence does not replace the bind check. A mis-set unit and a mis-set config have to both be wrong, in the same direction, before the API listens on a public address. The override string is easy to spot in a config review and is not a silent boolean.

## Request path

A signed-in screen refresh looks like this.

```mermaid
sequenceDiagram
  participant App as Android client
  participant API as API process
  participant Prom as Prometheus
  participant Col as Collector

  App->>API: GET a data route, device credential
  API->>API: Reject missing, bad, or revoked credentials
  API->>Prom: Fixed range and instant queries
  API->>Col: GET inventory or deployments, if that route needs them
  Prom-->>API: Series
  Col-->>API: Inventory
  API->>API: Align samples to the grid, mask thin histograms
  API-->>App: JSON, Cache-Control no-store
```

Unauthenticated calls stop before any query. The enroll route is the one unauthenticated POST, and it only accepts a code the operator just created on the host.

Query parameters are allowlisted. A container key that the collector does not know is not turned into a label match against arbitrary text. Label values that do reach PromQL are checked against a strict character class and quoted. That is defence in depth against injection, not the primary control. The primary control is that the client never supplies the query.

Response size is bounded in the API: on the order of a dozen series per chart, a cap on nginx servers and containers, and an 8 MiB ceiling. Chart steps are chosen so a range stays at or under about 300 points: 15 seconds for one hour, then 2 minutes, 5 minutes, 1 hour, and 3 hours. Rate windows are at least the step and at least one minute, so downsampling does not skip samples. Ranges of a day or more add a peak line beside the averaged CPU line, so a spike inside an hour is not flattened out of the chart.

Time on the server is UTC. The phone formats locally.

## Enrollment

Enrollment is an operator action on the host, then a one-time exchange with the phone.

```mermaid
sequenceDiagram
  actor Op as Operator
  participant CLI as Admin command
  participant Adm as Admin socket
  participant API as TLS API
  participant App as Phone

  Op->>CLI: enroll
  CLI->>Adm: Create a code
  Note over Adm: Peer uid must be root or the API user
  Adm-->>CLI: Code, certificate pin, listen address
  CLI-->>Op: QR and the pin, printed together
  Op->>App: Scan or paste, and compare the pin
  App->>API: Redeem the code over pinned TLS
  API-->>App: Device id and secret, once
```

The code is ten characters from an unambiguous alphabet, shown with a separator, valid for ten minutes, and single-use. The server stores a hash. Redemption is one conditional update: unused, not invalidated, not expired. A concurrent second redemption updates zero rows. After enough failed attempts, outstanding codes are invalidated. Per-source and global rate limits sit in front of that.

The secret returned to the phone is 256 bits of randomness. The server stores a hash of the device id and the secret and compares in constant time, including a dummy compare when the id does not exist. The phone keeps the credential in an AES-GCM ciphertext under a non-exportable Android Keystore key, in a directory excluded from backup. The manifest turns off cloud backup and device-to-device transfer. An optional biometric or device-credential prompt can gate opening the app. Removing a server in the UI deletes the local copy only. The operator still revokes the device on the host.

The pin compared at enrollment is the SHA-256 of the server public key (the certificate's Subject Public Key Info), not a hash of the certificate and not a trust anchor for a certificate authority. Replacing the key changes the pin, and phones have to enroll again. The install path keeps the certificate directory across reinstalls so a routine binary update does not generate a new key.

## Insights

The API evaluates rules about once a minute. Each rule's query already covers a sustained window, so one sample is not a one-second spike. On top of the query, a small state machine runs per rule and entity.

```mermaid
flowchart TD
  tick["Evaluation for one rule and entity"]
  tick --> bad["Query error or insufficient data"]
  bad --> freeze["Open findings stay open. The rule is reported as error or insufficient data."]
  tick --> hot["At or above the warn threshold"]
  hot --> open["Open a finding, unless cooldown blocks it"]
  hot --> stay["If it is already open, refresh measurements. Critical replaces warning. Warning does not replace critical."]
  tick --> mid["Between the clear threshold and the warn threshold"]
  mid --> reset["Reset the recovery streak and keep the finding"]
  tick --> cool["Below the clear threshold, or the entity disappeared from a successful evaluation"]
  cool --> streak["Increment the streak"]
  streak --> wait["Stay open until the streak reaches five"]
  streak --> resolved["Then resolve"]
```

Resolved rows are kept for 90 days, capped at 2000. Thresholds can be overridden in config; the defaults live with the rules.

The rule set covers CPU pressure, CPU steal, memory pressure together with swap-in, container working set against its limit, OOM kills, restarts minus deployments, filesystem space and inodes, a linear disk-fill forecast, I/O pressure, HTTP 5xx share, HTTP latency relative to the previous baseline, TCP data retransmits and uplink drops, probe failure, and a post-deploy resource jump. HTTP rules demand a minimum amount of real traffic before they will speak. The retransmit rule subtracts handshake retransmits, which on a public host are dominated by scans and spoofed SYNs, and leaves that handshake rate as a separate series.

Health on the overview is computed from key sources and open findings. Critical beats warning, warning beats a missing source, and a missing key source blocks "healthy" even when no finding is open. Optional sources, such as an unconfigured Coolify, do not count as key.

## What the client draws

Charts are Compose `Canvas`, not a chart library. Nulls break the stroke. Series also differ by dash pattern and marker shape, so two lines remain distinguishable if colour is hard to see. Thresholds are a distinct dash. Deployment events can be drawn as markers on a container chart. A scrub gesture reads a point. Reduced motion skips the reveal animation. Usage bars with a null fraction render as an empty track rather than as zero.

The client maps transport failures to distinct states: unreachable, authentication failure, revoked, and certificate changed. Those are different operator actions, and the UI treats them as different.

## Related documents

- [Data architecture](data-architecture.md)
- [Diagrams](diagrams.md)
- [Security and reliability](../docs/security-and-reliability.md)
- [Architectural decisions](../docs/architectural-decisions.md)
