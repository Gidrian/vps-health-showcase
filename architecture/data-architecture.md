# Data architecture

Three stores, with different jobs.

| Store | Holds | Does not hold |
|---|---|---|
| Prometheus | Host, request, and container series. Retention is whatever that Prometheus was given, read at runtime from its flags. The project notes describe a host configured for 30 days or 2 GB, whichever comes first. | Devices, findings, deployment rows |
| API SQLite | Device verifiers, enrollment-code hashes, insight findings | Time series, container samples |
| Collector SQLite | Deployment events observed from Coolify | Metrics |

Neither SQLite file is a queue and neither is shared between the processes. The API learns about deployments by calling the collector. Each file is opened in WAL mode with a single writer connection and `synchronous=NORMAL`.

A consistent copy of a live database is SQLite's online backup API, or the `VACUUM INTO` statement. Stopping the writer and then copying the database together with its `-wal` and `-shm` files is the other consistent option. Copying the main file alone, while the process is running, can omit commits that still sit in the WAL. Uninstall leaves the state directory in place unless a purge flag is set. That keeps the live files. It does not take a snapshot, and the project does not ship a backup command. `synchronous=NORMAL` can lose the last transactions if power fails before a checkpoint.

## Series the agent adds

Host series stay in node_exporter's names. The agent adds a bounded exporter, roughly twenty-five series per running container plus a few dozen fixed series: TCP state counts, a top-N of process command names, probe results, and the collector's own sample duration and resident memory.

Container labels are the stable identity: Coolify UUID, type, project, and a display name. Types are application, service, database, infra, and unmanaged. `infra` means Coolify manages the container but did not set a resource type; in practice that is Coolify's own containers, and they must not be counted as applications. Container ID and image digest are not labels. A redeploy would otherwise break every chart.

Counters are raw. Rates, increases, and quantiles are computed in PromQL at read time, so a counter reset from an agent restart or a new container is handled by `rate`. The client does not subtract two gauges.

CPU is in cores. A value of 1.0 is one full core, not "100% of the machine". The host's CPU count is queried, not hard-coded, and the UI says so. Memory distinguishes the cgroup current total, a working set that subtracts inactive file cache, anonymous memory, the limit, and swap. A missing limit stays absent. The UI then compares against host RAM and says there is no limit, instead of inventing one. Network counters prefer the container's own `/proc/<pid>/net/dev` and fall back to the Docker stats API. Host-network containers do not get attributed traffic, because there is nowhere honest to put it.

Process rows use the `comm` field only. Command lines and environments are not read.

## Identity across replacement

Coolify's labels carry the resource UUID for applications and databases. On the host this project was written against, service containers did not carry that UUID label; they carried a numeric service id, and the 24-character id was in the container name (`<sub-name>-<id>`). The collector uses the label when it exists and the name pattern when it does not. A config key can point at a different label if a future Coolify version moves the UUID. Unmanaged containers key off compose project and service, or off the name with a trailing deployment timestamp stripped.

That logic is covered by unit tests, including the service-name shape confirmed during discovery. The discovery notes themselves are not reproduced here. They contain host-specific names.

Prometheus recording rules for container CPU use the same label set, so a recorded series and a live query still refer to the same object after a redeploy.

## Requests

Request series already exist before this project: a counter by server and status class, and histograms for request duration and upstream duration. The API computes shares and quantiles. Overall latency is `histogram_quantile` over buckets summed across servers. It is not the average of per-server quantiles. A Prometheus rule test in the project pins that distinction on a fixture: the merged p95 and the average of the per-server p95s differ, and the rule asserts the merged value.

Windows with fewer than 50 requests do not get a percentile point. The latency-insight rule asks for more traffic than that, and for a p95 that is already large enough to be worth a ratio, before it will call a slowdown. If the timing target is down, or there are no series, the client says telemetry is unavailable. It does not draw a zero error rate.

Coverage is incomplete by construction. Traffic that terminates in a tunnel and never reaches this nginx, and servers with access logs disabled, are absent. The UI is expected to say so rather than imply the chart is the whole server.

## Charts as a contract

A chart is a grid: start timestamp, step, count, and one array of nullable numbers per series. The array index is the only time coordinate. A missing Prometheus sample becomes null. Nothing is interpolated and nothing is zero-filled. The client breaks the line at null. That contract is what makes "the uplink was idle" and "we have no sample" different statements.

For ranges of 24 hours and longer, an extra series carries the max over the step, so the average line cannot hide a short spike. Instant scalars that are NaN or infinite are treated as absent.

## Findings

A finding is a row: rule, entity, severity, status (`open` or `resolved`), timestamps, a clear streak, and a JSON document. The document holds the human title, the measurements, the hypothesis, the next step, the confidence, and which chart to open. The hypothesis text is stored because it is part of what the operator saw, not because the agent learned it. The strings are written with the rules.

Entities that vanish from a successful evaluation are treated as clear and start the recovery streak. Entities that vanish because the query failed do not. That difference is the whole point of the "insufficient data" status on a rule.

## Devices

A device row is an id, a display name, a verifier, created time, last seen, and an optional revoked time. An enrollment code row is a hash, an expiry, a used time, and an invalidated flag. Neither table contains the code or the secret. Last-seen updates are throttled to about a minute so a polling phone does not write the database on every request.

## Deployment events

The collector keeps a short history of Coolify deployments: which application, which status, a short commit prefix when the value is hexadecimal, and the created and updated timestamps. Duration is `updated_at` minus `created_at` for terminal statuses. Coolify, in the version this client was checked against (4.6.0), does not provide a separate finish time, so the UI treats duration as approximate. Commit messages are not stored. The API overlays these events on the matching container's charts.

Coolify deep links in this version open the dashboard root. Project and environment identifiers are not fetched for a deep link. That is a gap in the client, not a hidden feature.

## Bounds that protect Prometheus

The project estimates the exporter at about 25 series per container plus about 40 fixed series. At a 15-second scrape, a host with a few dozen containers is on the order of a few dozen samples per second. The notes project that as a few hundred megabytes over 30 days inside a 2 GB Prometheus cap, using a typical on-disk bytes-per-sample assumption. That projection was not confirmed with a one-day TSDB measurement. The systemd units also cap the agent: 96 MiB and 20% of one core for the collector, 128 MiB and 25% for the API.

Each phone refresh runs a handful to a few dozen short queries. Polling is 30 seconds and only while the app is open. There is no fan-out to other users.

## What is intentionally not modelled

- Logs, env vars, compose files, and Coolify configuration snapshots.
- Per-request traces or exemplars.
- A second copy of host CPU in the agent's own exporter.
- Cross-host aggregation. A second server is a second enrollment on the phone, not a cluster query.
