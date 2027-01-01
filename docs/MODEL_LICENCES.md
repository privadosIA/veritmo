# Model licences

What the licences of the models Veritmo can use say where it matters for how Veritmo is run, read from their sources (not from a summary). This page is
information, not legal advice; the text of each licence is the authority. An entry whose licence has conditions is never preselected and, where it is
installed through Veritmo, is shown to the person with the terms first (`licence` of the catalog entry).

## Ideogram 4.6 dev (Ideogram Non-Commercial Model Agreement, last updated 2026-12-09)

Text: <https://github.com/ideogram-oss/ideogram4.6/blob/main/model_licenses/LICENSE-IDEOGRAM-4-6-NON-COMMERCIAL> (the copy on Hugging Face is behind the
gate). The weights are gated on Hugging Face (`ideogram-ai/Ideogram-4.6-dev`, accept on the site); the quantised GGUF files of the stable-diffusion.cpp
maintainer (`leejet/Ideogram-4.6-dev-GGUF`) are not gated but say that they follow this licence.

| Point | What it says | For Veritmo |
|---|---|---|
| Non-commercial (2a) | Personal research, testing, hobby, private entertainment; a for-profit entity only in a non-production environment; charities. | A person's own use. |
| Small business (2b) | Commercial use of the model **and of its outputs** while the annual revenue of you and your affiliates is under US$1M; the same test for an employer or a client you run it for. After crossing it, 60 days, then it stops. | Whoever uses the outputs commercially answers for their own revenue. |
| Model Service (1i, 2c) | Offering the model's functionality to third parties **through an API, SDK, endpoint or other programmatic means**, as a hosting/inference service or on a white-label basis is not allowed under 2b without a written agreement. It is **not** a Model Service when end users use it through the product's own UI and receive neither a copy nor programmatic access. | A Veritmo run by the owner for the owner is fine. Opening Veritmo's HTTP API (which can draw with the model) to other people would be programmatic access: do not, and do not ship the model in an image. When Ideogram is installed and the server answers to other hosts (`--allowed-host`) the environment report (`notices`) says so in one line. The hosted sites behind a login that people use through the UI are the grey case; the answer is the definition's last sentence. |
| Distribution (1a, 3) | Sharing the model with a third party, including as a hosted service, needs the same terms, a copy of the agreement and a Notice file. | Veritmo does not carry the weights: each person downloads them with their own acceptance. |
| Use restrictions (4) | Not for military or surveillance purposes; **not for biometric processing**; not infringing rights of publicity; no CSAM or non-consensual intimate images; no high-risk automated decisions; AI-disclosure where the law asks; do not remove watermarks. Incorporates Ideogram's Usage Policy. | See the two points below. |
| Usage Policy | Restricts, among other things, pornographic or lewd content and "uploading images of individuals to the Services without their consent". | Ideogram must stay out of the adult styles (`nsfw`/`adult`), and a cast built from real people's photos needs their consent. |
| Outputs (7) | Ideogram claims no rights on outputs; they may not be used to train, fine-tune or distil a model or product competitive with Ideogram's. | Do not feed its pictures to Veritmo's dataset or training features. |
| Indemnity (8) | The user indemnifies Ideogram for claims from their use. | The person accepts it; the server never accepts for anyone. |

Open question: the clause on **biometric processing**. Putting a person's face into a picture as a reference (the cast's Retouch) generates;
it does not identify anyone, but the licence does not define the term. It is read here as identification or categorisation of people.

## Qwen3-VL-8B-Instruct (text encoder of Ideogram)

Apache-2.0 (the GGUF files of `unsloth/Qwen3-VL-8B-Instruct-GGUF` are not gated and say Apache-2.0). No conditions to accept.

## FLUX.2 VAE (`flux2_ae.safetensors`)

The VAE of the FLUX.2 family. Veritmo already installs it for the Flux.2 Klein models (`Comfy-Org/flux2-dev`, `flux2-vae.safetensors`, under the FLUX.2 [dev]
non-commercial licence of Black Forest Labs). The 4.6 repository of Ideogram carries its own copy (`vae/diffusion_pytorch_model.safetensors`, behind the same
gate and the Ideogram agreement). Either is non-commercial in the same way as the model it goes with; the Apache-2.0 `FLUX.2-klein-4B` repository has a
(half-precision) copy of the autoencoder too, which has not been checked as identical.

## MiniMax H3 and its Anime2Realism LoRA

Under the MiniMax H3 Community License (2 August 2026). Text: <https://huggingface.co/MiniMaxAI/MiniMax-H3/blob/main/LICENSE> (read in full on 2026-12-11, with its Acceptable Use Policy, Exhibit A). The LoRA
`LiseTY/Minimax-H3-ref2v_Anime_2_Realism` (310 MB, not gated) declares the same licence: a Model Derivative, which follows it.

| Point | What it says | For Veritmo |
|---|---|---|
| Territory (I.3, I.5, II, V.4) | The grant is only for the "Applicable Territory": **worldwide, excluding the European Union, the United Kingdom, the Republic of Korea and the United States of America**. Using, reproducing, modifying, distributing or displaying the works **or their outputs** outside it is not authorised. | Said wherever H3 appears; Veritmo does not guess where anybody is: the person accepts. |
| Asking for a licence (II) | "Should any person in such Excluded Territories be interested in deploying our models, you are welcome to contact us about obtaining a license", granted on robust controls and guardrails. | The docs and the acceptance text say that people there can ask MiniMax, with its form: <https://platform.minimax.io/h3-license>. |
| Commercial terms (IV) | Over US$20M of yearly revenue, a separate written authorization (api@minimax.io); "MiniMax H3" shown on the interface of a commercial product that uses it. | In the summary of the acceptance. |
| Flow-down (V.2) | Before giving anybody access to the works or to a product or service incorporating them, you must bind each recipient or user to enforceable terms **at least as protective** as section V and Exhibit A, and notify them that those restrictions apply. | The acceptance is that step: it shows the licence, its Acceptable Use Policy and the territory sentence together, and records the version (`2026-08-02`). |
| Safeguards (V.5) | Whoever offers a product that lets third parties generate outputs must keep reasonable safeguards against violations, must not weaken them, and must have a reachable way to report suspected violations, acting on good-faith reports. | Reports go through the **Report misuse** issue template and the "Reporting misuse" section of [SECURITY.md](../SECURITY.md); Veritmo adds no way around its own checks. |
| No training (V.3, III) | The works and their outputs may not be used to improve another AI model (except H3 and its derivatives). | Do not feed H3 clips to the datasets or the training features. |
| Acceptable Use Policy (Exhibit A) | Among others: unlawful or rights-infringing use; harming oneself or others; exploiting minors; false information or fake engagement; impersonation without consent; publishing machine-generated content in a public environment without saying so; high-risk automated decisions; military use; circumventing safeguards. | Linked from the acceptance. |
| Outputs (VI.4) | MiniMax claims no rights over the outputs. | – |

What Veritmo does with it: installing an H3 model (the setup page, `veritmo setup --unattended --accept-licence minimax-h3-community`, the Models screen,
`POST /api/downloads` with `accept_licence`) needs the explicit acceptance, recorded on the server with the version of the text and the client's label; H3 is
never preselected by the setup, "all" leaves it out, the generation options and the *extend* tool offer it only when it is installed **and** accepted (else
Wan or LTX, and the option says why), a project with `defaults.animate.engine: minimax-h3` is refused at launch without the acceptance, and no tier of the
README depends on it.

MiniMax gave the author of Veritmo a licence for their own use (2026-12-09); it does not cover the people who install Veritmo.

**Marks (a commitment made to MiniMax: keep any mark H3 writes). Checked on 2026-12-11:** H3 and the `sd` path that runs it (master-948, `7867f6d`)
write **no watermark and no provenance mark** of MiniMax's: the stable-diffusion.cpp sources have no watermark or provenance code, and the frames of the H3
clips I looked at show none. What `sd` does write into the raw clip is its own generation parameters (prompt, seed, steps, model and LoRA file names) as the container's
`comment` tag, which is not MiniMax's mark and which the video tools (they re-encode) and the final video do not carry. The licence only *encourages*
(III.3) a "Powered by MiniMax H3" notice and an AI-generation identifier on the files, and *requires* (IV.2) showing "MiniMax H3" on the interface of a
commercial product that uses it: a person who builds such a product on Veritmo's outputs does that themselves. So there is nothing for the joins and exports to
keep today; if a later H3 or `sd` writes a mark, `docs/MODEL_LICENCES.md` and the video tools get a test then.

## H3 outputs shown

MiniMax granted the author of Veritmo the use of H3 and its outputs on 2026-12-09 (the grant does not say it reaches what was made before). So every H3 clip or picture that a
public document shows is rendered after that date from the same `scenes.yaml` and credited ("Made with MiniMax H3, used under a licence from MiniMax", and
"Hecho con MiniMax H3, con licencia de MiniMax" in Spanish) within five lines of where it is embedded. `scripts/check-docs.sh` finds those files in this table and fails
when a document embeds or links one without the credit; with `CHECK_H3_RENDERS=1` (which `publish-github.sh` sets before it publishes) it also fails when a file's render
date is before 2026-12-09. The examples site is not listed: its owner redoes it.
The skating clip (`docs/media/chicas-patines.mp4`) is only in the private README and is never exported: it is not listed.

| File | Where it is shown | Rendered on |
|---|---|---|
| `cats-macarena.mp4` | public README | 2026-12-11 |
| `cats-macarena-shots.jpg` | public README | 2026-12-11 |

## Every model of the catalog

Read again from the licence texts on 2026-12-11 (the model cards where there is no text of their own). One row per entry of `internal/server/catalog.json`;
a test fails if an entry has no row here. "Accepts" says whether Veritmo makes the person accept the licence before the download (`licence.id`), or only
shows its summary. Territory: only the MiniMax H3 licence (above) excludes places; FLUX.1 [dev], LTX-2 and Krea 2 only bind you to export and sanctions
law (no use from comprehensively sanctioned places or by listed parties; FLUX also bars hiding your location). Where a licence says "pass these terms on",
what Veritmo does is show them with the entry and link the text; none of these licences asks Veritmo to report misuse (only H3's does, see above).

### Images

| Entry | Licence | Commercial use | What it asks that matters here | Accepts |
|---|---|---|---|---|
| `sd-1-5` | [CreativeML OpenRAIL-M](https://huggingface.co/spaces/CompVis/stable-diffusion-license/raw/main/license.txt) (22 Aug 2022; the file is a mirror of RunwayML's) | yes, no cap | Attachment A lists prohibited uses (minors, defamation, false information that harms, personal data, medical advice, discrimination…) and must be passed on to users; outputs are yours but may not contravene it | summary |
| `lora-lcm-sd15` | author's card: openrail++, derived from SD 1.5 | yes | SD 1.5's Attachment A also applies | summary |
| `sdxl-base-1-0` | [CreativeML OpenRAIL++-M](https://huggingface.co/stabilityai/stable-diffusion-xl-base-1.0/raw/main/LICENSE.md) (26 Jul 2023) | yes, no cap | The same Attachment A; hosting as a service is allowed if the restrictions are passed on | summary |
| `lora-lcm-sdxl` | author's card: openrail++ | yes | SDXL's restrictions apply | summary |
| `sdxl-juggernaut-xl-v9` | OpenRAIL-M plus a paragraph of the [model card](https://huggingface.co/RunDiffusion/Juggernaut-XL-v9) (no licence file) | yes, **except behind a paid API service** | "May not be deployed behind paid API services without explicit licensing" (juggernaut@rundiffusion.com); selling your images is not restricted | summary |
| `sdxl-pony-diffusion-v6` | [Fair AI Public License 1.0-SD](https://freedevproject.org/faipl-1.0-sd/), modified | selling images yes; **monetised inference no** | Not for websites or applications with any monetisation (paid inference, faster tiers), derivatives and merges included; commercial inference needs the author's permission (contact@purplesmart.ai); the licence text must go with every copy; prohibited-uses list. The Hugging Face copy is an unofficial mirror whose metadata says another licence | summary |
| `krea2-turbo-q4` | [Krea 2 Community License v.1](https://krea.ai/krea-2-licensing) (22 Jun 2026) + [use policy](https://www.krea.ai/krea-2-use-policy) | only under **US$1M** company-wide yearly revenue; above that an enterprise licence | Whoever deploys it must filter prohibited content (4.2); the policy applies to outputs (no CSAM or non-consensual deepfakes, no impersonation, no removing provenance); say it is AI-generated where the law requires; Krea may end the licence on 30 days' notice; you indemnify Krea. The original repository asks for a click-through, this third-party copy does not, but the licence binds you when you download it | **explicit** (`krea2-community`). Not used for pictures labelled for adults (see below) |
| `image-edit-flux-kontext-q4` | [FLUX.1 \[dev\] Non-Commercial v1.1.1](https://huggingface.co/QuantStack/FLUX.1-Kontext-dev-GGUF/raw/main/LICENSE.md) | **no** for the model; its outputs may be used commercially (2d), but 4(a) also says no commercial use of data it produces: if in doubt ask Black Forest Labs | Not from sanctioned jurisdictions nor hiding your location; do not use outputs to train a competing model; review or filter outputs; the licence text and attribution go with any copy. Same click-through caveat as Krea 2 | **explicit** (`flux-dev-non-commercial`) |
| `image-edit-qwen-image-edit-q4` | [Apache-2.0](https://www.apache.org/licenses/LICENSE-2.0.txt) | yes | Keep the licence and notices when redistributing | none |
| `image-edit-ideogram-4-6-q4`, `image-edit-ideogram-4-6-q8` | Ideogram Non-Commercial Model Agreement (above) | no, or under US$1M | See the Ideogram section | **explicit** (`ideogram-non-commercial`) |

Krea 2 and adult content. The Acceptable Use Policy (use 7) bars "obscene" content "under applicable law", and 4.2 makes whoever deploys the model filter
"prohibited, harmful, or unlawful content" (child sexual abuse material, non-consensual intimate images, impersonation...). It does not list consensual adult
content, but "obscene" depends on the place and Veritmo does not know where anybody is, so, as a rule (2026-12-11), a picture or video labelled for
adults is never made with Krea 2 (`no_adult` in its catalog entry, like Ideogram 4.6): the next model of the style takes its place, and asking for it by name is
refused. Without the acceptance of its licence, Krea 2 is not chosen for anybody (the Beast tier uses the next picture model and the options say why), and
FLUX.1 Kontext is not either (the Retouch uses Qwen-Image-Edit).

### Video

| Entry | Licence | Commercial use | What it asks that matters here | Accepts |
|---|---|---|---|---|
| `video-wan-2-2-ti2v-5b-q4`, `video-wan-2-2-ti2v-5b-q8`, `video-wan-2-2-i2v-a14b-q4`, `video-wan-vace-1-3b-motion-control`, `video-wan-vace-fun-14b-motion-control` | [Apache-2.0](https://raw.githubusercontent.com/Wan-Video/Wan2.2/main/LICENSE.txt) (the umt5 encoder and the VAEs too) | yes, no cap | No rights claimed on outputs; the model card says you are accountable for what you share (no unlawful or harmful content). The GGUF files are third-party conversions under the same licence | none |
| `video-ltx-2-3-distilled-q4` | [LTX-2 Community License, 5 Jan 2026](https://github.com/Lightricks/LTX-2/blob/main/LICENSE-2) | free under **US$10M** yearly revenue (affiliates added); above it a paid licence, with double damages if you do not take one | Attachment A binds outputs and must be passed on to users: say it is machine-generated where it is published (item 5), no deepfakes without consent (7), no training other models with it for commercial use (18), no circumventing its safety features (19), no product that competes with Lightricks (20); no use from sanctioned places (7); Lightricks may restrict use remotely; the licence ends if you sue Lightricks | summary |
| gemma-3-12b text encoder (file of the entry above) | [Gemma Terms of Use, 1 Apr 2026](https://gemma.ai/resources/terms/) + [Prohibited Use Policy](https://gemma.ai/resources/prohibited-use/) | yes, no cap | The policy (no sexually explicit content, no circumventing safety filters, no passing generated content off as human-made) must reach users as an enforceable term, and they must be told; Google may restrict use remotely | summary |
| `video-animatediff-sd15-v3` | Apache-2.0 (motion module; the file is a third-party conversion with no licence of its own) + SD 1.5 | yes | The SD 1.5 restrictions apply to the base it runs on | summary |
| `video-minimax-h3-ref2va-q4`, `video-minimax-h3-fl2va-q4`, `video-minimax-h3-anime2realism-lora` | MiniMax H3 Community License (section above) | yes under US$20M, showing "MiniMax H3" | Territory, flow-down, no training on outputs, abuse channel | **explicit** (`minimax-h3-community`) |

### Music

| Entry | Licence | Commercial use | What it asks that matters here | Accepts |
|---|---|---|---|---|
| `music-acestep-1-7b-turbo`, `music-acestep-0-6b-turbo`, `music-acestep-4b-turbo`, `music-acestep-8gb`, `music-acestep-6gb`, `music-acestep-xl-turbo`, `music-acestep-sft`, `music-acestep-base` | [MIT](https://huggingface.co/Serveurperso/ACE-Step-1.5-GGUF) (conversions of [ACE-Step 1.5](https://huggingface.co/ACE-Music/Ace-Step1.5)) | yes, no cap | Nothing binding; the authors ask you to check originality, say an AI was involved and get permission when adapting protected styles | none |
| `music-heartmula-3b` | [Apache-2.0](https://huggingface.co/HeartMuLa/HeartMuLa-oss-3B) (card metadata; no separate text read) | yes | Keep the licence and notices | none |
| `music-diffrhythm2` | [Apache-2.0](https://huggingface.co/ASLP-lab/DiffRhythm2) for the model, but it depends on the [MuQ weights, CC BY-NC 4.0](https://github.com/tencent-ailab/MuQ) | **no** (the MuQ weights are non-commercial) | Credit MuQ; the README asks you to verify originality and disclose AI involvement; the song-recognition feature uses the same weights | summary |
| `music-ace-music-flash-q8`, `music-ace-music-flash-q4` | [ACE Music v1 Flash Community License Agreement](https://huggingface.co/ACE-Music/ACE-Music-V1-Flash/blob/main/LICENSE) (TimeDomain, Inc.; its Acceptable Use Policy revised 2026-12-08; the code of the repository is Apache-2.0, the weights are under this text) | yes under **US$500,000** of yearly revenue of you and your affiliates (above it: tell ACE Music within 30 days, a written licence after 90 days); a **music generation service** for others (an API, or a site or app built mainly to make music from what people give it) needs a written licence whatever the revenue (4.3); music made inside a product whose main purpose is something else, or finished work delivered to a client, does not | Show the text "ACE Music" linked to <https://acemusic.ai> in a product others use (3); bind whoever uses it to terms at least as protective (5.2); do not train or distil another model with the model or its outputs (5.3); the policy bars imitating a real singer or artist without consent and passing an output off as theirs, minors, hatred and harassment, election and health deception, unlawful personal data, weapons and military use; keep reasonable safeguards and a way to report abuse if you host it for others (5.4) | **explicit** (`ace-music-v1-flash-community`). The environment report warns when it is installed and the server answers to other hosts (`--allowed-host`), which is what a hosted service is |
| `music-yue2-3b-q8` | [CC BY-NC 4.0](https://creativecommons.org/licenses/by-nc/4.0/) for the YuE2 weights (the card of the audio.cpp conversion follows the original) | **no** (non-commercial only). The authors give individual creators a separate permission to sell their own songs: ask them, Veritmo does not grant it | Attribution; no commercial use of the songs; the catalog marks it non-commercial | **explicit** (`yue2-cc-by-nc`) |
| `music-stable-audio-3-small-music`, `music-stable-audio-3-small-sfx`, `music-stable-audio-3-medium` | [Stability AI Community License](https://stability.ai/community-license-agreement) (the same text as Stable Fast 3D, below) | yes under **US$1M** of yearly revenue after registering with Stability AI; above it, a licence from Stability AI | Show "Powered by Stability AI"; outputs under their [use policy](https://stability.ai/use-policy); do not train foundation models with them; the text encoder (Gemma) has its own terms | **explicit** (`stability-community`) |
| `music-adapter-chinese-new-year` | OpenRAIL-M + the [card](https://huggingface.co/ACE-Music/ACE-Step-v1.5-chinese-new-year-LoRA): "intended solely for research and academic exchange use, and commercial use is prohibited" | **no** | OpenRAIL-M's Attachment A must be passed on; it imitates the vocal style of a real, unnamed singer, and the authors take it down on request | summary |
| `transcription-whisper-large-v3-turbo` | [MIT](https://huggingface.co/ggerganov/whisper.cpp) | yes | Advisory: do not transcribe people without their consent | none |

### Voices (Piper)

The catalog pins the voices to revision `e7229f7d` of `rhasspy/piper-voices` (2 Nov 2026). On 9 and 17 Nov 2026 the repository replaced the weights of several
voices (amy, davefx, sharvard, ald) with retrained ones that need Piper 1.5 or newer; Veritmo pins Piper 2023.11.14-2, which fails on them
(`"aɪ" is not a single codepoint`). Moving to a newer Piper and the new weights is a separate decision.

| Entry | Licence | Commercial use | What it asks that matters here | Accepts |
|---|---|---|---|---|
| `voice-en-us-ljspeech-medium` | public domain ([LJ Speech](https://keithito.com/LJ-Speech-Dataset/), read from public-domain LibriVox books; the model card says "License: public domain") | yes | Nothing. It is the default English voice; Spanish defaults to the CC0 one (`voice-es-es-davefx-medium`) | none |
| `voice-en-us-lessac-medium` (optional, with its notice) | [Blizzard 2013 research licence](https://www.cstr.ed.ac.uk/projects/blizzard/2013/lessac_blizzard2013/license.html) | **no**: "for non-commercial use only", it excludes voice-synthesis products | Personal and research use only. It is no longer the default voice: the English one is LJSpeech (below) | summary |
| `voice-en-us-amy-medium` | the recordings' source and licence were not found; the current weights start from Hi-Fi TTS (CC BY 4.0), earlier ones from Lessac | not confirmed | — | summary |
| `voice-es-es-davefx-medium` | [CC0](https://github.com/OHF-Voice/voice-datasets) | yes | Nothing (citing the repository is a request) | none |
| `voice-es-mx-claude-high` | Apache-2.0 (the model card; origin: a Hugging Face space) | yes | Keep the notices; origin not verified | summary |
| `voice-es-ar-daniela-high` | data [CC BY-SA 4.0](https://www.openslr.org/61/) (Google, OpenSLR SLR61) | not confirmed: the model is fine-tuned from the Lessac voice | Credit Google, say it was modified, share alike if you redistribute the model | summary |
| `voice-es-mx-ald-medium` | [Unlicense](https://unlicense.org/) | yes | Nothing | none |
| `voice-es-es-carlfm-x-low` | public domain (the dataset owner's statement; the origin of the audio is not documented) | yes | Nothing | none |
| `voice-es-es-sharvard-medium` | [CC BY 3.0](https://creativecommons.org/licenses/by/3.0/) | yes | Credit: Aubanel, García Lecumberri and Cooke (2014), Sharvard_IJA, LISTA Consortium, doi 10.7488/ds/75, and say the model is derived from it | summary |

### Video-edit tools

| Entry | Licence | Commercial use | What it asks that matters here | Accepts |
|---|---|---|---|---|
| `vision-video-edit` (**`u2net_human_seg` is a component to replace**) | Depth Anything V2 **Small**: [Apache-2.0](https://huggingface.co/depth-anything/Depth-Anything-V2-Small) (Base, Large and Giant are CC BY-NC and are not used); `u2net_human_seg`: Apache-2.0 / MIT code, trained on the Supervisely Person Dataset, which is for non-commercial use | not confirmed for the person mask | Whether the dataset's licence reaches the weights is unresolved, so by the rule of the other auxiliary components (DWPose, BiSeNet: a research-only or non-commercial training set is replaced, not used) the person mask is to be replaced by a model with a clean licence. Depth Anything V2 Small stays | summary |
| `vision-age-check` (the people detector of the age check) | CLIP ViT-B/32, picture half: [MIT](https://github.com/openai/CLIP/blob/main/LICENSE), in the ONNX export of [Xenova](https://huggingface.co/Xenova/clip-vit-base-patch32) (MIT) | yes | The model card of CLIP says that uses in a deployed product were not tested and are out of its scope; that is advice, not a licence term. Here it only decides whether the judge looks at a picture, never that a person is an adult, and it was measured on two sets of pictures for that | summary |

### Optional 3D engines (separate downloads, not in the catalog)

TripoSR is MIT (the card asks for no disturbing or stereotyping models). Stable Fast 3D is under the Stability AI Community License (5 Jul 2024): free under
US$1M yearly revenue after registering, "Powered by Stability AI" shown, outputs under their [use policy](https://stability.ai/use-policy) (no sexually explicit
content, no passing outputs off as human-made) and not used to train foundation models; Veritmo asks for an explicit acceptance (`stability-community`).

## The movements of the figure (made with Kimodo, checked 2026-12-24)

The mannequin of the film looks (`figure`) moves by 42 takes kept as data (`internal/music/musicmotion/looks/figure.json`). They are outputs of the model `Kimodo-SOMA-RP-v1.1`, made
once on 2026-12-24 from sentences in English. Drawing them needs neither the model nor its encoder; those two are downloaded only by who installs the engine of the
written movements (below).

- **Licence of the model:** [NVIDIA Open Model License](https://www.nvidia.com/en-us/agreements/enterprise-software/nvidia-open-model-license/), last modified 2025-10-24, read on 2026-12-24. It says: "NVIDIA does not claim
  ownership to any outputs generated using the Models or Derivative Models."
- **What is kept:** the positions of the hips and the turns of 23 joints, 15 a second, with the feet put on the floor afterwards. The proportions of the skeleton (the lengths between joints) are those of
  [kimodo.cpp](https://github.com/localai-org/kimodo.cpp) (Apache-2.0).

## Kimodo, the engine of the written movements (read 2026-12-26)

A movement written by the person is made by two models that run with [kimodo.cpp](https://github.com/localai-org/kimodo.cpp) (Apache-2.0, commit
`75ed52d`; its `ggml` is MIT). Read from their sources on 2026-12-26: **nothing in them forbids offering the engine in a free program into which each
person downloads the weights, nor using what comes out in a video that is sold.** What they ask is below.

| File | From | Converted by | Licence |
|---|---|---|---|
| `kimodo-soma-rp-v1.1-f32.gguf` (1.1 GB, motion) | [nvidia/Kimodo-SOMA-RP-v1.1](https://huggingface.co/nvidia/Kimodo-SOMA-RP-v1.1) at `6c9233af` | [LocalAI-io/Kimodo-SOMA-RP-v1.1-GGML](https://huggingface.co/LocalAI-io/Kimodo-SOMA-RP-v1.1-GGML) at `65f8b8ab`, not gated | NVIDIA Open Model License |
| `Llama-3-Kimodo-Q8_0.gguf` (8.1 GB) and `tokenizer.gguf` (text encoder) | `meta-llama/Meta-Llama-3-8B-Instruct` with McGill's two LLM2Vec adapters (their cards say MIT) | [LocalAI-io/Llama-3-Kimodo-GGML](https://huggingface.co/LocalAI-io/Llama-3-Kimodo-GGML) at `f583f3ee`, not gated | Meta Llama 3 Community License |

`LocalAI-io` is the account of the LocalAI project on Hugging Face, the same people who write kimodo.cpp. Their manifests name the upstream revisions and
the SHA-256 of each file.

**NVIDIA Open Model License** (last modified 2025-10-24; [text](https://www.nvidia.com/en-us/agreements/enterprise-software/nvidia-open-model-license/)):

| Point | What it says | For Veritmo |
|---|---|---|
| Commercial use | "Models are commercially usable." The model card says "This model is ready for commercial use", deployment "Global". No territory is excluded. | May be offered and used to earn money. |
| Outputs (2.4) | "NVIDIA claims no ownership rights in outputs. You are responsible for outputs and their subsequent uses." An output is not a Derivative Model (1.1). | The movements, and the videos with them, are the person's. |
| Distribution (3.1) | Whoever passes the model on gives a copy of the agreement and a Notice file: "Licensed by NVIDIA Corporation under the NVIDIA Open Model License". | Veritmo carries no weights and passes none on. The licence is shown before the download. The converted repository has the Notice and a link, not a copy of the agreement: theirs to mend. |
| Guardrails (2.1) | Circumventing a technical limitation or safety guardrail of the model ends the rights. Suing over the model ends them too. | The model is run as it is. |
| Changes (2.1) | NVIDIA may update the agreement to meet the law; then one complies or stops. | The version read is the one above. |
| Trustworthy AI (2.3) | Use must be [consistent with them](https://www.nvidia.com/en-us/agreements/trustworthy-ai/terms/) (June 27, 2024): no illegal surveillance, biometrics without consent, harassment or deception; tell users the nature and limits of the product. | The screen and the documents say that a model makes the movement and that it can get it wrong. |
| Names (5) | No NVIDIA names beyond saying where the model comes from. "Built on NVIDIA Cosmos" is for Cosmos models; Kimodo is not one. | "Kimodo (NVIDIA)", and no more. |

**Meta Llama 3 Community License** (April 18, 2024; [text](https://github.com/meta-llama/llama3/blob/main/LICENSE), with its
[Acceptable Use Policy](https://github.com/meta-llama/llama3/blob/main/USE_POLICY.md)):

| Point | What it says | For Veritmo |
|---|---|---|
| Grant (1a, 2) | Worldwide, royalty-free; to use, copy, change and distribute. A separate licence only above 700 million monthly users. | Free and commercial use. The European Union is not excluded (that is Llama 3.2's). |
| Name on the screen (1b i) | A product or service **that uses** the materials shows "Built with Meta Llama 3" on a site, its screen, an about page or its documentation. | In the catalog entry, the environment, the answer of the routes of the movements and the documents. |
| Derived models (1b i) | A model trained or improved with it starts its name with "Llama 3". | The encoder is called `Llama-3-Kimodo`. Veritmo trains nothing with it. |
| Distribution (1b iii) | A copy of the agreement and the Notice file with the materials. | Nothing is passed on; the converted repository has both (its copy lacks the appended policy, which the agreement takes in by reference). |
| Not to improve other LLMs (1b v) | Neither the materials "or any output or results" may improve another large language model. | Do not feed what the encoder gives to the datasets or the training features. |
| Acceptable use | Among others: nothing unlawful, violence, terrorism, harm to children, harassment, military or weapons; no saying its outputs are human-made; tell people the known dangers. | Linked from the acceptance. |
| Outputs (3) | No claim on them; no warranty. | – |

McGill's adapters say MIT on their cards; that does not lift Llama 3's terms from the whole encoder.

In the catalog they are `gesture-kimodo-soma` and `gesture-kimodo-encoder`, both behind the acceptance (`nvidia-open-model` and `llama3-community`),
never preselected. SMPL-X, for research only, is never offered.

## Demucs (splitting a song into parts)

The program ([demucs.cpp](https://github.com/sevagh/demucs.cpp)) is MIT. The weights are the `htdemucs` weights of Meta's [Demucs](https://github.com/facebookresearch/demucs) converted by the author of demucs.cpp: read what the Demucs repository says about them. `scripts/get-demucs.sh` downloads them on your machine; no image carries them.
