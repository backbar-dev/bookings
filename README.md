# South Bay Bookings

Bookings is under development. There is no working booking service. The timetable and inbox examples have been withdrawn. The tests use fictional records to check scheduling rules. They cannot establish that a boat or room is available.

Read the [Backbar engineering handbook](https://github.com/backbar-dev/engineering) for the shared workflow. With [Induction](https://github.com/backbar-dev/cli) installed, run `backbar guide app` and `backbar guide engineering`.

## Verification

```sh
go test -tags kittest -short ./internal/store/planner ./internal/web ./cmd/bookings
```

The tests cover the Melbourne clock changes, room and boat hours, the 14-day boat horizon and concurrent requests within one team database. Independent team databases can still accept the same interval. A working service needs a shared booking decision, cancellation and recovery across teams.

## Source and scope

This trial builds on Gas at `437c52b` and Circuit v0.30.1. The [planner design note](design-docs/bookings.md) describes the limits of the tests. The default server, image and deployment examples still belong to the starter. Do not deploy them as Bookings.

The project uses the [MIT licence](LICENSE). Font licences are under [brand/fonts](brand/fonts).
