# Diagrams

These figures are the ones the other documents describe. They name roles, not hosts. GitHub renders Mermaid in the file view.

## System context

The boxes are roles. No host, address, or port is named.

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

The second figure is where the series come from. The phone is not on it.

```mermaid
flowchart LR
  node["Host metrics"] --> prom["Prometheus"]
  nginx["Nginx request metrics"] --> prom
  col["Collector exporter"] --> prom
  docker["Docker API, GET only"] --> col
  cgroup["cgroup v2 and procfs"] --> col
  coolify["Coolify, read only"] --> col
```

| Box | What it is |
|---|---|
| Android client | Kotlin and Jetpack Compose. Polls while a screen is visible. Does not query Prometheus or Docker. |
| Network-facing API | The only process the phone reaches. Authenticates the device, runs fixed PromQL, evaluates insights. |
| SQLite: devices and findings | Enrollment verifiers and insight state. Not time series. |
| Privileged collector | The process that may open the Docker socket. Serves a loopback exporter and two reads. |
| SQLite: deployment events | Coolify deployment rows used as chart markers and as input to the restart rule. |
| Prometheus | Series history already on the host: host metrics, nginx timing, and the collector's exporter. |
| Host metrics | node_exporter, scraped by Prometheus. The agent does not collect host CPU a second time. |
| Nginx request metrics | The existing timing pipeline. The agent does not read nginx logs. |
| Docker API, GET only | List, inspect, events, and a stats fallback. Not a control API. Holding the socket is still privileged. |
| cgroup v2 and procfs | The metric source for container CPU, memory, I/O, network, and a bounded process top-N. |
| Coolify, read only | Optional. Names and deployments. Container metrics continue if it is absent. |

Enrollment is not on this drawing. It uses an admin socket that checks the caller's uid, then a one-time redemption on the TLS API. That sequence is below. Synthetic probes are optional egress from the collector to URLs in the server config. They are not a client-supplied URL.

## Process privileges

```mermaid
flowchart TB
  subgraph apiBox ["API user, no Docker group"]
    api["TLS API on a Tailscale or loopback address"]
    adm["Admin unix socket, root or same-user peer"]
    db1["SQLite: devices and findings"]
    api --- adm
    api --- db1
  end
  subgraph colBox ["Collector user, Docker group"]
    col["Loopback exporter and a group-restricted unix socket"]
    db2["SQLite: deployment events"]
    sock["Docker socket, GET only"]
    col --- db2
    col --- sock
  end
  api -->|"inventory and deployments"| col
```

## Device enrollment

```mermaid
sequenceDiagram
  actor Op as Operator
  participant CLI as Admin command
  participant API as API
  participant App as Phone

  Op->>CLI: enroll
  CLI->>API: Create code on the admin socket
  API-->>CLI: Single-use code, pin, listen address
  CLI-->>Op: QR printed beside the pin
  Op->>App: Scan, then compare the pin
  App->>API: Redeem code on the TLS port
  API-->>App: Device id and secret, shown once
  App->>App: Encrypt the secret with a Keystore key
```

A later request presents the secret. Revocation is a timestamp on the device row. The next call from that phone is forbidden, and the client has a distinct revoked state.

## Insight evaluation

```mermaid
flowchart TD
  tick["Evaluation for one rule and entity"]
  tick --> bad["Query error or insufficient data"]
  bad --> freeze["Leave open findings as they are"]
  tick --> hot["At or above the warn threshold"]
  hot --> open["Open, unless cooldown blocks a non-critical reopen"]
  hot --> stay["If open, refresh. Escalate to critical. Do not de-escalate."]
  tick --> mid["Between clear and warn"]
  mid --> reset["Reset the recovery streak"]
  tick --> cool["Below clear, on a successful evaluation"]
  cool --> streak["Increment the streak"]
  streak --> wait["Remain open"]
  streak --> resolved["Resolve after five consecutive clears"]
```

Cooldown after resolution is 30 minutes. During it, only a critical observation reopens the same rule and entity. After it, a warning may open a new finding.

## Read path for one chart

```mermaid
sequenceDiagram
  participant App as Client
  participant API as API
  participant Prom as Prometheus

  App->>API: range is one of five enums
  API->>Prom: query_range with step for that range
  Prom-->>API: samples at their own timestamps
  API->>API: Place each sample on the grid or leave null
  API->>API: Drop quantile points under the sample floor
  API-->>App: start, step, count, nullable values
  App->>App: Break the line at null
```

## Install shape

```mermaid
flowchart TB
  bin["One static binary"]
  pre["Read-only preflight"]
  units["Two systemd units"]
  cfg["Config without secrets"]
  creds["TLS key and optional token as root-only credentials"]
  prom["Prometheus job added by hand"]

  bin --> pre
  pre --> units
  cfg --> units
  creds --> units
  units --> prom
```

The binary is built off the server. The host does not need a Go toolchain. Prometheus configuration is a reviewed diff, not an automatic rewrite. Rollback is the previous binary, which the installer keeps.
