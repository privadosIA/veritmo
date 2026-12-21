# Components

The engines Veritmo runs (`sd`, the music engine, Whisper, demucs, the .NET services and the programs of other projects) are not part of
the server. A **components release** (tag `components-<YYYY.MM.N>`) builds the ones the project can redistribute, for each system and
backend, and lists every file in `components.json`. This page says what each one is, under which licence it travels and why some are
not published at all. The licences below were read on 2026-12-04 at the revisions the scripts pin; every link points to the licence
file at that revision. See also [THIRD_PARTY.md](../THIRD_PARTY.md) for the models.

## Built by the project

| Component | Pinned at | Licence | Licence file at that revision | Published as a binary |
|---|---|---|---|---|
| stable-diffusion.cpp (`sd`) | `7867f6d` (`SD_REF` of `scripts/build-sd.sh`) | MIT | [LICENSE](https://github.com/leejet/stable-diffusion.cpp/blob/7867f6da4af741d4d9d5fbd6c7f1197dfb8c6e39/LICENSE) | yes |
| ↳ ggml (fork of `leejet`) | `d25b121` | MIT | [LICENSE](https://github.com/leejet/ggml/blob/d25b121ce1d6ae0c7e62ad080460d9fc1e46dd93/LICENSE) | yes, inside `sd` |
| ↳ libwebp | `0c9546f` | BSD-3-Clause | [COPYING](https://github.com/webmproject/libwebp/blob/0c9546f7efc61eac7f79ae115c3f99c91c21c443/COPYING) | yes, inside `sd` |
| ↳ libwebm | `5bf1226` | BSD-3-Clause | [LICENSE.TXT](https://github.com/webmproject/libwebm/blob/5bf12267eea773a32fcf4949de52b0add158a8d5/LICENSE.TXT) | yes, inside `sd` |
| ↳ sdcpp-webui (frontend of the `sd` server, not used by Veritmo) | `8e7c115` | MIT | [LICENSE](https://github.com/leejet/sdcpp-webui/blob/8e7c11505925c0dbf9aaea56a3a5058b8690d66b/LICENSE) | not built |
| acestep.cpp (`ace-lm`, `ace-synth`, `ace-server`) | `d881ad2` (`ACESTEP_REF` of `scripts/build-acestep.sh`) | MIT | [LICENSE](https://github.com/ServeurpersoCom/acestep.cpp/blob/d881ad2c080bac65cc73cb3bbcc831f79462b98b/LICENSE) | yes |
| ↳ ggml (fork of `ServeurpersoCom`) | `2eddaf9` | MIT | [LICENSE](https://github.com/ServeurpersoCom/ggml/blob/2eddaf94a8cdbbf1c30017d28313cd661a9da543/LICENSE) | yes, inside the engine |
| audio.cpp (`audiocpp_cli`, `audiocpp_server`; only the ACE Music, YuE2 and Stable Audio 3 families) | `7c0253d` (`AUDIOCPP_REF` of `scripts/build-audiocpp.sh`) | Apache-2.0 | [LICENSE](https://github.com/0xShug0/audio.cpp/blob/7c0253d24a754f77484c2930a1b84e2e1435d3e8/LICENSE) | yes, optional |
| ↳ its vendored code (ggml, cJSON, cpp-httplib, libyaml, lz4, sentencepiece, utf8proc) | in the tree of `7c0253d` | MIT, BSD and Apache-2.0 | `external/*/LICENSE` of that commit | yes, inside the engine; each licence is in the archive under `LICENSES/` |
| whisper.cpp (`whisper-cli`, with its own `ggml/`) | `231638a` (`WHISPER_CPP_REV` of `scripts/get-whisper.sh`) | MIT | [LICENSE](https://github.com/ggml-org/whisper.cpp/blob/231638a0717b7822784297e5980965ffcec05810/LICENSE) | yes |
| demucs.cpp (`demucs`) | `4edae49` (`DEMUCS_CPP_REV` of `scripts/get-demucs.sh`) | MIT | [LICENSE](https://github.com/sevagh/demucs.cpp/blob/4edae497a114de1ccb17ac9b4a2b8fc0144714d7/LICENSE) | yes |
| ↳ Eigen (header-only, compiled in) | `dd8c71e` | MPL-2.0 | [COPYING.MPL2](https://gitlab.com/libeigen/eigen/-/blob/dd8c71e62852b2fe429edb6682ac91fd1c578a26/COPYING.MPL2) | yes, inside `demucs`; the archive carries the notice and points to Eigen's source |
| ↳ libnyquist (reads the WAV) | `767efd9` | BSD-2-Clause (its bundled decoders: "identical or similarly permissive licences", per its README) | [LICENSE](https://github.com/ddiakopoulos/libnyquist/blob/767efd97cdd7a281d193296586e708490eb6e54f/LICENSE) | yes, inside `demucs` |
| ↳ LLVM OpenMP runtime (`libomp`, only in the macOS build, linked statically) | Homebrew's | Apache-2.0 with the LLVM exception | [LICENSE.TXT](https://github.com/llvm/llvm-project/blob/main/openmp/LICENSE.TXT) | yes, inside `demucs` for macOS |
| ↳ demucs (Python, only to convert the weights) | `2496b8f` | MIT | [LICENSE](https://github.com/sevagh/demucs/blob/2496b8f7f12b01c8dd0187c040000c46e175b44d/LICENSE) | not linked, not shipped |
| ↳ googletest (its tests only) | `e4fdb87` | BSD-3-Clause | — | not built |
| The .NET services (HeartMuLa, DiffRhythm2, LION-CLAP, TripoSR; video-vision joins when its repository is published) | their own repositories | see each repository | see each repository of the family ([REPOSITORIES.md](REPOSITORIES.md)) | yes, **without** libtorch (see below) |
| Stable Fast 3D service | — | Stability AI Community License | — | **never**: local build only, behind `--accept-licence stability-community` |

None of these licences forbids distributing binaries. MIT and BSD ask to keep the copyright and licence text with the binary, and MPL-2.0
(Eigen) asks that the source of Eigen stay available and the licence be given: every archive carries a `LICENSES/` folder with the text
for each program inside, and the manifest names each library under `includes`. The guard `scripts/check-components.sh` refuses an
archive without it.

## What the CUDA builds carry

A CUDA build needs the CUDA runtime and cuBLAS at run time. NVIDIA's [CUDA Toolkit EULA](https://docs.nvidia.com/cuda/eula/index.html),
Attachment A ("The following CUDA Toolkit files may be distributed with applications developed by you"), allows distributing, as the
published list says: the **CUDA Runtime** (`cudart.dll`, `libcudart.so`) and the **CUDA BLAS library** (`cublas.dll`, `cublasLt.dll`,
`libcublas.so`, `libcublasLt.so`), including the variants with the version in the file name (`cudart64_12.dll`, `cublas64_12.dll`). The same list
has the **CUDA FFT library** (`cufft.dll`, `libcufft.so`): `audio.cpp` links it (its CUDA inverse-STFT path, `CUDA::cufft`), so only the `audiocpp` CUDA
archives carry it (`libcufft.so.11`, `cufft64_11.dll`, about 280 MB) and `sd` and `acestep.cpp` do not; the CUDA build of a Linux runner needs
`libcufft-dev` to compile it. Those are the only NVIDIA libraries a components archive may hold; the guard refuses any other. They go with the EULA text under `LICENSES/`,
and the user only needs the NVIDIA driver. The EULA has further conditions (among them: the files are distributed unmodified and as part of
an application that adds functionality of its own); they were not interpreted here, so the owner reads them before the first publish.

The Vulkan builds do not carry the Vulkan loader (`libvulkan.so.1`, `vulkan-1.dll`): it comes with the graphics driver. The Metal build
uses the system's frameworks.

## Programs of other projects: pinned, never re-hosted

These are listed in `components.json` with the upstream URL and SHA-256, verified by the workflow on every run, and downloaded from their
owners by the installer. Nothing of them is uploaded to the components release.

| Program | Licence | Licence file | Why it is not re-hosted |
|---|---|---|---|
| Piper (`2023.11.14-2`) | MIT; the archive bundles **espeak-ng (GPL-3.0)** and ONNX Runtime (MIT) | [LICENSE.md](https://github.com/rhasspy/piper/blob/2023.11.14-2/LICENSE.md) | the GPL part: it is downloaded from the owner, not redistributed by us |
| Real-ESRGAN ncnn-vulkan (`v0.2.5.0`) | program MIT; Real-ESRGAN BSD-3-Clause | [LICENSE](https://github.com/xinntao/Real-ESRGAN/blob/v0.2.5.0/LICENSE) | the authors publish the builds |
| RIFE ncnn-vulkan (`20221029`) | MIT | [LICENSE](https://github.com/nihui/rife-ncnn-vulkan/blob/20221029/LICENSE) | the authors publish the builds |
| yt-dlp | Unlicense | [LICENSE](https://github.com/yt-dlp/yt-dlp/blob/master/LICENSE) | the owner publishes the builds, which change often |
| Chrome for Testing | Google's terms | — | its terms do not allow it; never in an archive (the guard refuses it) |
| ffmpeg (GPL build, with libx264) | GPL-3.0-or-later; libx264 GPL-2.0-or-later | the build's own `versions.txt` / BtbN's licence notes | the build is someone else's |
| Blender | GPL-3.0-or-later | — | very large and published by the Blender Foundation |

## The CPU the builds ask for

A published binary must run on the CPU of the user, not only on the one of the runner that built it. ggml turns `GGML_NATIVE` on by default and
demucs.cpp hard-codes `-march=native`: a build on a CI runner with AVX-512 would die with "illegal instruction" on an older CPU. So the
workflows set `PORTABLE=1` (`scripts/lib/portable-cpu.sh`):

- **x86-64 (Linux and Windows)**: a fixed baseline, x86-64-v3: AVX2, FMA, F16C and BMI2, **no AVX-512**. The minimum is an Intel **Haswell** (2013)
  or an AMD **Zen** (2017) or newer. `sd`, acestep.cpp and whisper.cpp get `-DGGML_NATIVE=OFF` plus those instruction sets; demucs.cpp gets
  the same `-m` flags in place of `-march=native` (MSVC: `/arch:AVX2`).
- **macOS arm64**: `-DGGML_NATIVE=OFF`, and demucs.cpp without `-march=native`.
- **One level, not several**: ggml can also build one CPU backend per instruction level and choose at run time (`GGML_BACKEND_DL` with
  `GGML_CPU_ALL_VARIANTS`), but it turns every backend, CUDA and Vulkan too, into a library loaded at run time, which changes what each
  archive holds. A single baseline is simpler to package and check; a CPU older than Haswell is already far too slow for these engines.
- **Your own build** (`bash scripts/build-sd.sh` without `PORTABLE`) keeps `native`: for this machine it is the faster choice.

Checked on every Linux archive of the trial: no program or library in it holds a `zmm` register (AVX-512), see the step "No AVX-512" of
`.gitea/workflows/components-linux.yml`; the CMake line of each build, in the log, shows `GGML_NATIVE=OFF`.

## Local build only

A component that cannot be redistributed as a binary is not published and stays a build on the user's machine. Today that is **Stable
Fast 3D** (licence acceptance needed). Every other component above may be published.

## The .NET services and libtorch

The services are published self-contained (the .NET runtime travels inside each one, so nobody has to install it) and **without the native libtorch** (the CUDA libraries of TorchSharp are about 12 GB
shared by three services). The manifest names the NuGet packages that hold them (`TorchSharp-cuda-windows`, `TorchSharp-cuda-linux`,
`TorchSharp-cpu`) at an exact version with the SHA-512 nuget.org gives, and the installer fetches them from there.

The runtime is the same in every service, so each archive carries its own copy (measured on 2026-12-10, linux-x64, the five services: 31.6 MB to
download framework-dependent, 259.6 MB self-contained, 87 MB and 614 MB on disk). The download cannot be shared (each archive is its own file); the
disk can: when the installer has placed the services it keeps once every file of 16 KiB or more that is byte-identical in more than one of them
(a hard link, `internal/setup/share.go`; `scripts/get-services.sh` does the same for local builds), which brings the 614 MB to 153 MB. A disk that
cannot link (links need one volume) keeps the copies.

## What each archive holds

An archive is `<component>-<system>-<arch>-<variant>.tar.gz` (system: `linux`, `windows`, `macos`; arch: `x64`, `arm64`; variant: the
backend, or `managed` for the .NET services), made by `scripts/package-component.sh` and checked by `scripts/check-components.sh` before it
is uploaded. Every archive has a `LICENSES/` folder with the licence text of each program inside.

| Component | Variants | Holds |
|---|---|---|
| `sd` | `cuda`, `vulkan`, `cpu` on Linux and Windows; `metal` on macOS | the program (`sd`, `sd.exe`); a `cuda` build adds the CUDA runtime and cuBLAS (see above) and the EULA text |
| `acestep` | `cuda`, `vulkan`, `cpu` on Linux and Windows; `metal` on macOS | `ace-lm`, `ace-synth`, `ace-server` and the folder `acestep/` with the programs and their ggml libraries |
| `audiocpp` | `cuda`, `vulkan`, `cpu` on Linux and Windows; `metal` on macOS | `audiocpp_cli`, `audiocpp_server` and the folder `audiocpp/` with the programs and their libraries; optional, never part of an install unless asked for. The models are not inside (they are catalog entries) |
| `whisper-cli` | `cpu` on the three systems (macOS uses Metal by itself, with its shader inside) | the program |
| `demucs` | `cpu` on the three systems | the program (on macOS with `libomp` linked in, so it needs no Homebrew) |
| `heartmula`, `diffrhythm2`, `lionclap`, `triposr` | `managed` | the service, self-contained (it starts through its own executable and needs no .NET installed) and, to run on a GPU or the CPU, the libtorch of its backend, which the installer fetches from NuGet |

**Which variant a choice takes.** `veritmo setup` picks the variant of `sd` and of the music engine from the device the person chose (see [INSTALL.md](INSTALL.md#choosing-where-the-engines-run-optional)):

| Choice | `sd`, `acestep`, `audiocpp` | libtorch of the PyTorch services |
|---|---|---|
| Automatic, or the card with its own backend | the card's backend: `cuda` (NVIDIA), `vulkan` (AMD, Intel), `metal` (Apple) | `cuda` on NVIDIA, `cpu` otherwise |
| A card with Vulkan (not Apple's, with a loader) | `vulkan` | the card's own: `cuda` stays `cuda` |
| CPU only | `cpu` (there is none on macOS) | `cpu` |

No archive holds a model, Stable Fast 3D or Chrome for Testing: `scripts/check-components.sh` refuses them. The Linux programs are built
on Ubuntu 24.04 and need its glibc (2.39) or newer; the binaries are not signed, so Windows SmartScreen and macOS Gatekeeper warn the first time.

## The manifest

`components.json` has one entry per component, system, architecture and variant: its `version` or revision, `origin` (`built`, `upstream` or
`nuget`), `url`, `sha256` and `size`, its `licence` (SPDX id and, for what we build, the notice file inside the archive), the libraries of
other parties it `includes` with their licence, `evidence` (`measured`, `estimated` or `not-measured`) and the engine of the capability
table it serves. An entry of origin `nuget` lists its `packages` with the SHA-512 nuget.org publishes (base64). The file kept in the
repository (`internal/components/components.json`) is the source: what is built and what is pinned; a release fills in the URL, hash and size of
what it built (`veritmo components assemble`). `go test ./internal/components` compares it with the capability table in both directions: every
backend the table lists for an engine has an entry, and no entry has a backend the table does not list. ffmpeg and yt-dlp serve every feature,
so they are not an engine of the table.

## The programs of other projects

Pinned by URL and SHA-256, verified on every workflow run (`veritmo components verify-upstream`), downloaded from their owners by the installer:
Piper `2023.11.14-2`, Chrome for Testing `158.0.8127.36`, Real-ESRGAN ncnn-vulkan `v0.2.5.0` and RIFE ncnn-vulkan `20221029` (Linux and Windows
only: the authors' macOS builds are x86_64 and need MoltenVK, which is not shipped), yt-dlp `2026.11.23`, Blender `5.3.0` and ffmpeg, each with the
systems it has an entry for. A pin is raised in a components release, never silently: a file that no longer matches fails the workflow.

**ffmpeg** (a GPL build, because the project needs `libx264`; it runs as a program of its own, never linked): on Windows the GPL build of the 9.1 branch
from [BtbN's FFmpeg-Builds](https://github.com/BtbN/FFmpeg-Builds), pinned by the date of its autobuild release (`autobuild-2026-12-13-12-49`) and its
SHA-256 (ffmpeg and ffprobe are in the one zip); BtbN removes old autobuild releases after a while, so raising the pin to a newer date is part of making
a components release. On macOS arm64 the release build 9.1 of [martin-riedl.de](https://ffmpeg.martin-riedl.de/), which publishes a SHA-256 for each version
(one zip for `ffmpeg` and one for `ffprobe`). On Linux ffmpeg stays the package manager's.

## Checking a hash by hand

```bash
sha256sum sd-linux-x64-cuda.tar.gz            # Linux; on macOS: shasum -a 256 <file>
```

```powershell
Get-FileHash .\sd-windows-x64-cuda.tar.gz -Algorithm SHA256
```

Compare it with the `sha256` of that entry in the `components.json` of the release. The SHA-512 of a NuGet package is the base64 of its
digest: `openssl dgst -sha512 -binary <file>.nupkg | openssl base64 -A`.

## Build it yourself

The archives are a convenience, unsigned for now, not the only way: every component can be built from this repository with the scripts the
workflow runs (`.github/workflows/components.yml`). Each script clones its project at the revision it pins (`SD_REF`, `ACESTEP_REF`, `AUDIOCPP_REF`,
`WHISPER_CPP_REV`, `DEMUCS_CPP_REV`), so you get the same source the release was built from.

**What each system needs**

| | Linux | macOS (Apple Silicon) | Windows 10/11 x64 |
|---|---|---|---|
| Always | `git`, `cmake` ≥ 3.18, `bash`, a C++17 compiler (`build-essential`) | `git`, `cmake`, the Xcode command-line tools (`xcode-select --install`) | [Git for Windows](https://git-scm.com/download/win) (its Git Bash runs the scripts), `cmake`, the Visual Studio Build Tools with the C++ workload (MSVC) |
| CUDA backend | the [CUDA toolkit](https://developer.nvidia.com/cuda-downloads) ≥ 12.8 (`nvcc` on the `PATH`) | — | the CUDA toolkit ≥ 12.8 with its Visual Studio integration |
| Vulkan backend | the [Vulkan SDK](https://vulkan.lunarg.com/) (`glslc` on the `PATH`, or `VULKAN_SDK`) | — | the Vulkan SDK |
| Metal backend | — | nothing more | — |
| demucs | OpenMP comes with `g++` | `brew install libomp` | MSVC has OpenMP |
| .NET services | the .NET SDK 10 or newer | the .NET SDK | the .NET SDK |
| `veritmo` itself | Go (the version of `go.mod`) | Go | Go (the server still runs only on Linux; the port is a later change) |

**The engines.** From a Bash shell in the repository (Git Bash on Windows). Each script puts its program in `bin/` (`sd`, `sd.exe`, `ace-lm`, ...):

```bash
BACKEND=cuda   CUDA_ARCHS='75;80;86;89;120' bash scripts/build-sd.sh      # NVIDIA: Turing to Blackwell; leave CUDA_ARCHS out to build for the card of this machine
BACKEND=vulkan bash scripts/build-sd.sh                                   # AMD, Intel, NVIDIA through Vulkan (experimental)
BACKEND=metal  bash scripts/build-sd.sh                                   # macOS
BACKEND=cpu    bash scripts/build-sd.sh                                   # no GPU: very slow

BACKEND=cuda|vulkan|metal|cpu bash scripts/build-acestep.sh               # the music engine: the same variable (CUDA_ARCHS too)
BACKEND=cuda|vulkan|metal|cpu bash scripts/build-audiocpp.sh              # ACE Music, YuE2 and Stable Audio 3 (about 4 minutes on 20 cores)

bash scripts/get-whisper.sh --build-only                                  # whisper-cli, no model (--build also downloads it)
bash scripts/get-demucs.sh --build-only                                   # demucs, no weights (--build also downloads them)
```

**Which cards the published CUDA archives cover.** They are built for the compute capabilities 7.5, 8.0, 8.6, 8.9 and 12.0: the RTX 20, 30, 40 and 50 series (an RTX 3060 is 8.6) and the A100. **The GTX 10 and 9 series and the Titan V (Pascal, Maxwell, Volta) are not in the build**, and `veritmo setup` says so before installing. To use one of those cards, either use the Vulkan archive (no build, experimental) or build for it yourself: `BACKEND=cuda bash scripts/build-sd.sh` takes the architectures of the cards it finds in the machine, and `CUDA_ARCHS='61'` (the capability without the dot; `veritmo machine` shows it) builds for a card that is not in this one. The list the archives are built for is `cuda_archs` of each CUDA entry of `components.json`, kept equal to the `cuda-archs` of `.github/actions/build-component` by a test; widening it costs size and build time, and is a decision of its own.

**Vulkan on Windows** builds with Ninja, from the environment of the Visual Studio C++ tools: ggml builds its Vulkan shader generator as a nested
CMake project inside MSBuild, which the Visual Studio generator cannot configure from a plain shell (it fails with "The C compiler identification is
unknown"). `scripts/with-msvc.sh` loads that environment (`vcvars64.bat`) and starts the command again in Git Bash, so on Windows use

```bash
BACKEND=vulkan bash scripts/with-msvc.sh bash scripts/build-sd.sh
BACKEND=vulkan bash scripts/with-msvc.sh bash scripts/build-acestep.sh
```

(from a "Developer Command Prompt" `cl` is already on the `PATH` and it just runs the command). The scripts refuse a Windows Vulkan build without `cl` and
say so. A build folder configured with the other generator is started again.

Without `BACKEND` the scripts build for CUDA, as they always did (`SD_CUDA=OFF` still means the CPU). The CMake line behind each is what
the script prints as `cmake configure:`; for `sd` it is, for example, `cmake -S third_party/stable-diffusion.cpp -B third_party/stable-diffusion.cpp/build
-DSD_CUDA=ON -DCMAKE_BUILD_TYPE=Release` (`-DSD_VULKAN=ON`, `-DSD_METAL=ON` or `-DSD_CUDA=OFF` for the others), then `cmake --build ... --config Release`.
With the Visual Studio generator on Windows the program lands in `build/bin/Release/`, which the scripts look in.

**The .NET services.** `bash scripts/get-services.sh` builds all of them for an NVIDIA GPU on Linux, with their libtorch, as before (`--cpu` for the CPU;
Stable Fast 3D only with `--accept-licence stability-community`). On Windows build each one with
`dotnet publish <project> -c Release -p:TorchBackend=cuda-windows` (or `cpu`). To make what the release publishes (self-contained, no libtorch: about 115 to 140 MB each, 50 to 57 MB as an archive):

```bash
bash scripts/get-services.sh --publish-dir out --rid linux-x64            # or win-x64, osx-arm64
```

**Check what you built** the way the workflow does: `bash scripts/package-component.sh <component> --system linux --arch x64 --variant cuda --out out`
packs it with its licences and runs `scripts/check-components.sh` on the archive.

## The trial on the owner's runners

Before a tag on GitHub the builds are tried at home, on two runners of the owner's Gitea (`.gitea/workflows/components-windows.yml` and
`components-linux.yml`, both started by hand). They build, pack and run the guard on every archive and offer the archives as artifacts to
download and try on a laptop; they publish nothing. The GitHub workflow installs its toolchain with actions; on these machines **nothing is
installed by the workflow**: the composite action is told `toolchain: preinstalled`, and the first step of each job
(`scripts/check-toolchain.sh`) prints the version of every tool and fails with the list of what is missing.

**The Windows VM** (`win11-build`, act_runner in host mode, label `windows-x64`, Windows PowerShell 5.1 only). Install once:

| What | Version | Notes |
|---|---|---|
| Git for Windows | any recent | its Git Bash runs every step, named by its short path with forward slashes (`C:/PROGRA~1/Git/bin/bash.exe`: act_runner eats backslashes) so that `bash` is never WSL's; the first step puts it first on the `PATH` |
| Visual Studio Build Tools | 2022, with the "Desktop development with C++" workload | MSVC and the CMake generator; found with `vswhere` |
| CMake | 3.18 or newer | not needed if the Build Tools have "C++ CMake tools for Windows" ticked: `scripts/windows-path.sh`, the first step of each job, adds the CMake inside Visual Studio to the `PATH` when there is no other |
| CUDA toolkit | 12.8.1 (what the GitHub workflow pins) | **toolkit only**: nvcc, cudart and cuBLAS, with the Visual Studio integration; not the driver. The VM has no NVIDIA card: the installer warns that no compatible card is found, and lets you continue |
| Vulkan SDK | 1.4.309.0 (what the GitHub workflow pins) | it installs and compiles without a card |
| .NET SDK | 8 or newer | for the services |
| Go | the version of `go.mod` | only the release job and `veritmo` itself need it: the trial does not (`scripts/check-toolchain.sh` asks for it only with `--go`) |

The VM has only integrated graphics: it **compiles the engines and never runs them**; running the archives is checked on the 12 GB laptop. Expect
several GB of disk for the toolkit and as much for the build cache. Set two runner variables (Settings, Actions, Variables):
`COMPONENTS_CACHE_DIR`, a persistent folder outside the workspace (for example `C:\gitea-runner\components`), where each build lives in
`<id>-<variant>/<revision>` so that a second run reuses it (the scripts take it as `COMPONENTS_BUILD_ROOT`; the archives of the previous run are
removed before packing); and, if you want, `COMPONENTS_CUDA_ARCHS`: the trial builds the CUDA variants for `89;120` (Ada, the laptop and the RTX 4070, and Blackwell, the RTX 5060: a card newer than the architectures of
an archive cannot run it) to keep time down on a modest VM, while the GitHub workflow builds the five architectures of the published ones (`75;80;86;89;120`).
A machine with two different cards, such as a 4070 and a 5060, needs an archive built for both: the published ones are, and a build of your own with `CUDA_ARCHS` unset takes every card it finds. The server numbers the cards by PCI bus (`CUDA_DEVICE_ORDER=PCI_BUS_ID`, set unless you set it), as `nvidia-smi` does, so the card it picks by free memory is the one it pins.

**The Linux runner** (`proxmox-runner`, label `ubuntu-latest`, an Ubuntu 24.04 container). The container is thrown away after each job, so the
workflow installs what it needs with `apt` (the .NET 10 SDK for the services, if the container has none): the compilers, `libvulkan-dev` and `glslc` for Vulkan, and for CUDA the toolkit of NVIDIA's apt
repository (`cuda-nvcc-12-8`, `cuda-cudart-dev-12-8`, `libcublas-dev-12-8`; no card is needed to compile), plus `g++-14` as the host compiler of nvcc (`NVCC_CCBIN`): nvcc 12.8 accepts GCC up to 14 and this image has a newer one. Nothing is cached. The jobs run in the image `gitea/runner-images:ubuntu-24.04`, named in the workflow, like GitHub's runner of the published builds (glibc 2.39): the label's own `ubuntu-latest` image is a newer Ubuntu (26.04, glibc 2.43), whose headers nvcc 12.8 cannot compile and whose builds would need a glibc that new. Ubuntu 24.04 has `dotnet-sdk-10.0`; the workflow takes the first SDK it finds in the repositories.

If `act_runner` rejects the custom shell of the Windows workflow (it fails as soon as it starts, with something about the shell), the plan B is to
delete the `defaults.run.shell` block and make the first step of each job run in Windows PowerShell, which every host-mode runner has:
`shell: powershell` and `Add-Content $env:GITHUB_PATH 'C:\Program Files\Git\bin'`. From then on `bash` resolves to Git Bash for the steps and for
the composite action, and `scripts/check-toolchain.sh` refuses the build if it still found WSL's.


Both trials build the services from `dotnet/` of the private repository (the public one has none) and leave out `video-vision`, as the manifest
does. The artifacts are uploaded with `actions/upload-artifact` v3, the version this Gitea accepts, taken as its **`v3.2.2-node20`** build pinned by commit (`c6a3b2bd…`): the plain `v3.2.2` tag was moved to a Node 24 build, which this runner refuses (`The runs.using key in action.yml must be one of: [composite docker node12 node16 node20 go], got node24`). The upload step is in the workflow, not in the composite action, because the runner reads the runtime of every action of a composite even in a step that is skipped.
