package chat

import (
	"crypto/sha256"
	"regexp"
	"strings"
	"time"
)

const (
	historyBytes    = 4000
	replyTTL        = 5 * time.Minute
	replyEntries    = 256
	cacheableLength = 200
)

// recentHistory keeps the newest whole exchanges within historyBytes. The latest
// exchange is always kept so follow-up questions retain their referent.
func recentHistory(history []Message) []Message {
	start, size := len(history), 0
	for start >= 2 {
		size += len(history[start-2].Content) + len(history[start-1].Content)
		if size > historyBytes && start < len(history) {
			break
		}
		start -= 2
	}
	return history[start:]
}

// Index numbers, NICs, phone numbers and email addresses never reach the cache.
var personal = regexp.MustCompile(`[0-9](?:[ -]?[0-9]){4,}|@`)

// replyKey returns a cache key for a short, standalone public question. Only a
// hash of the question is retained, and only an identical question can match.
func replyKey(messages []Message, docs []DocumentContext, language string) (string, bool) {
	if len(messages) != 1 || len(docs) > 0 {
		return "", false
	}
	question := strings.ToLower(strings.Join(strings.Fields(messages[0].Content), " "))
	if len(question) > cacheableLength || personal.MatchString(question) {
		return "", false
	}
	sum := sha256.Sum256([]byte(language + "\x00" + question))
	return string(sum[:]), true
}
