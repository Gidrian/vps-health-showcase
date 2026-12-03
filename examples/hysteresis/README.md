# Hysteresis loop

A fictional lab alarm. It opens at 70, becomes critical at 90, and starts recovering only below 50. Three consecutive clear readings resolve it. A reading between 50 and 70 resets that streak. An unknown reading changes nothing. For ten minutes after resolution, only a critical reading can reopen the alarm.

These thresholds are example numbers.

```bash
go test .
```
