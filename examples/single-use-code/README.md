# Single-use code

A fictional lab door. `Issue` stores the SHA-256 of a random code. `Redeem` accepts that code once. A second call, including a concurrent one, returns `ErrRejected`.

The store is in memory. The operation that matters is the check-and-set on the unused slot, the same contract as a conditional SQL update (`SET used_at WHERE used_at IS NULL`). The application uses that SQL form. This example does not, and it does not share that schema.

```bash
go test .
```
