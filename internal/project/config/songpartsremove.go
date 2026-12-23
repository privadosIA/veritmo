package config

import (
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// songpartsremove.go undoes a split (openspec add-song-parts, design D12): all the parts of a song, or only the takes a cancelled run did not make. The patterns of
// the song are not parts of a split: their definitions stay. Like songpartsedit.go it edits the text in place; the caller checks it, saves it and deletes the files.

// PartsRemoval is what was taken out of a definition.
type PartsRemoval struct {
	Definition []byte
	Tracks     []string   // the part tracks that are gone
	Mixes      []string   // the mixes that are gone
	Used       []MixMoved // the mixes of the person that lost clips
}

// RemoveAllParts takes every part of the song out: its tracks with all their takes and intermediate outputs, the parts mix, the helper mixes and song_parts. A mix of
// the person that plays a part is a conflict unless force, which takes those clips out (and the mix, when it is left with none).
func RemoveAllParts(def []byte, song string, force bool) (*PartsRemoval, error) {
	cfg, err := LoadBytes(def)
	if err != nil {
		return nil, err
	}
	songTrack, err := cfg.songOf(song)
	if err != nil {
		return nil, err
	}
	gone := map[string]bool{}
	for _, t := range cfg.Tracks {
		if t.PartOf == song {
			gone[t.ID] = true
		}
	}
	if len(gone) == 0 && len(songTrack.SongParts) == 0 {
		return nil, partsErr(PartsNotFound, "the song %q has no parts", song)
	}
	doc, root, tracks, err := docOf(def)
	if err != nil {
		return nil, err
	}
	nodeDel(trackNode(tracks, song), "song_parts")
	res := &PartsRemoval{}
	dropTracks(tracks, gone, res)
	if mixes := nodeGet(root, "mixes"); mixes != nil && mixes.Kind == yaml.SequenceNode {
		var keep []*yaml.Node
		for _, mix := range mixes.Content {
			id := scalar(mix, "id")
			if scalar(mix, "parts_of") == song {
				res.Mixes = append(res.Mixes, id)
				continue
			}
			n, left := dropClips(mix, gone)
			if n > 0 {
				res.Used = append(res.Used, MixMoved{ID: id, Clips: n})
				if left == 0 {
					res.Mixes = append(res.Mixes, id)
					continue
				}
			}
			keep = append(keep, mix)
		}
		mixes.Content = keep
		if len(keep) == 0 {
			nodeDel(root, "mixes")
		}
	}
	if len(res.Used) > 0 && !force {
		var names []string
		for _, u := range res.Used {
			names = append(names, fmt.Sprintf("%q (%d clip(s))", u.ID, u.Clips))
		}
		return nil, partsErr(PartsConflict, "these mixes of yours play a part: %s; send force to take those clips out", strings.Join(names, ", "))
	}
	res.Definition, err = yaml.Marshal(doc)
	return res, err
}

// RemoveUnmadeTakes takes out the takes of the song's parts that were never made (ids: part tracks, takes and intermediate outputs). A part that keeps an earlier take
// goes back to it in the parts mix; a part left with no take leaves song_parts and the mix; a parts mix left with no clip goes.
func RemoveUnmadeTakes(def []byte, song string, ids []string) (*PartsRemoval, error) {
	return removeTakes(def, song, ids, nil)
}

// removeTakes is RemoveUnmadeTakes; the mixes of the person keep the clips of the ids in kept, which are written again.
func removeTakes(def []byte, song string, ids []string, kept map[string]bool) (*PartsRemoval, error) {
	cfg, err := LoadBytes(def)
	if err != nil {
		return nil, err
	}
	songTrack, err := cfg.songOf(song)
	if err != nil {
		return nil, err
	}
	gone := map[string]bool{}
	for _, id := range ids {
		gone[id] = true
	}
	doc, root, tracks, err := docOf(def)
	if err != nil {
		return nil, err
	}
	res := &PartsRemoval{}
	dropTracks(tracks, gone, res)
	var left []string           // the parts that still have a take
	back := map[string]string{} // a take that is gone -> the take that plays instead
	for _, p := range songTrack.SongParts {
		prev, takes := "", cfg.PartTakes(song, p)
		for _, tk := range takes {
			if !gone[tk.Track.ID] {
				prev = tk.Track.ID
			}
		}
		if prev == "" && len(takes) > 0 {
			continue
		}
		left = append(left, p)
		for _, tk := range takes {
			if gone[tk.Track.ID] && prev != "" {
				back[tk.Track.ID] = prev
			}
		}
	}
	songNode := trackNode(tracks, song)
	if len(left) == 0 {
		nodeDel(songNode, "song_parts")
	} else if err := setSongParts(songNode, left); err != nil {
		return nil, err
	}
	if mixes := nodeGet(root, "mixes"); mixes != nil && mixes.Kind == yaml.SequenceNode {
		var keep []*yaml.Node
		for _, mix := range mixes.Content {
			if clips := nodeGet(mix, "clips"); clips != nil && scalar(mix, "parts_of") == song {
				for _, cl := range clips.Content {
					if to := back[scalar(cl, "track")]; to != "" {
						nodeSet(cl, "track", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: to})
					}
				}
			}
			drop := gone
			if scalar(mix, "parts_of") != song && kept != nil {
				drop = map[string]bool{}
				for id := range gone {
					drop[id] = !kept[id]
				}
			}
			if _, n := dropClips(mix, drop); n == 0 && scalar(mix, "parts_of") == song {
				res.Mixes = append(res.Mixes, scalar(mix, "id"))
				continue
			}
			keep = append(keep, mix)
		}
		mixes.Content = keep
		if len(keep) == 0 {
			nodeDel(root, "mixes")
		}
	}
	res.Definition, err = yaml.Marshal(doc)
	return res, err
}

func scalar(m *yaml.Node, key string) string {
	if v := nodeGet(m, key); v != nil {
		return v.Value
	}
	return ""
}

func dropTracks(tracks *yaml.Node, gone map[string]bool, res *PartsRemoval) {
	var keep []*yaml.Node
	for _, item := range tracks.Content {
		if id := scalar(item, "id"); gone[id] {
			res.Tracks = append(res.Tracks, id)
			continue
		}
		keep = append(keep, item)
	}
	tracks.Content = keep
}

// dropClips takes the clips of the gone tracks out of a mix; it answers how many went and how many are left.
func dropClips(mix *yaml.Node, gone map[string]bool) (dropped, left int) {
	clips := nodeGet(mix, "clips")
	if clips == nil || clips.Kind != yaml.SequenceNode {
		return 0, 0
	}
	var keep []*yaml.Node
	for _, cl := range clips.Content {
		if t := scalar(cl, "track"); t != "" && gone[t] {
			dropped++
			continue
		}
		keep = append(keep, cl)
	}
	clips.Content = slices.Clip(keep)
	return dropped, len(keep)
}
