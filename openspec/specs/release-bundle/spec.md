# release-bundle Specification

## Purpose
TBD - created by archiving change add-setup-wizard. Update Purpose after archive.

## Requirements

### Requirement: The release carries dashboard-full and only it

Every Veritmo release archive SHALL contain `web/dashboard-full/`, built from `dashboards-labs` at the commit recorded in the repository, with that commit in its `VERSION`; it SHALL contain no other dashboard. The user SHALL NOT need Node.

#### Scenario: Archive contents
- **WHEN** a release archive is checked
- **THEN** it holds exactly one dashboard, `dashboard-full`, and its `VERSION` matches `web/DASHBOARD_COMMIT`

### Requirement: The server serves the bundled dashboard by default

When neither `--web-dir` nor `VERITMO_WEB_DIR` is set and `web/dashboard-full` exists next to the binary, the server SHALL serve it at the root. `--web-dir` SHALL keep overriding it.

#### Scenario: Default front end
- **WHEN** the server starts from an unpacked release without `--web-dir`
- **THEN** the root answers with `dashboard-full`
