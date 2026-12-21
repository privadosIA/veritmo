package story

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"veritmo/internal/project/config"
)

// shotcheck.go: the check of a made shot-prompt project (openspec change import-timed-shot-prompt, 2.3). The length of a line is an estimate (2.5 words a second),
// so after the clips are made Whisper reads what each clip says and this says which line was cut by the end of its clip, or was not said. It is not a blocker of
// the import: the person regenerates that clip or moves the cut.

// saidRe finds the lines the model is asked to say in a clip's prompt (BuildShot writes them as `says: "…"` and `says clearly, in <language>: "…"`).
var saidRe = regexp.MustCompile(`says(?: clearly, in [A-Za-z]+)?: "([^"]*)"`)

// ExpectedLines are the lines the video model is asked to say in a scene, in order: the ones of its prompt (the off-screen lines a Chatbox voice says are mixed
// afterwards and are not in the model's audio).
func ExpectedLines(sc config.Scene) []string {
	var out []string
	for _, m := range saidRe.FindAllStringSubmatch(sc.MotionPrompt, -1) {
		if strings.TrimSpace(m[1]) != "" {
			out = append(out, m[1])
		}
	}
	return out
}

// CheckSpeech compares the lines a clip was asked to say with what Whisper heard in it and says, for each line, what is wrong with it: said whole (nothing is
// returned), cut at its end (the clip ended before the line did: the usual fault of a line placed across a join) or not said. heard is the text of the transcript.
func CheckSpeech(scene string, expected []string, heard string) []string {
	h := speechTokens(heard)
	var out []string
	for _, line := range expected {
		e := speechTokens(line)
		if len(e) == 0 {
			continue
		}
		matched := orderedMatches(e, h)
		found := 0
		last := -1
		for i, ok := range matched {
			if ok {
				found++
				last = i
			}
		}
		switch {
		case found == len(e) || len(e) >= 8 && len(e)-found <= 1: // a long line may lose a word to the spelling of Whisper; a short one may not
			continue
		case found == 0:
			out = append(out, fmt.Sprintf("scene %s: the line «%s» was not heard in the clip", scene, line))
		case last < len(e)-1 && allTrailing(matched, last):
			out = append(out, fmt.Sprintf("scene %s: the line «%s» was cut at its end (heard «%s», missing «%s»): the clip ended before the line did; regenerate it or move the cut",
				scene, line, strings.Join(e[:last+1], " "), strings.Join(e[last+1:], " ")))
		default:
			out = append(out, fmt.Sprintf("scene %s: the line «%s» was only partly heard (%d of %d words)", scene, line, found, len(e)))
		}
	}
	return out
}

// allTrailing says every unmatched token is after the last matched one (nothing is missing in the middle).
func allTrailing(matched []bool, last int) bool {
	for i := 0; i <= last; i++ {
		if !matched[i] {
			return false
		}
	}
	return true
}

// orderedMatches says, for each token of want, whether it is in have in the same order (the longest common subsequence, a word that differs by one letter
// counting as the same: Whisper spells what it hears).
func orderedMatches(want, have []string) []bool {
	n, m := len(want), len(have)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			switch {
			case sameWord(want[i], have[j]):
				dp[i][j] = dp[i+1][j+1] + 1
			case dp[i+1][j] >= dp[i][j+1]:
				dp[i][j] = dp[i+1][j]
			default:
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	out := make([]bool, n)
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case sameWord(want[i], have[j]) && dp[i][j] == dp[i+1][j+1]+1:
			out[i] = true
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

// sameWord is equality of two normalised words, or a difference of one letter in words of four letters or more.
func sameWord(a, b string) bool {
	if a == b {
		return true
	}
	ra, rb := []rune(a), []rune(b)
	if len(ra) < 4 || len(rb) < 4 || len(ra)-len(rb) > 1 || len(rb)-len(ra) > 1 {
		return false
	}
	i, diff := 0, 0
	j := 0
	for i < len(ra) && j < len(rb) {
		if ra[i] == rb[j] {
			i++
			j++
			continue
		}
		diff++
		if diff > 1 {
			return false
		}
		switch {
		case len(ra) > len(rb):
			i++
		case len(rb) > len(ra):
			j++
		default:
			i++
			j++
		}
	}
	return diff+(len(ra)-i)+(len(rb)-j) <= 1
}

var accents = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "à", "a", "è", "e", "ì", "i", "ò", "o", "ù", "u")

// speechTokens are the words of a text lower-cased, without accents or punctuation.
func speechTokens(s string) []string {
	s = accents.Replace(strings.ToLower(s))
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}
