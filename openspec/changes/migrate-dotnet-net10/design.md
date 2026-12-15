# Design: migrate-dotnet-net10

## D1. Where the change is made

The services' sources live in their own repositories; `dotnet/` of Veritmo holds copies at the commits of `dotnet/REVISIONS.txt` (heartmula,
diffrhythm2, lion-clap, musicgen-core, triposr, stable-fast-3d; video-vision lives only here). Order: musicgen-core first (the others use it), then
each service in its repository (TargetFramework, any API the compiler flags, tests), then the copies refreshed here with the new revisions. A source
repository the owner cannot reach is migrated in the copy and the divergence written in `REVISIONS.txt`.

## D2. Build and publish

- `TargetFramework` net10.0; `LangVersion` default; nullable and warnings as they are.
- `dotnet publish -c Release --self-contained -r <rid>` (linux-x64, win-x64, osx-arm64 where a service is built for it) in `scripts/get-services.sh`,
  the components workflows and the Dockerfile; `PublishTrimmed` off (TorchSharp and ONNX Runtime load native code by reflection).
- The hard-link sharing of identical files across services (`get-services.sh`) now also shares the runtime: measure the size before and after.

## D3. Installer

`scripts/lib/install-lib.sh` `IL_MIN_DOTNET="10.0"`; `scripts/install.sh` package names (apt/dnf `dotnet-sdk-10.0`; pacman `dotnet-sdk`); the check
for the ASP.NET runtime only where a service is still framework-dependent (none after this change: the check goes); the tests of `scripts/test/` with
SDK 10 stubs; `docs/INSTALL.md` (en/es), `docs/COMPONENTS.md`, `docs/COMPOSE.md`.

## D4. Risks

- TorchSharp 0.107 on .NET 10: it targets netstandard2.0/net6.0 and should load; proven by the parity tests on the server, not assumed.
- ASP.NET Core minimal APIs: small breaking changes between 8 and 10 (the compiler and the route tests say which).
- Ubuntu 24.04 packages: `dotnet-sdk-10.0` may need the backports source the workflow already tries; the installer says where it came from.
