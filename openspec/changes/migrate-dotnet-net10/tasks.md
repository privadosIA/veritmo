# Tasks: migrate-dotnet-net10

**When**: after `improve-videoclip-shots` 3.4, before the next release. Commit messages in Spanish. **(owner)** marks the owner's tasks.

## 1. Sources

- [x] 1.1 **(owner)** (done: the six repositories were migrated in place under `~/Proyectos`) Say where each source repository is (server paths or Gitea) so they can be migrated in place.
- [x] 1.2 (done 2026-12-10/11 in each repository, archived there as `heartmula/openspec/changes/archive/2026-12-11-migrate-dotnet-net10`, kept as the reference; 0 warnings, 0 errors, `dotnet format` clean; `video-vision` 27/27 here, 376a3fe3) musicgen-core to net10.0; tests. Then heartmula, diffrhythm2, lion-clap, triposr, stable-fast-3d in their repositories, and video-vision
  here: TargetFramework, what the compiler flags, tests. Verify: `dotnet test` of each passes on the server.
- [x] 1.3 Parity with the real weights on the server, per service, against the numbers of net8.0 (the tolerance of each repository); paste them here.
  Result (2026-12-10, GPU, `-p:TorchBackend=cuda-linux`, RTX 4070 = card 0, RTX 5060 Ti = card 1; table copied from the archived change of `heartmula`):

  | Repository / project | On .NET 10 | Against .NET 8 |
  |---|---|---|
  | `musicgen-core` | 176 / 176 | – |
  | `lion-clap` | 307 / 307 | – |
  | `triposr` | 171 / 171 | – |
  | `diffrhythm2` | 501 passed, 10 skipped | – |
  | `stable-fast-3d` | 186 passed, 2 fail (roughness/metallic of the model; peak 10716 MiB above the 8 GB of the container) | the same two fail the same way on `851e9d8` (net8): previous to the migration |
  | `heartmula` `HeartMuLa.Net.Tests` | 188 passed, 6 skipped | – |
  | `heartmula` `HeartMuLa.Net.Server.Tests` | 227 / 227 outside `RealIsolationTests`; those 4 / 4 on their own on card 1 | – |
  | `heartmula` `PeakMemory_LoadingBf16OnCpu` (CPU) | passes: 7.34 GiB of weights, peak 9.78 GiB (1.33x, limit 11 GiB) | the same numbers on `2380992` |
  | `veritmo/dotnet/video-vision` | 27 / 27 | – |
- [x] 1.4 (done: `dotnet/REVISIONS.txt` at the 3.7 commit of heartmula, veritmo 23987374) Refresh the copies in `dotnet/` and `dotnet/REVISIONS.txt`.

Commit: `Servicios .NET a net10.0 (LTS hasta 2028): mismas versiones de TorchSharp y ONNX Runtime`

## 2. Publish and install

- [x] 2.1 (done: `get-services.sh` local builds and `--publish-dir` are self-contained, `share_libraries` and `internal/setup/share.go` link identical files of 16 KiB or more: 614 -> 153 MB on disk, 259.6 MB to download; Dockerfile without `aspnetcore-runtime`; the comments of the Gitea and GitHub workflows say self-contained) Self-contained publish (D2) in `scripts/get-services.sh`, the components workflows (Gitea and GitHub) and the Dockerfile; the hard-link
  sharing measured before and after.
- [x] 2.2 (done 2026-12-11: `IL_MIN_DOTNET` 10.0 was already there; the ASP.NET runtime check and the `aspnet-runtime` package of Arch are gone, the SDK alone is "ok"; `install_lib_test`, `install_test` and `install_services_test` updated and passing; the clean Ubuntu 24.04 container check is NOT done, see 2.4) Installer (D3): `IL_MIN_DOTNET` 10.0, package names, the ASP.NET runtime check removed; tests of `scripts/test/` updated. Verify: the
  installer tests; a clean Ubuntu 24.04 container builds and starts the services; a machine without .NET runs a published service.
- [x] 2.3 (done: COMPONENTS, INSTALL, MODEL_GENERATION and CHANGELOG say self-contained and SDK only to build; COMPOSE, SERVER and INSTALL.es never named the runtime) Docs (INSTALL en/es, COMPONENTS, COMPOSE, SERVER) and CHANGELOG.
- [x] 2.4 (done 2026-12-11 in a clean `ubuntu:24.04` container, the RESULTADOS.md of the test folder `dotnet-ubuntu-limpio`: the installer asks only for `dotnet-sdk-10.0`, `get-services.sh --cpu --only videovision` builds the self-contained service in 14 s, and with every `dotnet*` package removed it starts and answers `/health`; what is not tried is the archive of a downloaded components release, which is 3.1) The two checks that were left of 2.2: a clean Ubuntu 24.04 container builds and starts the services; a machine without .NET runs a published service.

Commit: `Servicios autocontenidos: la máquina ya no necesita el runtime de .NET; el SDK 10 solo para compilar`

## 3. Close

- [ ] 3.1 **(owner)** A components release with the migrated services; install it on the laptop (CachyOS) and on Windows.
- [ ] 3.2 Archive.
