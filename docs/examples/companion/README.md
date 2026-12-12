# From inbox to planner

Download the branch and open `docs/examples/companion/index.html` in a browser. The example works offline and needs no account or running server. The messages and people are fictional. It makes no reservations and sends no mail.

1. Open **Inbox** and choose **Your booking of Training dinghy 001**.
2. Choose **View in planner**. The occupied slot for Sunday 13 December, 13:00–17:30, receives focus.
3. Open **Week**. Only the morning session is free for that dinghy on Sunday. Choose **Day** to return to Sunday.
4. Choose **Back to inbox message**. The message is now read. Choose Jamie under **Fictional persona** to see the empty example. Press Escape to close the inbox. Reload the page to start again.

The planner shows 7–13 December 2026, as at 07:00 on Saturday 12 December in Melbourne. The sample message points to a matching occupied interval. The planner data contains no record of who booked it. The persona control switches between examples on this page and provides no sign-in or visitor separation. Open **Under the bonnet** above the planner slots to see what the sample shows and open the saved planner evidence and see how to check it.

## Check the example

From the repository root, run `go test ./internal/web -run '^TestCompanionFixture$'`. The test asks the planner for the same seven days and compares the result with the saved fixture. The 224 slots and 28 resource summaries come from the [read-only planner](https://github.com/backbar-dev/bookings/commit/678fe228e2ad2b76824baacfca7859eb3c446521).

The example uses the Harbour Glass treatment from the approved Label gallery. Public Sans and Source Serif 4 are bundled with their [Public Sans licence](brands/fonts/OFL-public-sans.txt) and [Source Serif 4 licence](brands/fonts/OFL-source-serif-4.txt). The [Label licence](brands/LICENSE) covers the palette and marks. The dinghy illustration comes from the South Bay demo gallery. Keep the example folder together when opening it offline.
