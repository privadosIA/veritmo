package models

// folders_busy.go: what the change of a folder has to wait for (spec folder-choice).

// ActiveDownloads are the downloads that are waiting or running, by name.
func (h *Handler) ActiveDownloads() []string {
	var out []string
	for _, d := range h.dm.list() {
		if d.State == dlQueued || d.State == dlRunning {
			out = append(out, d.Name)
		}
	}
	return out
}
