# Architectural decisions

Nine choices shape VPS Health. Some are written down next to the implementation, with the constraint that produced them: reuse the Prometheus that is already installed, read cgroup files instead of adding cAdvisor, keep the Docker socket out of the API process, pin a self-signed key instead of a Tailscale certificate, and skip an on-host alerting path that cannot fire when the host is down. Those are documented decisions.

Other notes below are retrospective. They describe what the code does and which other designs would have been reasonable for the same constraints. They are not a record that every alternative was compared at the time.

The setting for all of them is one small self-hosted machine that already runs Prometheus, Docker, and optionally Coolify, with a single operator and a phone on a tailnet. A choice that fits that machine is not a claim that the same choice is the right default for a fleet, a team with partial access, or a host that does not already have Prometheus.

## Reuse the Prometheus installation that is already there

**Problem.** The phone needs history for host resources and for request rate and latency. That history already exists.

**Constraints.** The host is a small VPS. Prometheus 2.45 is already installed and already scrapes node_exporter and the nginx timing pipeline. A second time-series database would spend RAM and would split one machine's history across two query languages. A 30-day view is available only when Prometheus actually retains those samples.

**Approach.** This is a documented decision. The agent queries the existing Prometheus and adds one scrape job for its own exporter. Optional recording rules compute a few host ratios and the merged request quantiles. Retention is read from Prometheus flags at runtime, and the client marks a range that starts before the oldest sample.

Reusing the installed server is appropriate here because the operator already runs it, already understands its retention, and does not need a second query language for one host. The agent inherits that server's limits instead of inventing a smaller store beside it.

**Alternatives.** An embedded TSDB inside the agent, remote write to a hosted Prometheus, or a ring buffer filled by reading node_exporter's text endpoint would each be a reasonable way to keep history. None of those is recorded as a comparison that was run. The implementation notes record a shorter list of things that were not added, for stated reasons: OpenTelemetry Collector, because nothing on the host emits OTLP; Grafana, because the phone is the UI; Loki, because logs are out of scope.

**Trade-offs.** The agent inherits Prometheus's retention, its lack of authentication, and the cost of the queries the API runs. The API therefore refuses to start unless the Prometheus URL is a loopback address, and it probes the same port on other local addresses before it serves. An operator who wanted a managed backend would run that backend themselves. The gain on this host is one history and one query language, and no extra database process.

**Validation.** Chart and insight queries are PromQL against that server. A rule test runs in Prometheus 2.45.3 and checks the merged-quantile expression. That test is a check of the expression, not a benchmark against another database.

## Read cgroup files instead of adding another exporter

**Problem.** Per-container CPU, memory, I/O, restarts, and health were not in Prometheus. The phone cannot show container history without a source that lands in the existing server.

**Constraints.** The machine is small. Coolify's sentinel already collects some container stats for Coolify's own UI. Its storage format and push path are internal, and reading its settings through the API exposes a token unless the caller has a sensitive-read scope. Those series do not arrive in Prometheus.

**Approach.** This is a documented decision. The implementation notes reject cAdvisor as too heavy for this box and reject a dependency on sentinel. The collector reads cgroup v2 (`cpu.stat`, `memory.current`, `memory.stat`, `memory.events`, `io.stat`, `pids.current`) and the container network namespace. Docker is used for the container list, the inspect fields the agent stores, health, restart count, and the event stream. The Docker client issues GET only, and a container id placed in a path is checked as 64 hex digits. Environment, mounts, and the command line are not decoded.

Reading the cgroup files is appropriate because the kernel already maintains the counters, the collector can publish them on a loopback port Prometheus already knows how to scrape, and the host does not gain another long-running exporter. That fit is specific to cgroup v2 and to systemd's docker scope paths. It is not a general argument against cAdvisor on a larger host.

**Alternatives.** cAdvisor is the alternative the notes name and decline. Parsing `docker stats`, or adopting a general-purpose Docker client, would also have produced numbers. Those two are reasonable in retrospect. They are not written down as a trial that was run. The notes do record that the project does not use the official Docker SDK. The client in the tree is a short GET-only implementation.

**Trade-offs.** The collector has to understand the cgroup layout, including `cpu.max` and `memory.max` values of `max` (no limit) and missing files (unknown, not zero). That is more code than enabling a known exporter, and it will not track a cgroup v1 host or a different scope layout without further work. A GET-only client limits the calls this program contains. It does not sandbox the socket. The daemon accepts whatever the collector process is later changed to send.

The measured size of this collector, on a development laptop after 24 minutes with ten containers, was about 20 MiB RSS. The notes' description of cAdvisor as too heavy is a sizing judgment for this machine. No cAdvisor process was measured beside it, so this document does not state a resource delta.

**Validation.** Parser tests use fixture trees, including the case where `max` means no limit and a missing file stays absent. An end-to-end run on the development machine read real cgroup and network-namespace counters without root and served them as Prometheus text. The same notes say unit coverage of the collector loop is thinner than coverage of the parser and the identity function. The loop was exercised by that end-to-end run, not by a unit test.

## One static Go binary, two process responsibilities

**Problem.** The server component has to run as a privileged collector and as a locked-down API, and the host should not gain a language runtime or a package tree in order to do that.

**Constraints.** The intended install is a binary built on a workstation, copied to the server, and checked with a checksum. CGO is off, so the SQLite driver has to be pure Go. The recorded VPS install was compiled on the server with the same settings, because a toolchain had been placed there for that attempt. Both paths produce one Linux amd64 binary.

**Approach.** This is a documented decision. `vps-health collector` and `vps-health api` are two commands of one program, together with `init-tls`, `enroll`, `devices`, and `check-config`. The dependencies written down next to that choice are a YAML parser, pure-Go SQLite, and a QR encoder. Prometheus text format is written by a short encoder in the tree. The Docker and Coolify clients are local as well.

One binary fits this environment because there is one host to update, rollback is a copy of the previous binary, and the two responsibilities still run as different users under systemd. The split of responsibility is in the unit files and the command, not in a second language or a second repository of packages.

**Alternatives.** The notes estimate that a Python interpreter would sit at roughly 30–40 MiB per process before doing work. That figure is an estimate, not a side-by-side run. A shell pipeline of `curl` and `jq` is a reasonable retrospective alternative for a few counters and a poor fit for TLS, SQLite, and a long-running collector. The official Prometheus and Docker client libraries are the libraries the implementation explicitly does not use. The reason recorded for the Docker client is the small GET-only surface, not a measured performance difference.

**Trade-offs.** Hand-rolled clients miss features and can drift from upstream. They also cannot call a method that was never written, which is the property the Docker client is there to keep. The measured side, on the development laptop, is the Go processes: about 20 MiB RSS for the collector and 19 MiB for the API. Those are one session. They are not a comparison with another language on the same workload, and they are not a capacity plan.

**Validation.** The install path is one Linux amd64 binary. Development used the workstation build. The first VPS install was built on the VPS with CGO disabled, from the same tree.

## Separate the network-facing API from the collector

**Problem.** Something has to hold the Docker socket, and something has to be reachable from the phone. Docker's socket can start containers and mount the host. The phone is on a tailnet where every member can open a TCP connection.

**Constraints.** A bug, a path injection, or a later endpoint should not put that socket in the process the phone can reach. Tailscale provides the network path. It does not authenticate the device.

**Approach.** This is a documented decision. Two systemd services run the same binary as different users. The collector user is in the `docker` group. The API user is not. The API reads inventory and deployments from a Unix socket. Its unit denies addresses and then allows loopback and the Tailscale prefixes, and the process checks the listen address and Prometheus's exposure before it serves.

The split matches a single self-hosted host because the privilege boundary is two unit files an operator can read, not a service mesh. It is the right amount of separation when one person installs both units and can see if `SupplementaryGroups=docker` was copied onto the API.

**Alternatives.** One process with the socket, bound to Tailscale and protected only by device authentication, is the arrangement the split exists to avoid. The implementation notes describe an optional socket-proxy container as a further hop in front of Docker. That proxy is not required, and it was not part of the recorded install. Mutual TLS among more services would be reasonable on a larger deployment. It is not recorded as a design that was tried here.

**Trade-offs.** Two processes mean two logs and a failure mode the UI has to show: the API up, Docker metrics missing. The split does not survive a unit file that puts the API user in the docker group, and it does not protect against a kernel bug. A GET-only client does not make the socket safe. The collector process can open it, and a later change that adds a write call is not stopped by the kernel. Inspect decoding drops environment, mounts, and the command. That is a property of this decoder.

**Validation.** The two units declare different users and different capabilities. Tests cover rejected binds. On the recorded VPS install the API listened on the tailnet address, refused unauthenticated calls, and was not reachable on the public address. The address itself is not repeated here. Those checks are in the project test notes.

## Pin the server public key

**Problem.** The phone has to know it is talking to this agent. Another device on the tailnet that answers on the same port, or a certificate signed by a public authority for a name the phone did not intend, should not be accepted.

**Constraints.** A Tailscale HTTPS certificate needs MagicDNS and HTTPS enabled, and it renews on a short lifetime. Operating a private CA for one phone is more machinery than this threat needs. The operator can compare a pin once, at enrollment, because there is one operator and a small number of phones.

**Approach.** This is a documented decision. `init-tls` writes an ECDSA P-256 key and a self-signed certificate with a ten-year lifetime and the listen address as an IP SAN. Enrollment prints the pin beside the code and inside the QR. The pin is the SHA-256 of the leaf certificate's Subject Public Key Info, not a hash of the certificate bytes.

The client checks the leaf's validity period, lets the HTTP stack check the IP SAN, and compares the SPKI digest with the pin stored at enrollment. It does not consult the system CA store or a user CA store. Both sides require TLS 1.3. The app's network security config disables cleartext, and the client does not follow redirects.

Trusting a certificate authority would mean accepting any certificate that authority signs for the expected name, subject to path building. Pinning this public key means rejecting every other key, including other certificates from the same authority. A replacement certificate that reused the same key would still match the pin. `init-tls` generates a new key, so replacing the certificate changes the pin.

**Alternatives.** The implementation notes consider `tailscale cert` and do not use it. Pinning each renewed Tailscale key would break the app at every renewal. Leaving the pin off and trusting that public issuer would accept any certificate the issuer signs for the name. A public name and a public certificate authority, with the API on a public interface, would be a reasonable alternative in retrospect. It is not recorded as a trial, and it would publish the API in exchange for a CA the phone already trusts. The notes do reject treating the VPN as login: every data request still needs a device credential.

**Trade-offs.** Key rotation is a re-enrollment of every phone. Ten years is a long lifetime for a key that lives on the VPS. The project prefers that operational cost to a short renewal that would either break pins or, if the pin were dropped, trust a much larger set of keys. The pin is only as strong as the comparison the operator makes at enroll time. The CLI prints the pin for that comparison. There is no certificate-revocation protocol other than replacing the key and enrolling again. Device credentials can still be revoked without touching the certificate.

**Validation.** Client tests against a local TLS server accept the matching pin and refuse a different pin before sending a request. The recorded VPS install refused TLS 1.2 and refused plain HTTP on the TLS port.

## SQLite for rows that are not series

**Problem.** Devices, findings, and deployment events are updated in place and queried by identity. They are a poor fit for Prometheus labels, and they must survive a process restart.

**Constraints.** No extra database server. Writes are single-writer and small. CGO is off, so the driver is pure Go. There is one API process and one collector process, not a set of replicas.

**Approach.** This is a documented decision, stated briefly: these rows are not time series, and they are bounded. Each process opens its own SQLite file under its state directory, mode 0600. The open flags set WAL mode, a busy timeout, foreign keys, `synchronous=NORMAL`, and a single connection. Enrollment consumes a code with a conditional update inside a transaction. Findings are indexed for the open set and for resolved retention. The schema in this version is applied with `CREATE TABLE IF NOT EXISTS`.

SQLite fits this host because the data is a few kinds of row, one writer, and no need for a second server process beside Prometheus. It would be the wrong store if the API were replicated.

**Alternatives.** A JSON file rewritten on each change, an embedded key-value store, or Prometheus annotations would be reasonable in retrospect. They are not recorded as options that were tried. The property the notes do record is the split: series stay in Prometheus, and these rows stay in SQLite.

**Trade-offs.** WAL mode changes how a copy has to be taken. Committed data can sit in the `-wal` file until a checkpoint. Copying the main database file while the process is running can omit those commits or produce a file SQLite will not open cleanly. A consistent snapshot is SQLite's online backup API, or the `VACUUM INTO` statement, which writes a quiescent copy. Stopping the writer and then copying the database together with its `-wal` and `-shm` files is the other consistent option. The project does not ship a backup command.

Uninstall leaves the state directory in place unless a purge flag is passed. That keeps the live files. It is not a point-in-time copy. `synchronous=NORMAL` can lose the last transactions on a power loss. That matches a monitor whose series of record are in Prometheus, and it is a weaker durability setting than `FULL`.

`CREATE TABLE IF NOT EXISTS` is enough while one operator has not shipped an incompatible change to live data. It will not migrate an existing table when a later version needs a different shape. No such migration is claimed here.

**Validation.** Auth tests cover expiry, single use, and a 16-goroutine redemption that yields one winner. Insight tests cover hysteresis, the recovery streak, relapse, cooldown, escalation, and the rule that a query error does not count as recovery.

## Draw charts in Compose

**Problem.** The client has to show gaps, stacked series, threshold lines, deployment markers, and a point the operator can scrub. Two series also have to remain distinguishable when colour is hard to see.

**Constraints.** The UI is a phone, including large text and a reduced-motion setting. A chart that interpolates across a missing sample, or that draws a gap as zero, would contradict the API contract.

**Approach.** This is a documented decision. Charts are a Compose canvas with an explicit nullable series. The implementation notes prefer that to a chart library because the gap behaviour stays under the app's control, and because dash pattern and marker shape carry the series identity as well as colour. Stacking is a pure function tested on the JVM. Legend swatches repeat the dash and the marker.

A custom canvas is appropriate for this app because the unusual requirement is the null, not a large catalogue of chart types. The request screen still has a table of numbers beside the chart.

**Alternatives.** A Compose chart library is the alternative the notes set aside, for gap handling. A WebView around a JavaScript chart, or images rendered on the server, would also have drawn lines. Those two are reasonable in retrospect and are not recorded as prototypes.

**Trade-offs.** A canvas is harder to read with a screen reader than a table. The chart's content description is the latest non-null point, which is a summary. Custom drawing is more code to keep, and every new series has to keep the null. Screenshot tests rendered the real composables, which is how a broken header was found and fixed during development. Those tests do not replace a pass on a physical phone.

**Validation.** JVM tests cover gap and stack math, and formatting that must not turn null into zero. The frames in this repository are from that render path.

## Do not alert from the host that is being watched

**Problem.** It is natural to want the phone to buzz when the VPS is in trouble, and to implement that buzz in the same agent.

**Constraints.** If the VPS, its network, or Tailscale is down, the agent is down with it. A notification path that starts on the VPS cannot deliver the message that the VPS has disappeared. The phone polls only while a screen is open.

**Approach.** This is a documented decision. Alertmanager is in the list of components that were not added, because an alerting path on this host cannot run while the host is down. The app has no notification permission and no background work in this version. Insights are evaluated when the API is up, and the operator sees them by opening the app. An external uptime check, any hosted HTTP probe against a public site, is the complement the operator documentation points at. It is not implemented here.

That limit is appropriate to state plainly for a single self-hosted machine. Building the push path inside this agent would not have created an observer outside the failure domain.

**Alternatives.** Alertmanager on the same host is the alternative the notes decline. A push from the API to the phone has the same failure domain. A second watcher outside the VPS would close the gap. The client can enroll another server later. That data model does not create the watcher.

**Trade-offs.** The product will not wake the operator. Outages that happen while the app is closed are invisible here. That is a real gap for incident response. Closing it would be a different system, with a network position the agent does not have.

**Validation.** The app in this version has no notification permission and no background work. The test notes repeat the limit. Nothing in the recorded install demonstrates an alert delivered while the host was down, because that path was not built.

## Read Coolify, and do not operate it

**Problem.** Coolify already knows application names, status, and deployments. The charts are more useful with those names, and a restart finding is more useful if a deployment in the same window is visible. A token that can deploy would make the agent a second control plane.

**Constraints.** The operator still wants names and recent deployments next to the charts. The integration has to tolerate Coolify being down, unconfigured, or on a slightly different response shape. Container metrics have to continue in all of those cases.

**Approach.** This is a documented decision. The token permission written down for the integration is read, not sensitive-read, write, deploy, or root. The client decodes a fixed set of fields. FQDNs are reduced to scheme and host. Redirects are not followed, so a bearer token is not sent to another host. Commit values are kept only when they look like a short hex prefix. Failures back off. The collector continues if Coolify does not answer.

A read-only client is the right scope for a monitor on a machine Coolify already administers. The agent does not need to deploy in order to show that a deploy happened.

**Alternatives.** Skipping Coolify and showing Docker names only would have avoided the version dependency. The notes instead use the documented HTTP API, checked against Coolify 4.6.0. Depending on sentinel for these names was declined for the same reasons as the metrics decision: an internal protocol, and a sensitive token to read its settings. Scraping Coolify's database is a reasonable retrospective alternative and is not what was built. It would have coupled the agent to a schema and to credentials that can read more than names and deployments.

**Trade-offs.** The integration is version-sensitive. It was checked against Coolify 4.6.0, including a deployments response that was an object with a count and a list where that version's OpenAPI schema described a bare list. The client accepts the shape the server returned. A later Coolify can break the mapping. Identity fallbacks exist because the labels on the host were already not the simplest reading of the documentation. Deep links in this version open the dashboard root.

**Validation.** Coolify tests cover redaction, authentication failure, and unavailability. The recorded install used a read-only token and linked containers to applications. Counts from that host are not included here.
