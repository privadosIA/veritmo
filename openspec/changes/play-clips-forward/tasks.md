# Tasks

- [x] 1.1 The longest pass of each option on this machine, from what is measured, and `max_pass_seconds` in the options. Verify: unit tests by card.
- [x] 1.2 The whole duration in one pass when it fits, `playback`, the warning, the estimate (D1, D2). Verify: the args for 4 s of LTX on 12 GB ask for the 4 s and use the forward conversion; 10 s without `playback` warns.
- [x] 1.3 `playback` in projects (D3). Verify: the hashes of a project without it are the same as before.
- [x] 1.4 One real 4 s clip with a person walking: no mirrored half (compare frames around the middle). Write the time here.
  Done 2026-12-22 with the cover street (`POST /api/generations`, `ltx`, 4 s, 16:9, high) on the 12 GB RTX 4070: **171 s** from the request to the video (estimate said 306 s),
  97 frames stored forward only, 4.0 s, `playback: once`, no warnings. Frames around the middle are not a mirror and the figure walks away all the way. VRAM seen
  while it ran: 11.1 GB.
- [x] 1.5 Contract, `docs/SCENES_YAML.md`, `docs/http-api.md`, CHANGELOG, request for the dashboards in `docs/requests/`.
- [ ] 2.1 **(owner)** Ask for someone walking and look at it.
- [ ] 2.2 `openspec validate`; archive in its own commit.
