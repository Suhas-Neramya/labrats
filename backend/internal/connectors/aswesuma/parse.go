package aswesuma

import (
	"html"
	"regexp"
	"strings"
)

// Outcome is what the portal said about one search. Private; UI only.
type Outcome struct {
	Found  bool
	Fields []Field // label/value pairs shown by the portal, in order
}

const maxValue = 200

type Field struct{ Label, Value string }

var (
	tagRE      = regexp.MustCompile(`(?s)<[^>]*>`)
	detailsRE  = regexp.MustCompile(`(?s)<dl[^>]*class="[^"]*household-details[^"]*"[^>]*>(.*?)</dl>`)
	pairRE     = regexp.MustCompile(`(?s)<dt[^>]*>(.*?)</dt>\s*<dd[^>]*>(.*?)</dd>`)
	notFoundRE = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*alert[^"]*"[^>]*>(.*?)</div>`)
)

// Only labels in this list leave the parser; names, addresses and bank
// account numbers on the page are dropped.
var shownLabels = map[string]bool{
	"Category": true, "Eligibility": true, "Verified": true,
	"Appeals": true, "Objections": true, "Payable status": true,
}

func parseResult(page []byte) (Outcome, error) {
	s := string(page)
	if m := detailsRE.FindStringSubmatch(s); m != nil {
		var out Outcome
		seen := map[string]bool{}
		for _, p := range pairRE.FindAllStringSubmatch(m[1], -1) {
			label, value := clean(p[1]), clean(p[2])
			if shownLabels[label] && !seen[label] && value != "" && len(value) <= maxValue {
				seen[label] = true
				out.Fields = append(out.Fields, Field{label, value})
			}
		}
		if len(out.Fields) == 0 {
			return Outcome{}, ErrPageChanged
		}
		out.Found = true
		return out, nil
	}
	if m := notFoundRE.FindStringSubmatch(s); m != nil && strings.EqualFold(strings.TrimSuffix(clean(m[1]), "."), "no result found") {
		return Outcome{}, nil
	}
	return Outcome{}, ErrPageChanged // includes portal validation errors: we validated first
}

func clean(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tagRE.ReplaceAllString(s, " "))), " ")
}
