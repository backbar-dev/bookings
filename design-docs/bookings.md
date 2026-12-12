# South Bay Bookings

Run `make bookings` for the private, loopback-only trial. Use the development identity screen at `http://127.0.0.1:8186/dev/identity` with synthetic email `alex@demo.example.invalid`, display name Alex Morgan, user role and team `trial-a`. The root page shows the selected Melbourne day, with two boat sessions and hourly room availability. Occupancy comes from a fixed synthetic schedule. No booking can be saved.

The command uses the embedded manifest under `internal/store/planner`. Circuit creates separate team files under the local trial data directory. No member records are read. Only the contention test inserts synthetic rows in temporary files. A conflict check inside one team file cannot exclude bookings in another file. An approved mechanism for consistent shared claims and private records, including cancellation, expiry and recovery, is needed before enabling writes.

The trial has no deployment configuration. Do not deploy while hard decisions remain provisional.

## Weekly planner

Open **Weekly planner** from any day to see free intervals for seven Melbourne calendar days. Select a date to inspect individual slots. **Previous week** and **Next week** retain the selected weekday. **Daily planner** beside those links returns to that date. The week starts on Monday provisionally. The summary combines adjacent free hours, so a long free interval may contain several possible room bookings. Each booking would still be limited to four hours. At small widths each day becomes a separate agenda section.
