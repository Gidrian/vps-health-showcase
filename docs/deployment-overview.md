# Deployment overview

This is how the software is meant to be installed. It is not a copy of a host, and it is not a tutorial that can be followed from this repository. The installer, unit files, and binary are not published here.

## Shape

One statically linked Linux amd64 binary is built on a workstation (`CGO_ENABLED=0`, version stamped from the git description) and copied to the server with a SHA-256 file. The server does not need Go installed for that path. The recorded VPS install was in fact compiled on the server, with the same settings, because a toolchain had been placed there for that attempt. Both paths produce the same kind of artifact.

An installer creates two system users, a configuration directory, a TLS certificate if one is not already there, and two systemd units. It does not start the services until the config exists. A preflight script performs read-only checks before that: the operator is expected to run it and read it, not to pipe it into a shell from the network.

Secrets are not in the YAML file. The TLS private key and the optional Coolify token are root-owned files passed into the units as systemd credentials. The operator fills in a display name, probe URLs, Prometheus job names, the uplink interface, and a listen address. No live listen address is included here.

Prometheus is changed by hand. The repository contains a diff for a scrape job and a pointer at the recording-rule file. The operator runs `promtool check config` and reloads. The agent does not rewrite Prometheus configuration.

## Processes on the host

| Unit | User | Listens | Holds |
|---|---|---|---|
| Collector | dedicated user, plus the docker group | loopback metrics port, plus a Unix socket | Docker socket, cgroup and proc reads, Coolify token, probe egress, deployment SQLite |
| API | dedicated user, not in the docker group | Tailscale address, TLS, plus a root-checked admin socket | Device SQLite, Prometheus queries, insight evaluation |

Both units restart on failure. The API's restart delay is what covers Tailscale coming up after boot. Both units set `NoNewPrivileges`, a strict filesystem, an empty capability set, and a system-call filter. Memory and CPU quotas are 96 MiB and 20% of one core for the collector, 128 MiB and 25% for the API. Those quotas are ceilings, not measurements.

State directories hold the SQLite files. Each database is opened in WAL mode. Uninstall leaves the directory in place unless a purge flag is passed. Leaving the files in place is not a snapshot. A consistent copy is SQLite's online backup API or `VACUUM INTO`, or a copy of the database together with its `-wal` and `-shm` files after the writer has stopped. Copying the main file alone, while the process is running, can omit commits that still sit in the WAL. The TLS directory is intended to persist across reinstalls so phones keep their pin. An update is a new binary through the installer. Rollback is copying the retained previous binary back into place and restarting the units.

## Phone

The operator installs a debug or release APK through their own channel. There is no store listing. The phone needs a path to the API address. In the intended setup that path is Tailscale. For a local development stack the project uses an emulator or a USB reverse forward to the workstation. The operator runs the enroll command, compares the certificate pin, and keeps the code private for its ten-minute life. Lost-phone handling is revocation on the server, and optionally removing the node from the tailnet.

The release build enables shrinking. The debug build does not. The recorded APK size in the test notes is for the debug build and is not a release-size claim.

## What was exercised

| Check | Where it was recorded |
|---|---|
| Unit files pass `systemd-analyze verify` | Development machine. Units not started there under systemd. |
| Local stack: Prometheus 2.45.3, node_exporter 1.7.0, synthetic nginx timing, real local Docker | Development machine, 6 November 2026. |
| Preflight, Prometheus reload, API bind and TLS behaviour, one enrolled phone | The VPS, same day, after the API unit exited because the address-family filter omitted netlink. |
| One-day CPU, RSS, and TSDB growth | Not recorded. The notes leave a blank section and the commands to run. |

Overhead figures that do exist are in [Accurate network and resource monitoring](engineering-case-study.md#4-accurate-network-and-resource-monitoring). They are one session and one start-up observation, not a service-level objective.

## Operational limits

- The agent cannot tell the phone that the whole machine is gone. An external check is out of band.
- Job names in the config must match Prometheus. A mismatch looks like missing container metrics, not like a crash.
- The collector's Docker group membership is load-bearing. A permission error on the socket is the symptom if it is dropped.
- Coolify is optional. A rejected token is a source error, not an outage of the rest.
- Request telemetry depends on the existing nginx timing pipeline. Turning an access log off removes that server from the charts.
- Disk statistics describe the guest's virtual disk.

## What this repository omits on purpose

Hostnames, IP addresses, the contents of a live Prometheus configuration, firewall listings, site names, and the output of discovery commands. Job names, cgroup paths, label shapes, and non-root reads of a container's network counters were confirmed on the host before the collector relied on them. The answers identify the machine, so they are not included here.
