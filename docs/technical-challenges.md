# Technical challenges

Shorter notes than the [case studies](engineering-case-study.md). Each item is a problem the implementation addresses, with the constraint that shaped the code.

## Gaps rendered as zeros

**Problem.** Operators read a line. If the query layer or the chart fills a scrape gap with zero, idle and unknown become the same story.

**Approach.** The API places samples on a fixed grid and emits null for a missing timestamp. Widgets break the stroke or draw an empty track. Text formatters are tested so a null never becomes `0`.

**Trade-off.** New charts look sparse until Prometheus has data. The range control marks that case with an asterisk instead of hiding it.

## Quantiles that are not averages of quantiles

**Problem.** Averaging a p95 from two nginx servers does not produce the p95 of their combined traffic. Thin windows make histogram quantiles look more precise than the buckets support.

**Approach.** Overall and per-server quantiles are `histogram_quantile` over summed bucket rates. A Prometheus rule test locks the merged result against a fixture where the average of per-server p95s would differ. Points with fewer than 50 requests are removed from the chart. Insight rules ask for a higher floor before they will call a regression.

**Trade-off.** Quantiles remain bucket estimates. The UI says so. The test guards one algebraic mistake. It does not calibrate buckets against real latency.

## Restart noise from deploys

**Problem.** A platform that replaces containers will increment start counters on every release. An alert on starts then tracks the release calendar.

**Approach.** Container series are keyed by a stable Coolify or compose identity, not by container id. The restart rule subtracts deployments of that application inside the window. A separate low-confidence note flags a large CPU or memory jump after a finished deploy and calls it a correlation.

**Trade-off.** A crash loop that begins during a deploy can be partly hidden. The correlation note is easy to over-read if the label is ignored, so the label is part of the finding text, not only the documentation.

## Handshake retransmits on a public address

**Problem.** SYN and SYN-ACK retransmits on a public VPS are often scans and spoofed sources. Folded into the data-retransmit ratio, they look like path loss.

**Approach.** The insight ratio subtracts those handshake retransmits and keeps them as a separate series. If the exporter does not offer the counter, the ratio falls back to the uncorrected one rather than failing closed to a false zero.

**Trade-off.** Real SYN loss is less visible in the single number. It remains visible in the handshake series. There is no capture in the repo that quantifies how often the subtraction changes a verdict.

## Privileged API next to an untrusted network

**Problem.** Docker's socket is administrative power. The phone is on a tailnet that contains more than the phone.

**Approach.** Split processes and users. GET-only Docker client. API bind restricted to Tailscale or loopback, with a kernel address filter in the unit. Device credentials on every data route. Prometheus must be loopback or the API will not start.

**Trade-off.** Tailscale reachability and device authentication solve different problems. The [security document](security-and-reliability.md) separates them: every data request still needs a device credential.

## Probes that must not become an SSRF gadget

**Problem.** An availability check that accepts a URL from the client, or that dials a name after checking a previous resolution, can be aimed at cloud metadata or at the host itself.

**Approach.** Targets exist only in the server config. The dialer resolves the name and connects to the addresses it just accepted, and it repeats that check for every address. Private, loopback, link-local, CGNAT, and documentation ranges are refused. Redirects are limited and must stay on the original host or an explicit extra list. Bodies are capped. Environment proxies are ignored. Timeouts are short.

**Trade-off.** The agent cannot probe an internal admin port. An operator who needs that check runs it somewhere else. Redirect allowlists are easy to widen by accident, and the default is empty.

## Public-key pinning versus a short-lived certificate

**Problem.** A Tailscale-issued certificate renews often, and the key changes with it. Pinning each new key would break the app at every renewal. Trusting the public issuer instead would accept any certificate that issuer signs for the name.

**Approach.** The pin is the SHA-256 of the leaf's Subject Public Key Info, not a hash of the certificate and not a pin of a certificate authority. The certificate is self-signed, with the listen address as an IP SAN, a ten-year lifetime, and TLS 1.3. The operator compares the pin at enrollment. The client does not consult system CAs. Trusting an authority and pinning one public key are different checks: the first accepts that authority's certificates for the name, and the second accepts only this key.

**Trade-off.** Replacing the key is a manual re-enrollment, because `init-tls` generates a new key. A certificate that reused the key would still match, and a stolen key stays valid until it is replaced. There is no revocation protocol for the certificate other than that replacement. Device credentials can still be revoked without touching the key.

## systemd hardening versus the checks the process must run

**Problem.** A locked-down unit that forbids the wrong address family or hides all of procfs will not start, or will start and see no processes. A unit that is too loose does not add anything the code forgot.

**Approach.** The API unit allows Unix, IPv4, IPv6, and netlink. The collector unit does not hide procfs, because it must read per-pid stat and netns counters, and the unit comment says why. Both units drop capabilities, protect the kernel settings, and set memory and CPU quotas. `systemd-analyze verify` passed on the development machine. The units were not started under systemd there. They were started on the VPS, which is how the missing netlink family was found.

**Trade-off.** Hardening options can still break on a different systemd or a different cgroup layout. The project notes say to read the journal after the first start, because `systemd-analyze verify` does not execute the process. The netlink failure is the case that showed the difference: verify passed on the development machine, and the first start on the VPS exited.

## No alert when the host itself is down

**Problem.** An operator may expect the phone to notify them when the VPS disappears.

**Approach.** There is no push path. A notifier that runs on the VPS cannot deliver the message that the VPS is down. The operator documentation says so and points at an external check. When the phone tries and cannot connect, the UI shows unreachable.

**Trade-off.** Outages that happen while the app is closed are invisible to this system. That is the largest product limit recorded for this version.

## Coolify's API was not quite its schema

**Problem.** Deployment history was required. The published schema and the live 4.6.0 response disagreed: the server returned an object with a count and a list, where the schema described a bare list.

**Approach.** The client accepts both shapes. It still decodes into a struct that has no field for logs, env, or compose. Unknown JSON is discarded by the decoder. Duration is computed from the timestamps that do exist and labelled approximate.

**Trade-off.** Accepting two shapes hides a future third shape until the fields come back empty. Version skew is a maintenance cost of a read-only integration that was checked against one tag.
