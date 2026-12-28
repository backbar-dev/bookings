---
title: Privacy, retention and deletion
summary: What the app holds about people, who can see it, where it is kept, how long it is kept and how it is deleted.
weight: 5
---

The app's privacy policy is published at `/privacy`. This page restates the
same rules for the people who decide them, and the two must change together.
If `backbar.yaml` sets `data.class` to `none`, say here that the app holds no
personal information and why.

## What the app holds

| Information | About whom | Who can see it |
|---|---|---|
| Date, session, purpose, status and revision for a booking | One signed-in account | Anyone using that account |
| Gateway account identity used as the owner key | One signed-in account | The app and the sign-in service |

## Where it is kept

Bookings stores plans in its own SQLite database. The app sends no
plan details by email or to another service. The [connections](connections.md) page is
generated from `backbar.yaml`.

## How long it is kept

For the South Bay demonstration, use fictional details only. The shared
accounts must reset every 12 hours before public access is enabled. Until
the reset, anyone using the same account can see its cancelled plans.
Any earlier backups follow the server's own retention period.

Other installations need their own retention, backup and deletion decisions.
