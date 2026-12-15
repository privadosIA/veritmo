# web/

What the Veritmo release carries as its front end: **only `dashboard-full`**, already built, so the user never needs Node.

- `DASHBOARD_COMMIT`: the commit of `dashboards-labs` the bundle is built from (one line, updated by hand when a new version of the dashboard is adopted).
- The built dashboard is not in the repository: `bash scripts/build-dashboard.sh` builds it into `web/dashboard-full/` of an output folder, with a `VERSION` file that holds that commit, and `bash scripts/check-bundle.sh` checks it (exactly one dashboard, the one of `DASHBOARD_COMMIT`).
- The server serves `web/dashboard-full/` next to its binary at the root when `--web-dir` and `VERITMO_WEB_DIR` are not set.
