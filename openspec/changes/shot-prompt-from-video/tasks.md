## 1. Notes and measure

- [x] 1.1 Cuts, frames, heard lines and `shotNotes` with fakes. Verify: unit tests.
- [x] 1.2 **Gate**: the measure of the design on `casting-keyframes.mp4` and one outside video, per vision model; recorded with the recommendation.

## 2. Route

- [x] 2.1 `ShotPromptFromVideo` and `POST /api/assist/shot-prompt/from-video` with its guards, the consent text for frames, `features`, contract. Verify:
  unit tests; contract check.

## 2b. After the owner's test (2026-12-22)

- [x] 2.2 Long blocks cut at 7.5 s, frames at the seconds of the lines, words under 0.1 s dropped. Verify: unit tests; the time on a 70 s video, before and after, in the design.
- [x] 2.3 The age check with two answers, the extra frames, and the description without the person (`subject_unknown`). Verify: tests with a fake model: under 18 in one frame of any block refuses; unjudged
  then confirmed describes in full; never confirmed gives a blank subject and no word of the person; two people, one unjudged, gives a blank subject; unjudged with nudity refuses. The neutral instruction is the
  one used in both editions.
- [x] 2.4 The reader and the conversion with a blank subject; contract. Verify: unit tests; contract check.

## 3. Close

- [ ] 3.1 **(owner)** Upload a video of his own and one from outside; read the prompts.
- [ ] 3.2 `docs/ASSISTANT.md`, `docs/IMPORT.md`, the request for the dashboards; `go test ./...`, `openspec validate`; archive in its own commit.
