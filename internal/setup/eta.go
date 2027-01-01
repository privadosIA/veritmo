package setup

import "time"

// Estimate says how much is left to download and, once there is a measure of the speed, how long it will take. It is about the downloads: checking the
// hashes and unpacking depend on the disk and come after each one.
type Estimate struct {
	// RemainingBytes is what is not downloaded yet.
	RemainingBytes int64 `json:"remaining_bytes"`
	// Rate is the speed now, in bytes per second (0 while there is no measure).
	Rate int64 `json:"rate,omitempty"`
	// Seconds is how long the rest takes at that speed; 0 means there is no estimate (no measure yet, or nothing left).
	Seconds int64 `json:"eta_seconds,omitempty"`
	// Approximate is true when some item has no known size: there is more to download than RemainingBytes says.
	Approximate bool `json:"approximate,omitempty"`
	// DownloadedBytes of TotalBytes is how far the downloads of the whole install are: what came in (all of an item whose file is whole), of what the
	// items that are downloaded add up to. What the release archive carries (it is copied, not downloaded) and what turned out to be there already do
	// not count; an item that is found already installed leaves the total when its turn comes, so the total can go down.
	DownloadedBytes int64 `json:"downloaded_bytes"`
	TotalBytes      int64 `json:"total_bytes"`
	// ItemsDone of ItemsTotal: the items that are finished (installed, or already there).
	ItemsDone  int `json:"items_done"`
	ItemsTotal int `json:"items_total"`
}

// minMeasure is how long a run must have been going before its speed is believed: the first seconds are a connection being opened.
const minMeasure = 5 * time.Second

// estimate adds up what is left of every item of the plan: what the item is still to download (the part of its file not yet there, or all of it when
// it has not started) and divides it by the speed. events is the last progress of each item by its key; rate is the smoothed speed of the downloads.
func estimate(p *Plan, events map[string]Progress, rate float64, elapsed time.Duration) Estimate {
	var e Estimate
	if p == nil {
		return e
	}
	e.ItemsTotal = len(p.Items)
	for _, it := range p.Items {
		ev := events[itemKey(it)]
		if ev.Phase == PhaseDone || ev.Phase == PhaseSkipped {
			e.ItemsDone++
		}
		if !it.Bundled && ev.Phase != PhaseSkipped {
			size := it.Size
			if size <= 0 {
				size = ev.Total
			}
			e.TotalBytes += size
			switch ev.Phase {
			case PhaseDone, PhaseVerify, PhaseUnpack:
				e.DownloadedBytes += size
			case PhaseDownload:
				if dl, _, ok := fileFigures(ev, size); ok {
					e.DownloadedBytes += min(dl, size)
				} else {
					e.DownloadedBytes += min(ev.Done, size)
				}
			}
		}
		if it.Bundled {
			continue // copied from the release archive, not downloaded
		}
		switch ev.Phase {
		case PhaseDone, PhaseSkipped, PhaseFailed, PhaseVerify, PhaseUnpack:
			continue // nothing more to download: finished, left alone, or whole and being checked
		case PhaseDownload:
			if dl, size, ok := fileFigures(ev, it.Size); ok { // a model of several files: what is left is what is left of all of them, not of the one that is coming in
				if left := size - dl; left > 0 {
					e.RemainingBytes += left
				}
				if it.Size <= 0 && size <= 0 {
					e.Approximate = true
				}
				continue
			}
			if ev.Total > 0 {
				if left := ev.Total - ev.Done; left > 0 {
					e.RemainingBytes += left
				}
				continue
			}
		}
		if it.Size > 0 {
			e.RemainingBytes += it.Size
		} else {
			e.Approximate = true
		}
	}
	e.Rate = int64(rate)
	if rate >= 1 && e.RemainingBytes > 0 && elapsed >= minMeasure {
		e.Seconds = int64(float64(e.RemainingBytes)/rate + 0.5)
	}
	return e
}

// fileFigures adds up the files of an item that brings several: how much of them is in (a file that is done counts whole, the one that comes in counts what
// came) and how big they are all together (the size of the item when the files do not all say theirs). ok is false for an item with one file, whose own figures
// are the ones of the event.
func fileFigures(ev Progress, itemSize int64) (downloaded, total int64, ok bool) {
	if len(ev.Files) < 2 {
		return 0, 0, false
	}
	known := true
	for _, f := range ev.Files {
		switch f.State {
		case "done":
			downloaded += max(f.Total, f.Done)
		case "downloading":
			downloaded += f.Done
		}
		if f.Total <= 0 {
			known = false
		}
		total += f.Total
	}
	if !known || itemSize > total {
		total = max(itemSize, total)
	}
	return downloaded, total, true
}
