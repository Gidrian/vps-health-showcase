# Examples

Small Go programs for three ideas in the monitoring design: a grid that keeps missing samples empty, a finding that does not clear on a failed reading, and a code that can be redeemed once.

They are standalone. They do not connect to an agent, and they are not the implementation used by the application. Each one has its own tests.

| Example | Idea it illustrates | Case study |
|---|---|---|
| [single-use-code](single-use-code/) | A code stored as a hash and accepted once, including under concurrency | [Secure device enrollment and revocation](../docs/engineering-case-study.md#2-secure-device-enrollment-and-revocation) |
| [series-grid](series-grid/) | Laying irregular samples onto a fixed grid without filling gaps | [Reliable metric processing and health evaluation](../docs/engineering-case-study.md#3-reliable-metric-processing-and-health-evaluation) |
| [hysteresis](hysteresis/) | Separate open and clear thresholds, a recovery streak, cooldown, and a failed reading that leaves the finding open | [Reliable metric processing and health evaluation](../docs/engineering-case-study.md#3-reliable-metric-processing-and-health-evaluation) |

Run all three from this directory:

```bash
go test ./single-use-code/ ./series-grid/ ./hysteresis/
```

Each module is self-contained and uses only the standard library.

See [COPYRIGHT](../COPYRIGHT).

## What these examples are not

The three programs above illustrate the grid, the recovery loop, and single-use redemption. The application implements those contracts, and also the histogram merge and the container identity rules. Those implementations are not in this repository.
