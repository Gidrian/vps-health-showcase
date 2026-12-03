# Series grid

Aligns timestamped samples onto a fixed set of buckets.

A bucket with no sample is nil. A sample whose value is zero stays zero. Samples marked absent, and samples outside the grid, are ignored. When two samples fall in the same bucket, the later one wins.

```bash
go test .
```
