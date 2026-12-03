# Examples

Small Go programs for three ideas in the monitoring design: a grid that keeps missing samples empty, a finding that does not clear on a failed reading, and a code that can be redeemed once.

They are standalone. They do not connect to an agent, and they are not the implementation used by the application. Each one has its own tests.

| Example | Idea it illustrates | Case study |
|---|---|---|
| [single-use-code](single-use-code/) | A code stored as a hash and accepted once, including under concurrency | Enrollment |
| [series-grid](series-grid/) | Laying irregular samples onto a fixed grid without filling gaps | Charts |
| [hysteresis](hysteresis/) | Separate open and clear thresholds, a recovery streak, cooldown, and "no data is not recovery" | Insights |

Run all three from this directory:

```bash
go test ./single-use-code/ ./series-grid/ ./hysteresis/
```

Each module is self-contained and uses only the standard library.

See [COPYRIGHT](../COPYRIGHT).

## Possible later libraries

These are not implemented here. They would be new programs, written separately, if they were built at all.

- Time-series alignment that preserves missing samples as missing, with tests that a measured zero survives.
- Histogram merging that fails a test if someone averages per-series percentiles.
- Single-use redemption as a conditional database update, with a concurrent test.
- Container identity from synthetic labels, so a replaced container keeps its history.
- A monitoring rule loop where a failed query does not count as recovery.

Those would be new code.
