# Engineering case studies

Five write-ups from VPS Health. Each one is implemented. None of them depends on a performance number the repository does not contain. Container identity across redeploy sits in the third write-up, next to the rules for missing data, because both are about not inventing a story from a gap.

The write-ups avoid production names, addresses, and inventories. Where a measurement exists, it is quoted from the project notes and dated.

## 1. A monitor that cannot become a remote shell

### Problem

The useful container data sits behind Docker's socket, and the useful human interface is a phone on the internet side of a VPN. Those two facts want to live in one program. They should not. Anyone who can speak the Docker API as root can mount the host. A monitoring UI that grows a "restart" button later is how that happens by accident.

### Requirements

- The phone can read health, history, and findings.
- No request from the phone can start, stop, exec, or deploy.
- A defect in the HTTP layer should not have the Docker socket in the same address space.
- The API should refuse a configuration that publishes it on a public or LAN address.
- Prometheus, which has no authentication in this setup, should not be reachable off loopback either. If it is, the API should not start.

### Implementation

Two systemd services run the same static binary as different users.

The collector user is a supplementary member of the `docker` group. Its Docker client has a handful of GET paths: version, container list, one container's inspect, a one-shot stats call used only if network counters cannot be read from the namespace, and the event stream. Paths are not taken from the caller. Inspect decoding ignores environment, mounts, and the command. The collector's network listener is the metrics port, and startup rejects a non-loopback bind. The API reads inventory and deployments from a Unix socket in the collector's runtime directory.

The API user is not in the `docker` group. Its unit sets `IPAddressDeny=any` and allows loopback plus the Tailscale prefixes. It also has to allow the netlink address family, or the exposure check cannot list local addresses. The first boot on the VPS hit that omission. [Case study 5](#5-a-unit-file-that-failed-closed) records it. Startup still probes whether Prometheus's port accepts a connection on any non-loopback local address, and it refuses if it does. Device authentication sits on every data route. The enroll route is the exception, and it does not proxy anywhere.

There is no shell execution and no generic file or URL endpoint. Process inspection reads `comm`, not the command line.

### Technical considerations

Socket isolation is a privilege boundary, not a performance trick. The expensive mistakes are a future pull request that adds `POST /containers/{id}/restart`, and a config typo of `0.0.0.0`. Both are made louder: the Docker client has no POST method to extend by accident, and the public bind requires a specific acknowledgement string.

The admin socket that mints enrollment codes checks the peer uid with `SO_PEERCRED` and accepts root or the API's own uid. Mode `0600` on the socket is not the only control, because a local process that can connect would otherwise be enough if the mode were ever loosened.

### Trade-offs

Two processes mean two logs and a new failure mode: the API up, the collector down. The UI already has a source row for that. The design does not survive `SupplementaryGroups=docker` being copied onto the API unit. Review of the unit file is part of the control.

A GET-only Docker client does not make the socket safe. The collector process can open it. Docker will accept whatever that process sends, and a later change that adds a write call would not be stopped by the kernel. Inspect responses can still contain secrets if the decoder keeps them. This client drops environment, mounts, and the command. That is a property of this decoder, not of "read-only Docker". A socket-proxy image is documented as an optional extra hop. It was not part of the recorded install. Kernel bugs are outside what the client can fix.

The API's address check trusts that "Tailscale range" means "the operator's tailnet". It does not. Any tailnet address is allowed by the classifier. Authentication of the device is what keeps other tailnet members out. The threat notes say that directly.

### Result

Code inspection shows no write calls to Docker and no control routes. Tests reject wildcard, public, and LAN binds, and they reject a non-loopback Prometheus URL. On the recorded install, unauthenticated and invalid credentials were refused, plain HTTP on the TLS port was refused, and the API was not reachable on the public address. The missing netlink family was a real startup defect, found by running the unit, and fixed in the shipped file.

## 2. Enrollment for a phone that will be lost

### Problem

The API sits on a tailnet. Every device that joins the tailnet can open the port. The operator also loses phones. A long-lived bearer token in a backup, or a certificate that any installed CA can satisfy, is a poor fit for both facts.

### Requirements

- Putting a device on the tailnet must not be enough to read metrics.
- Pairing must be something the operator does on the server, with a short lifetime, and it must not be reusable.
- The server must not store a secret it can show again.
- The phone must not put the credential where backup or device transfer will copy it.
- Revocation must work even if the lost phone is never recovered.
- The phone must refuse a different server key, including one signed by a public CA.

### Implementation

The operator runs an enroll command. It talks to the API over the admin socket, not over the network. The API returns a ten-character code, a ten-minute expiry, the listen address, and the certificate pin. The command prints a QR of a custom URI and prints the pin beside it. The operator compares the pin on the phone with the pin on the terminal.

The code is hashed before it is stored. Redemption is a single conditional update: the row must be unused, not invalidated, and unexpired. The transaction inserts the device only if that update changed a row. Sixteen concurrent redemptions in the test produce one device. Failed attempts are counted. After a threshold, outstanding codes are invalidated. A per-source limit and a global limit sit in front.

The device credential is a new 256-bit random value, returned once, in a versioned string with the device id. The row stores a SHA-256 verifier. Comparison is constant time, and an unknown id still does a compare against a dummy hash so the missing-row path is not a cheaper early return. A slow password hash is not used. The secret is random, not a human password.

The phone's trust manager checks the leaf certificate's validity period and the SPKI hash. It does not call the system trust store. OkHttp still checks the IP SAN. TLS 1.3 only. The credential is encrypted with an AES-256-GCM key in the Android Keystore and written under `noBackupFilesDir`. Backup and device transfer exclude the application data. Revocation sets a timestamp. The next request gets a distinct forbidden error, and the client has a revoked state that is not the same as "bad password".

### Technical considerations

Rate limits live in process memory. A restart clears them. Codes are still single-use on disk, so the durable control survives the restart. The memory limits exist to slow guessing and to burn unused codes under a burst.

The pin does not travel as a secret. It is a name for the public key. Its value is the moment the operator looks at both screens. A QR that already contains the pin will enroll a phone that does not display it for comparison. The UI is written to show the pin and ask for the comparison. Whether that screen is obvious enough was not re-checked on a device for this case study. The project notes list QR scanning and the Keystore path as unverified on hardware.

Constant-time compare on a 256-bit value is about implementation hygiene. It is not the control that stops brute force. The size of the secret is.

### Trade-offs

Self-signed pins make rotation a re-enrollment. The project accepts that, and the install notes say to keep the TLS directory across binary updates so routine upgrades do not rotate the key.

There is no per-device scope. An enrolled phone can read every route. For one operator that matches the threat. It would be the wrong model for a team with partial access. No such role split exists, and this document does not imply one.

Keystore protection depends on the phone. A rooted device or an unlocked emulator is outside the design. The tests use a fake trust manager and an in-memory credential store. They show the pin check and the request behaviour. They do not show hardware key storage.

### Result

Agent tests cover invalid, expired, reused, and raced codes, plus revoked credentials on the data routes. Client tests show that a wrong pin does not send the HTTP request, that a missing credential does not send one either, and that 401 and revoked map to different errors. The recorded install enrolled one phone over Tailscale. Hardware Keystore, biometric prompt, and the camera scanner were not part of that verification.

## 3. Charts and verdicts that refuse to fill gaps

### Problem

Monitoring UIs quietly turn absence into a number. A gap in the scrape becomes a zero, and the operator thinks the uplink went idle. A percentile over twenty requests becomes a precise-looking p99. A rule whose query starts failing resolves the incident, because "no data" was coded as "condition false". A container replaced by a deploy shows up as a new series, and the history the operator wanted is on the previous id.

### Requirements

- A missing sample must stay missing from the JSON to the pixels.
- Histogram estimates must not be drawn when the window is too thin, and the UI must say why the point is empty.
- Overall latency must be the quantile of the merged histogram, not the average of quantiles.
- An insight must not recover because Prometheus errored or a target disappeared.
- The overview must not say healthy while a key source is missing.
- Container history must survive a Coolify redeploy that changes the container id and appends a timestamp to the name.
- Restart alerts must not treat a deployment as a crash.

### Implementation

Range queries are aligned to a grid whose step depends on the selected range. The series type is a list of nullable floats. The grid writer emits null when no sample lands in that bucket. The canvas chart breaks the path at null. Sparkline and usage-bar widgets use the same rule. A null fraction is an empty track.

Quantile series travel with the histogram count. Points under 50 requests in the window are nulled and the chart text calls them insufficient data. Recording rules and the API both compute `histogram_quantile` from summed buckets. A `promtool` test fixes the numbers on a toy histogram: the merged p95 is 0.4555, and an average of the per-server p95s would have been 0.48. The test exists so a later "simplification" that averages quantiles fails in CI-less local checks. There is no hosted CI. The test is what the repository has.

Insight evaluation classifies each observation as critical, warning, hold, or clear, using separate thresholds. Hold resets the recovery streak. Clear increments it. Five clears resolve. A warning does not reduce a critical finding while it is open. For 30 minutes after resolution, only a critical observation can reopen that rule and entity. If the query errors or the rule reports insufficient data, the loop does not touch open rows for that rule.

Health ranking is critical, then warning, then missing key source, then healthy. The healthy sentence is specific: every key source is reporting, and nothing is over threshold. Optional sources are marked in the payload. An unconfigured Coolify on the development fixture does not spoil the verdict. A down node_exporter would.

Container identity prefers Coolify's UUID label, then a documented parse of the container name for services that only have a numeric service id, then compose project and service, then a stable name with the deployment timestamp removed. Prometheus labels use that identity. The restart rule's query window subtracts deployments of that application in the same window. The post-deploy rule looks at CPU and working set against the hour before a finished deployment and files an info finding whose text says the link is temporal.

### Technical considerations

Nulls cost a custom chart. They also cost API discipline: every new series has to use the grid helper. The type system in Go does not force that. Review does.

Histogram quantiles are estimates between bucket boundaries. The UI says "estimate". Masking thin windows does not make the remaining points exact. It stops the worst misreadings.

The recovery streak is five evaluations at a one-minute cadence, about five minutes, on top of a query that is already a multi-minute average. Short blips do not open. Real problems are slow to clear. That is deliberate hysteresis, and it means the overview lags the moment a box recovers.

Stable identity depends on Coolify's labels and naming. The code was adjusted after read-only discovery of the live label set, which did not match the simplest reading of the documentation. A future engine that names containers differently will need another fallback. The label override in config is the escape hatch that was actually added.

### Trade-offs

Preserving gaps makes charts look emptier, especially in the first hour of a new Prometheus, which the screenshots show. Filling them would look more "finished" and would be wrong.

Subtracting deployments from restarts can hide a crash loop that happens to coincide with a deploy. The post-deploy info finding is the partial compensation, and it is low confidence on purpose. It will also fire on a deploy that simply loads a larger cache. The text tells the operator not to treat it as a cause.

The disk-fill rule needs six hours of history and is low confidence. It is a `predict_linear` sketch, not a capacity model. Filesystem charts also refuse a "days to full" number until there is a day of history and a shrinking trend.

Downsampling to a few hundred points will hide structure inside a step. The peak series on long CPU ranges is the mitigation that was implemented. It is not a full min/max band for every chart.

### Result

Unit tests cover grid gaps, quantile masking, identity across the service-name shape, insight hysteresis and the "errors are not recovery" path, and client formatting that preserves null. The Prometheus rule test pins the merged percentile. Screenshot fixtures from the development stack show empty chart regions before the first samples and a stale-data banner when the cached overview is old. No production chart is included, so this result is about the contract and the tests, not about a claimed reduction in false alarms.

## 4. Telling the truth about a small host's traffic and CPU

### Problem

A public VPS collects a lot of TCP noise. Port scans and spoofed SYNs produce handshake retransmits. If those are folded into "the path is lossy", the operator debugs a network that is fine. Separately, container CPU as a percentage of the machine depends on a core count that changes if the plan changes, and it is the wrong unit when a limit is one core on a larger host.

### Requirements

- The retransmit signal used for insights should describe established connections, not handshake noise.
- The handshake noise should remain visible, because it is real and sometimes useful.
- Container CPU should be comparable across hosts with different core counts.
- Disk latency must not be described as physical-disk latency when the guest only sees a virtual device.
- The agent should stay small enough that monitoring is not the thing the operator is monitoring.

### Implementation

The network insight's ratio subtracts SYN and SYN-ACK retransmits from retransmitted segments, clamps at zero, and divides by outgoing segments. If the node_exporter build does not export the handshake counter, the query falls back to the plain ratio. The handshake rate is still queried and shown as its own series. This adjustment is the last behaviour change recorded in the repository, and it is explained in the rule commentary: on a public host those retransmits are mostly scans and reflection, and they do not describe path quality.

Container CPU is `rate` of cgroup usage in cores. The UI states that 1.0 is one full core and that a container can exceed one core. Host share is a second number, cores divided by the host's current CPU count. Limits come from `cpu.max`. Absent means unlimited, not zero.

Disk await is computed from the guest's disk counters and labelled as the virtual disk. The same honesty shows up in the uplink: the configured uplink and the tailnet interface are separate, and bridge or veth traffic is not summed into "server traffic".

Overhead is part of the design, not a later tune. Collection is a 15-second pass over cgroup files and a bounded top-N. Exposition is a snapshot in memory. systemd applies memory and CPU quotas below which a runaway agent is killed rather than allowed to crowd the workloads. The development-machine notes, after 24 minutes with ten containers and the app polling, record collector CPU at 0.20% of one core and 20 MiB RSS, API at 0.04% and 19 MiB, and a 26 ms collection cycle, with 244 exported samples. The first VPS start recorded roughly 10 MB and 5 MB resident and a cycle around 0.3 seconds. The notes also contain a formula for expected series and an unfilled section titled as the one-day measurement. That section still says it was not taken.

### Technical considerations

Subtracting handshake retransmits can under-count real handshake trouble, for example a middlebox that drops SYNs. The separate series is how an operator sees that the subtraction is doing something. The fallback to the plain ratio avoids a fake zero when the counter is missing. A missing counter and a zero counter are different, and the `or` in the PromQL is the branch.

Top-N CPU uses `/proc` stat deltas and assumes `USER_HZ` is 100, which the notes tie to x86-64 Ubuntu. PID reuse is accounted for in the tests of that delta. The command shown is `comm`, truncated by the kernel, which will collide for different processes of the same binary. That is acceptable for a top-N hint and unacceptable for an audit log. This is a hint.

Probe targets are the other traffic the agent itself creates. They are allowlisted, time-limited, body-capped, and barred from private addresses at dial time. They are not a general HTTP client with the collector's network position.

### Trade-offs

The retransmit change makes the insight quieter on a scanned host and slightly less sensitive to some real SYN loss. That trade was accepted in code, with the raw handshake rate still on screen. No before-and-after packet capture is in the repository. The reasoning is mechanistic, not statistical.

Cores as the CPU unit surprise people who expect a percentage. The UI spends a sentence on it. A percentage would be easier to glance at and would lie when comparing a one-core limit with the rest of the machine, or when the provider resizes the VM.

Resource quotas can kill the agent under a memory leak and cause a gap. The charts are built to show that gap. A quota that is too low would also kill a healthy agent. The recorded RSS values sit well under the 96 MiB and 128 MiB caps. Those values are not a leak test.

The 0.3 second cycle on the VPS is one observation at start, with whatever container count that host had. It is not a regression budget. The empty measurement section is the honest status of the sustained number.

### Result

The insight query and the fallback are in the rule definitions, with tests around insight evaluation. Exposition tests cover escaping and the difference between an absent series and a zero. The overhead numbers above are the ones the repository recorded on 6 November 2026. No later measurement is included, because none was written down.

## 5. A unit file that failed closed

### Problem

The API refuses to start if Prometheus accepts connections on a non-loopback address. That check lists the machine's addresses. On Linux, listing addresses uses netlink. The systemd unit for the API restricted address families to Unix sockets, IPv4, and IPv6. Netlink was not on the list.

### Requirements

The exposure check has to be able to run. If the sandbox blocks it, the process should stop. Skipping the check because the sandbox is in the way would hide the condition the check exists to catch.

### Implementation

On the first start on the VPS the API exited. The project notes name the error: the route lookup reported that the address family was not supported. The collector unit was unaffected. A drop-in on that host allowed the family, and the unit shipped in the repository was updated so `RestrictAddressFamilies` includes netlink alongside Unix, IPv4, and IPv6. The check itself was not removed and was not given a bypass. `systemd-analyze verify` had already passed on the development machine, where the units were not started under systemd.

### Technical considerations

Address-family filters are a real confinement control. They also fail in a way that unit-file lint does not see, because the forbidden call happens only when the process runs. The recovery behaviour of the unit is `Restart=always` with a 10 second delay, so a missing Tailscale address at boot and a crash loop look similar until someone reads the journal. The notes say to do that after the first start. This incident is why.

Allowing netlink lets the process talk to the kernel's routing interface. It does not grant the Docker socket, and it does not put the API user in the Docker group. Those remain separate lines in the unit.

### Trade-offs

The sandbox is slightly wider than the first version. The alternative, deleting the exposure check so the unit could stay narrower, would have made a public Prometheus look like a successful start. The project kept the check.

A verify pass is not a boot. The notes already said the hardening options might block something at runtime. They did.

### Result

After the unit change, the recorded install started the API on the tailnet address only. Missing and invalid credentials were refused, plain HTTP on the TLS port was refused, TLS 1.2 was refused, and the service was not reachable on the public address. No other hardening flag is claimed to have been proven by that boot. The one-day resource measurement discussed in the previous case study was still not taken.
