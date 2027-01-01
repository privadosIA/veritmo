package looks

import (
	"slices"
	"strings"
)

// A drawing is searched only if the thing is known at a glance, drawn with one weight of line and nothing else. These were seen among what the usual words
// of songs gave, and they stay out of the search; they can still be drawn by name.

// carriers end the name of a drawing that is something else carrying a little sign: a calendar with a heart, a bell with a key.
var carriers = []string{"-heart", "-star", "-key", "-flame", "-lock", "-shield", "-smile"}

// families are drawings that are all signs of a screen, a device or a diagram.
var families = []string{"file", "mood", "circuit", "keyframe", "topology", "square", "wave", "battery", "device", "devices", "map", "browser", "picture-in", "clock-hour",
	"car-fan", "face", "hand", "cloud", "database", "folder", "building", "home", "zodiac", "table", "navigation", "focus", "lens", "location", "video", "tag", "window", "sun", "eye",
	"cell-signal", "coin", "brightness", "phone", "photo", "plane", "clock", "calendar", "car", "lock", "mail", "moon", "door", "exposure", "solar", "temperature", "world",
	"server", "camera", "cash", "bell", "book", "play-card", "receipt", "umbrella-closed"}

// known are the ones of those families and endings that are a thing.
var known = strings.Fields(`heart heart-broken star key lock home eye window sun hand-stop cloud cloud-rain cloud-snow cloud-storm building-castle building-lighthouse
	building-bridge building-skyscraper map face-mask coin coins phone plane clock car car-suv car-off-road lock lock-open mail mail-opened moon moon-stars door camera bell bell-ringing book
	cash cash-banknote`)

var dubious = strings.Fields(`address-book air-traffic-control airpods-l alarm-smoke alarm-snooze article bolt-off broadcast bubble cannabis chair-director circle circle-dot
	clipboard-smile compass crosshair curling current-location dental dental-broken drop-circle ear-scan exchange exposure external-link flare geometry gps grid-pattern
	haze haze-moon hdr lane list-tree lunar-node macro maximize minimize new-section page-break paint prism-light receipt repeat report-money ripple road road-sign mist
	sandbox shadow storm subtask sunrise sunset sunset-2 tabs tilde track transform uv-index viewfinder voice voice-2 wall waveform wind-electricity wood twig
	air-conditioning air-conditioning-disabled airpods-r alarm-average aperture beach-bag bed-flat binary-tree binary-tree-2 circle-asterisk circle-play circle-stop
	circles-dots clef-staff cliff-jumping command credit-card-hand deaf dialpad disc email-stamp emergency-bed engine fish-christianity fish-bone flood growth
	health-recognition heart-rate-monitor heart-handshake hexagon-asterisk history history-toggle hourglass-low keyframes live-photo live-view load-balancer
	michelin-star-green option pacman parking paywall playlist recharging record-mail robot-face self-hosting shield-half smart-home snowflake-sun swipe target-2
	tilt-shift timezone vacuum-cleaner vaccine-bottle wash-hand wiper wiper-wash
	augmented-reality augmented-reality-2 automatic-gearbox manual-gearbox businessplan credit-card cube-send circle transaction-euro transaction-yen transaction-yuan moneybag-move
	player-play player-skip-back player-stop player-track-next player-track-prev playlist-add repeat-once parking-circle parking-meter
	octahedron status-change podium tournament scuba-diving waterpolo play-volleyball soccer-field file-music star-half sticker-smile`)

// banned are never drawn for anybody: tobacco, what is smoked or vaped, and drugs, medicines and syringes among them.
var banned = strings.Fields(`smoking smoking-no lighter cannabis pill pills capsule capsule-horizontal vaccine vaccine-bottle medicine-syrup prescription`)

// recognised says whether a drawing may be an answer of the search.
func recognised(name string) bool {
	if slices.Contains(banned, name) {
		return false
	}
	if slices.Contains(known, name) {
		return true
	}
	if slices.Contains(dubious, name) {
		return false
	}
	for _, end := range carriers {
		if strings.HasSuffix(name, end) {
			return false
		}
	}
	for _, family := range families {
		if name == family || strings.HasPrefix(name, family+"-") {
			return false
		}
	}
	return true
}
