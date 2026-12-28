---
title: Access matrix
summary: What each kind of reader may do with the app's records, which the app's tests check on every change.
---

Each row is something a person can do in the app, and each column is a kind
of reader. "Yes" means the reader may do it to anyone's record. "No" means
the app refuses. "Own" means the reader may do it to a record they added
themselves, and the app answers as though anyone else's record did not exist.
The id in backticks names the test that checks the row, and the route is the
page or form the row's action uses. The app's tests fail
when a row has no test, when a test has no row, or when the app does anything
the matrix does not allow.

| Action | Route | Owner | Another person | Administrator | Not signed in | Network | Break-glass card |
|---|---|---|---|---|---|---|---|
| Read own bookings `booking.list` | `GET /bookings` | own | own | own | no | no | no |
| Add a booking `booking.add` | `POST /bookings` | yes | yes | yes | no | no | no |
| Cancel own booking `booking.cancel` | `POST /bookings/{id}/cancel` | own | own | own | no | no | no |

The shared demonstration uses fictional accounts and plans. Visitors using the same account share the owner’s actions.
An administrator holding the app's administrator role has no booking override.
The owner and another person are both people who hold the app's user role.
The administrator also holds the Administrator role. A device on the
organisation's network and a break-glass card name nobody, so they never
reach records kept for one person.
