package music

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/server/generation"
)

// piecestate.go: the state of a piece is kept with it (the column `state` of the pieces), so that the lists filter and count by it.

// The states of a piece, as the generations have them (generation.StateOf says which a run is in).
const (
	pieceDraft   = "draft"
	pieceQueued  = "queued"
	pieceRunning = "running"
	pieceDone    = "done"
	pieceFailed  = "failed"
)

// pieceStates are the five, in the order the counts answer them.
var pieceStates = []string{pieceDraft, pieceQueued, pieceRunning, pieceDone, pieceFailed}

// stateOfPiece is the state of a piece: what its film says while there is one under way or failed, and else what its run does.
func (h *Handler) stateOfPiece(info *pieceInfo, run *Run) string {
	if state, _ := h.filmStateOfPiece(info); state != "" {
		return state
	}
	return h.stateOfRender(info, run)
}

// stateOfRender works out the state of a piece from its run and its video: the state of the run, and `failed` when the run succeeded and the video is not
// in the folder. A piece with no run (or whose run is no longer in the history) is a draft.
func (h *Handler) stateOfRender(info *pieceInfo, run *Run) string {
	if info.RunID == "" || run == nil {
		return pieceDraft
	}
	state, _ := generation.StateOf(run)
	if state == generation.GenDone {
		out := filepath.Join(h.pieceDir(info.ID), "out", info.ID+".mp4")
		if fi, err := os.Stat(out); err != nil || !fi.Mode().IsRegular() {
			return pieceFailed
		}
	}
	return state
}

// keepPieceState keeps the state a read of the piece worked out when it is not the one in the row, and says so in the piece it was given.
func (h *Handler) keepPieceState(info *pieceInfo, state string) {
	if state == "" || info.State == state {
		return
	}
	if err := h.pieces().setState(info.ID, state); err != nil {
		slog.Warn("cannot keep the state of a piece", "piece", info.ID, "err", err)
		return
	}
	info.State = state
}

// syncPieceState works out the state of a piece again, from its run and its video as they are now, and keeps it.
func (h *Handler) syncPieceState(id string) {
	info, ok := h.readPiece(id)
	if !ok {
		return
	}
	var run *Run
	if info.RunID != "" {
		run, _ = h.ws.RunRecord(info.RunID)
	}
	h.keepPieceState(info, h.stateOfPiece(info, run))
}

// pieceRunChanged is called each time a run is queued or its state is kept: when it is the current run of a piece, the piece's state follows it. It runs
// where the run is saved, with the lock of the run manager held, so it does not ask the manager for anything: the run it was given is the one it reads.
func (h *Handler) pieceRunChanged(run Run) {
	if !strings.HasPrefix(run.Project, piecePrefix) {
		return
	}
	info, ok := h.pieces().get(run.Project)
	if !ok || info.RunID != run.ID {
		return // not its current run: an older one, or one the render handler has not yet given its piece
	}
	h.keepPieceState(info, h.stateOfPiece(info, &run))
}

// RebuildPieceStates works out the state of every piece again. The server calls it when it starts: it is the one time the videos are looked at for all of
// them, and the history has just marked the runs the last server left running as interrupted.
func (h *Handler) RebuildPieceStates() {
	for _, id := range h.pieces().ids() {
		h.syncPieceState(id)
	}
}
