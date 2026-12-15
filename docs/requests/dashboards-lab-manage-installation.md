# Request for the dashboards: a "Manage installation" link to the server's setup page

> **For the dashboard side (change to open in `dashboards-lab`).** Server side: OpenSpec change `add-proxmox-lxc`, task 3.1. Nothing in the API contract changes: the page is not an `/api/` endpoint.

`veritmo serve` now serves the setup page of its own install at **`/setup/`**, in manage mode: what is installed and what it takes, the tier of the machine, adding features, the tests of speed (benchmark) and the list of installs. It is the same page `veritmo setup` opens, and it is how an install made without a screen (`veritmo setup --unattended`, a container, a server reached by SSH) is managed from another computer.

## What the dashboard does

| Need | How |
|---|---|
| A "Manage installation" entry (in the menu or in Settings) | A link that opens `<server address>/setup/` in a new tab. The server address is the one the dashboard already talks to. |
| Make it open without asking for the token again | When the dashboard has the access token, open `<server address>/setup/?t=<token>`: the server takes the token from the address once, leaves a cookie for the files the page asks for, and the page keeps it for its own calls. Without a token on the server (loopback only) open `/setup/` plain. |
| Do not show it when it cannot work | `GET /api/health` answers whether the server is there. A server that was started without the page answers `404` at `/setup/` with the token: show no link in that case. |

## What to know

- **It is behind the access token.** The page itself is refused without it (`401`), not only its API, so a link without the token asks the person to open the address with `?t=`.
- **It cannot remove the install that serves it.** Removing programs stops the server, and the page would go with it: the page says so and points to the dashboard's own uninstall (`POST /api/install/uninstall`, which stops the server through a helper) or to the terminal. Adding features and the tests of speed do work from there, and an install waits while a run is going on (`409`, code `busy`).
- **Do not embed it in a frame.** The page forbids it (`frame-ancestors 'none'`): open it in a tab.
