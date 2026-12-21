# Releasing

[← Back to the README](../README.md)

A release is a version number (`v0.1.0`) on the public repository, the two images that go with it on GitHub Container Registry
and a GitHub release whose notes are the changelog section of that version. This page is the list of steps; `scripts/` does the
parts that can be scripted.

## Between releases: the changelog

[CHANGELOG.md](../CHANGELOG.md) follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). It is written for a person who
uses the program, grouped by what they can do (music videos and motion graphics, video, images and retouch, music, 3D, editing a
video you have, assistant and providers, dashboard / phone / API, installation and data), with one line per capability, not one
per commit.

**When a change is archived** (`/opsx:archive`), add its line to `## [Unreleased]`, under the group it belongs to, written from
the change's *What changes*. A change with nothing a user could notice (a refactor, tests, documentation of the code) gets no
line. The line goes in the commit that archives the change.

## Making a release

Run these from a clean `main`, in the order given. Version numbers follow [Semantic Versioning](https://semver.org/): while the
major version is 0, a new feature raises the minor number and a fix raises the patch.

1. **Check.** `components.lock` names the components release this version was tested with (see *Components releases* below). The tests of what changed pass (`go test` of the packages touched, with and without `-tags private`), and
   `bash scripts/check-image.sh` passes on the images built from the tree (see *The images* below).
2. **Date the changelog.** In `CHANGELOG.md` turn `## [Unreleased]` into `## [X.Y.Z] - YYYY-MM-DD`, start a new empty
   `## [Unreleased]` above it, and commit (`Changelog de la X.Y.Z`).
   Do the same in `CHANGELOG.es.md` (the Spanish copy; the release notes come from `CHANGELOG.md` only), and carry any change of `docs/CLI.md`
   and of the installer sections of `docs/INSTALL.md` into `docs/CLI.es.md` and `docs/INSTALL.es.md`.
3. **Do not tag `main` with the release name.** The private repository and the public worktree (`../veritmo-public`) are one git
   repository and share one list of tags, and `publish-github.sh` refuses a tag that already exists. The release tag `vX.Y.Z`
   therefore lives only on the public commit (step 5), which is also the one the workflow needs. A binary built from `main`
   says `dev` (`scripts/version.sh` reads the tag it is on or after). To stamp private builds, tag `main` after step 5 with another
   name, for example `git tag -a vX.Y.Z-private -m "Veritmo X.Y.Z (private edition)"`: `version.sh` accepts it, and it is never
   pushed to GitHub.
4. **Sync the public edition.** `bash scripts/sync-public.sh "X.Y.Z"` commits the public tree on `public-release`. Read what it says
   about the README, which the public edition owns.
5. **Publish and tag.** `bash scripts/publish-github.sh --tag vX.Y.Z "Release X.Y.Z"` (first with `--dry-run`). It puts one new commit
   on GitHub and tags it; the push of the tag starts the workflow.
6. **Watch the workflow** `release-images.yml` on GitHub (Actions). It checks that no image holds a model, the source of Stable Fast
   3D or Chrome, builds `veritmo-server` and `veritmo-tools` for `linux/amd64` and pushes them as `X.Y.Z`, `X.Y` and `latest`. If
   the check fails, nothing is pushed: fix it in `main`, delete the tag on GitHub and here (`git tag -d vX.Y.Z` and
   `git push github :refs/tags/vX.Y.Z` from the public worktree), and start again from step 2. The same tag starts
   `release-binaries.yml`, which makes the archives people download (see *The archives people download* below).
7. **Check the GitHub release.** `release-binaries.yml` creates it, with the section of this version of `CHANGELOG.md` as its notes and the three
   archives (Linux, macOS, Windows), their `.sha256` files and `SHA256SUMS` attached; do not create it by hand (`gh release create` would fail:
   it already exists). Open it, read the notes and download the archive of your system to try it (step 9). If the workflow failed, nothing was
   published: fix it in `main`, delete the tag as in step 6 and start again.

8. **First release only:** a package starts private in an organisation: make `veritmo-server` and `veritmo-tools` public in the
   organisation's package settings once.
9. **Try it on a machine that never built them:** follow only the public README (`bash scripts/compose-init.sh`, then
   `docker compose up -d`), and check `GET /api/health`. What got stuck is fixed before the release is announced.
10. **Push the private repository** (`git push origin main public-release github-main --tags`; the release tag goes to Gitea too, on the public commit) and update the site's requirements and its link to the release.
11. **The desktop app is released with it** (see *The desktop app* below): step 5 runs `scripts/release-desktop.sh` by itself once the tag is pushed. If it
    stopped (a merge with conflicts), finish it with `bash scripts/release-desktop.sh X.Y.Z`, and push its branches too (`git push origin desktop public-desktop
    github-desktop --tags`).

## The desktop app

The app lives on its own branch, `desktop`, which is the main branch plus the app (`desktop/` and what the program needs for it). There are two branches in
each place: `main` and `desktop` here and on the Gitea of the house (the private edition), and `main` and `desktop` on GitHub (the public edition of each).
`desktop` is never merged into `main`; `main` is merged into `desktop` at every release, so the app always carries the released program.

Work is always done on `main`. The release of the main branch does the app too: when `publish-github.sh --tag vX.Y.Z` has pushed the tag, it runs
`scripts/release-desktop.sh X.Y.Z` (not with `--no-desktop`). The same by hand, from any branch (the branches `desktop` and `public-desktop` have their own
worktrees, `../veritmo-desktop` and `../veritmo-public-desktop`, made the first time):

```bash
bash scripts/release-desktop.sh --dry-run X.Y.Z   # says what the merge would do and checks what would be published
bash scripts/release-desktop.sh X.Y.Z
```

It merges `main` into `desktop` (and stops if there are conflicts: resolve them in `../veritmo-desktop`, commit there, run it again; the two changelogs are the usual ones, the entry of
the app stays under `[Unreleased]` of `desktop`), makes the public edition of `desktop` on `public-desktop` with the checks of `sync-public.sh`, puts it on the
branch `desktop` of GitHub as one commit and tags it `desktop-vX.Y.Z`. That tag starts `release-desktop.yml`, which builds the installers (Windows, macOS,
Linux) and adds them to the release `vX.Y.Z` that `release-binaries.yml` made. The tag does not start with `v` on purpose: the workflows of the `v*` tags are
in the tree of `desktop` too and must not run again from it.

Then push the house's copy: `git push origin desktop public-desktop github-desktop --tags`.

Between releases, `bash scripts/release-desktop.sh --no-tag X.Y.Z` brings the branch `desktop` of GitHub up to date without a release.

## The archives people download

The program is built for each system and packed with the dashboard so that a person with nothing installed (no Go, no Node, no compiler) downloads one file,
unpacks it and runs `veritmo setup`. `release-binaries.yml` does it when a tag `vX.Y.Z` is pushed, in one job on Linux: it builds the dashboard once
(`scripts/build-dashboard.sh`, with the guard that refuses a checkout with other dashboards or the compression service), downloads the components release that `components.lock` names
(`scripts/fetch-components.sh`: every archive is checked against the SHA-256 and the size of its `components.json`, and that file against the lock) and calls
`scripts/package-release.sh` twice for each system. The Go build is cross-compiled without CGO (the SQLite driver is pure Go) and carries the version of the tag. It leaves:

| Archive | Holds |
|---|---|
| `veritmo-vX.Y.Z-linux-x64.tar.gz`, `-macos-arm64.tar.gz`, `-windows-x64.zip` | **The normal one.** `veritmo`/`veritmo.exe`, `web/dashboard-full/`, `components.lock`, `components/` (the `components.json` of the release and the archives of that system: all its backends), `LICENSE`, `NOTICE`, `THIRD_PARTY.md`, `LEEME.txt` |
| the same with `-build` before the extension | **For building the engines yourself.** The same without `components/`, with `scripts/` (the build scripts, without their tests), `docs/INSTALL.md`, `docs/COMPONENTS.md` and, in `LEEME.txt`, what to install on that system with the official links |

`veritmo setup` finds `components/components.json` next to the executable, checks that it is the manifest `components.lock` names and installs each archive from
`components/` (by the name it has in its address, checking its SHA-256 and size; a file that is missing or does not match is downloaded from its address as
always). The programs of other projects (ffmpeg, Piper, Chrome for Testing, yt-dlp…) are not in the archive: they are downloaded from their own project, checked
against the SHA-256 the manifest pins. The page of setup, when the person chooses to build, shows the checklist of tools with the official links and a *Check again* button.

Each archive has a `.sha256` and the release has a `SHA256SUMS` with all of them. The program is not signed: SmartScreen and Gatekeeper warn the first time
(signing is a later change). **A tag needs a components release in `components.lock`**: the workflow stops, saying so, when it holds none (the normal archive
would have nothing to install). Make the components release first (*Components releases*, below) and record it, then tag. A release asset cannot exceed
2 GiB: the workflow stops if an archive does (the Windows one, with CUDA, is the one to watch). That is why the audio.cpp engines (`audiocpp`, 1.1 GB for CUDA alone) are not
inside the normal archive (`NOT_INSIDE` in `scripts/package-release.sh`): `veritmo setup` downloads them from their address when the person chooses them. With them the Linux and
Windows archives were 3.1 GB; without them, about 1.8 GiB. If another engine grows past the limit, add it to that list (or split the archive) before tagging.

**Try it before tagging.** On GitHub (Actions → *Release binaries* → *Run workflow*) it builds and packs everything with a name that cannot be
mistaken for a release (`v0.0.0-run<N>`), publishes nothing and leaves the artifact `release-archives`; with no release in the lock it makes only the `-build`
archives. The same, in the house, without GitHub: `.gitea/workflows/release-binaries.yml` (Gitea → Actions → *Run workflow*) builds the dashboard from the copy
of `dashboards-labs` in the Gitea (its `public` branch must hold the pinned commit) and leaves the same artifact, besides a draft pre-release of that Gitea (Releases
tab) with the archives attached (only the `-build` ones: the engines are not made in the Gitea), to see how a person would download them (delete it afterwards).
By hand on your machine: `bash scripts/package-release.sh --system windows --arch x64 --web <folder with dashboard-full> --out dist/release`
(the `-build` archive; add `--components <folder>` for the normal one, with the components release that `scripts/fetch-components.sh <tag> <folder> --system … --arch …`
downloads). Go and, for Windows, `zip` are needed; `scripts/test/package_release_test.sh` and `scripts/test/fetch_components_test.sh` test them.

## The dashboard of the release

A release carries one front end, `dashboard-full`, already built so nobody needs Node. `web/DASHBOARD_COMMIT` pins the commit of
`dashboards-labs` it is built from; to adopt a newer dashboard, write the new commit there. The workflow `dashboard-bundle.yml` builds it
with `scripts/build-dashboard.sh` (clone at the pin, `ng build dashboard-full`, `web/dashboard-full/` plus `VERSION`), runs the guard
`scripts/check-bundle.sh` (exactly one dashboard, the pinned commit) and leaves the artifact `web-dashboard-full`, which the packaging of each
release archive adds as its `web/` (`release-binaries.yml` builds it again for the archives, from the same pin). If `dashboards-labs` is private, the repository needs a secret `DASHBOARDS_READ_TOKEN` that can read it.
The server serves `web/dashboard-full/` next to its binary by default.

**Only the public dashboard.** All of `dashboard-full` is public, with every one of its panels (Animation, Video, Music, Guided flow, Dataset, Assistant). What is
not public is the other dashboards of `dashboards-labs`, the compression service and the edition without censorship, and none of them goes in a release.
`web/DASHBOARD_COMMIT` therefore pins a commit of the **public branch** of `dashboards-labs`, never one of its private `main`. `scripts/build-dashboard.sh`
refuses a checkout in which (a) `apps/` holds anything besides `dashboard-full`, or there is `templates/dashboard` or the generator of dashboards (`scripts/new-dashboard.mjs` and its test; `scripts/generate-client.mjs` is the API client's and stays), or (b) a text file outside `node_modules`, `.git` and `dist` names the compression
service (any case), so a pin on the wrong branch stops the build instead of shipping it; `scripts/test/build_dashboard_test.sh` covers it.
The pin must be a commit the workflow can fetch from GitHub: push the public branch of `dashboards-labs` **before** the commit of this repository that records it. The guard `scripts/check-bundle.sh` also looks inside the **built** dashboard for the name of the compression service (any case) and fails the release if it finds it; the panels are not looked for, because they are public.

## Components releases

The engines (`sd`, the music engine, Whisper, demucs, the .NET services) are built once for each system and backend and published in
a release of their own, so a Veritmo release does not rebuild CUDA: it names the components release it was tested with
(`components.lock`). What each archive holds and its licence is in [COMPONENTS.md](COMPONENTS.md).

**When to make one:** when an engine's pinned revision changes, a backend or a system is added, a pinned program of another project
(Piper, Chrome for Testing, Real-ESRGAN, RIFE, yt-dlp, Blender, ffmpeg) is raised, TorchSharp changes version, or a licence changes.
Not for every Veritmo release. The tag is `components-YYYY.MM.N` (`N` counts the releases of that month).

1. **Raise the ffmpeg pin for Windows.** BtbN deletes its old autobuild releases, so the URL of the pinned build stops working after a while and
   `verify-upstream` fails. In every components release, take a current `autobuild-YYYY-MM-DD-HH-MM` of
   [BtbN's FFmpeg-Builds](https://github.com/BtbN/FFmpeg-Builds/releases), the GPL build of the same branch as the one pinned
   (`win64-gpl-9.1`), and put its URL, SHA-256 (from the release's `checksums.sha256`), size and version in `internal/components/components.json`.
   The other pinned programs (Piper, Chrome for Testing, Real-ESRGAN, RIFE, yt-dlp, Blender, ffmpeg for macOS) keep their URLs; raise them only
   when you mean to.
2. **Change the source of the manifest** (`internal/components/components.json`) and, if a backend is new, the capability table
   (`internal/capability/table.json`, then regenerate the table of `INSTALL.md`). `go test ./internal/components ./internal/capability`
   fails when the two disagree, and when a pinned hash no longer matches the one a script pins.
3. **Try it without publishing.** On GitHub (Actions → *Components* → *Run workflow*) with `dry_run` on: it builds everything, runs
   `scripts/check-components.sh` on every archive, writes `components.json`, verifies the pinned programs of other projects against
   their SHA-256 and publishes nothing. By hand it takes `systems` (`linux`, `windows`, `macos`) and `only`: a list of jobs as `component/system/variant`
   (`sd/linux/cuda`) or `services/linux`, so that ONE job that failed is tried again without building the rest (a CUDA build takes about 45 minutes). The Windows jobs can be tried first on the Proxmox runner
   (`.gitea/workflows/components-windows.yml`, by hand). Fix what fails, in `main`.
4. **Tag the public commit.** As for a Veritmo release (see *Making a release*, step 3), the tag goes only on the commit of the public
   worktree: `components-YYYY.MM.N`. The push of the tag starts `components.yml`, which publishes the archives and `components.json` as
   the release of that tag. If the tag is on the same commit as a full dry run that came out green (step 3) and its archives are still alive
   (GitHub keeps them 7 days), nothing is built again: the release job takes the archives of that run, writes `components.json` with the name of
   the tag, checks it and publishes. The summary of the run says which of the two happened. Nothing is published if any job, check or hash fails:
   delete the tag and start again from step 1.
5. **Record it.** `bash scripts/lock-components.sh components-YYYY.MM.N` writes the tag and the SHA-256 of that release's
   `components.json` in `components.lock`; commit it with the Veritmo release that was tested with these components.

The guard refuses an archive with a model, Stable Fast 3D, Chrome for Testing, a missing licence, or an NVIDIA library the CUDA EULA
does not let us distribute; a component whose licence does not allow distributing its binaries is not published and stays a local
build. Unsigned binaries make SmartScreen and Gatekeeper warn: signing is a later change.

## The images

Only two images are published: `ghcr.io/privadosia/veritmo-server` and `ghcr.io/privadosia/veritmo-tools`. The music, 3D and
compression images are built by whoever uses them (`docker compose build …`), because they carry large stacks or software with
terms of its own.

No published image holds a model, however small. `scripts/check-image.sh <image>` lists the image's files (without running it) and
fails, naming the paths, on a file with a model extension (`.gguf`, `.safetensors`, `.ckpt`, `.pt`, `.pth`, `.onnx`, or `.bin` over
10 MB), any file over 200 MB, anything of Stable Fast 3D, and Chrome for Testing unless [IMAGES.md](IMAGES.md) records that its
terms allow it. The workflow runs the same script before it pushes. What each image contains, with its licence, is in
[IMAGES.md](IMAGES.md).

The version of an image and of the program inside it comes from the tag: the workflow passes it as the build argument `VERSION`,
and `veritmo --version` inside the image prints it.
