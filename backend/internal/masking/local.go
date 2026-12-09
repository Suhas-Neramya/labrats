package masking

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// Kinds that the local extractor can add to the layer 1 kinds.
const (
	KindName    PIIKind = "name"
	KindAddress PIIKind = "address"
	KindDOB     PIIKind = "dob"
	KindOther   PIIKind = "other"
)

// DefaultGateThreshold is the gate score at or above which a message goes to the extractor.
// Keep it low: a gate miss is a leak. At 0.05 the gate caught every sensitive held-out benchmark message.
const DefaultGateThreshold = 0.05

// Gate says how likely a text is to hold personal data. It runs locally, on the raw text.
type Gate interface {
	Score(ctx context.Context, text string) (float64, error)
}

// Span is one value found by the extractor. Start and End are byte offsets into the text.
type Span struct {
	Start, End int
	Label      string
}

// Extractor finds personal values in a text. It runs locally, on the raw text.
type Extractor interface {
	Extract(ctx context.Context, text string) ([]Span, error)
}

// extractorKinds maps the extractor's labels to placeholder kinds. Labels not listed (organisations,
// designations, gender, times, links, account types and so on) are not personal data for masking.
var extractorKinds = map[string]PIIKind{
	"PERSON": KindName, "ADDRESS": KindAddress, "LOCATION": KindAddress, "DATE": KindDOB,
	"NIC": KindNIC, "PHONE": KindPhone, "BANK_ACCOUNT": KindBank, "CARD_NUMBER": KindBank,
	"EMAIL": KindOther, "PASSWORD": KindOther, "USERNAME": KindOther,
}

// idKinds are the kinds layer 1 recognises by format and checksum. When layer 1 and the extractor
// cover the same text, layer 1's kind wins, because the extractor often mislabels IDs.
var idKinds = map[PIIKind]bool{
	KindNIC: true, KindPhone: true, KindPassport: true, KindExamIndex: true,
	KindVehicle: true, KindTIN: true, KindBank: true,
}

// yearLabel is an exam year such as 2025(2026). It is copied exactly, never masked.
var yearLabel = regexp.MustCompile(`\d{4}\s?\(\d{4}\)`)

// Local runs the Go rules (layer 1) and the local models (layer 2) on the same raw text and masks the union.
type Local struct {
	*Service
	gate      Gate
	extractor Extractor
	threshold float64

	mu    sync.Mutex
	cache map[string]string
}

var _ Masker = (*Local)(nil)

const localCacheLimit = 256

// MaxLocalText is the longest text sent to the local models, in bytes. It matches the sidecar's limit (200000 characters).
const MaxLocalText = 200000

// WithLocalModels adds the local gate and extractor to base, which must be the *Service from New
// (as returned by the store). With no gate and no extractor it returns base unchanged.
func WithLocalModels(base Masker, gate Gate, extractor Extractor, threshold float64) (Masker, error) {
	if gate == nil && extractor == nil {
		return base, nil
	}
	if gate == nil || extractor == nil {
		return nil, errors.New("masking layer 2 needs both a gate and an extractor")
	}
	s, ok := base.(*Service)
	if !ok {
		return nil, errors.New("masking layer 2 needs the placeholder service")
	}
	if threshold <= 0 || threshold >= 1 {
		threshold = DefaultGateThreshold
	}
	return &Local{Service: s, gate: gate, extractor: extractor, threshold: threshold, cache: map[string]string{}}, nil
}

// Mask fails closed: any model error, timeout or answer it cannot read returns an error and no text.
func (l *Local) Mask(ctx context.Context, scope Scope, text string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return l.Service.Mask(ctx, scope, text)
	}
	if scope.OwnerID == "" || scope.ChatID == "" {
		return "", errors.New("masking needs an owner and a chat")
	}
	ck := l.cacheKey(scope, text)
	if out, ok := l.cached(ck); ok {
		return out, nil
	}
	if len(text) > MaxLocalText {
		return "", errors.New("masking: text too long for the local models")
	}
	matches := Detect(text)
	score, err := l.gate.Score(ctx, text)
	if err != nil {
		return "", fmt.Errorf("masking gate: %w", err)
	}
	if score >= l.threshold {
		spans, err := l.extractor.Extract(ctx, text)
		if err != nil {
			return "", fmt.Errorf("masking extractor: %w", err)
		}
		extra, err := extractorMatches(text, spans)
		if err != nil {
			return "", err
		}
		matches = mergeMatches(text, matches, extra)
	}
	out, err := l.Service.maskMatches(ctx, scope, text, matches)
	if err != nil {
		return "", err
	}
	l.store(ck, out)
	return out, nil
}

// extractorMatches turns extractor spans into matches. A span outside the text is an error (the model
// answered about something else), so the message is refused rather than half masked.
func extractorMatches(text string, spans []Span) ([]Match, error) {
	protected := protectedRanges(text)
	var out []Match
	for _, sp := range spans {
		if sp.Start < 0 || sp.End > len(text) || sp.Start >= sp.End || !utf8.ValidString(text[sp.Start:sp.End]) {
			return nil, errors.New("masking extractor: span outside the text")
		}
		kind, ok := extractorKinds[strings.ToUpper(sp.Label)]
		if !ok {
			continue
		}
		// Mask what lies outside protected text; a span that merely touches a placeholder or year label still counts.
		for _, piece := range subtractRanges(sp.Start, sp.End, protected) {
			raw := text[piece[0]:piece[1]]
			if utf8.RuneCountInString(strings.TrimSpace(raw)) < 2 {
				continue
			}
			out = append(out, Match{Start: piece[0], End: piece[1], Kind: kind, Key: normalizeKey(raw)})
		}
	}
	return out, nil
}

// protectedRanges are the byte ranges the extractor must not touch: placeholders already in the text
// (stored documents are masked again) and year labels.
func protectedRanges(text string) [][2]int {
	var out [][2]int
	for _, re := range []*regexp.Regexp{placeholderRE, yearLabel} {
		for _, loc := range re.FindAllStringIndex(text, -1) {
			out = append(out, [2]int{loc[0], loc[1]})
		}
	}
	return out
}

// subtractRanges returns the parts of [start, end) that lie outside every range.
func subtractRanges(start, end int, ranges [][2]int) [][2]int {
	pieces := [][2]int{{start, end}}
	for _, r := range ranges {
		var next [][2]int
		for _, p := range pieces {
			if r[1] <= p[0] || p[1] <= r[0] {
				next = append(next, p)
				continue
			}
			if p[0] < r[0] {
				next = append(next, [2]int{p[0], r[0]})
			}
			if r[1] < p[1] {
				next = append(next, [2]int{r[1], p[1]})
			}
		}
		pieces = next
	}
	return pieces
}

func normalizeKey(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

type source struct {
	Match
	fromL1 bool
}

// mergeMatches unions layer 1 matches and extractor matches. Overlapping ranges become one range that
// covers all of them. The kind is layer 1's when it found an ID there, otherwise the first one in the group.
// A merged range equal to a layer 1 match keeps that match's key, so an old and a new NIC still share a placeholder.
func mergeMatches(text string, l1, ext []Match) []Match {
	items := make([]source, 0, len(l1)+len(ext))
	for _, m := range l1 {
		items = append(items, source{m, true})
	}
	for _, m := range ext {
		items = append(items, source{m, false})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Start != items[j].Start {
			return items[i].Start < items[j].Start
		}
		return items[i].End > items[j].End
	})
	var out []Match
	for i := 0; i < len(items); {
		group, end := []source{items[i]}, items[i].End
		j := i + 1
		for ; j < len(items) && items[j].Start < end; j++ {
			group = append(group, items[j])
			end = max(end, items[j].End)
		}
		merged := Match{Start: group[0].Start, End: end, Kind: group[0].Kind, Key: normalizeKey(text[group[0].Start:end])}
		for _, g := range group {
			if !g.fromL1 {
				continue
			}
			if idKinds[g.Kind] {
				merged.Kind = g.Kind
			}
			if g.Start == merged.Start && g.End == merged.End {
				merged.Key = g.Key
			}
		}
		out = append(out, merged)
		i = j
	}
	return out
}

func (l *Local) cacheKey(scope Scope, text string) string {
	mac := hmac.New(sha256.New, l.fpKey)
	mac.Write([]byte("l2\x00" + scope.OwnerID + "\x00" + scope.ChatID + "\x00" + text))
	return string(mac.Sum(nil))
}

func (l *Local) cached(k string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	v, ok := l.cache[k]
	return v, ok
}

func (l *Local) store(k, v string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.cache) >= localCacheLimit {
		clear(l.cache)
	}
	l.cache[k] = v
}
