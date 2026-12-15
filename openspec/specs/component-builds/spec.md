# component-builds Specification

## Purpose
TBD - created by archiving change build-platform-components. Update Purpose after archive.

## Requirements

### Requirement: The engines are built per system and backend in a components release

A tag `components-<YYYY.MM.N>` SHALL build, on GitHub Actions, `sd` and acestep.cpp for Linux and Windows x64 with CUDA, Vulkan and CPU and for macOS arm64 with Metal, and whisper-cli and demucs for the three systems, each at the revision its script pins, and publish them with a manifest in that tag's release. A Veritmo release SHALL record the components release it was tested with.

#### Scenario: Components tag
- **WHEN** `components-2026.12.1` is pushed to the public repository
- **THEN** its release holds an archive per component, system and backend of the matrix and `components.json`

#### Scenario: Dry run
- **WHEN** the workflow is run by hand with the dry-run input
- **THEN** everything is built and checked and nothing is published

### Requirement: The manifest describes every file exactly

`components.json` SHALL give, for each component, system, architecture and variant, its version or revision, URL, SHA-256, size, licence with its notice file, origin (`built` or `upstream`), the libraries of other parties it includes with their licence, and the capability-table engine it serves. Every backend the capability table lists for an engine SHALL have an entry, and no entry SHALL have a backend the table does not list.

#### Scenario: Table and manifest disagree
- **WHEN** the capability table lists `vulkan` for `sd` and the manifest has no `sd` Vulkan entry
- **THEN** the test suite fails naming the engine and the backend

### Requirement: Upstream programs are pinned, verified and not re-hosted

Piper, Chrome for Testing, Real-ESRGAN, RIFE, yt-dlp, ffmpeg and Blender SHALL be listed per system with their upstream URL and SHA-256, verified by the workflow on every run, and SHALL NOT be uploaded to the components release.

#### Scenario: Upstream file changed
- **WHEN** an upstream archive no longer matches its SHA-256
- **THEN** the workflow fails naming it and publishes nothing

### Requirement: The .NET services are published without libtorch

The .NET services SHALL be published self-contained (the .NET runtime in each service, so that no runtime has to be installed) and without the native libtorch, and the installer SHALL keep once on the disk the byte-identical files of 16 KiB or more that several services have in common (hard links), and the manifest SHALL name the exact NuGet packages and hashes that provide it for each system and backend. Stable Fast 3D SHALL NOT be built or published by the workflow.

#### Scenario: Service archive size
- **WHEN** the TripoSR service archive for Windows is built
- **THEN** it holds no libtorch library and the manifest names the `TorchSharp-cuda-windows` package to fetch from nuget.org

### Requirement: No archive is published that breaks the project's rules

Before upload every archive SHALL pass a check that refuses model files, Stable Fast 3D, Chrome for Testing, NVIDIA libraries outside the CUDA EULA's redistributable list, and archives without the licence of every program inside. A component whose licence does not allow distributing its binaries SHALL NOT be published.

#### Scenario: Missing licence
- **WHEN** an archive has no `LICENSES/` entry for a program it contains
- **THEN** the check fails and nothing is uploaded
