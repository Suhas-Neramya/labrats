package masking

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PIIKind names the sort of value a placeholder stands for.
type PIIKind string

const (
	KindNIC       PIIKind = "nic"
	KindPhone     PIIKind = "phone"
	KindPassport  PIIKind = "passport"
	KindExamIndex PIIKind = "exam_index"
	KindVehicle   PIIKind = "vehicle"
	KindTIN       PIIKind = "tin"
	KindBank      PIIKind = "bank_account"
)

// Match is one sensitive value found in text. Key is the canonical form used
// to give equal values (such as an old and a new NIC) the same placeholder.
type Match struct {
	Start, End int
	Kind       PIIKind
	Key        string
}

// Context words, in English, Sinhala and Tamil, that make a bare number sensitive.
const (
	indexWords = `index(?:\s*(?:number|no\.?|#))?|exam(?:ination)?\s*(?:number|no\.?)|දර්ශක\s*අංකය|ඉන්ඩෙක්ස්(?:\s*අංකය)?|சுட்டெண்|சுட்டி\s*எண்`
	tinWords   = `tin(?:\s*(?:number|no\.?))?|tax\s+identification(?:\s+(?:number|no\.?))?|බදු\s*(?:ගෙවන්නාගේ\s*)?හඳුනාගැනීමේ\s*අංකය|வரி\s*அடையாள\s*எண்`
	bankWords  = `account\s*(?:number|no\.?|#)|a/c(?:\s*(?:number|no\.?))?|acc\.?\s*no\.?|ගිණුම(?:්|ේ)\s*අංකය|கணக்கு\s*(?:எண்|இலக்கம்)`
	joiner     = `\s*(?:is|:|=|-|–|යි|ය)?\s*[:=-]?\s*`
	// filler allows up to two short words between a context word and its number, such as the
	// "eka" in "Index number eka 4342456" or the "අංකය" in "TIN අංකය 753069288". Go's \b is ASCII-only, so
	// words are matched with \p{L}\p{M} instead.
	filler = `(?:[\p{L}\p{M}]{1,10}\s*(?:[:=-]\s*)?){0,2}`
)

var (
	nicOld       = regexp.MustCompile(`\b\d{9}[VvXx]\b`)
	nicNew       = regexp.MustCompile(`\b\d{12}\b`)
	nicLookalike = regexp.MustCompile(`\b\d{12,13}\b`)
	phone        = regexp.MustCompile(`(?:\+\s?94|\b0094|\b0)[\s-]?\(?\d{2}\)?[\s-]?\d{3}[\s-]?\d{4}\b`)
	passport     = regexp.MustCompile(`\b[A-Za-z]\d{7}\b`)
	vehicle      = regexp.MustCompile(`\b(?:[A-Z]{2}\s)?[A-Z]{2,3}-\d{4}\b|\b\d{1,3}\s?(?i:sri)\s?\d{4}\b`)
	examIndex    = regexp.MustCompile(`(?:^|[^A-Za-z0-9])(?i:` + indexWords + `)` + joiner + filler + `(\d+)`)
	tinCtx       = regexp.MustCompile(`(?:^|[^A-Za-z0-9])(?i:` + tinWords + `)` + joiner + filler + `(\d+)`)
	bankCtx      = regexp.MustCompile(`(?:^|[^A-Za-z0-9])(?i:` + bankWords + `)` + joiner + `(\d{3,}(?:[ -]\d{3,})*)`)
	nonDigit     = regexp.MustCompile(`\D`)
	sriLankaMob  = regexp.MustCompile(`^7[0-8]\d{7}$`)
	sriLankaTel  = regexp.MustCompile(`^[1-689]\d{8}$`)
)

// notPlate lists letter prefixes that look like a plate but are exam and paperwork terms.
var notPlate = map[string]bool{"GCE": true, "NIC": true, "TIN": true, "SMS": true, "PDF": true, "ISO": true, "RFC": true, "OL": true, "AL": true}

// Detect returns the non-overlapping sensitive values in text, in order.
// Context rules run first, then the more specific formats, so that an
// account number that happens to look like an NIC is masked as an account.
func Detect(text string) []Match {
	var found []Match
	add := func(m Match) {
		for _, f := range found {
			if m.Start < f.End && f.Start < m.End {
				return
			}
		}
		found = append(found, m)
	}
	captured := func(re *regexp.Regexp, kind PIIKind, valid func(string) (string, bool)) {
		for _, loc := range re.FindAllStringSubmatchIndex(text, -1) {
			raw := text[loc[2]:loc[3]]
			if key, ok := valid(raw); ok {
				add(Match{loc[2], loc[3], kind, key})
			}
		}
	}
	digitsBetween := func(lo, hi int) func(string) (string, bool) {
		return func(s string) (string, bool) {
			d := nonDigit.ReplaceAllString(s, "")
			return d, len(d) >= lo && len(d) <= hi
		}
	}
	captured(examIndex, KindExamIndex, digitsBetween(6, 12))
	captured(tinCtx, KindTIN, digitsBetween(9, 13))
	captured(bankCtx, KindBank, digitsBetween(8, 20))
	for _, loc := range nicOld.FindAllStringIndex(text, -1) {
		if key, ok := oldNICKey(text[loc[0]:loc[1]]); ok {
			add(Match{loc[0], loc[1], KindNIC, key})
		}
	}
	thisYear := time.Now().Year()
	for _, loc := range nicNew.FindAllStringIndex(text, -1) {
		if validNIC(text[loc[0]:loc[1]], thisYear) {
			add(Match{loc[0], loc[1], KindNIC, text[loc[0]:loc[1]]})
		}
	}
	for _, loc := range phone.FindAllStringIndex(text, -1) {
		if key, ok := phoneKey(text[loc[0]:loc[1]]); ok {
			add(Match{loc[0], loc[1], KindPhone, key})
		}
	}
	for _, loc := range passport.FindAllStringIndex(text, -1) {
		add(Match{loc[0], loc[1], KindPassport, strings.ToUpper(text[loc[0]:loc[1]])})
	}
	for _, loc := range vehicle.FindAllStringIndex(text, -1) {
		if notPlate[strings.TrimRight(text[loc[0]:loc[1]-5], "-")] {
			continue
		}
		add(Match{loc[0], loc[1], KindVehicle, strings.ToUpper(strings.Join(strings.Fields(text[loc[0]:loc[1]]), ""))})
	}
	// Fail toward masking: a 12 or 13 digit run or a 9 digit + V/X that is not a valid NIC (a typo) is
	// still an identifier, so mask it rather than let it through.
	for _, loc := range nicLookalike.FindAllStringIndex(text, -1) {
		add(Match{loc[0], loc[1], KindNIC, text[loc[0]:loc[1]]})
	}
	for _, loc := range nicOld.FindAllStringIndex(text, -1) {
		add(Match{loc[0], loc[1], KindNIC, strings.ToUpper(text[loc[0]:loc[1]])})
	}
	sort.Slice(found, func(i, j int) bool { return found[i].Start < found[j].Start })
	return found
}

// validNIC checks a 12-digit NIC: year, then a day of year (women add 500).
func validNIC(s string, thisYear int) bool {
	year := atoi(s[:4])
	return year >= 1900 && year <= thisYear && validDay(year, atoi(s[4:7]))
}

func validDay(year, day int) bool {
	if day > 500 {
		day -= 500
	}
	max := 365
	if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
		max = 366
	}
	return day >= 1 && day <= max
}

// oldNICKey validates a 9-digit + V/X NIC and returns its 12-digit form, so
// that the two forms of one NIC share a placeholder.
func oldNICKey(s string) (string, bool) {
	year := 1900 + atoi(s[:2])
	if !validDay(year, atoi(s[2:5])) {
		return "", false
	}
	return "19" + s[:5] + "0" + s[5:9], true
}

// phoneKey accepts Sri Lankan mobile (07x) and landline numbers and returns +94 form.
func phoneKey(s string) (string, bool) {
	d := nonDigit.ReplaceAllString(s, "")
	switch {
	case strings.HasPrefix(d, "0094"):
		d = d[4:]
	case strings.HasPrefix(d, "94") && strings.HasPrefix(strings.TrimSpace(s), "+"):
		d = d[2:]
	case strings.HasPrefix(d, "0"):
		d = d[1:]
	default:
		return "", false
	}
	if sriLankaMob.MatchString(d) || sriLankaTel.MatchString(d) {
		return "+94" + d, true
	}
	return "", false
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s) // callers pass digit-only slices
	return n
}
