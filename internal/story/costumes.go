package story

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/music/clipproject"
	"veritmo/internal/music/director"
)

// CostumeDir is the folder, inside the story's, with the pictures of the cast in their costumes.
const CostumeDir = "costumes"

// costumeVersion changes with the instruction below, so the pictures made with an older one are made again.
const costumeVersion = "1"

// Redraw redraws a reference picture as the instruction says, with the editing model of the project's retouch engine and the seed it is given, and returns the
// PNG (the test seam of that engine: the server gives the real one, see handleStoryCostumes).
type Redraw func(ctx context.Context, reference []byte, instruction string, seed int64) ([]byte, error)

// MemberSeed is the seed of a cast member: the same every time, whatever they wear, so that the face of the redrawn picture is theirs (design D4). It is the one the videoclip's redrawn
// pictures use (clipproject.MemberSeed), made of the member's name.
func MemberSeed(name string) int64 { return int64(clipproject.MemberSeed(name)) }

// CostumeInstruction is what the editing model is told to do with a member's reference: change the clothes and nothing else.
func CostumeInstruction(c Costume) string {
	return "Keep this exact person: the same face, hair, skin, age and body. Change only the clothes: they wear " + strings.TrimSpace(c.Look) +
		". Keep the pose, the framing and the plain light background."
}

// CostumeReport says what MakeCostumes did.
type CostumeReport struct {
	Made, Cached int
	// Skipped says why a costume was not made: its member has no reference picture yet.
	Skipped []string
}

// MakeCostumes makes the picture of each costume of the treatment: the reference of its member, redrawn in that costume, with the member's own seed. The picture
// is kept in dir/costumes under a name that has the hash of what makes it (the member's picture, the clothes, the seed and the instruction), so asking again for
// the same costume reuses the file and changing the member's picture or the clothes makes another one. When any is made the approval of the cast is taken back:
// the person looks at the costumes with the cast and approves them together. The costumes made before an error are kept.
func MakeCostumes(ctx context.Context, dir string, t *Treatment, redraw Redraw) (CostumeReport, error) {
	var rep CostumeReport
	if err := os.MkdirAll(filepath.Join(dir, CostumeDir), 0o755); err != nil {
		return rep, err
	}
	for i := range t.Costumes {
		c := &t.Costumes[i]
		m, _, ok := t.Member(c.Member)
		if !ok {
			return rep, fmt.Errorf("the costume of %q is for someone who is not in the cast", c.Member)
		}
		if m.Reference == "" {
			rep.Skipped = append(rep.Skipped, fmt.Sprintf("%s has no reference picture yet: the costume %q waits for it", m.Name, c.Look))
			continue
		}
		ref, err := os.ReadFile(filepath.Join(dir, director.CastDir, m.Reference))
		if err != nil {
			return rep, fmt.Errorf("the reference of %s cannot be read: %w", m.Name, err)
		}
		seed := MemberSeed(m.Name)
		sum := sha256.Sum256([]byte(strings.Join([]string{costumeVersion, string(ref), CostumeInstruction(*c), fmt.Sprint(seed)}, "\x00")))
		name := c.Key() + "-" + hex.EncodeToString(sum[:])[:10] + ".png"
		path := filepath.Join(dir, CostumeDir, name)
		if fi, err := os.Stat(path); err == nil && fi.Size() > 0 {
			c.Reference, c.ReferenceSource = name, "redrawn"
			rep.Cached++
			continue
		}
		data, err := redraw(ctx, ref, CostumeInstruction(*c), seed)
		if err != nil {
			return rep, fmt.Errorf("the costume of %s (%s): %w", m.Name, c.Look, err)
		}
		if len(data) == 0 {
			return rep, fmt.Errorf("the costume of %s (%s): the editing model gave no picture", m.Name, c.Look)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return rep, err
		}
		removeOldCostumes(filepath.Join(dir, CostumeDir), c.Key(), name)
		c.Reference, c.ReferenceSource = name, "redrawn"
		rep.Made++
		t.CastApproved = false
	}
	return rep, nil
}

// removeOldCostumes deletes the pictures of the same costume that an earlier hash made.
func removeOldCostumes(dir, key, keep string) {
	old, _ := filepath.Glob(filepath.Join(dir, key+"-*.png"))
	for _, p := range old {
		if filepath.Base(p) != keep {
			_ = os.Remove(p)
		}
	}
}

// CostumesReady says whether the cast is ready to make the film: every member has a reference and every costume a picture.
func (t Treatment) CostumesReady() error {
	for _, c := range t.Costumes {
		if c.Reference == "" {
			return fmt.Errorf("the costume of %s (%s) has no picture yet: make the costumes", c.Member, c.Look)
		}
	}
	return t.CastReady()
}

// ReferenceFor is the picture that shows a member in a shot: the costume that covers the shot's place and beat (beat counted from 1) when it has its picture,
// else the member's own reference. The path is relative to the story's folder (cast/luna.png, costumes/luna-the-pier-3f9a....png); empty when there is none.
func (t Treatment) ReferenceFor(member, place string, beat int) string {
	if c, ok := t.CostumeFor(member, place, beat); ok && c.Reference != "" {
		return CostumeDir + "/" + c.Reference
	}
	if m, _, ok := t.Member(member); ok && m.Reference != "" {
		return director.CastDir + "/" + m.Reference
	}
	return ""
}
