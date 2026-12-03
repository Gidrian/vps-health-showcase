# Screenshots

The images in this directory are re-encoded copies of frames the private test suite rendered with Roborazzi on 6 November 2026. They show the real Compose UI against JSON fixtures. The fixtures came from a development laptop's local stack: that machine's node_exporter and Docker, plus a synthetic nginx timing generator. They are not production captures, and they were not taken on a physical phone. The project notes say no emulator was available on that machine either.

The insight card uses a synthetic finding about a container named `shop-api`. That name is a test fixture.

## Included

| File | Layout | What it shows |
|---|---|---|
| [phone/overview.png](phone/overview.png) | 1080×2280, from a 360 dp phone layout | Health verdict and the current resource cards |
| [phone/overview-offline.png](phone/overview-offline.png) | same | Cached overview, age visible, retry action, stale-data state |
| [phone/resources-cpu.png](phone/resources-cpu.png) | same | Per-core bars and a CPU chart that stays empty until samples exist |
| [phone/requests.png](phone/requests.png) | same | Histogram latency estimates, a table, and a gap before the first points |
| [phone/insights.png](phone/insights.png) | same | A warning with measurement, hypothesis, next step, and rule status |
| [tablet/overview.png](tablet/overview.png) | 1680×2400, from an 840 dp layout | The overview plus the data-source list. Coolify is not configured. |

The private suite also rendered unreachable, revoked, and loading states, and a 1.3× font scale. Those frames are not duplicated here. The phone layout in the wide file is a tablet width, not a desktop web app. There is no desktop web UI.

## Left out

A container-list frame was rendered from the same fixture set and is not published. The fixture includes the name of a compose project that also appears in private notes about the author's server. Publishing the image would publish that name. The UI behaviour (search, filters, CPU as a fraction of one core, health text that is not colour-only) is described in the [system overview](../architecture/system-overview.md) without the names.

No frame was cropped or relabelled. The files were re-encoded as PNG so they do not carry the original file's ancillary chunks. They had no text metadata when reviewed.

## If you capture more later

Use the local development stack or the screenshot tests. Do not capture the enrolled production phone. Before adding a frame to this repository, read it at full size and reject any image that shows:

- a real hostname, IP, or tailnet address
- a site name, customer name, or repository name from the host
- a token, pin, enrollment code, or QR that encodes them
- an account email

Prefer the states that are easy to misunderstand in prose: revoked versus unauthenticated, certificate pin mismatch, a chart with an intentional gap, a container with no memory limit, and a rule stuck on insufficient data.
