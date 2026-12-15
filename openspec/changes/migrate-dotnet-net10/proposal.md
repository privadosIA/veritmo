# Proposal: migrate-dotnet-net10

## Why

Every .NET service of Veritmo targets **net8.0**: HeartMuLa, DiffRhythm2, LAION-CLAP, musicgen-core, TripoSR, Stable Fast 3D and video-vision
(`dotnet/*`, 23 projects). .NET 8 left Microsoft's support in November 2026; .NET 10 is the current LTS (supported until November 2028). The new
MuseTalk.Net port starts on net10.0 (the owner's Mac has only the .NET 10 runtime). The owner (2026-12-10): migrate the rest too.

The installer, the Dockerfile and the workflows install the .NET 8 SDK and the ASP.NET Core 8 runtime (`dotnet-sdk-8.0`, `aspnetcore-runtime-8.0`,
`IL_MIN_DOTNET="8.0"`), because the services are published framework-dependent and need that runtime on the user's machine.

## What changes

- **net10.0 everywhere**: the 23 projects of `dotnet/` and MuseTalk.Net, in their source repositories (the copies in `dotnet/` follow, with
  `dotnet/REVISIONS.txt` updated).
- **Published self-contained**: each service carries its own runtime, so the user's machine needs no .NET runtime at all; the SDK is needed only
  to build (the components release and `--build`). The duplicate runtime files of the services are shared by the existing hard-link step.
- **The installer and the images**: `IL_MIN_DOTNET` 10.0; `dotnet-sdk-10.0` (apt/dnf; on Ubuntu 24.04 from the source the workflow already looks in),
  Arch's `dotnet-sdk`; no `aspnet-runtime` / `aspnetcore-runtime` any more where the services are self-contained; the Dockerfile's runtime stage
  without the ASP.NET runtime (only `runtime-deps`), its build stage with SDK 10.
- **Nothing else changes**: same TorchSharp (0.107) and ONNX Runtime (1.20.1) versions; a bump of either is another change.

## Parity criterion

No change of behaviour: every service's existing tests pass, and its parity tests with the real weights give the same numbers as on net8.0 (the
same golden results within the tolerance each repository already uses), on the server (CUDA) and on the CPU.
