# Veritmo

**Veritmo — ver el ritmo.** A self-hosted studio that turns a song into typographic motion graphics, and makes videos, images, music and 3D models from a script or a sentence, on your own machine.

[![Two cats dancing the Macarena, a 30-second clip made entirely with Veritmo](docs/media/cats-macarena-shots.jpg)](docs/media/cats-macarena.mp4)

*A 30-second clip made entirely with Veritmo: 15 scenes of one script, [how it was made](docs/OVERVIEW.md#an-example). Made with MiniMax H3, used under a licence from MiniMax. H3 is not licensed in the European Union, the United Kingdom, South Korea or the United States without a licence from MiniMax ([request one](https://platform.minimax.io/h3-license)); the same script runs with Wan 2.2 (Apache-2.0).*

![The Veritmo dashboard: opening a piece and playing it, with the preview, the controls and the timeline](docs/media/hero.gif)

*The dashboard, with example data.*

> **Live examples:** videos, songs, animation and images made with Veritmo on a local machine, with how they were made: [veritmo.xuxo.net](https://veritmo.xuxo.net/) (es/en).

## What it does

- **Music videos from a song.** Animated typography and characters that follow the words and the beat of a song you have or that it writes. See the music videos on the [examples site](https://veritmo.xuxo.net/).
- **Video from a script.** Each scene is narrated, drawn, animated (Wan, AnimateDiff, MiniMax-H3, LTX-2.3) and joined into one video; or start from a picture or a clip of your own, retouch a picture by an instruction, and edit a video you already have.
- **Music.** Songs from a style and lyrics (ACE-Step, and optionally HeartMuLa and DiffRhythm2), with a studio to repaint, separate, mix and take lyrics, tempo and key from a song you have.
- **3D scenes and models.** Scenes made in Blender from a description, a library of 3D models, and a 3D model from one picture (TripoSR, and Stable Fast 3D under its own licence).

Everything runs on your machine, with your models and your GPU: nothing leaves it unless you choose a remote provider. [More, end to end: docs/OVERVIEW.md](docs/OVERVIEW.md).

**Requirements.** Linux x86_64, Windows 10/11 x64 or macOS on Apple Silicon, with 32 GB of RAM for the full set (the server caps its own memory so a render cannot starve the machine); an NVIDIA card (CUDA) on Linux and Windows, Metal on the Mac. Without a card the editor, the import and the lyrics still work, and everything else runs slowly on the CPU. Which engines run with 8, 12, 16 and 24 GB of video memory: [the table](docs/INSTALL.md#what-runs-with-how-much-video-memory). What has been run on each system, and what each one lacks: [Windows and macOS](docs/INSTALL.md#other-platforms-windows-and-macos). Intel Macs are not supported.

## Ways to install it

Four ways, from the easiest to the most hands-on. All of them look at your machine first and tell you what it can run (the [tiers of machine](docs/INSTALL.md#what-runs-with-how-much-video-memory)); none installs anything until you say yes.

[![The setup page of Veritmo: your machine, how to install it, what to install and where, and the Install button](docs/media/install.gif)](docs/INSTALL.md)

*`veritmo setup`: it tells you what your machine is, asks how (native or Docker, ready-made programs or building them), lets you pick the folder, the device and the features (the essentials come ticked, the rest is optional) and shows the size and time before you press Install.*

| Way | Good for | In short | Guide |
|---|---|---|---|
| **The setup page** (`veritmo setup`) | Most people: Windows, macOS on Apple Silicon and Linux | Take the archive of your system from the [releases page](https://github.com/privadosIA/veritmo/releases), unpack it and run `./veritmo setup`. A page opens in your browser and installs what you choose, checking every download. It can be managed from there afterwards (add features, tests of speed, uninstall). With no screen: `veritmo setup --unattended`. | [INSTALL.md](docs/INSTALL.md) |
| **A Proxmox container** | A home server with Proxmox, one NVIDIA card shared with other guests | On the host, as root: `bash veritmo-lxc.sh`. It looks at the machine, tells you what it found, asks, and makes a light LXC with the models and what is generated in folders of the host. At the end it prints the link to open Veritmo, with its token. | [PROXMOX.md](docs/PROXMOX.md) |
| **Docker Compose** | Linux with Docker and an NVIDIA card; everything in one file | `bash scripts/compose-init.sh`, then `docker compose --profile install run --rm installer` (once) and `docker compose up -d`: the server, its database, Prometheus and Grafana. | [COMPOSE.md](docs/COMPOSE.md) |
| **From the source, by hand** | Linux, or whoever wants to see every piece | `bash scripts/install.sh --check`, then `bash scripts/install.sh`: it installs what is missing, asking about each piece. It is also how to build the engines yourself. | [INSTALL.md](docs/INSTALL.md#the-installer) |

**On a Mac with Apple Silicon** (macOS 14 or later), one line in Terminal takes the last release and opens its setup ([more](docs/INSTALL.md#on-a-mac-in-one-line)):

```bash
curl -fsSL https://raw.githubusercontent.com/privadosIA/veritmo/main/scripts/install-macos.sh | sh
```

The Compose stack uses the published images (`ghcr.io/privadosia/veritmo-server` and `veritmo-tools`; nothing in them is a model, and [docs/IMAGES.md](docs/IMAGES.md) lists what they hold, with each licence). It leaves out the dashboard, a separate project ([dashboards-labs](https://github.com/privadosIA/dashboards-labs)) that connects from outside ([how](docs/COMPOSE.md#the-dashboard-connects-from-outside)), and a container for the .NET services (the song recognition and the vision of the video-edit tools): the server runs those itself from the installation folder, and where it has none the tasks that need them are reported unavailable, with their reason.

New here? **[docs/TUTORIAL.md](docs/TUTORIAL.md)** explains the concepts, the same things from the terminal and a complete worked example ([also in Spanish](docs/TUTORIAL.es.md)).

## What can your machine do?

Veritmo gives your machine a tier before it installs anything, so you know what to expect. The tier names are a joke about the machine, never about you; what works and what does not is said plainly. Nobody is refused at any tier: a smaller machine runs less, or runs it slowly.

<!-- machine-tiers:begin -->
| Tier | Name | Reached when these run | A machine that gets there, for example |
|---|---|---|---|
| 1 | Potato 🥔 (Mierder) | Motion graphics, music videos and song lyrics: they run on anything | any machine, with a card or without one |
| 2 | Decent (Apañao) | Pictures: Stable Diffusion 1.5; Video: Wan 2.2 5B (Q4) | a card with 8 GB of video memory |
| 3 | Solid (Majo) | Everything of tier 2, and Pictures: SDXL, Juggernaut XL, Pony; Video: Wan 2.2 A14B (Q4); Music: ACE-Step 1.5 | a card with 12 GB of video memory and 21 GB of RAM |
| 4 | Beast (Bestia) | Everything of tier 3, and Pictures: Krea 2 Turbo (Q4); Video: LTX 2.3 (Q4, with sound) | a card with 16 GB of video memory and 24 GB of RAM |
<!-- machine-tiers:end -->

`veritmo machine` tells you which tier yours is and, feature by feature, what fits (the table is in [docs/INSTALL.md](docs/INSTALL.md#what-runs-with-how-much-video-memory)).

**AMD or Intel card?** Vulkan is experimental: no card has run it yet for these engines, so tiers 1 and 2 are the safe ground and the rest is a bet. Try it and [send a machine report](https://github.com/privadosIA/veritmo/issues/new?template=machine-report.yml): `veritmo machine --json`, or the report the setup benchmark exports. It holds no paths, user name or machine name, and you decide what to share.

## Documentation

| Topic | Document |
|---|---|
| What it is and does, end to end, with a worked example | [docs/OVERVIEW.md](docs/OVERVIEW.md) |
| Install it on a machine (requirements, what runs with how much video memory, the installer, per-distribution commands, troubleshooting) | [docs/INSTALL.md](docs/INSTALL.md) ([guía del instalador en español](docs/INSTALL.es.md)) |
| Run it in a Proxmox container, light, with the models and what is generated in folders of the host | [docs/PROXMOX.md](docs/PROXMOX.md) ([español](docs/PROXMOX.es.md)) |
| Concepts, the terminal and a complete worked example | [docs/TUTORIAL.md](docs/TUTORIAL.md) ([español](docs/TUTORIAL.es.md)) |
| The command line: usage, flags, using both GPUs | [docs/CLI.md](docs/CLI.md) ([español](docs/CLI.es.md)) |
| The published images (what is in them, with each licence), the Compose stack | [docs/IMAGES.md](docs/IMAGES.md), [docs/COMPOSE.md](docs/COMPOSE.md) |
| The ten repositories of the family and their licences; what changed in each version | [docs/REPOSITORIES.md](docs/REPOSITORIES.md), [CHANGELOG.md](CHANGELOG.md) ([español](CHANGELOG.es.md)) |
| The `scenes.yaml` reference: scenes, animation, own pictures and clips, motion graphics and overlays, model sets, images and music modes | [docs/SCENES_YAML.md](docs/SCENES_YAML.md) |
| The management server and dashboard: API, models, voices, LoRAs, remote use, Settings (the Ollama address, providers and API keys, which provider runs each task) | [docs/SERVER.md](docs/SERVER.md) |
| The HTTP API reference (including settings, providers, routing and describe) | [docs/http-api.md](docs/http-api.md) |
| The prompt assistant, describing a picture or a clip, and other model providers (local Ollama by default) | [docs/ASSISTANT.md](docs/ASSISTANT.md) |
| Importing datasets (scenes, animated graphics and songs, with worked examples), exporting, and background music | [docs/IMPORT.md](docs/IMPORT.md) |
| Images mode | [docs/IMAGE_MODE.md](docs/IMAGE_MODE.md) |
| Editing a video you already have: scale, frame rate, reframe, remove background, depth, extend, motion control and the library of motions | [docs/VIDEO_EDIT.md](docs/VIDEO_EDIT.md) |
| Music mode, including the optional HeartMuLa generator | [docs/MUSIC_MODE.md](docs/MUSIC_MODE.md) |
| HyperFrames: 210 blocks and 238 components kept whole (local libraries, checks, thumbnails, edit and preview, render to a clip, layers over a verse, the script writer uses them) | [docs/HYPERFRAMES.md](docs/HYPERFRAMES.md) |
| The `--json` event stream | [docs/events.md](docs/events.md) |
| Building, testing, the OpenSpec workflow, and working on a dashboard against the contract | [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md#working-on-a-dashboard-against-the-contract) |

## Related repositories

Depends on `heartmula`, `diffrhythm2` and `lion-clap` (the music services it starts) and, through them, on `musicgen-core`; `triposr` and `stable-fast-3d` are the .NET ports of the 3D model makers (the `model3d` container stays as the fallback). Used by `dashboards-labs` (its API contract).

| Repository | What it is | Licence |
|---|---|---|
| [`veritmo`](https://github.com/privadosIA/veritmo) | The server: the HTTP API and its contract, the pipelines (video, images, music, 3D), the run history and the services it starts. | Apache-2.0 |
| [`dashboards-labs`](https://github.com/privadosIA/dashboards-labs) | The dashboards (Angular) that talk to the server through its OpenAPI contract. | Apache-2.0 |
| [`forms-lib`](https://github.com/privadosIA/forms-lib) | `@core/dynamic-forms`, the Angular library that draws forms and tables from JSON. | Apache-2.0 |
| [`heartmula`](https://github.com/privadosIA/heartmula) | C# (.NET 10 + TorchSharp) port of [heartlib](https://github.com/HeartMuLa/heartlib): the HeartMuLa song generator, run by the server as a service. | Apache-2.0 |
| [`DiffRhythm2`](https://github.com/privadosIA/DiffRhythm2) | C# port of [DiffRhythm2](https://github.com/ASLP-lab/DiffRhythm2): a diffusion model that writes a whole song. | Apache-2.0 |
| [`lion-clap`](https://github.com/privadosIA/lion-clap) | C# port of [LAION-CLAP](https://github.com/LAION-AI/CLAP): audio and text embeddings, used to recognise songs. | Apache-2.0 |
| [`musicgen-core`](https://github.com/privadosIA/musicgen-core) | The TorchSharp building blocks shared by the five ports. | Apache-2.0 |
| [`musetalk`](https://github.com/privadosIA/musetalk) | C# (.NET 10 + ONNX Runtime) port of [MuseTalk 1.5](https://github.com/TMElyralab/MuseTalk): lip re-sync of a clip with a voice track, run by the server. | Apache-2.0 (MuseTalk is MIT) |
| [`triposr`](https://github.com/privadosIA/triposr) | C# port of [TripoSR](https://github.com/VAST-AI-Research/TripoSR): one picture in, one 3D model (`.glb`) out. | Apache-2.0 |
| [`stable-fast-3d`](https://github.com/privadosIA/stable-fast-3d) | C# port of [Stable Fast 3D](https://github.com/Stability-AI/stable-fast-3d): one picture in, one textured 3D model (`.glb`) out. | **Stability AI Community License — not Apache-2.0**: free for research and non-commercial use and under US$1M of yearly revenue (register with Stability AI), a commercial licence above |

The links are to the public copies of these repositories. The third-party tools, models and libraries they build on, with their licenses, are listed in [THIRD_PARTY.md](THIRD_PARTY.md).

## License

Released under the [Apache License 2.0](LICENSE). Third-party models and voices keep their own licenses (see the model catalog notes in [docs/SERVER.md](docs/SERVER.md#models-voices-and-loras)). The full list of tools and models with their licenses, and which are non-commercial, is in [THIRD_PARTY.md](THIRD_PARTY.md).

## Maintenance

Maintained by one person in their free time: issues and pull requests are welcome, with no promised response time. See [CONTRIBUTING.md](CONTRIBUTING.md) and, for vulnerabilities, [SECURITY.md](SECURITY.md).
