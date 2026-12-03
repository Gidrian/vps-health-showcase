# Architectural decisions

The private repository does not keep a formal ADR log. Several choices are written down next to the code, with a reason: reuse Prometheus, skip cAdvisor, pin a self-signed certificate instead of a Tailscale certificate, keep Docker out of the API process. Those are treated below as documented decisions.

Other notes are retrospective. They describe what the implementation does and what else would have been reasonable. They are not a claim that every alternative was debated at the time.

## Reuse the Prometheus that is already installed

**Context.** The host already stores host and request series in Prometheus 2.45 and already scrapes node_exporter.

**Constraints.** A small VPS. A second time-series database would cost RAM and would split history across two query languages. The phone needs 30 days only if Prometheus actually has them.

**Approach.** The agent queries the existing Prometheus. It adds one scrape job for its own exporter. Optional recording rules compute a few ratios and the merged request quantiles. Retention is read from Prometheus, and the client marks ranges that start before the oldest sample.

**Alternatives.** A embedded TSDB inside the agent. Remote write to a hosted Prometheus. Reading node_exporter's text endpoint directly and keeping a ring buffer on disk.

**Trade-offs.** The agent inherits Prometheus's retention, its lack of authentication, and its query cost. The API therefore refuses to start unless Prometheus is bound to loopback, and it checks that the port is not accepting connections on other local addresses. Operators who wanted a managed backend would have to run one themselves. The gain is one history, one query language, and no extra database process.

**Outcome.** Chart and insight queries are PromQL against that server. A rule unit test runs in Prometheus 2.45.3 and checks the merged-quantile expression. This is documented project behaviour, not a benchmark against another database.

## Read cgroup files instead of running cAdvisor

**Context.** Per-container CPU, memory, I/O, restarts, and health were not in Prometheus. Coolify's own sentinel collects some container stats for Coolify's UI. Its storage format and push path are internal, and reading its settings through the API exposes a token unless the caller has a sensitive-read scope.

**Constraints.** The box is small. cAdvisor is a large process for this job. Depending on sentinel would couple the agent to an undocumented protocol and would still not land series in Prometheus.

**Approach.** A collector reads cgroup v2 (`cpu.stat`, `memory.current`, `memory.stat`, `memory.events`, `io.stat`, `pids.current`) and the container network namespace. Docker is used for the container list, inspect fields the agent actually stores, health, restart count, and the event stream. The Docker client issues GET only, and container ids placed in a path are checked as 64 hex digits. Environment, mounts, and the command line are not decoded.

**Alternatives.** cAdvisor. The full Docker SDK with a general-purpose client. Parsing `docker stats`.

**Trade-offs.** The collector must understand cgroup layout, including `cpu.max` and `memory.max` values of `max` (no limit) and missing files (unknown, not zero). That is more code than enabling a known exporter, and it is specific to cgroup v2 under systemd's docker scope paths. The project tests the parser with fixture trees, including the "max means absent" case. The benefit is a few tens of megabytes instead of another heavy exporter, and a client that cannot call the Docker endpoints it does not contain.

**Outcome.** An end-to-end run on the development machine read real cgroup and netns counters without root and served them as Prometheus text. The same notes say unit coverage of the collector loop itself is thinner than coverage of the parser and the identity function. The loop was exercised by that end-to-end run, not by a unit test.

## One static Go binary and two commands

**Context.** The server should not gain a language runtime or a tree of packages. The same program has to run as a privileged collector and as a locked-down API.

**Constraints.** Build on a workstation, copy a binary, check a checksum. CGO off, so SQLite has to be pure Go.

**Approach.** `vps-health collector` and `vps-health api`, plus `init-tls`, `enroll`, `devices`, and `check-config`. Dependencies are a YAML parser, pure-Go SQLite, and a QR encoder. Prometheus text format is written by a short encoder in the repo. The Docker and Coolify clients are likewise local.

**Alternatives.** A Python agent. A shell pipeline of `curl` and `jq`. The official Prometheus and Docker client libraries.

**Trade-offs.** Hand-rolled clients miss features and can drift from upstream. They also cannot grow a method the author did not write, which is the property the security model wants. The project notes contrast the measured RSS with a rough expectation for a Python process. That comparison is an estimate in the notes, not a side-by-side run. The measured side is the Go processes on the development laptop: about 20 MiB and 19 MiB RSS.

**Outcome.** The install path copies one Linux amd64 binary. The first VPS install was built on the VPS with CGO disabled, from the same tree, after the workstation build path had already been used in development.

## Split the API from the collector

**Context.** Something has to hold the Docker socket, and something has to be reachable from the phone.

**Constraints.** A bug, a path injection, or a future endpoint should not turn phone reachability into root. Tailscale gets the phone onto a private network, but every device on that network can open a TCP connection.

**Approach.** Two systemd services, two users, socket communication for the two reads the API needs. The API's address-family and IP allowlists are in the unit. The process also checks the listen address and Prometheus's exposure before it serves.

**Alternatives.** One process with the socket, bound to Tailscale, relying on device auth. A socket-proxy container in front of Docker as the only isolation. Mutual TLS between more services.

**Trade-offs.** Two failure domains. The API can be up while Docker metrics are missing, which the UI already has to represent. A socket proxy is documented as an optional extra, not as a requirement, because the collector's client is already GET-only. The split does not protect against a kernel bug or a mistake that puts the API user in the docker group. The unit file is the thing a reviewer checks for that.

**Outcome.** The API unit and the collector unit declare different users and different capabilities. Tests cover rejected binds. On the recorded VPS install, the API listened on the tailnet address only, refused unauthenticated calls, and was not reachable on the public address. Those checks are in the project test notes. The address itself is not repeated here.

## Pin a self-signed certificate

**Context.** The phone must know it is talking to this agent, not to another device on the tailnet that obtained a name.

**Constraints.** A Tailscale HTTPS certificate needs MagicDNS and HTTPS enabled, and it renews on a short lifetime. Pinning the leaf of a public CA would trust every certificate that CA issues. Operating a private CA for one phone is more machinery than the threat needs.

**Approach.** `init-tls` writes an ECDSA P-256 key and a self-signed certificate with a long lifetime and the listen address as an IP SAN. Enrollment prints the SPKI SHA-256 pin next to the code and inside the QR. The client checks the leaf's dates, the IP SAN through the normal hostname verifier, and the pin. System and user CAs are not consulted. The server and the client both require TLS 1.3. Cleartext is disabled in the app's network security config. Redirects are not followed.

**Alternatives.** Tailscale certificates, pinned or not. A public name and Let's Encrypt, with the API on a public interface. A VPN without application-level authentication.

**Trade-offs.** Certificate rotation means re-enrolling every phone. Ten years is a long lifetime for a key that lives on the VPS. The project prefers that operational cost to a 90-day renewal that would break pins or, if pins were dropped, would trust a much larger set of keys. The pin is only as good as the operator's comparison at enroll time. The CLI prints it for that comparison. It does not skip it.

**Outcome.** Client tests against a local TLS server accept the matching pin and refuse a different pin before sending a request. The recorded VPS install refused TLS 1.2 and refused plain HTTP on the TLS port.

## SQLite for rows that are not series

**Context.** Devices, findings, and deployment events are updated in place and queried by identity. They are a poor fit for Prometheus labels.

**Constraints.** No extra database server. The files must survive restart. Writes are single-writer and small.

**Approach.** Each process owns a SQLite file under its state directory, mode 0700, via a pure-Go driver. Enrollment uses a conditional update inside a transaction. Findings have indexes for the open set and for resolved retention.

**Alternatives.** A JSON file rewritten on each change. Bolt or another embedded key-value store. Tables inside Prometheus as annotations.

**Trade-offs.** SQLite concurrency is limited, which matches the one-writer design and would be the wrong tool if many API replicas existed. There are no replicas. Backup is "copy the state directory", and the uninstall path can keep it. The schema is migrated only by `CREATE TABLE IF NOT EXISTS` in this version. That is acceptable while there is one operator and no shipped migration of live data. It will not do for a later incompatible change. No such change is claimed here.

**Outcome.** Auth tests cover expiry, single use, and a 16-goroutine redemption that yields one winner. Insight tests cover hysteresis, the recovery streak, relapse, cooldown, escalation, and the rule that a query error does not count as recovery.

## Draw charts in Compose

**Context.** The client needs gaps, stacked series, threshold lines, deployment markers, and a scrubbable point. It also needs line style that does not depend on colour alone.

**Constraints.** A phone UI, including large text and a reduced-motion setting. No desire to adopt a chart library whose default is to interpolate or to fill gaps with zero.

**Approach.** A canvas chart with an explicit nullable series. Stacking is a pure function tested on the JVM. Legend swatches repeat the dash and the marker.

**Alternatives.** A Compose chart library. A WebView around a JavaScript chart. Server-rendered images.

**Trade-offs.** Accessibility of a canvas is weaker than text. The chart sets a content description from the latest non-null point, which is a summary, not a data table. The request screen still has a table of numbers beside the chart. Custom drawing is more code to maintain and is easier to get exactly right about nulls. Screenshot tests rendered the real composables, which is how a broken header was found and fixed during development. Those tests do not replace a pass on a physical phone. The project says so.

**Outcome.** JVM tests cover gap and stack math, and formatting that must not turn null into zero. The frames in this showcase are from that render path.

## No on-box alerting

**Context.** It is tempting to add push notifications from the same agent.

**Constraints.** If the VPS, its network, or Tailscale is down, the agent is down with it. A notification path that starts on the VPS cannot deliver the one alert that matters most.

**Approach.** Do not build that path. Document the limit in the operator-facing README. Insights exist for when a person opens the app. An external uptime check, any hosted HTTP probe against a public site, is the recommended complement. It is not implemented here.

**Alternatives.** Alertmanager on the same host. A phone push from the API. A second agent outside the VPS.

**Trade-offs.** The product will not wake the operator. That is a real gap for incident response. Closing it inside this repository would have pretended the gap was smaller than it is. The client data model can enroll another server later. That does not create an external watchdog.

**Outcome.** The app has no notification permission and no background work in this version. The test notes repeat the limit.

## Monitoring only, including toward Coolify

**Context.** Coolify can deploy. A token with deploy or write scope would make the agent a second control plane.

**Constraints.** The operator still wants application names, status, and recent deployments next to the charts.

**Approach.** The documented token permission is read, not sensitive-read, write, deploy, or root. The client decodes whitelisted fields. FQDNs are reduced to scheme and host. Redirects are not followed, so a token cannot be bounced to another host. Commit values are kept only when they look like a short hex prefix. Failures back off, and a Coolify outage does not stop the rest of the collector.

**Alternatives.** Scrape Coolify's database. Use the sentinel token. Skip Coolify entirely and show Docker names only.

**Trade-offs.** The integration is version-sensitive. It was checked against Coolify 4.6.0's API, including a deployments response shape that did not match that version's OpenAPI schema. The client accepts the shape that the server actually returned. A later Coolify can break the mapping. The identity fallbacks exist because the live labels were already not the happy path. Deep links stop at the dashboard root.

**Outcome.** Coolify tests cover redaction, authentication failure, and unavailability. The recorded install used a read-only token and linked containers. Counts from that host are omitted here.
