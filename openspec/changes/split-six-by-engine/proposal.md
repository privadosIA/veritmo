# Proposal

## Why

A split gives four parts: vocals, drums, bass and the rest. demucs has another model that also separates **guitar and piano**. Sonnet measured it and the owner listened (2026-12-22): it is clean in the song made with ACE-Step and not in
the one of HeartMuLa nor in the uploaded one. He wants it offered **according to the engine of the song**.

## What Changes

- A split of an ACE-Step song can also give `guitar` and `keyboard`, taken out of the rest. Asked for, never by default.
- The server says for each song which parts its split can give, so no dashboard holds a list of engines.
- The other engines and the uploaded songs keep the four; asking for more is the same `422` as today, which says why.
- The weights of the six-source model are an optional download.

## Capabilities

### Modified Capabilities
- `song-parts`: a split may give two parts more, by the engine of the song.

## Impact

`internal/music/separate`, `internal/project/config`, `internal/server/music`, the contract, the catalog and `THIRD_PARTY.md`. The dashboard has its own change afterwards.
