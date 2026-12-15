# Plan: native install on Linux, Windows and macOS

Owner's decisions (2026-12-04) and the order of the OpenSpec changes that carry them out. Each item becomes a change in
`openspec/changes/` before anyone implements it; this file is the list of what is decided and not yet written.

## Decided

- Three builds of the same Go program (no CGO): Linux x86_64, Windows 10/11 x64, macOS Apple Silicon. No WSL.
- NVIDIA through CUDA on Linux and Windows; Metal on macOS; Vulkan (AMD, Intel) offered as **experimental**; the CPU only informed
  ("almost everything runs if you have plenty of time; video takes hours").
- Inform before installing, never refuse: the machine's tier and what it can and cannot do come first (`add-machine-tiers`).
- Tiers with humour: **Mierder 🥔 / Potato, Apañao / Decent, Majo / Solid, Bestia / Beast**. The joke is in the tier name and about
  the machine, never the user; the sentence under it is plain.
- Only `dashboard-full` is bundled, already built, served with `--web-dir`. Native by default, Docker as an option.
- Engines built by the project in a separate components release (`build-platform-components`), or built by the user with the same
  scripts (`docs/COMPONENTS.md`, "Build it yourself").
- Unsigned at first. Later: macOS through the Apple Developer Program and notarisation; Windows through SignPath Foundation (free
  for open source, signs as the foundation; Microsoft's Artifact Signing is only for individuals in the USA and Canada).

## AMD and Vulkan without buying a card

- Run `sd` with Vulkan on the NVIDIA cards and on the laptop's integrated GPU (`vulkaninfo --summary`).
- **Community reports**: Vulkan shown as "experimental, help us test it" on the site and in the installer; a GitHub issue template
  "Machine report" asking for `veritmo machine --json`, whether it worked, time and memory; each report turns a row of the capability
  table from `not-measured` to `measured`, naming the machine. A call for AMD testers on r/LocalLLaMA.
- **Lemonade** (AMD's local AI server): it already ships stable-diffusion.cpp on Vulkan, ROCm, CUDA and Metal and whisper.cpp behind an
  OpenAI-compatible API.
  - As a **provider** in Veritmo, an AMD user gets pictures (and dictation) through engines AMD already tested. The capability table
    and the tier must count what a detected provider serves, or that user stays Mierder.
  - Its **apps marketplace** (listed with a pull request) puts Veritmo in front of the AMD users who can test it.
  - Its community (Discord) as another source of testers.
  - To check: whether it serves video (Wan through sd.cpp) or only pictures, and which models.

## Changes, in order

1. `add-machine-capabilities` — archived.
2. `build-platform-components` — built and trialled; pending the owner's dry run on GitHub and the `components-2026.12.1` tag.
3. `add-machine-tiers` and `mark-experimental-tiers` — archived.
4. `port-to-windows-macos` — done and run end to end by the owner on Windows and on the Mac M4 (2026-12-07): `veritmo serve`,
   a picture and a render. Only its docs remain; it is archived after them.
5. `add-setup-wizard` — done and run on the three systems (install and uninstall, 2026-12-07): `veritmo setup`, a page in the browser that opens with the tier (and disk space), then native or
   Docker, binaries or build, what to install, the download, and `dashboard-full` open at the end; `dashboard-full` inside the release.
6. (merged into 5.)
7. Packaging (Windows installer, macOS zip or dmg, Linux tar.gz), SignPath application, the "Machine report" issue template.
8. Site: "What can I do with my machine?", the tiers before the download link, the call for AMD testers.
9. Lemonade as a provider (pictures, dictation) and its marketplace entry.
10. Owner's measurements (8 GB figures on the 12 GB laptop, Vulkan on NVIDIA and the integrated GPU, Metal on the M4, a CPU benchmark
    on the 8 GB Windows machine, disk space per feature) and models that fit in 8 GB.

## Next, in the owner's order (2026-12-08)

1. Finish the public images and the release on GitHub; announce it (LinkedIn, Reddit).
2. `add-proxmox-lxc` (written): unattended install, systemd service, the setup page served by the server at `/setup/`, a Proxmox LXC
   with one command, with or without the NVIDIA card. Implemented by Sonnet.
3. The lip-sync study (`docs/LIPSYNC_STUDY.md`), then the singer music-video mode.

## Priorities (owner, 2026-12-09)

1. The desktop app (`add-desktop-app`, branch `desktop`).
2. `improve-videoclip-shots`: cut the song where it is sung, a cast with reference pictures, continuity, every shot animated to its length.
   This is what matters most.
3. Lip sync (`docs/LIPSYNC_STUDY.md`) and the 8 GB models (`add-8gb-profile`): additions, welcome if they work well.

