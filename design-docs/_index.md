---
title: Starter app
summary: Replace this with one sentence on what the app helps people do.
status: in development
contact: Your name
decided-by: Your name
weight: 50
---

Replace this page with a short account of the app, written for the people
who decide or question the rules it applies. Say who uses it, what it holds
and what it does for them. The design docs site publishes everything in this
folder, so keep secrets, personal information and internal identifiers out.

## Who does what

| Role | Held by | Does in the app |
|---|---|---|
| Staff member | Anyone who signs in through the gateway | Reads and adds notes |
| Administrator | Holders of the app's Administrator role | Sees the administration page |

## Decisions

These historical decisions describe the withdrawn local planner. The command now stops before startup. The following scenarios apply only to isolated tests. The separate starter command retains its existing example routes.

1. Only signed-in users can see the daily planner. The local identity screen is the kit's development stand-in.
2. Network access alone opens no planner.
3. The gateway assigns user and administrator roles. The trial uses synthetic identities.
4. The planner reads only synthetic availability. The team schema limits reservation details to their owner and same-team administrator. No route currently reads or writes those records.
5. provisional: HARD: personal, because the private schema includes a synthetic member address.
6. provisional: HARD: nothing leaves this local trial. Mail and noticeboard integration remain deferred.
7. No break-glass card opens the planner.

## Connections

The [connections](connections.md) page lists every service that sends
information to the app and every service the app sends information to.
