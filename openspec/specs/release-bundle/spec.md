# release-bundle Specification

## Purpose
The dashboard that ships inside a release. Each archive carries `dashboard-full` only, built from a recorded commit, and the server serves it by default.

## Requirements

### Requirement: The release carries dashboard-full and only it

Every Veritmo release archive SHALL contain `web/dashboard-full/`, built from `dashboards-labs` at the commit recorded in the repository, with that commit in its `VERSION`; it SHALL contain no other dashboard. The user SHALL NOT need Node.

#### Scenario: Archive contents
- **WHEN** a release archive is checked
- **THEN** it holds exactly one dashboard, `dashboard-full`, and its `VERSION` matches `web/DASHBOARD_COMMIT`

### Requirement: The server serves the bundled dashboard by default

When neither `--web-dir` nor `VERITMO_WEB_DIR` is set, `--no-web` is not given and `web/dashboard-full` exists next to the binary, the server SHALL serve it at the root. `--web-dir` SHALL keep overriding it, and `--no-web` (an install of the server only) SHALL leave the bundled one out.

#### Scenario: Default front end
- **WHEN** the server starts from an unpacked release without `--web-dir`
- **THEN** the root answers with `dashboard-full`
