# Study: singing a song with the person's own voice (Vevo2 and RVC, 2026-12-20)

**Status: parked on 2026-12-20** (no recording of a real voice, and no plan to use one for now; see the top of the change's `tasks.md` to resume). Change: `openspec/changes/add-sing-with-own-voice`. Question: can Veritmo turn the `vocals` part of one of its songs into the person's own voice, locally,
well enough to be worth a port, with which engine, and under which licence? This is a study **outside the application**, like the lip-sync one
([LIPSYNC_STUDY.md](LIPSYNC_STUDY.md)): the engines run in throwaway Python containers under `scripts/study-voice-conversion/`; nothing enters the server
until the owner decides at the gate (end of this document), and then the chosen engine is ported to .NET like HeartMuLa, DiffRhythm2 and TripoSR (no Python in
the product).

The owner's recordings, voice models and every file made with them are private: they stay outside the repository and are never quoted here.

## Status

| Part | State |
|---|---|
| 1. Licences | read 2026-12-20, open points in 1.4 |
| 2. Harness | written and built 2026-12-20 (`scripts/study-voice-conversion/`): the three images build and run end to end (see 4.0) |
| 3. Inputs | made 2026-12-20 (two Spanish songs, their `vocals` parts) |
| 4. Vevo2 measured | to measure |
| 5. RVC measured (inference, training) | to measure |
| 6. Port estimates | to write |
| 7. Listening comparison | owner |
| 8. Decision (gate) | owner |

## 1. Licences, read from the sources

Rules applied (design D2): weights under CC BY-NC-ND are never bundled, converted or re-saved, and are downloaded by the person through the licence gate;
MIT and Apache-2.0 code may be ported and is credited; GPL code, and code built on it, gives ideas only; a file whose licence is **not found** does not ship and
is not offered for download until it is read. "Not found" below means the page that was read does not say; it does not mean "free". Every page was opened on
2026-12-20; where a commit hash was not shown on the page it says so. This page is information, not legal advice; the text of each licence is the authority.

### 1.1 Vevo2

| File or code | What it is | Licence as the source states it | Read at | For Veritmo |
|---|---|---|---|---|
| `RMSnow/Vevo2` weights on Hugging Face (about 11 GB: `acoustic_modeling/`, `contentstyle_modeling/`, `tokenizer/`, `vocoder/`) | prosody tokenizer, content-style tokenizer, Qwen2.5-0.5B-based autoregressive model, flow-matching transformer (350M), Vocos-based vocoder | **CC BY-NC-ND 4.0** (the card's tag `cc-by-nc-nd-4.0`; the repository has **no LICENSE file** and the card has no licence section). Latest commit `2674843c` ("Update README.md"). | <https://huggingface.co/RMSnow/Vevo2>, `/tree/main`, `/commits/main` | gated download, non-commercial only, never bundled or converted. The tag is the only statement: the full text is the one of CC BY-NC-ND 4.0 (<https://creativecommons.org/licenses/by-nc-nd/4.0/>) |
| A third-party mirror of the inference files (`AEmotionStudio/vevo2-models`) | a repackaging | tag `mit` | <https://huggingface.co/AEmotionStudio/vevo2-models/blob/main/README.md> | **not a source**: it contradicts the upstream tag and the mirror's owner is not the weights' owner. Not used. |
| Amphion code `models/svc/vevo2/` (`infer_vevo2_fm.py`, `infer_vevo2_ar.py`, `vevo2_utils.py`, `qwen_utils.py`, `requirements.txt`) | the inference code the port follows | **MIT**, "Copyright (c) 2023 Amphion" (repository `LICENSE`); the `models/` folder and the `vevo2` folder carry no licence or notice file of their own | <https://github.com/open-mmlab/Amphion/blob/main/LICENSE>, commit `26f68831` ("Vevo2 Release (#481)") | portable, credited in `dotnet/THIRD_PARTY.md` with the MIT text |
| Whisper `medium` (loaded by `vevo2_utils.py` with `whisper.load_model("medium")`) | speech encoder that gives the content features | **MIT** for code and weights ("Whisper's code and model weights are released under the MIT License") | <https://github.com/openai/whisper> | downloaded from OpenAI's own host by the `openai-whisper` package, not from the Vevo2 repository; **an engine dependency the port must also carry** (or replace by an equivalent loaded from its original file). Revision: not shown |
| Qwen2.5-0.5B | base of the autoregressive model | **Apache-2.0** (HF tag); the code loads the fine-tuned copy from the Vevo2 folder, not from Qwen | <https://huggingface.co/Qwen/Qwen2.5-0.5B> | only the base of the weights above; its tokenizer files travel inside the Vevo2 folder |
| `praat-parselmouth`, `torchcrepe`, `openai-whisper` (`requirements.txt`) | Python packages used for pitch and content | licences **not read** | <https://raw.githubusercontent.com/open-mmlab/Amphion/main/models/svc/vevo2/requirements.txt> | open point 1 |
| Files named by the Vevo2 configs (`tokenizer_path`, `whisper_stats_path`) | tokenizer and Whisper statistics files | **not found** (the config files were not read) | – | open point 2 |
| Vocos-based vocoder, Mel, content-style tokenizer and flow-matching transformer **code** | in-repository modules under `models/codec` and `models/svc` | covered by the repository's MIT | as the first MIT row | portable |

Languages: the card says "6 languages" (training data `amphion/Emilia-Dataset`) and does not name them; the earlier Vevo's README lists English, Chinese, German,
French, Japanese and Korean for Emilia. The internal singing data (SingNet-7k) has no language list that was found. **Spanish is not claimed anywhere**: it is
measured in part 4.

Tasks and scripts (card and README): zero-shot TTS, text-to-singing and score-to-singing, style-preserved VC/SVC, style-converted VC/SVC, speech and singing
editing, singing style conversion, humming and instrument to singing. `python -m models.svc.vevo2.infer_vevo2_fm` is "FM model only (style-preserved VC/SVC)";
`infer_vevo2_ar` is "AR + FM (TTS, SVS, style-converted VC/SVC, editing, melody control)". The study measures the first for the product and the second for scope.

### 1.2 RVC

| File or code | What it is | Licence as the source states it | Read at | For Veritmo |
|---|---|---|---|---|
| Retrieval-based-Voice-Conversion-WebUI code | inference and training code | **MIT**, copyright "(c) 2023 liujing04", "(c) 2023 源文雨", "(c) 2023 Ftps" | <https://github.com/RVC-Project/Retrieval-based-Voice-Conversion-WebUI/blob/main/LICENSE> (commit hash not shown on the page) | portable, credited |
| `lj1995/VoiceConversionWebUI` on Hugging Face (103 GB; the files below) | the host of every base file | tag **`mit`**; the card text is empty and the repository has **no LICENSE file**; latest commit `e6d0c1a` | <https://huggingface.co/lj1995/VoiceConversionWebUI>, `/tree/main` | the tag is a statement about the repository, not a licence of what each file was derived from (see the rows below) |
| `hubert_base.pt` (190 MB, SHA-256 `f54b40fd…db96`) / `hubert_base/pytorch_model.bin` | the content encoder (HuBERT Base, pre-trained on LibriSpeech 960 h) | fairseq's **code is MIT** ("Copyright (c) Facebook, Inc. and its affiliates", `LICENSE`); the **checkpoint's licence is not found**: the HuBERT README only links the download (`hubert_base_ls960.pt`) and states none. The `lj1995` page tags the file `mit` and does not say it is the same file as fairseq's | <https://github.com/facebookresearch/fairseq/blob/main/LICENSE>, <https://github.com/facebookresearch/fairseq/blob/main/examples/hubert/README.md>, <https://huggingface.co/lj1995/VoiceConversionWebUI/blob/main/hubert_base.pt> | open point 3. Which of the two files the code loads, and whether the SHA-256 equals fairseq's download, were not verified |
| ContentVec (the alternative content encoder of RVC v2 forks) | code and checkpoint | code **MIT** (`LICENSE`, "Copyright (c) 2019"); checkpoint **not found** (a third-party file host link, no licence stated) | <https://github.com/auspicious3000/contentvec> | open point 3 |
| `rmvpe.pt` (181 MB) and `rmvpe.onnx` (362 MB) | the pitch extractor | code **Apache-2.0** (sidebar of <https://github.com/Dream-High/RMVPE>; the file itself was not opened; the original author's repository `yxlllc/RMVPE` shows **no licence**); checkpoint **not found** (no README states one); the ONNX file is not mentioned in either repository | <https://github.com/Dream-High/RMVPE> | open point 4: an ONNX file is a conversion; whether it may be made or fetched depends on the checkpoint's licence |
| `pretrained_v2/f0G40k.pth` and the other base generators | the pretrained generator and discriminator RVC trains on top of | no licence of their own; the RVC README says they were trained on nearly 50 hours of the open VCTK set "with no copyright worries" (its words, translated) | the README at <https://github.com/RVC-Project/Retrieval-based-Voice-Conversion-WebUI> | only the repository's MIT applies; VCTK's terms are open point 5 |
| `MIT协议暨相关引用库协议` (file in the RVC repository root) | its own MIT text and the list of the licences of the libraries it uses | MIT for RVC; ContentVec, VITS, HiFi-GAN, UVR5 and audio-slicer **MIT**, gradio Apache-2.0, ffmpeg LGPL-3, PySimpleGUI LGPL-3. It also says that whoever uses the software or spreads the voices it exports is fully responsible. It lists **no** checkpoint of HuBERT, RMVPE or the pretrained generators | <https://github.com/RVC-Project/Retrieval-based-Voice-Conversion-WebUI> at `81eed5e8` | confirms the code side of the table; the checkpoints stay open points 3 to 5 |
| the person's trained voice model (`.pth` and `.index`) | made from the person's own recordings | belongs to the person | – | never downloaded, shipped or gated by Veritmo; the licences of the base files above are the ones that bind what it was trained on |
| Python dependencies (`requirments_*.txt` of the repository, with `faiss-cpu`, `onnxruntime`, `librosa`, `praat-parselmouth`, `torchfcpe`, `transformers`, `gradio`) | the reference code's packages | not read | – | only in the study container; a port does not carry them |

### 1.3 YingMusic-SVC and Seed-VC (comparison only, never ported)

| Item | What it is | Licence as the source states it | Read at | For Veritmo |
|---|---|---|---|---|
| YingMusic-SVC code | zero-shot singing voice conversion, "built upon Seed-VC" (its README's own words) | **MIT**: "Our code is released under MIT License", `LICENSE.txt`; latest commit `4974a80c` | <https://github.com/GiantAILab/YingMusic-SVC> | **unsettled**: see open point 6 |
| `GiantAILab/YingMusic-SVC` weights (`YingMusic-SVC-full.pt` 732 MB; `bs_roformer.ckpt` 1.3 GB, the separator) | the checkpoint | tag **`cc-by-nc-4.0`** | <https://huggingface.co/GiantAILab/YingMusic-SVC> | non-commercial; used only to listen, from the original code, outside the product |
| Seed-VC | the project YingMusic-SVC is built on | **GPL-3.0** (`LICENSE`), repository archived by its owner in Nov 2025, last commit `51383efd` | <https://github.com/Plachtaa/seed-vc> | ideas only, never code, never ported |
| Its external files: RMVPE (`lj1995/VoiceConversionWebUI`), CAM++ (`funasr/campplus`), the Whisper and BigVGAN repositories named in its config | pitch, speaker embedding, content and vocoder | RMVPE as above; the others **not read** | `my_inference.py` and `configs/YingMusic-SVC.yml` | not shipped; only the study container fetches them |

### 1.4 Open points (what stays "not found" until it is read)

1. Licences of `praat-parselmouth`, `torchcrepe` and `openai-whisper` as Vevo2 uses them (the last is MIT, already read).
2. The tokenizer and Whisper-statistics files the Vevo2 configs name.
3. The licence of the HuBERT Base checkpoint and of the ContentVec checkpoint (both code repositories are MIT; the released checkpoints state nothing).
4. The licence of the RMVPE checkpoint (and the original author's repository shows no licence at all), and whether an ONNX export of it is allowed.
5. The terms of the VCTK data the RVC base generators were trained on: the record page (University of Edinburgh DataShare) shows only the university's own terms and a `license_text.txt` that was not read; "CC BY 4.0" was not found there.
6. YingMusic-SVC says MIT while saying it is built on a GPL-3.0 project; whether its code contains Seed-VC code (which would make the combined work GPL) was **not
   checked** (the code was not diffed). It does not change what Veritmo does: nothing of it enters the repository.
7. The CC BY-NC-ND 4.0 text is the only statement about the Vevo2 weights; whether the people who hold the weights grant anything beyond it can only be asked
   of them (Amphion). Until then Vevo2 is for non-commercial use only, and a song made with it to be sold is at least a grey area.

Consequence for the gate: **Vevo2 can be used and ported only for non-commercial use, with the weights loaded as downloaded**; **RVC's code is MIT and its base
files have unread licences (points 3 to 5), so "RVC is the clean path to sell" is true only for the code and for the voice model of the person, not yet for the
base files**. Reading points 3 to 5 comes before anyone relies on that sentence.

## 3. The inputs (made 2026-12-20)

Two songs with sung Spanish lyrics, written for the study and made with Veritmo (an isolated server with its own database and home; the ACE-Step XL turbo
model for the song, the SFT model for the `extract` of the part, as the product does), then the `vocals` part of each through the song-parts route
(`POST .../songs/{track}/parts {"parts": ["vocals"]}`). The `vocals` part is what the engines receive: **a vocal regenerated by the engine, not the original
voice of the song**, with the artefacts that brings, which is what the product would feed them.

| Input | What it is | Length | Loudness (ebur128) |
|---|---|---|---|
| `balada` | slow pop ballad (72 bpm, A minor), female lead, clear diction, piano and guitar; the song and its `vocals` part | 90 s | song -11.8 LUFS, vocals -11.0 LUFS |
| `rapida` | pop rock (128 bpm, E minor), male lead, fast syllables in the verses and a long held note on "todavía" in the chorus; the song and its `vocals` part | 80 s | song -11.1 LUFS, vocals -10.7 LUFS |

The vocals are converted to 44.1 kHz stereo WAV for the engines. The files, with the project definition that made them, are in the deploy folder of the
study, not in the repository. **Not checked yet**: how the Spanish sounds in each vocal (it needs ears: the first listening is the owner's, part 7); the
vocals' loudness is as high as the whole song's, so the part is not a quiet leftover.

The recordings of the owner's voice (10 to 30 s for Vevo2) and the singing material for RVC training are still to come and stay private (parts 4 and 5).

## 4.0 Technical test with stand-in voices (2026-12-20)

**This is not the measure of the study.** It only shows that each engine runs end to end on this machine, with **stand-in voices**: a 15 s slice of a vocal that
Veritmo made (no recording of anybody) as the reference of Vevo2 and YingMusic-SVC, and a 3-epoch RVC model trained on the two engine-made vocals (170 s). The
input is the `rapida` vocals (80 s). Machine: RTX 4070 12 GB (card 0), 62 GB of RAM, nothing else on the card. Wall time includes the start of the container and
the load of the models; VRAM is what `nvidia-smi` says the whole card uses (the allocator's cache included), so it is an upper bound of what each needs.

| Engine | Step | Wall | Peak VRAM over the baseline | Peak RAM | Output |
|---|---|---|---|---|---|
| Vevo2 (flow-matching path, 32 steps) | 15 s clip | 29 s | not measured | – | 15 s |
| Vevo2 | 80 s vocals | 61.2 s (45.8 s per minute of audio) | **11.1 GB** (11.4 GB used of 12.3) | 4.6 GB | 80.1 s |
| YingMusic-SVC (100 diffusion steps, fp16; comparison only) | 80 s vocals | 57.9 s (43.4 s per minute; its own RTF 0.56) | 3.4 GB | 1.9 GB | 80.1 s |
| RVC inference (RMVPE, with the index) | 80 s vocals | 14.2 s (10.6 s per minute; features 0.5 s, F0 6.5 s, synthesis 2.9 s) | 6.1 GB | 2.4 GB | 80.1 s |
| RVC training, 3 epochs, batch 6 | 49 pieces of 3.7 s (170 s of audio) | 26.5 s in all: preprocess 6.5, F0 3.1, features 3.3, train 11.8 (3.9 s per epoch), index 0.6 | 4.8 GB | 3.6 GB | model and index |

What it already says, to be confirmed with the real measures:

- **Vevo2 nearly fills a 12 GB card** on an 80 s input (11.1 GB over the baseline). The FM transformer attends over the whole source in one pass, so the cost grows
  with the length: a port in pieces (which Whisper's 30 s window asks for anyway) or half precision would be needed to be comfortable on 12 GB. On 8 GB it
  does not fit as it is. Parameters read from the log: flow-matching transformer 362.9 M, content-style tokenizer 38.0 M, vocoder 255.0 M (plus Whisper medium's encoder).
- **The reference does not stop at 30 s**: the output of the 80 s input lasts 80.1 s. Whether what comes after the first 30 s is sung content or a held frame
  (Whisper's window is padded with its last frame) **cannot be told from these numbers**: the output is much quieter than the input (RMS 0.005 to 0.05 against
  0.15 to 0.2) and a crude melody check per 10 s (chroma and YIN) is not conclusive. It is the first thing the owner listens to (part 7); the file is in the deploy
  folder of the study.
- **RVC is the lightest and the fastest** (10.6 s per minute of audio against about 45 for the other two), and training costs seconds per epoch at this size;
  what a good voice needs (minutes of singing, how many epochs) is still part 5.
- The three images needed a few packages the READMEs do not list (`pyworld`, `ruamel.yaml` and `six` for Vevo2) and RVC's training scripts only work when run as
  modules; all of it is in the harness. In RVC's training the index file of `indices/` is a link into the container: use `logs/<name>/added_*.index`.

## 6. Port estimates (draft 2026-12-20, to be settled with the measures)

### 6.1 Vevo2, flow-matching path (style-preserved voice and singing voice conversion)

Read in the Amphion code at `26f68831` (`models/svc/vevo2/vevo2_utils.py`, `infer_vevo2_fm.py`, and the modules they import). The path does **not** use the
autoregressive model or the prosody tokenizer: it is `Whisper medium encoder` + `chromagram` -> `content-style tokenizer` -> `flow-matching transformer`
(reference prompt + source codes -> mel) -> `Vocos vocoder`. Parameter counts are the card's where it gives them.

| # | Module (reference) | What it does | Size | In .NET | Risk |
|---|---|---|---|---|---|
| 1 | loading and resampling to 16 kHz and 24 kHz (`load_wav`) | audio in | – | ffmpeg or a resampler; the other ports already have one | low |
| 2 | Whisper `medium` encoder (`whisper.load_model("medium")`, `embed_audio`, log-mel of 30 s) | content features, 1024 dim, 50 Hz | about 300 M (encoder only) | `MuseTalk.Core/Audio/WhisperEncoder.cs` exists for `tiny`; `medium` is the same architecture with larger sizes. Its file is a **PyTorch pickle** (`medium.pt`), which no port reads: the port reads Whisper's own safetensors copy (`openai/whisper-medium`, MIT: Whisper is not under the Vevo2 licence, so this is not a conversion of the Vevo2 weights) | medium: sizes and the 30 s window |
| 3 | `chroma_stft`, 24 bins (librosa) on the source | style/pitch cue | – | STFT + chroma filter bank: about 100 lines with a parity test against librosa | low-medium |
| 4 | `pitch_shift` of the source wav, only when `shifted_src` is on (librosa phase-vocoder) | moves the source chromagram by the median F0 difference in semitones | – | **replace** by shifting the chroma bins (2 bins per semitone): to be checked numerically in part 4 before it is trusted; else a phase-vocoder port | medium |
| 5 | `extract_f0_hz` (Amphion evaluation) for the median F0 of source and reference | integer semitone shift | – | any F0 estimator gives the same rounded step on a sung vocal: a small YIN or the RMVPE of the other engine; one test on the two inputs | low |
| 6 | `CocoContentStyle` (`rep_coco_model.py`, 441 lines): `VocosBackbone` encoders + `ResidualVQ` (one codebook of 16384, 12.5 Hz) | content-style token ids | small | ConvNeXt blocks and a nearest-code lookup: new layers in `musicgen-core` | medium |
| 7 | `FlowMatchingTransformer` (`fmt_model.py`) around `DiffLlama` (`llama_nar.py`, 586 lines): a Llama non-autoregressive decoder with adaptive RMSNorm from the diffusion step, rotary positions, 32 Euler steps | codes + reference mel prompt -> mel | 350 M | `musicgen-core` has `RmsNorm`, `FlowRmsNorm`, `FlowAttention` and `RotaryEmbedding` (the DiffRhythm2 port is a flow-matching transformer too); the Hugging Face `LlamaDecoderLayer` it subclasses is replaced by those blocks | **the main work**; parity tensor by tensor |
| 8 | `MelSpectrogram` (24 kHz, `melspec.py`, librosa mel filters) | the reference prompt's mel | – | `torch.stft` plus a mel filter bank: small | low |
| 9 | `Vocos` vocoder (`vocos.py`, 881 lines): ConvNeXt backbone + inverse STFT head | mel -> 24 kHz audio | 250 M | `ConvNeXt` blocks; `torch.istft` exists in TorchSharp; weight-norm layers are folded at load | medium |
| 10 | weight loading | the files `acoustic_modeling/…`, `tokenizer/…`, `vocoder/` | 11 GB repository (the FM path needs a part of it) | **the original files as downloaded** (safetensors per the imports; to be confirmed in part 4), never re-saved | medium |

What the first reading says about the *product*, to measure in part 4:

- **Whisper's window is 30 s.** `extract_whisper_features` calls `pad_or_trim`: a source longer than 30 s is cut and the features are padded with the last frame.
  The reference script is meant for short clips, so a 90 s vocal part would have to be **converted in pieces of under 30 s with a crossfade**. That is a product
  decision (where to cut: silences of the vocal), and it changes how the take is made. Part 4 measures what the reference does with the 90 s input.
- **No port is needed for the autoregressive model, the prosody tokenizer, Qwen or the text tokenizer** (the FM path with `use_text_as_condition` off), if
  the checkpoint's config says so: part 4 checks `config.json` of the acoustic model.
- **Reference prompt**: the whole reference (10 to 30 s) is tokenised and concatenated in front of the source codes, so the cost of a piece grows with the
  reference's length too.
- Rough effort, **before** measuring, in the units of the existing ports: modules 6, 7 and 9 are each about the size of a DiffRhythm2 stage; module 2 is
  a resize of the MuseTalk one; the DSP (3, 4, 5, 8) is small but needs parity tests against librosa. A first guess is two thirds of a HeartMuLa port, with
  Whisper and the flow-matching transformer as the parts that decide it. This is a guess to be replaced in part 4.
