# Engineering case studies

Five notes on behaviour that is in the implementation. Measurements are quoted from the project notes of 6 November 2026 and are not extended past what those notes contain. Host names, addresses, and inventories are left out.

Container identity across a redeploy sits in the third note, next to the rules for missing data. Both are about what the UI is allowed to invent when a series or a name changes.

## 1. Privilege separation and secure monitoring

### Problem

The container data worth showing sits behind Docker's socket, and the interface is a phone on the far side of a VPN. Anyone who can speak the Docker API with that socket can mount the host. Putting the socket in the same process as the HTTP API would mean a defect in request handling sits next to that capability. A later "restart" route would be the same mistake, added on purpose.

### Requirements

- The phone can read health, history, and findings.
- No request from the phone can start, stop, exec, or deploy.
- A defect in the HTTP layer should not have the Docker socket in the same address space.
- The API should refuse a configuration that publishes it on a public or LAN address.
- Prometheus has no authentication in this setup. If it accepts connections beyond loopback, the API should not start.

### Implementation

Two systemd services run the same static binary as different users.

The collector user is a supplementary member of the `docker` group. Its Docker client has a small set of GET paths: version, container list, one container's inspect, a one-shot stats call used only when network counters cannot be read from the namespace, and the event stream. Paths are not taken from the caller. Inspect decoding ignores environment, mounts, and the command. The collector's network listener is the metrics port, and startup rejects a non-loopback bind. The API reads inventory and deployments from a Unix socket in the collector's runtime directory. That socket has no generic proxy to Docker.

The API user is not in the `docker` group. Its unit sets `IPAddressDeny=any` and allows loopback plus the Tailscale prefixes. It also has to allow the netlink address family, or the exposure check cannot list local addresses. The first boot on the VPS hit that omission, which [case study 5](#5-diagnosing-a-systemd-startup-failure) records. Startup still probes whether Prometheus's port accepts a connection on any non-loopback local address, and it refuses to serve if one does. Device authentication sits on every data route. The enroll route is the exception, and it does not proxy to Docker or to Prometheus.

There is no shell execution and no generic file or URL endpoint. Process inspection reads `comm`, not the command line.

### Technical considerations

The split is there so the process the phone can reach does not hold the socket. Two mistakes are made visible in review. The Docker client has no POST method to extend by accident, and a public bind requires a specific acknowledgement string in the configuration rather than a silent boolean.

The admin socket that mints enrollment codes checks the peer uid with `SO_PEERCRED` and accepts root or the API's own uid. Mode `0600` on the socket is not the only control. A local process that could connect would otherwise be enough if the mode were loosened.

The API's address check treats the Tailscale ranges as allowable listen addresses. Any address in those ranges passes the classifier. Device authentication is what keeps other tailnet members from reading metrics.

### Trade-offs

Two processes mean two logs and a failure mode the UI already has a source row for: the API up, the collector down. The design does not survive `SupplementaryGroups=docker` being copied onto the API unit. Review of the unit file is part of the control.

A GET-only Docker client does not make the socket safe. The collector process can open it, and Docker will accept whatever that process sends. A later change that adds a write call would not be stopped by the kernel. Inspect responses can still contain secrets if the decoder keeps them. This client drops environment, mounts, and the command. That property belongs to this decoder. A socket-proxy image is described as an optional extra hop. It was not part of the recorded install. Kernel bugs are outside what the client can fix.

### Result

Code inspection shows no write calls to Docker and no control routes. Tests reject wildcard, public, and LAN binds, and they reject a non-loopback Prometheus URL. On the recorded install, unauthenticated and invalid credentials were refused, plain HTTP on the TLS port was refused, and the API was not reachable on the public address. The missing netlink family was a startup defect of the API unit, found by running it, and fixed in the shipped file. The notes do not describe an outage of the workloads on that host.

## 2. Secure device enrollment and revocation

### Problem

The API listens on a tailnet. Every device that joins the tailnet can open the port. Phones also get lost. A long-lived bearer token that a backup can copy, or a certificate that any installed CA can satisfy, fits neither fact.

### Requirements

- Putting a device on the tailnet must not be enough to read metrics.
- Pairing is something the operator does on the server. The code has a short lifetime and cannot be reused.
- The server must not store a secret it can show again.
- The phone must not put the credential where backup or device transfer will copy it.
- Revocation must work even if the lost phone is never recovered.
- The phone must refuse a server key other than the one it enrolled, including a key presented in a certificate a public CA would accept.

### Implementation

The operator runs an enroll command. It talks to the API over the admin socket, not over the network. The API returns a ten-character code, a ten-minute expiry, the listen address, and the certificate pin. The command prints a QR of a custom URI and prints the pin beside it. The operator compares the pin on the phone with the pin on the terminal.

The code is hashed before it is stored. Redemption is a single conditional update: the row must be unused, not invalidated, and unexpired. The transaction inserts the device only if that update changed a row. Sixteen concurrent redemptions in the test produce one device. Failed attempts are counted. After a threshold, outstanding codes are invalidated. A per-source limit and a global limit sit in front of that.

The device credential is a new 256-bit random value, returned once, in a versioned string with the device id. The row stores a SHA-256 verifier. Comparison is constant time, and an unknown id still compares against a dummy hash so the missing-row path is not a cheaper early return. A slow password hash is not used. The secret is random, not a human password.

The phone's trust manager checks the leaf certificate's validity period and the SPKI hash. It does not call the system trust store. OkHttp still checks the IP SAN. TLS is 1.3 only. The credential is encrypted with an AES-256-GCM key in the Android Keystore and written under `noBackupFilesDir`. Backup and device transfer exclude the application data. Revocation sets a timestamp. The next request gets a distinct forbidden error, and the client has a revoked state that is separate from a bad credential.

### Technical considerations

Rate limits live in process memory. A restart clears them. Codes are still single-use on disk, so the durable control survives the restart. The memory limits slow guessing and burn unused codes under a burst.

The pin is a name for the public key, not a second secret. Its value is the moment the operator looks at both screens. A QR that already contains the pin will enroll a phone that does not display the pin for comparison. The UI shows the pin and asks for the comparison. Whether that screen is obvious enough was not checked on a device. The project notes list QR scanning and the Keystore path as unverified on hardware.

Constant-time compare on a 256-bit value is implementation hygiene. The size of the secret is what makes guessing impractical.

### Trade-offs

A self-signed pin makes rotation a re-enrollment. The install notes say to keep the TLS directory across binary updates so a routine upgrade does not rotate the key.

There is no per-device scope. An enrolled phone can read every route. For one operator and one host, that matches the threat. It would be the wrong model for a team with partial access. No role split exists in this version.

Keystore protection depends on the phone. A rooted device or an unlocked emulator is outside the design. The tests use a fake trust manager and an in-memory credential store. They show the pin check and the request behaviour. They do not show hardware key storage.

### Result

Agent tests cover invalid, expired, reused, and raced codes, plus revoked credentials on the data routes. Client tests show that a wrong pin does not send the HTTP request, that a missing credential does not send one either, and that 401 and the revoked error map to different client states. The recorded install enrolled one phone over Tailscale. Hardware Keystore, the biometric prompt, and the camera scanner were not part of that verification.

## 3. Reliable metric processing and health evaluation

### Problem

Monitoring UIs often turn absence into a number. A gap in the scrape becomes a zero, and the operator reads an idle uplink. A percentile over a thin window looks as precise as a busy one. A rule whose query starts failing resolves the incident, because "no data" was coded as "condition false". A container replaced by a deploy shows up as a new series, and the history the operator wanted stays on the previous id.

### Requirements

- A missing sample must stay missing from the JSON through to the pixels.
- Histogram estimates must not be drawn when the window is too thin, and the UI must say why the point is empty.
- Overall latency must be the quantile of the merged histogram, not the average of quantiles.
- An insight must not recover because Prometheus errored or a target disappeared.
- The overview must not say healthy while a key source is missing.
- Container history must survive a Coolify redeploy that changes the container id and appends a timestamp to the name.
- Restart findings must not treat a deployment as a crash.

### Implementation

Range queries are aligned to a grid whose step depends on the selected range. The series type is a list of nullable floats. The grid writer emits null when no sample lands in that bucket. The canvas chart breaks the path at null, and sparkline and usage-bar widgets use the same rule. A null fraction is an empty track. A sample whose value is zero stays zero, so an idle period and a missing scrape remain different statements.

Quantile series travel with the histogram count. Points under 50 requests in the window are nulled, and the chart text calls them insufficient data. Recording rules and the API both compute `histogram_quantile` from summed buckets. A `promtool` test fixes the numbers on a toy histogram: the merged p95 is 0.4555, and an average of the per-server p95s on that fixture is 0.48. The test fails if a later change averages quantiles. There is no hosted CI. The test is what the repository has.

Insight evaluation classifies each observation as critical, warning, hold, or clear, using separate thresholds. Hold resets the recovery streak. Clear increments it. Five clears resolve the finding. A warning does not reduce a critical finding while it is open. For 30 minutes after resolution, only a critical observation can reopen that rule and entity. If the query errors or the rule reports insufficient data, the loop does not touch open rows for that rule.

Health ranking is critical, then warning, then a missing key source, then healthy. The healthy sentence is specific: every key source is reporting, and nothing is over threshold. Optional sources are marked in the payload. An unconfigured Coolify on the development fixture does not change the verdict. A down node_exporter would.

Container identity prefers Coolify's UUID label, then a documented parse of the container name for services that only have a numeric service id, then compose project and service, then a stable name with the deployment timestamp removed. Prometheus labels use that identity. The restart rule's query window subtracts deployments of that application in the same window. The post-deploy rule looks at CPU and working set against the hour before a finished deployment and files an info finding whose text says the link is temporal.

### Technical considerations

Nulls require the chart to understand a break, and they require every new series to use the grid helper. The Go type system does not force that. Review does.

Histogram quantiles are estimates between bucket boundaries. The UI says "estimate". Masking thin windows does not make the remaining points exact. It stops the worst misreadings, where a handful of requests produce a percentile that looks as settled as a busy hour.

The recovery streak is five evaluations at about a one-minute cadence, on top of a query that is already a multi-minute average. Short blips do not open a finding. A problem that has cleared still takes several evaluations to resolve. The overview lags the moment the host recovers. That lag is the hysteresis.

Stable identity depends on Coolify's labels and naming. The code was adjusted after the live label set turned out not to match the simplest reading of the documentation. A future engine that names containers differently will need another fallback. The label override in config is the escape hatch that was added.

### Trade-offs

Preserving gaps makes charts look emptier, especially in the first hour of a new Prometheus. The screenshots show that empty region. Filling it would look more complete and would report a value that was not measured.

Subtracting deployments from restarts can hide a crash loop that happens to coincide with a deploy. The post-deploy info finding is the partial compensation, and it is low confidence on purpose. It will also fire on a deploy that simply loads a larger cache. The text tells the operator the link is temporal.

The disk-fill rule needs six hours of history and is low confidence. It is a `predict_linear` sketch, not a capacity model. Filesystem charts also refuse a "days to full" number until there is a day of history and a shrinking trend.

Downsampling to a few hundred points hides structure inside a step. The peak series on long CPU ranges is the mitigation that was implemented. It is not a full min/max band on every chart.

### Result

Unit tests cover grid gaps, quantile masking, identity across the service-name shape, insight hysteresis, and the path where a query error does not count as recovery. Client formatting tests preserve null. The Prometheus rule test pins the merged percentile. Screenshot fixtures from the development stack show empty chart regions before the first samples and a stale-data banner when the cached overview is old. No production chart is included. This result is about the contract and the tests. It is not a measured change in false alarms.

## 4. Accurate network and resource monitoring

### Problem

A public VPS collects a lot of TCP noise. Port scans and spoofed SYNs produce handshake retransmits. Folding those into "the path is lossy" sends the operator to debug a network that is fine. Separately, container CPU as a percentage of the machine depends on a core count that changes if the plan changes, and it is the wrong unit when a limit is one core on a larger host.

### Requirements

- The retransmit signal used for insights should describe established connections, not handshake noise.
- The handshake noise should remain visible, because it is real and sometimes useful.
- Container CPU should be comparable across hosts with different core counts.
- Disk latency must not be described as physical-disk latency when the guest only sees a virtual device.
- The agent should stay small enough that monitoring is not the workload being watched. The evidence for that is a measurement, not a target stated as a result.

### Implementation

The network insight's ratio subtracts SYN and SYN-ACK retransmits from retransmitted segments, clamps at zero, and divides by outgoing segments. If the node_exporter build does not export the handshake counter, the query falls back to the plain ratio. The handshake rate is still queried and shown as its own series. The rule commentary records why: on a public host those retransmits are mostly scans and reflection, and they do not describe path quality. This adjustment is the last behaviour change recorded in the project.

Container CPU is `rate` of cgroup usage in cores. The UI states that 1.0 is one full core and that a container can exceed one core. Host share is a second number, cores divided by the host's current CPU count. Limits come from `cpu.max`. Absent means unlimited, not zero.

Disk await is computed from the guest's disk counters and labelled as the virtual disk. The configured uplink and the tailnet interface are separate series, and bridge or veth traffic is not summed into server traffic.

Collection is a 15-second pass over cgroup files and a bounded top-N. Exposition is a snapshot in memory. systemd applies memory and CPU quotas, and a process that exceeds them is killed rather than allowed to crowd the workloads. The development-machine notes, after 24 minutes with ten containers and the app polling, record collector CPU at 0.20% of one core and 20 MiB RSS, API at 0.04% and 19 MiB, and a 26 ms collection cycle, with 244 exported samples. The first VPS start recorded roughly 10 MB and 5 MB resident and a cycle around 0.3 seconds. The notes also contain a formula for expected series and a section for a one-day measurement. That section was not filled in.

### Technical considerations

Subtracting handshake retransmits can under-count real handshake trouble, for example a middlebox that drops SYNs. The separate series is how an operator sees that the subtraction is doing something. The fallback to the plain ratio avoids reporting zero when the counter is missing. A missing counter and a zero counter take different branches, and the `or` in the PromQL is that branch.

Top-N CPU uses `/proc` stat deltas and assumes `USER_HZ` is 100, which the notes tie to x86-64 Ubuntu. PID reuse is accounted for in the tests of that delta. The command shown is `comm`, truncated by the kernel, which collides for different processes of the same binary. That is acceptable for a top-N hint and a poor fit for an audit log.

Probe targets are the other traffic the agent itself creates. They are allowlisted, time-limited, body-capped, and barred from private addresses at dial time. They are not a general HTTP client with the collector's network position.

### Trade-offs

The retransmit change makes the insight quieter on a scanned host and slightly less sensitive to some real SYN loss. The raw handshake rate stays on screen. No before-and-after packet capture is in the notes. The reasoning is about what the counters count, not a measured change in how often the verdict flips.

Cores as the CPU unit take a sentence of explanation in the UI. A percentage of the machine is easier to glance at and changes meaning when the provider resizes the VM, or when a container limit is one core of a larger host.

Resource quotas can kill the agent under a memory leak and cause a gap. The charts are built to show that gap. A quota that is too low would also kill a healthy agent. The recorded RSS values sit under the 96 MiB and 128 MiB caps. Those values are not a leak test.

The 0.3 second cycle on the VPS is one observation at start, with whatever container count that host had. It is not a regression budget. The empty one-day section is the status of the sustained number.

### Result

The insight query and the fallback are in the rule definitions, with tests around insight evaluation. Exposition tests cover escaping and the difference between an absent series and a zero. The overhead numbers above are the ones recorded on 6 November 2026. No later measurement is included, because none was written down.

## 5. Diagnosing a systemd startup failure

### Problem

The API refuses to start if Prometheus accepts connections on a non-loopback address. That check lists the machine's addresses and probes the Prometheus port on them. On Linux, listing addresses uses netlink. The first systemd unit for the API restricted address families to Unix sockets, IPv4, and IPv6. Netlink was not on the list, so the check the unit was meant to protect could not run.

### Requirements

The exposure check has to be able to run. If the sandbox blocks it, the process should stop. Skipping the check because the sandbox is in the way would hide the condition the check exists to catch: a Prometheus that accepts connections beyond loopback.

### Implementation

On the first start on the VPS, the API exited. The collector unit was unaffected. The journal reported that the route lookup failed because the address family was not supported. `net.InterfaceAddrs` was the call, and `RestrictAddressFamilies` was the reason it could not complete.

`systemd-analyze verify` had already passed on the development machine. That check looks at the unit file. It does not start the service, and the units were not started under systemd on that machine. The forbidden call happens only when the process runs, so a verify pass could not have seen it. The project notes already said the hardening options might block something at runtime and that the journal should be read after the first start.

I kept the exposure check and widened the unit. A drop-in on that host allowed the netlink family, and the unit shipped with the project was updated so `RestrictAddressFamilies` includes netlink alongside Unix, IPv4, and IPv6. The check was not removed and was not given a bypass.

### Technical considerations

Address-family filters are a real confinement control, and they fail closed in a way static unit checks do not see. The unit's recovery behaviour is `Restart=always` with a 10 second delay, so a missing Tailscale address at boot and a process that exits on this error look similar until someone reads the journal.

Allowing netlink lets the process talk to the kernel's routing interface so it can list addresses. It does not grant the Docker socket, and it does not put the API user in the Docker group. Those remain separate lines in the unit.

### Trade-offs

The sandbox is slightly wider than the first version. Deleting the exposure check would have let the unit stay narrower, and it would have made a public Prometheus look like a successful start. The check stayed because that is the failure it was written to catch.

A verify pass is not a boot. The first real start is what found the missing family.

### Result

After the unit change, the recorded install started the API on the tailnet address. Missing and invalid credentials were refused, plain HTTP on the TLS port was refused, TLS 1.2 was refused, and the service was not reachable on the public address. The notes record that startup failure and the correction on the same day. They do not record downtime of the other workloads, and they do not claim that any other hardening flag was proven by that boot. The one-day resource measurement discussed in the previous case study was still not taken.
