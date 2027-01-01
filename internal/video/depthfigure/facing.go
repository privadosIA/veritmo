package depthfigure

// facing.go: which way the figure looks when a movement starts. It faces the camera, unless the sentence it was written with asks otherwise. A movement
// that walks forwards therefore comes towards the camera.

import (
	"math"
	"regexp"
	"strings"

	"veritmo/internal/music/musicmotion/looks/skeleton"
)

// The ways a sentence in Spanish or English asks for a start other than facing the camera.
var (
	startsBack = regexp.MustCompile(`\b(starts?|starting|begins?|beginning)\b[^,.]*\bback\b|\b(empieza|empezando|comienza|comenzando)\b[^,.]*\bde espaldas?\b`)
	turning    = regexp.MustCompile(`\b(turns?|turning|spins?|spinning|twirls?|rotates?|gira|giran|girando|girarse|voltea|voltearse|vuelta)\b`)
	fromBehind = regexp.MustCompile(`\b(back to (us|the camera|the viewer)|back turned|facing away|faces away|from behind|de espaldas?|dando la espalda)\b`)
	sideways   = regexp.MustCompile(`\b(in profile|side view|side[- ]on|de perfil)\b|\bde lado\b`)
)

// Facing is how far from the camera the figure looks when the movement starts, in degrees: 0 facing it, 90 side on, 180 with its back to it. The
// sentences are those of the movement, in either language. One that turns round starts facing the camera: the back it asks for comes later.
func Facing(sentences ...string) float64 {
	// "from side to side" is not a side view
	said := strings.ReplaceAll(strings.ToLower(strings.Join(sentences, ". ")), "de lado a lado", "")
	switch {
	case startsBack.MatchString(said):
		return 180
	case turning.MatchString(said):
		return 0
	case fromBehind.MatchString(said):
		return 180
	case sideways.MatchString(said):
		return 90
	}
	return 0
}

// Face turns a whole movement about the vertical so that its first pose looks degrees away from the camera. The way it looks is read from the line of
// the hips, which says it too when the body is bent over or lying down.
func Face(ps []skeleton.Pose, degrees float64) {
	if len(ps) == 0 {
		return
	}
	across := ps[0].P[skeleton.LeftLeg].Sub(ps[0].P[skeleton.RightLeg])
	now := math.Atan2(-across[2], across[0]) * 180 / math.Pi
	for i := range ps {
		turned(&ps[i], degrees-now)
	}
}

// away says whether a pose looks farther than degrees from the camera.
func away(p *skeleton.Pose, degrees float64) bool {
	across := p.P[skeleton.LeftLeg].Sub(p.P[skeleton.RightLeg])
	return math.Abs(math.Atan2(-across[2], across[0])) > degrees*math.Pi/180
}

// TurnsItsBack says whether in some moment the figure looks well away from the camera. The model does not always follow
// it there: a depth picture of a back and of a front are nearly the same (try-character-animation).
func TurnsItsBack(ps []skeleton.Pose) bool {
	for i := range ps {
		if away(&ps[i], 135) {
			return true
		}
	}
	return false
}

// SideOrBack says whether in some moment the figure does not show its front: a clip cannot be joined there (the next piece starts from a picture of
// its back, and draws a face over it).
func SideOrBack(ps []skeleton.Pose) bool {
	for i := range ps {
		if away(&ps[i], 90) {
			return true
		}
	}
	return false
}
