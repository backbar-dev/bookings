# South Bay Bookings

Use the planner to find a boat session or a free room at a fictional Melbourne sailing club. Choose a date, open **Weekly planner**, then select a day to see its individual slots. The weekly view combines adjacent free hours. Boat sessions stay separate.

**Development preview.** The timetable is synthetic and read-only. The planner runs on your computer. There is no hosted service or release.

## Run locally

Use Go with toolchain support for Go 1.27.4 and Make. From the repository root run

```sh
make bookings
```

Open the [local development identity page](http://127.0.0.1:8186/dev/identity). Use only these fictional details.

| Field | Value |
| --- | --- |
| Email | alex@demo.example.invalid |
| Display name | Alex Morgan |
| Remote-Roles | user |
| Remote-Tenant | trial-a |

Choose **Continue** and open the [planner](http://127.0.0.1:8186/). Stop the local process with Ctrl+C.

## Verification

```sh
go test -tags kittest -short ./internal/store/planner ./internal/web ./cmd/bookings
```

The tests cover the Melbourne clock changes, room and boat hours, the 14-day boat horizon and concurrent requests within one team database. Independent team databases can still accept the same interval. Shared booking, cancellation and recovery need a consistent decision across teams before we can enable writes. The two-upcoming-boat limit is displayed only.

## Try the inbox and planner together

Open the [offline companion example](docs/examples/companion/README.md) to follow a fictional booking message to its occupied slot and back through the week. It runs locally from files and sends nothing.

## Source and scope

This trial builds on [Gas at 437c52b](https://github.com/uppertoe/vps-app-template/tree/437c52b1230d17cc33f3615782d907e6dea7fee9) and Circuit v0.30.1. The [planner design note](design-docs/bookings.md) describes the separate development command. The default server, image and deployment examples still belong to the starter. Do not deploy them as Bookings.

The project uses the [MIT licence](LICENSE). Font licences are under [brand/fonts](brand/fonts).
