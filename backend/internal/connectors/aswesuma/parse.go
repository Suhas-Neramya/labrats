package aswesuma

import (
	"html"
	"regexp"
	"strings"
)

// Outcome is what the portal said about one search. Only whether a record
// exists leaves the parser; the private fields on the page are not kept.
type Outcome struct{ Found bool }

var (
	tagRE      = regexp.MustCompile(`(?s)<[^>]*>`)
	detailsRE  = regexp.MustCompile(`(?s)<dl[^>]*class="[^"]*household-details[^"]*"[^>]*>(.*?)</dl>`)
	pairRE     = regexp.MustCompile(`(?s)<dt[^>]*>(.*?)</dt>\s*<dd[^>]*>(.*?)</dd>`)
	notFoundRE = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*alert[^"]*"[^>]*>(.*?)</div>`)
)

// A result counts as found only when the page shows one of these labels, so a
// changed layout fails closed instead of reporting a record.
var knownLabels = map[string]bool{
	"Category": true, "Eligibility": true, "Verified": true,
	"Appeals": true, "Objections": true, "Payable status": true,
}

func parseResult(page []byte) (Outcome, error) {
	s := string(page)
	if m := detailsRE.FindStringSubmatch(s); m != nil {
		for _, p := range pairRE.FindAllStringSubmatch(m[1], -1) {
			if knownLabels[clean(p[1])] && clean(p[2]) != "" {
				return Outcome{Found: true}, nil
			}
		}
		return Outcome{}, ErrPageChanged
	}
	if m := notFoundRE.FindStringSubmatch(s); m != nil && strings.EqualFold(strings.TrimSuffix(clean(m[1]), "."), "no result found") {
		return Outcome{}, nil
	}
	return Outcome{}, ErrPageChanged // includes portal validation errors: we validated first
}

func clean(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tagRE.ReplaceAllString(s, " "))), " ")
}
