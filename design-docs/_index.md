---
title: South Bay Bookings
summary: Members can save and cancel a half-day sailing plan.
status: in development
contact: 'Unassigned'
decided-by: Project owner
weight: 50
---

A South Bay Sailing Club member can choose a date and session, save a
plan, review their plans and cancel one. Anyone using the same demonstration
account can see and cancel its plans. Saving a plan does not reserve a boat
or check availability.
A new form asks before saving a second active plan for the same member,
day, session and purpose. The comparison ignores surrounding whitespace.
Cancelling allows a new plan. Resending the same form returns its original
result even if that plan has since been cancelled.

In the shared demo, the time picker opens from a boat in Register. The
link identifies the boat and can mark sessions taken when the list was
loaded. A signed-in visit refreshes those marks from Register’s public
calendar in Club mail, including when returning through browser history.
If the calendar is unavailable, the picker marks earlier results as
out of date and still lets the visitor check each time in Register.
When the visitor switches roles, the picker can reopen the selected
dinghy for up to five minutes in the same visit. It checks times again
and leaves the previous account’s plans behind.
Each time links back with the boat, local date and session.
Register checks availability again and handles reservation and cancellation.
The picker never saves a sailing plan. Use fictional details only.

On a phone the envelope counts upcoming club reservations. Club mail
leads with the selected receipt, or the newest active reservation across
all three apps. Register supplies the order. The date on each notice is
the sailing time. The reader keeps no reservation order in tab storage.

## Who does what

| Role | Held by | Does in the app |
|---|---|---|
| Member | Anyone who signs in through the gateway | Reads, adds and cancels the signed-in account's plans |
| Administrator | Holders of the app's Administrator role | Can view the administration page without access to another account's plans |

The administration page links to the sailing planner and saved plans. In the
shared club demonstration it also links to Register's dinghy reservations.

## Decisions

The owner confirmed these settings for the shared demonstration on 27 December 2026.
The shared accounts are for fictional data only.

1. Landing and privacy pages are public. Viewing or changing plans requires the user role.
2. No page admits someone by network location alone.
3. The gateway assigns the user and administrator roles.
4. Only the owning account can read or cancel a plan. All visitors using that account share access. Administrators have no override.
5. Personal data class because a plan is linked to a signed-in account.
6. The app sends no plan information to another service or by mail.
7. No break-glass access.

## Connections

The [connections](connections.md) page lists every service that sends
information to the app and every service the app sends information to.
