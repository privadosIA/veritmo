# Tasks: extend-8gb-video

**After `improve-videoclip-shots`.** Commit messages in Spanish. Every task names how to verify it. **(owner)** marks the owner's tasks.

## 1. Measure

- [x] 1.1 Benchmark entries for the rows of the proposal in both modes (setup benchmark, one clip of 5 s or one picture each). Verify: the benchmark lists them on a fake 8 GB machine.
- [ ] 1.2 **(owner)** Run them on the RTX 5060 8 GB / 32 GB RAM; export the report. Cap the memory (`--mem-max`) for the 14B runs.
- [ ] 1.4 **Ideogram 4.6 Retouch in low-VRAM mode (moved from `add-ideogram-and-multi-lora`, 2026-12-11).** Measure `sd-ideogram` Q4 with `--offload-to-cpu --clip-on-cpu --vae-tiling` on the 8 GB card (one edit with one and with two references: peak VRAM, RAM, time; on the RTX 4070 it peaked at 6.7 GB of VRAM and 6.7 GB of RAM at 12/15/18 s, never tried on a card of 8 GB), and connect that mode to the Ideogram Retouch (`render` adds the flags when the card is under the normal figure and the RAM covers the low one). Until then the capability row asks for 12 GB (owner, 2026-12-11) and Ideogram is listed unavailable below it. Verify: the benchmark lists the row in both modes on a fake 8 GB machine; a render test checks the flags. **Connected (2026-12-12), not measured:** the pipeline gives the Ideogram pictures and retouches the low mode by the same table rule as the clips (`ideogramRowID`), and the Retouch lists an Ideogram entry that has a measured `low_vram` figure as fitting the card; no figure is entered, so nothing changes until the 8 GB card measures it. Left: the measurement and the figures.
- [ ] 1.3 Figures into `table.json` (`measured`, machine named); regenerate INSTALL and README tiers. Verify: `check-capability-table.sh`.

Commit: `Vídeo en 8 GB: cifras medidas del modo de poca VRAM`

## 2. Planner and preview

- [x] 2.1 Per-row mode choice and estimate; mode in the run statistics. Verify: planner tests 8/12/16 GB. (Done: `applyPlannedLowMode` takes the row of the clip engine or of the Ideogram model and asks the capability table, `NeedsLowMode`; the run records `memory` = normal|low. It changes nothing until a row has `vram_mb_low`/`ram_mb_low`, i.e. after 1.2/1.3. The estimate by history is unchanged: it learns the time of each mode from the runs, which now say which one they used.)
- [x] 2.2 Half-resolution preview for scenes and videoclip pieces; full render reuses the seed. Verify: route tests; the preview's size and seed.

Commit: `El planificador elige el modo por modelo y vista previa a media resolución`

## 3. Note and close

- [x] 3.1 How `sd` loads and offloads at the pin vs per-block streaming (`docs/DEVELOPMENT.md`); an upstream issue if it helps.
- [ ] 3.2 CHANGELOG; `go test ./...`, `scripts/check-docs.sh`; archive.
