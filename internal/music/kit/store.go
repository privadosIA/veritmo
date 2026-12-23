package kit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// Errors of the store.
var (
	ErrNotFound = errors.New("not found")
	ErrExists   = errors.New("already exists")
	ErrFull     = fmt.Errorf("a kit holds at most %d sounds", MaxSounds)
)

// Store keeps the kits in a folder: <Dir>/<kit>/kit.json and, beside it, one <sound>.wav for each sound. The kits are the person's, not a project's:
// any song can use any kit.
type Store struct {
	Dir string
	mu  sync.Mutex
}

func (s *Store) kitDir(kit string) string   { return filepath.Join(s.Dir, kit) }
func (s *Store) manifest(kit string) string { return filepath.Join(s.kitDir(kit), "kit.json") }

// AudioPath is the WAV of a sound; ErrNotFound when the kit or the sound is not there.
func (s *Store) AudioPath(kit, sound string) (string, error) {
	k, err := s.Get(kit)
	if err != nil {
		return "", err
	}
	if _, ok := k.Sound(sound); !ok {
		return "", fmt.Errorf("sound %q of kit %q: %w", sound, kit, ErrNotFound)
	}
	return filepath.Join(s.kitDir(kit), sound+".wav"), nil
}

func (s *Store) read(kit string) (Kit, error) {
	if err := CheckName(kit); err != nil {
		return Kit{}, err
	}
	data, err := os.ReadFile(s.manifest(kit))
	if err != nil {
		if os.IsNotExist(err) {
			return Kit{}, fmt.Errorf("kit %q: %w", kit, ErrNotFound)
		}
		return Kit{}, err
	}
	var k Kit
	if err := json.Unmarshal(data, &k); err != nil {
		return Kit{}, fmt.Errorf("kit %q: unreadable manifest: %w", kit, err)
	}
	k.Name = kit
	if k.Sounds == nil {
		k.Sounds = []Sound{}
	}
	return k, nil
}

func (s *Store) write(k Kit) error {
	data, err := json.MarshalIndent(k, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.manifest(k.Name), data)
}

func writeAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Get reads a kit.
func (s *Store) Get(kit string) (Kit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read(kit)
}

// List reads every kit, by name.
func (s *Store) List() ([]Kit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Kit{}, nil
		}
		return nil, err
	}
	out := []Kit{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if k, err := s.read(e.Name()); err == nil {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Create makes an empty kit; ErrExists when there is one with the name.
func (s *Store) Create(name string) (Kit, error) {
	if err := CheckName(name); err != nil {
		return Kit{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := os.Stat(s.manifest(name)); err == nil {
		return Kit{}, fmt.Errorf("kit %q: %w", name, ErrExists)
	}
	if err := os.MkdirAll(s.kitDir(name), 0o755); err != nil {
		return Kit{}, err
	}
	k := Kit{Name: name, Sounds: []Sound{}}
	return k, s.write(k)
}

// Delete removes a kit and its sounds.
func (s *Store) Delete(name string) error {
	if err := CheckName(name); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.read(name); err != nil {
		return err
	}
	return os.RemoveAll(s.kitDir(name))
}

// AddSound keeps a prepared sound in a kit; ErrExists when the kit has a sound of the name (replace says to overwrite it) and ErrFull at MaxSounds.
func (s *Store) AddSound(kit string, p Prepared, replace bool) (Sound, error) {
	if err := CheckName(p.Sound.Name); err != nil {
		return Sound{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k, err := s.read(kit)
	if err != nil {
		return Sound{}, err
	}
	at := -1
	for i, e := range k.Sounds {
		if e.Name == p.Sound.Name {
			at = i
		}
	}
	switch {
	case at >= 0 && !replace:
		return Sound{}, fmt.Errorf("sound %q of kit %q: %w", p.Sound.Name, kit, ErrExists)
	case at < 0 && len(k.Sounds) >= MaxSounds:
		return Sound{}, ErrFull
	}
	if err := writeAtomic(filepath.Join(s.kitDir(kit), p.Sound.Name+".wav"), EncodeWAV(p.Samples)); err != nil {
		return Sound{}, err
	}
	if at >= 0 {
		k.Sounds[at] = p.Sound
	} else {
		k.Sounds = append(k.Sounds, p.Sound)
	}
	return p.Sound, s.write(k)
}

// DeleteSound removes a sound of a kit.
func (s *Store) DeleteSound(kit, sound string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, err := s.read(kit)
	if err != nil {
		return err
	}
	at := -1
	for i, e := range k.Sounds {
		if e.Name == sound {
			at = i
		}
	}
	if at < 0 {
		return fmt.Errorf("sound %q of kit %q: %w", sound, kit, ErrNotFound)
	}
	k.Sounds = append(k.Sounds[:at], k.Sounds[at+1:]...)
	if err := s.write(k); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(s.kitDir(kit), sound+".wav"))
	return nil
}
