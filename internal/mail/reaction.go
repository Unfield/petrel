package mail

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ReactionType is the MIME type of an emoji reaction, as Gmail sends and
// shows them: a short reply whose multipart/alternative holds, beside
// its text, {"emoji":"👍","version":1}. Other mail programs show the text.
const ReactionType = "text/vnd.google.email-reaction+json"

// Reaction returns s as a reaction emoji, or "" if it isn't one: a single
// emoji (with its modifiers and joiners), no letters or digits.
func Reaction(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 32 || !utf8.ValidString(s) {
		return ""
	}
	for _, r := range s {
		if r < 0x80 || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
			return ""
		}
	}
	return s
}

// reactionOf reads a reaction part's emoji.
func reactionOf(body []byte) string {
	var v struct {
		Emoji   string `json:"emoji"`
		Version int    `json:"version"`
	}
	if json.Unmarshal(body, &v) != nil || v.Version != 1 {
		return ""
	}
	return Reaction(v.Emoji)
}

// reactionPart is a reaction's JSON part.
func reactionPart(emoji string) []byte {
	b, _ := json.Marshal(map[string]any{"emoji": emoji, "version": 1})
	return b
}
