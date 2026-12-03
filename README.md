<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/wordmark-dark.svg">
    <img src="assets/brand/wordmark-light.svg" alt="VPS Health" width="300">
  </picture>
</p>

# VPS Health

VPS Health is a lightweight infrastructure monitoring system that combines a Go agent on a Linux host with a native Android application. It shows server resources, Docker workloads, network activity, and application request timing through the Prometheus installation that is already on the machine. Host series come from node_exporter. Request counters and histograms come from the existing nginx timing pipeline. Container series are what the agent adds.

The system is built for a self-hosted host that already runs Prometheus and Docker, and that may also run Coolify. The emphasis is on a small agent, device access that does not treat VPN membership as a login, and charts and findings that keep a missing sample distinct from a measured zero. The phone reports whether that machine is healthy. It does not restart containers, deploy releases, or change configuration.

The agent is one static binary with two processes and two users. The network-facing API is what the phone reaches. The collector reads cgroup files and is the process that may open the Docker socket. The Android client enrolls once, records the SHA-256 of the server's public key, and polls while a screen is open.

<p>
  <img alt="Go" src="https://img.shields.io/badge/Go-0D1117?style=flat-square">
  <img alt="Kotlin" src="https://img.shields.io/badge/Kotlin-0D1117?style=flat-square">
  <img alt="Jetpack Compose" src="https://img.shields.io/badge/Jetpack%20Compose-0D1117?style=flat-square">
  <img alt="Prometheus" src="https://img.shields.io/badge/Prometheus-0D1117?style=flat-square">
  <img alt="Linux" src="https://img.shields.io/badge/Linux-0D1117?style=flat-square">
</p>

## Features

- CPU, memory, pressure, and storage for the host
- Network throughput, drops, and TCP state counts
- Docker containers, with CPU, memory, I/O, and network from cgroup v2
- Historical charts from Prometheus, with gaps left empty
- Request rate and histogram latency from nginx timing
- Optional Coolify names and deployment events, read only
- Health findings with a measurement, a threshold, and a next step
- Container history that survives a redeploy
- Restart findings that account for deployments in the same window
- Single-use device enrollment, public-key pinning, and revocation
- Native Android dashboard in Kotlin and Jetpack Compose

The API has no control routes. This version has no background push alerts and no automatic remediation.

## Application preview

The frames in this section, and the ones further down, were rendered from the Compose UI with Roborazzi on 6 November 2026. They use development fixtures: a local node_exporter, local Docker, and a synthetic nginx timing generator. They were not captured on a physical phone or from a production server.

<p>
  <a href="screenshots/phone/overview.png"><img src="screenshots/phone/overview.png" alt="Phone overview with a health verdict and current CPU, memory, disk, and uplink cards." width="220"></a>
  &nbsp;
  <a href="screenshots/phone/resources-cpu.png"><img src="screenshots/phone/resources-cpu.png" alt="CPU screen with per-core bars and a chart that stays empty until samples exist." width="220"></a>
  &nbsp;
  <a href="screenshots/phone/requests.png"><img src="screenshots/phone/requests.png" alt="Request latency chart. Percentile lines start only after enough requests, and the earlier range stays empty." width="220"></a>
</p>

The overview shows the health verdict beside the current CPU, memory, disk, and uplink. The CPU screen shows per-core bars and leaves the history chart empty until samples exist. The request screen draws latency estimates only after the window contains enough requests, so the earlier part of the range stays empty. Open an image for the full frame.

## Technology stack

| Layer | Role |
|---|---|
| Go | One static binary: the API and the collector. Standard-library HTTP and TLS. |
| Kotlin, Jetpack Compose | Native Android client. Charts are drawn on a canvas so a missing sample can break the line. |
| Android Keystore | Encrypts the device credential. Backups and device transfer are excluded. |
| Prometheus | Time-series store and query engine. Host metrics come from node_exporter. |
| Nginx timing | Existing request counters and histograms. The agent does not read access logs. |
| Docker | Container list, inspect, and events. The client issues GET only. |
| Linux, cgroup v2, systemd | Container counters, and two hardened units with separate users. |
| SQLite | Devices, findings, and deployment events. Not the metrics store. |
| Coolify | Optional read-only API for application names and deployments. |
| Tailscale | Path from the phone to the API. Membership of the network is not login. |

## Architecture

The phone talks only to the API. The API authenticates the device, runs fixed PromQL, and evaluates findings. The collector is the process that may open the Docker socket. It serves metrics on loopback for Prometheus to scrape.

```mermaid
flowchart TB
  phone["Android client"] -->|"pinned TLS and device credential"| api
  subgraph apiBox ["Network-facing API"]
    direction TB
    api["Device authentication"] --> insights["Insight evaluation"] --> apidb["SQLite: devices and findings"]
  end
  api -->|"fixed PromQL"| prom["Prometheus series history"]
  api -->|"unix socket, two reads"| col
  subgraph colBox ["Privileged collector"]
    direction TB
    col["Sampler and exporter"] --> coldb["SQLite: deployment events"]
  end
  col -->|"loopback metrics"| prom
```

Host and request series are already in Prometheus. Container series are what the collector adds.

```mermaid
flowchart LR
  node["Host metrics"] --> prom["Prometheus"]
  nginx["Nginx request metrics"] --> prom
  col["Collector exporter"] --> prom
  docker["Docker API, GET only"] --> col
  cgroup["cgroup v2 and procfs"] --> col
  coolify["Coolify, read only"] --> col
```

The phone sends a time range, a container key the collector already published, or an nginx server name that already exists in Prometheus. It does not send PromQL. A GET-only Docker client limits the calls this program contains. It does not sandbox the socket. The collector user is in the Docker group, and the daemon will accept a later write call if one is added.

Enrollment, the finding state machine, and the install shape are in [diagrams](architecture/diagrams.md). Series and identities are in [data architecture](architecture/data-architecture.md).

## Engineering highlights

### Privilege separation

The API and the collector are different users. The API has no Docker socket. The collector exposes two reads over a Unix socket: inventory and deployments. Its Docker client has no write call. The API refuses to listen on a wildcard, public, or LAN address, and it refuses to start if Prometheus accepts connections beyond loopback.

Docker group membership is not a kernel policy that rejects write calls. Inspect decoding drops environment, mounts, and the command, which is a property of this decoder.

[Privilege separation and secure monitoring](docs/engineering-case-study.md#1-privilege-separation-and-secure-monitoring)

### Secure device enrollment

The operator creates a code on the host. The server stores a hash, and a conditional update consumes the code once. A second redemption, including a concurrent one, changes no row. The phone receives a random device secret a single time. The server stores a hash of that secret. The client checks the leaf certificate's dates and IP SAN, compares the SHA-256 of its public key with the pin from enrollment, and does not consult the system CA store. The secret is encrypted with an Android Keystore key and excluded from backup.

Revocation is a timestamp on the device. The next request is rejected. Removing the server in the app deletes only the local copy. Replacing the TLS key requires enrolling again.

[Secure device enrollment and revocation](docs/engineering-case-study.md#2-secure-device-enrollment-and-revocation) · [Single-use code](examples/single-use-code/)

### Metric processing and data integrity

Range queries are placed on a fixed grid. A timestamp with no sample becomes null, and the chart breaks the line there. A measured zero stays zero, so an idle uplink and a missing scrape stay different. Histogram percentiles are computed from merged buckets. Windows with too few requests are left empty and labelled as insufficient data. An average of per-server p95 values is a different statistic from the p95 of the combined traffic.

[Reliable metric processing and health evaluation](docs/engineering-case-study.md#3-reliable-metric-processing-and-health-evaluation) · [Series grid](examples/series-grid/) · [Accurate network and resource monitoring](docs/engineering-case-study.md#4-accurate-network-and-resource-monitoring)

### Evidence-based health insights

Fourteen rules run about once a minute. Each query already covers a sustained window. A finding opens at a warn threshold and starts to clear only below a lower threshold. Five consecutive clear evaluations resolve it. A reading between the two thresholds resets that streak. Critical replaces warning. Warning does not replace critical while the finding is open.

If the query fails, or the rule reports insufficient data, open findings stay open. The overview does not say healthy while a key source is down. Restart findings subtract deployments of that application in the window, so a release is not reported as a crash loop. A resource jump after a deploy is filed as a time correlation. The finding text says the link is temporal.

[Insight rules](docs/technical-challenges.md) · [Hysteresis example](examples/hysteresis/)

### Container lifecycle tracking

Coolify replaces container ids and often appends a timestamp to names. Metrics and deployment markers use a stable identity: the Coolify UUID label when it is present, a documented parse of the container name for services that only carry a numeric id, and compose project plus service for unmanaged containers. Prometheus labels are that identity. They are not the container id or the image digest.

[Data architecture](architecture/data-architecture.md)

### Linux service reliability

Before the API serves, it checks that Prometheus is not reachable off loopback. Listing local addresses uses netlink. The first unit file restricted address families to Unix sockets, IPv4, and IPv6. `systemd-analyze verify` passed, because that check does not start the process. On the first start the API exited: the address listing could not run. The unit was updated to allow netlink, and the exposure check stayed. Allowing netlink does not grant the Docker socket.

After that change, the API listened on the tailnet address, rejected missing and invalid credentials, rejected TLS 1.2 and cleartext, and was not reachable on the public address. The notes record that API startup failure and the correction. They do not record downtime of the other workloads.

[Diagnosing a systemd startup failure](docs/engineering-case-study.md#5-diagnosing-a-systemd-startup-failure)

## Additional screenshots

The wide frame is an 840 dp layout. There is no web dashboard.

### Wide overview

<a href="screenshots/tablet/overview.png">
  <img src="screenshots/tablet/overview.png" alt="Wide overview with resource cards and a data-source list. Coolify is shown as not configured." width="640">
</a>

The wide overview keeps the resource cards and adds the data-source list. Coolify is shown as not configured. An optional source in that state does not, by itself, change the verdict.

### Offline and insights

<p>
  <a href="screenshots/phone/overview-offline.png"><img src="screenshots/phone/overview-offline.png" alt="Overview while the phone is offline, showing cached data, its age, and a retry action." width="220"></a>
  &nbsp;
  <a href="screenshots/phone/insights.png"><img src="screenshots/phone/insights.png" alt="Insight card for a synthetic memory warning, with the measurement, a labelled hypothesis, and a next step." width="220"></a>
</p>

When the phone is offline, the last overview stays on screen with its age and a retry action. The insight card shows an open memory warning with the measurement, a labelled hypothesis, and a suggested next step.

## Testing and reliability

The notes dated 6 November 2026 are a historical record. During this documentation review the three example packages were run again with `go test`, and they passed. The agent suite, the Prometheus rule test, and the Android suite were not re-run.

Those notes record a clean `go vet`, Go tests passing with the race detector (48 test functions in that run), a Prometheus rule test on the 2.45 engine, and 24 Android JVM tests. Roborazzi rendered the Compose screens, including offline, unreachable, revoked, and loading. The same notes record one install on a VPS: the netlink startup failure above, then an API process that enforced TLS 1.3 and device authentication. Counting `func Test` in the packages at the time of the write-up gave 53. The recorded run remains 48.

On a development laptop, after 24 minutes with ten containers, the notes show the collector near 0.20% of one core and 20 MiB RSS, and the API near 0.04% and 19 MiB. Those figures are one session. A one-day measurement of agent CPU, memory, and Prometheus disk use was not recorded.

Still open in that record:

- No background push alerts.
- No outage history for the time the phone is closed.
- QR scanning, the hardware keystore, and the biometric prompt have not been checked on a physical phone.

## Technical documentation

- [System overview](architecture/system-overview.md)
- [Data architecture](architecture/data-architecture.md)
- [Diagrams](architecture/diagrams.md)
- [Architectural decisions](docs/architectural-decisions.md)
- [Engineering case studies](docs/engineering-case-study.md)
- [Technical challenges](docs/technical-challenges.md)
- [Security and reliability](docs/security-and-reliability.md)
- [Deployment overview](docs/deployment-overview.md)
- [Technical examples](examples/README.md)
- [Screenshots](screenshots/README.md)

## Copyright

Copyright © 2026 Adrian Penayo. All rights reserved.

No permission is granted to copy, modify, distribute, sublicense, or reuse the text, diagrams, screenshots, or example programs, except for the limited right to view this repository on GitHub.

The full notice is in [COPYRIGHT](COPYRIGHT).
