# South Bay Bookings

Club members can save and cancel half-day sailing plans. A plan does not
reserve a boat or show live availability. Plans belong to the signed-in
account. Everyone using the same demonstration account can see and
cancel its plans. Use fictional details only.

In the shared South Bay demo, choose **Reserve a dinghy** to see the
fleet in Register. Select **Choose a session** beside a boat. Bookings
shows weekend sessions in the next 14 days. It marks times taken when
you opened the list. Pick a time to check it again and confirm in Register. Use **Choose
another dinghy** to switch boats or **My reservations** to cancel.

Each reset offers the next two complete weekends in Melbourne. The dates
stay with the shared data across restarts. The standalone example keeps
its original weekends of 16–17 and 23–24 January 2027.

The public demonstration at `https://bookings.demo.backbar.run` requires
a separate installation with shared accounts and a 12-hour reset. Set
`WORD_FILTER=on`. On first start at this address, Bookings prepares a
fresh database with no saved plans if `SQLITE_PATH` is absent. A restart
keeps the existing plans and generation. Bookings refuses to serve a
demo database without a valid generation and its first Saturday. Start
this version on fresh demo data. The ordinary installation retains its
existing plans and their original dates.

For each reset run the pinned image offline with `-demo-data`, the exact
demo `PUBLIC_URL` and `SQLITE_PATH=/data/app.db` on a fresh volume.
The command refuses an existing database. It replaces interrupted
preparations at `app.db.demo-new` and leaves the server’s files intact.
Drain the old app before switching volumes. Forms from the old visit
cannot change the new plans.
The withdrawn sample timetable and inbox are not part of the app.

Read the [Backbar engineering handbook](https://github.com/backbar-dev/engineering)
for the shared workflow. With [Induction](https://github.com/backbar-dev/cli)
installed, run `backbar guide app` and `backbar guide engineering`.

The app was started from
[Gas](https://github.com/backbar-dev/gas) and runs on
Backbar behind its sign-in service. The shared parts come
from [Circuit](https://github.com/backbar-dev/circuit), which Renovate
keeps up to date.

## Working on the app

Use the Go toolchain named in `go.mod` and `make`. For a disconnected
build, install that toolchain and cache the Go modules first. A complete
source archive supports `make build` and `make run`. Use a Git checkout
for `make ci` and `make check-generated` so the generated files can be
compared with the tracked files. Docker is needed to build an image and
run the Docker checks in `make ci`.

- Run the app with `make run` and open `http://127.0.0.1:8080/`. To change
  the home page description, edit `internal/web/templates/home.html`.
  The app embeds its templates, so press `Ctrl+C` in the terminal, run
  `make run` again and refresh the page. By default the preview keeps its
  data in `./data/dev.db`. For disposable data, use the command under
  [Browser checks](#browser-checks).
- Open `http://127.0.0.1:8080/dev/identity` and choose who you are signed in as.
  Enter the roles that person holds in the app, separated by commas, such as
  `user` or `user,admin`. This stand-in for the sign-in service exists only
  in the local build.
- If you work with an AI assistant such as Claude Code, ask it to read
  `AGENTS.md` first; the rules there are the ones CI enforces.
  `docs/RECIPES.md` has worked examples of the usual changes, and
  `docs/SECURITY.md` sets out what keeps the app safe.
- Sign in with the `user` role, open **Bookings**, choose a day and session,
  and enter a purpose. Select **Save this plan**, refresh and find it under
  **Saved plans**. Use **Cancel this plan** to keep the record and mark it
  cancelled. A different member should see only their own plans.
- The [planner](internal/web/bookings.go) and its [store](internal/store/bookings.go)
  handle retries and member access. Follow the [data change guide](docs/RECIPES.md#changing-the-data-an-app-stores)
  before changing what the app stores.
- If you change the `TIME_ZONE` default in `backbar.yaml` after setup,
  `make generate` leaves both example files unchanged. To change the
  default for `make run`, edit `deploy/apps/bookings/.env.example`.
  Set the same zone in `deploy/standalone/app.env.example`. If you already
  copied it to `app.env`, update that local file too.
- Before pushing from a Git checkout, run `make generate`, then review and
  commit the output. Run `make ci` to check the change and see any skipped
  steps.

## Browser checks

The browser check saves fictional sailing plans. Start the preview with a
disposable database in one terminal. The snapshot uses the same filename
under `snapshot/` next to the database.

```sh
(
  trial_dir="$(mktemp -d)" || exit 1
  trap 'rm -rf -- "$trial_dir"' EXIT
  DEV_DB="$trial_dir/bookings.db" make run PORT=18081
)
```

In a second terminal, install Playwright in your Python environment and
install Chromium, then run the browser check.

```sh
python3 -m pip install playwright
python3 -m playwright install chromium
python3 e2e/browser_check.py http://127.0.0.1:18081
```

Stop the preview with Ctrl+C when finished. The temporary directory holds
the database and its snapshot and is removed when the command exits.

## Keeping the app up to date

Updating Circuit in `go.mod` changes the library the app uses. To run the
GitHub checks from the same release, set the Circuit `uses:` lines in
`.github/workflows/ci.yml` and `.github/workflows/mutation.yml` to that
release’s full commit SHA.

Renovate proposes updates and can merge patch releases of Circuit’s Go
module once CI passes.
Review and merge minor and major releases and changes to either workflow.
If CI reports a generated file has changed, run `make generate` on the
update branch, commit the changes and push them.

For a repository under your own account, install the [Renovate GitHub
app](https://github.com/apps/renovate). For a repository in the server
organisation, ask the platform owner to add it to the update bot.

## Commands

| Command | Does |
|---|---|
| `make run` | Runs the app locally with the dev sign-in stand-in |
| `make build` | Builds the server binary at `bin/bookings` |
| `make test` | Vets and tests the code, with `go test -tags kittest ./...` |
| `make lint` | Runs formatting, staticcheck, govulncheck and the platform's checks |
| `make ci` | Runs the local CI checks in a Git checkout and reports skipped steps. Docker-dependent checks run when Docker is running |
| `make generate` | Rebuilds the stylesheet, Caddy snippet, connections and records pages, app declaration, data definition and image labels |
| `make check-generated` | Regenerates files in a Git checkout and fails when the tracked output differs |
| `make pack` | Copies the brand pack that `brand/brand.yaml` names into `brand/pack/`; run `make generate` after it |
| `make image` | Builds the container image |
| `make standalone` | Runs the app behind Caddy and Authelia without the platform, and checks who can reach it (`docs/STANDALONE.md`) |

## Deploying

If you started with `--offline`, keep the trial on your computer. Set up
a fresh copy of [Gas](https://github.com/backbar-dev/gas) without `--offline`
using your repository and approver. Commit that setup. In the new repository,
run `BASE=$(git rev-parse HEAD)` to record the starting point for your first
feature. If you have the trial’s Git history, review its changes since setup.
Bring across the features, tests and design decisions you want to keep.
Use the new module path in imports and review any changes to
`backbar.yaml` with the app owner. Keep the new copy’s repository settings,
approver and deployment files. Leave trial data behind. Run `make generate`
and `make ci`, then repeat the task you tried locally.

When checks pass on `main`, CI publishes the image. Follow
`docs/DEPLOYING.md` to give the platform owner the
reviewed declaration and the image digest.

## Portability

The app does not need the platform to run. `deploy/standalone/` runs it on
any Linux host with Docker, behind Caddy and Authelia. The app generates
the standalone routes. On Backbar, Machine generates the routes for each
copy from the app's declaration and the server owner's decisions.

`docs/STANDALONE.md` sets out the steps, what the platform no longer does
for you, where the trust boundary lies, and how to bring the data across.
`make standalone` checks the profile on your computer with Docker.
`make ci` includes this check when Docker is running.
