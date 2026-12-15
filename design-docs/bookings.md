---
title: South Bay Bookings
summary: The former local command exits before opening storage or starting a listener.
weight: 10
---

The scheduling tests check daily slots, weekly summaries and room durations with a fixed timetable. Only Go tests can supply that timetable. The former local command exits before opening storage or starting a listener. The starter server is a different application and cannot serve the planner.

The tests use the embedded manifest under `internal/store/planner`. A conflict check inside one team file cannot exclude bookings in another file. A supported service must coordinate shared availability with private records, including cancellation, expiry and recovery. Until then, no booking service is available.
