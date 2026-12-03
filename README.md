<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/wordmark-dark.svg">
    <img src="assets/brand/wordmark-light.svg" alt="VPS Health" width="300">
  </picture>
</p>

# VPS Health

A lightweight infrastructure monitoring system. A Go agent on the Linux host collects server, container, and request data. A native Android application is the dashboard.

It is built for a self-hosted machine that already runs Prometheus, Docker, and, optionally, Coolify. The phone shows whether that machine is healthy. It does not restart containers, deploy releases, or change configuration.

<p>
  <img alt="Go" src="https://img.shields.io/badge/Go-0D1117?style=flat-square">
  <img alt="Kotlin" src="https://img.shields.io/badge/Kotlin-0D1117?style=flat-square">
  <img alt="Jetpack Compose" src="https://img.shields.io/badge/Jetpack%20Compose-0D1117?style=flat-square">
  <img alt="Prometheus" src="https://img.shields.io/badge/Prometheus-0D1117?style=flat-square">
  <img alt="Linux" src="https://img.shields.io/badge/Linux-0D1117?style=flat-square">
</p>

The agent is one static binary with two processes. The API is what the phone reaches. The collector reads cgroup files and talks to Docker. Prometheus keeps the history. The Android client enrolls once, pins the server certificate, and polls while a screen is open.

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
- Single-use device enrollment, certificate pinning, and revocation
- Native Android dashboard in Kotlin and Jetpack Compose

There is no control API. There are no background push alerts and no automatic remediation.

## Application preview

Development fixtures, rendered from the Compose UI with Roborazzi. Not captured on a physical phone, and not from a production server. Request timing in these frames comes from a local synthetic generator.

<p>
  <a href="screenshots/phone/overview.png"><img src="screenshots/phone/overview.png" alt="Phone overview with a health verdict and current CPU, memory, disk, and uplink cards." width="220"></a>
  &nbsp;
  <a href="screenshots/phone/resources-cpu.png"><img src="screenshots/phone/resources-cpu.png" alt="CPU screen with per-core bars and a chart that stays empty until samples exist." width="220"></a>
  &nbsp;
  <a href="screenshots/phone/requests.png"><img src="screenshots/phone/requests.png" alt="Request latency chart. Percentile lines start only after enough requests, and the earlier range stays empty." width="220"></a>
</p>

Overview, CPU, and request latency. Open an image for the full frame.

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

The phone sends a time range, a container key the collector already published, or an nginx server name that already exists in Prometheus. It does not send PromQL. A GET-only Docker client limits the calls this program makes. It does not sandbox the socket. The collector user is in the Docker group.

Enrollment, the finding state machine, and the install shape are in [diagrams](architecture/diagrams.md). Series and identities are in [data architecture](architecture/data-architecture.md).

## Engineering highlights

### Privilege separation

The API and the collector are different users. The API has no Docker socket. The collector exposes two reads over a Unix socket: inventory and deployments. Its Docker client has no write call. The API also refuses to listen on a wildcard, public, or LAN address, and it refuses to start if Prometheus accepts connections beyond loopback.

Docker group membership is not a read-only kernel policy. The daemon will accept whatever that process sends. A later change that adds a POST is not blocked by cgroup or by the GET methods that exist today. Inspect decoding drops environment, mounts, and the command. That is a property of this decoder.

[Privilege case study](docs/engineering-case-study.md#1-a-monitor-that-cannot-become-a-remote-shell)

### Secure device enrollment

The operator creates a code on the host. The server stores a hash, and a conditional update consumes the code once. A second redemption, including a concurrent one, changes no row. The phone receives a random device secret a single time. The server stores a hash of that secret. The client trusts one public key, checks the certificate pin, and does not use the system CA store. The secret is encrypted with an Android Keystore key and excluded from backup.

Revocation is a timestamp on the device. The next request is rejected. Removing the server in the app deletes only the local copy. Rotating the TLS key requires enrolling again.

[Enrollment case study](docs/engineering-case-study.md#2-enrollment-for-a-phone-that-will-be-lost) · [Single-use code](examples/single-use-code/)

### Metric processing and data integrity

Range queries are placed on a fixed grid. A timestamp with no sample becomes null. The chart breaks the line. A measured zero stays zero, so idle and unknown are different. Histogram percentiles are computed from merged buckets, not by averaging per-server percentiles. Windows with too few requests are left empty and labelled as insufficient data.

A gap drawn as zero tells the operator the uplink went idle. An average of p95 values is not the p95 of the combined traffic.

[Charts and verdicts](docs/engineering-case-study.md#3-charts-and-verdicts-that-refuse-to-fill-gaps) · [Series grid](examples/series-grid/) · [Latency and retransmits](docs/engineering-case-study.md#4-telling-the-truth-about-a-small-hosts-traffic-and-cpu)

### Evidence-based health insights

Fourteen rules run about once a minute. Each query already covers a sustained window. A finding opens at a warn threshold and starts to clear only below a lower threshold. Five consecutive clear evaluations resolve it. A reading between the two thresholds resets that streak. Critical replaces warning. Warning does not replace critical while the finding is open.

If the query fails, or the rule reports insufficient data, open findings stay open. Absence of data is not recovery. The overview does not say healthy while a key source is down. Restart findings subtract deployments of that application in the window, so a release is not reported as a crash loop. A resource jump after a deploy is filed as a time correlation, not a cause.

[Insight rules](docs/technical-challenges.md) · [Hysteresis example](examples/hysteresis/)

### Container lifecycle tracking

Coolify replaces container ids and often appends a timestamp to names. Metrics and deployment markers use a stable identity: the Coolify UUID label when it is present, a documented parse of the container name for services that only carry a numeric id, and compose project plus service for unmanaged containers. Prometheus labels are that identity. They are not the container id or the image digest.

[Data architecture](architecture/data-architecture.md)

### Linux service reliability

The API checks, before it serves, that Prometheus is not reachable off loopback. Listing local addresses uses netlink. The first unit file restricted address families to Unix sockets, IPv4, and IPv6. `systemd-analyze verify` passed. On first start the process exited, because the check could not list addresses.

The unit was corrected to allow netlink. The check stayed. Removing the check would have let a public Prometheus look like a successful start. Allowing netlink does not grant the Docker socket.

After that change, the API listened on the tailnet address, rejected missing and invalid credentials, rejected TLS 1.2 and cleartext, and was not reachable on the public address.

[Startup case study](docs/engineering-case-study.md#5-a-unit-file-that-failed-closed)

## Additional screenshots

Same development fixtures. The wide frame is an 840 dp layout, not a desktop web app. There is no web dashboard.

### Wide overview

<a href="screenshots/tablet/overview.png">
  <img src="screenshots/tablet/overview.png" alt="Wide overview with resource cards and a data-source list. Coolify is shown as not configured." width="640">
</a>

Resource cards and the source list. An optional source that is not configured does not, by itself, change the verdict.

### Offline and insights

<p>
  <a href="screenshots/phone/overview-offline.png"><img src="screenshots/phone/overview-offline.png" alt="Overview while the phone is offline, showing cached data, its age, and a retry action." width="220"></a>
  &nbsp;
  <a href="screenshots/phone/insights.png"><img src="screenshots/phone/insights.png" alt="Insight card for a synthetic memory warning, with the measurement, a labelled hypothesis, and a next step." width="220"></a>
</p>

Cached data stays on screen with its age. The insight card uses a synthetic finding, `shop-api`, not a production incident.

## Testing and reliability

Notes from 6 November 2026 record a clean `go vet`, Go tests passing with the race detector (48 test functions in that run), a Prometheus rule test on the 2.45 engine, and 24 Android JVM tests. Roborazzi rendered the Compose screens, including offline, unreachable, revoked, and loading. The same notes record one install on a VPS: the netlink startup failure above, then a process that enforced TLS 1.3 and device authentication.

The three example packages in this repository pass `go test`. The twelve Mermaid diagrams render.

Still open:

- No background push alerts.
- No outage history for the time the phone is closed.
- QR scanning, the hardware keystore, and the biometric prompt have not been checked on a physical phone.
- A one-day measurement of agent CPU, memory, and Prometheus disk use was not recorded.

On a development laptop, after 24 minutes with ten containers, the notes show the collector near 0.20% of one core and 20 MiB, and the API near 0.04% and 19 MiB. Those are one session, not a capacity plan.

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
