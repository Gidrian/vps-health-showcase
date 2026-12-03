# Security and reliability

This is a single-operator monitor. The attacker who matters is anyone on the tailnet, a person who finds a lost phone, and a bug that turns a read API into a write API. Nation-state physical access to the VPS is out of scope. So is a rooted phone.

Nothing in this document is a penetration test. The evidence is the code's structure, its tests, and one recorded installation.

## Threats the design actually names

- Tailnet membership is not authorisation. The API port is reachable by other tailnet nodes. Every data request needs a device credential.
- The phone will be lost. The credential must be revocable from the server and must not be sitting in a cloud backup.
- The Docker socket is root. It must not sit in the process the phone can reach.
- Prometheus on this host has no authentication. If it is reachable beyond loopback, the API should refuse to run rather than become a friendly frontend for an open database.
- A probe feature is an SSRF bug unless the target list is server-owned and the dialer checks the address it connects to.
- Coolify tokens and container inspect payloads are full of secrets if the client is careless about which fields it keeps and which permission it asks for.

## Transport

The server certificate is self-signed, ECDSA P-256, with the listen IP as a subject alternative name, and a ten-year lifetime. Enrollment records the SHA-256 of the leaf's Subject Public Key Info. That digest names the public key. It is not a hash of the certificate bytes, so a replacement certificate that reused the same key would still match. `init-tls` generates a new key, so replacing the certificate changes the pin.

The client checks the leaf's validity period, lets the HTTP stack check the IP SAN, and compares the SPKI digest with the pin stored at enrollment. It does not consult the system CA store or a user CA store. A certificate that a public authority would accept is still rejected when the public key does not match. Both sides require TLS 1.3. The app's network security config disables cleartext. The client does not follow redirects.

Trusting a certificate authority would mean accepting any certificate that authority signs for the expected name. Pinning this one public key means rejecting every other key, including other certificates from the same authority.

Enrollment shows the pin in the terminal and on the phone so the operator can compare them. Replacing the key requires a new enrollment. The installer keeps the TLS directory across binary replacements so an ordinary upgrade does not rotate it. There is no certificate-revocation protocol other than that replacement. Device credentials can still be revoked without touching the key.

A Tailscale-managed certificate is the alternative written down for this setup, and it was not used. It depends on MagicDNS and HTTPS, and it renews on a short lifetime. Pinning each renewed key would break the app at every renewal. Leaving the pin off and trusting that public issuer would accept any certificate the issuer signs for the name.

## Device credentials

| Property | Implementation |
|---|---|
| Pairing secret | Ten-character code, ten-minute lifetime, single use, only a hash stored |
| Redemption | Conditional update inside a transaction. Concurrent attempts: one winner |
| Brute force | Per-source and global attempt limits. Enough failures invalidate outstanding codes |
| Device secret | 256-bit random, returned once, stored as a hash, compared in constant time |
| Phone storage | AES-256-GCM under Android Keystore, `noBackupFilesDir`, backup and transfer excluded in the manifest |
| Revocation | Server-side timestamp. Next request is forbidden with a distinct error |
| Optional gate | Biometric or device-credential prompt before the UI unlocks. Off unless the operator turns it on |

The admin command that creates a code connects through a Unix socket. The accept path reads `SO_PEERCRED` and drops peers that are neither root nor the API user.

Removing a server in the app deletes the local credential only. The operator-facing notes say to revoke it on the server as well, and to remove the phone from the tailnet if it is gone.

## Bind and exposure checks

Without an explicit override acknowledgement, the API refuses to listen on an empty host, a wildcard, a hostname, or any IP that is not loopback or in the Tailscale ranges. The exporter refuses a non-loopback bind with no override at all. The API also requires the Prometheus URL to be a loopback IP, then dials that port on each local address and refuses to start if any non-loopback address accepts the connection.

The systemd unit repeats the API restriction with `IPAddressDeny` and `IPAddressAllow`. The first boot on the VPS showed the limit of a unit allowlist: `RestrictAddressFamilies` did not include netlink, `net.InterfaceAddrs` failed, and the API exited. The process did not skip the check. The unit was updated. That is the reliability property worth keeping: a sandbox that breaks a safety check should stop the process.

## Docker and Coolify

Only the collector opens the Docker socket. Its client cannot express a non-GET call. Inspect results do not retain environment, mounts, or commands. That client is not a sandbox. The process is in the Docker group, and the daemon will honour any request the process is later changed to send. An optional socket proxy is described for operators who want a third restriction. It is not required for the design as shipped, and it was not part of the recorded install.

The Coolify token is a root-owned file handed to the collector with systemd's credential mechanism, so the collector user does not have a world of read access to the file. The documented permission is `read`. Sensitive-read, write, deploy, and root are called out as the wrong choice. Responses decode into specific structs. Logs, environment, compose files, and configuration snapshots have nowhere to land. Redirects are refused so the bearer token is not forwarded. Errors returned to logs are stripped of URL detail.

If Coolify fails, the rest of the collector continues.

## Probes

Targets come from the config file. The dialer resolves the host and rejects any address that is not public unicast, including loopback, RFC 1918, link-local and the metadata address, CGNAT and Tailscale, unique-local IPv6, multicast, and documentation ranges. The connection uses the addresses that passed the check. Redirects stop after three hops and may only stay on the same host or a host listed for that target. The timeout is 10 seconds. The body read is capped at 64 KiB. The transport does not use environment proxies.

## Input surface

Data routes take a range enum, and on some routes a container key or an nginx server name. The key has to be one the collector knows. The server name has to exist in Prometheus. Values that are interpolated into PromQL are matched to a short allowlist of characters and quoted. Query strings over a small limit are rejected. Enrollment bodies are size-limited. Security response headers on the API are modest and concrete: `Cache-Control: no-store` and `X-Content-Type-Options: nosniff`. This is not a browser app.

## Logging

The project rule is that logs do not contain credentials, enrollment codes, or tokens. Enrollment logs the device id. The Coolify client avoids putting request URLs into wrapped errors.

## Tests that were recorded

On 6 November 2026, on a development machine, the project notes record:

- `go vet` clean, and the Go tests passing with the race detector. The notes say 48 test functions across 12 packages. Counting `func Test` in those packages at the time of this write-up gives 53. This documentation review did not re-run the agent suite. Treat 48 as the recorded run, not as a fresh result.
- The areas named in that run include credential rejection on every endpoint, enrollment expiry and single use, a 16-goroutine redemption, rate limits and code burning, bind refusals, parameter allowlists, PromQL label injection, probe SSRF cases, cgroup parsing for "max" and for missing files, TCP state counts, top-N CPU with PID reuse, chart grids, percentile masking, the insight state machine, Coolify redaction, and exposition escaping.
- `promtool test rules` on Prometheus 2.45.3, including the merged-quantile fixture, and `promtool check rules` on the recording rules.
- An end-to-end pass against a local Prometheus, node_exporter, and the machine's own Docker: exporter series present, chart queries returning, TLS enrollment, reuse of a code rejected, missing credential rejected, plain HTTP on the TLS port rejected, real cgroup reads without root.
- `systemd-analyze verify` on both units. The units were not started under systemd on that machine.
- Android: debug APK assembled, 24 JVM and Robolectric tests passing, lint with zero errors. Tests cover the loader's single-flight and stale-response behaviour, pin mismatch before any HTTP request, JSON nulls, chart math, and enrollment URI parsing.
- Screenshots rendered with Roborazzi at phone width, tablet width, and 1.3× font scale, including offline, unreachable, revoked, and loading. No emulator was available. The notes say a review of those frames found a broken header and a black section title, which were fixed.

The same notes then record a first installation on the VPS: preflight ok aside from the expected ports already taken by the agent, Prometheus job up, recording rules loaded, API authentication and TLS checks as above, one phone enrolled. The API unit failed its first start because the address-family restriction omitted netlink. That was corrected the same day. The notes do not describe downtime of the other workloads.

## What was not verified

- QR scanning through Play services, on a real phone.
- Hardware-backed Keystore encryption and the biometric prompt, on a real phone.
- Touch scrubbing, system "remove animations", connectivity callbacks, and edge-to-edge insets.
- A sustained one-day overhead and TSDB-growth measurement. The overhead document still contains an empty section for it, and an older sentence saying the agent had not been deployed. The later test notes contradict the "not deployed" sentence. They do not fill in the one-day numbers. Both facts are left standing.
- An independent security review. None is claimed.
- The optional Docker socket proxy.
- Changing how the host publishes other containers' ports. An operational note about container-published ports and the host firewall names specific ports on one machine and is not copied here. The monitor does not close those ports.

## Reliability limits that are properties of the design

- If the VPS or Tailscale is down, the phone shows unreachable only when it tries. Nothing runs in the background.
- The API restarts every 10 seconds until its address exists, so a boot where Tailscale is late recovers without an operator. That retry will also restart a crash loop. The journal is the way to tell those apart.
- Counter resets are handled by Prometheus `rate` and `increase`.
- Insight state survives an API restart because it is in SQLite. In-memory rate-limit windows do not.
- Rollback of a bad binary is a copy of the previous binary the installer retained, then a restart of the two units. Config and TLS material stay in their directory. Uninstall can keep or purge them.
- The agent does not page a human. Health in the UI is a statement about the last evaluation, not an SLA.

## Disclosure boundary

This document does not include listen addresses, tailnet addresses, hostnames, customer or project names, token material, firewall snapshots, or a container inventory. Those details are not needed to explain the controls.
