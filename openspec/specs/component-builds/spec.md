# component-builds Specification

## Purpose
Defines how the engines and tools Veritmo installs are built or taken from upstream, packaged, verified and listed per system and backend. It covers the CI builds, the release manifest and the pinned lock the installer trusts.

## Requirements

### Requirement: The engines are built per system and backend in a components release

A tag `components-<YYYY.MM.N>` SHALL publish in that tag's release, with a manifest, `sd`, acestep.cpp and audio.cpp for Linux and Windows x64 with CUDA, Vulkan and CPU and for macOS arm64 with Metal, whisper-cli and demucs for the three systems, kimodo for Linux x64 with Vulkan and CPU, and the .NET services for the three systems, each engine at the revision its script pins. They SHALL be built on GitHub Actions for that tag, or taken from a full dry run of the same commit that passed. A Veritmo release SHALL record the components release it was tested with.

#### Scenario: Components tag
- **WHEN** `components-2026.12.1` is pushed to the public repository
- **THEN** its release holds an archive per component, system and backend of the matrix and `components.json`

#### Scenario: Dry run
- **WHEN** the workflow is run by hand with the dry-run input
- **THEN** everything is built and checked and nothing is published

### Requirement: The manifest describes every file exactly

`components.json` SHALL give, for each component, system, architecture and variant, its version or revision, URL, SHA-256, size, licence (with its notice file for what the workflow builds), origin (`built`, `upstream` or `nuget`), the libraries of other parties it includes with their licence, and the engine it serves; a `nuget` entry SHALL name its packages with their version, SHA-512 and size instead of a URL and a SHA-256. Every backend the capability table lists for an engine SHALL have an entry, except for an engine that is only built on the machine (`sd-ideogram`), and no entry SHALL have a backend the table does not list; programs that serve every feature (ffmpeg, ffprobe, yt-dlp) need no row in the table.

#### Scenario: Table and manifest disagree
- **WHEN** the capability table lists `vulkan` for `sd` and the manifest has no `sd` Vulkan entry
- **THEN** the test suite fails naming the engine and the backend

### Requirement: Upstream programs are pinned, verified and not re-hosted

Piper, Chrome for Testing, Real-ESRGAN, RIFE, yt-dlp, ffmpeg and Blender SHALL be listed, for each system the installer fetches them on, with their upstream URL and SHA-256, verified by the workflow on every run, and SHALL NOT be uploaded to the components release.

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
