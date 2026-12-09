package a2ui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const goodLayout = `{"components":[
 {"id":"root","component":"Column","children":["card"]},
 {"id":"card","component":"Card","child":"body"},
 {"id":"body","component":"Column","children":["title","who","rule","subjects","note"],"align":"start"},
 {"id":"title","component":"Text","text":"### Your results"},
 {"id":"who","component":"Row","children":["exam","year"],"justify":"spaceBetween"},
 {"id":"exam","component":"Text","text":{"@path":"/result/exam"}},
 {"id":"year","component":"Text","text":{"@path":"/result/year"},"variant":"caption"},
 {"id":"rule","component":"Divider"},
 {"id":"subjects","component":"List","children":{"componentId":"line","path":"/result/subjects"}},
 {"id":"line","component":"Row","children":["subject","grade"],"justify":"spaceBetween"},
 {"id":"subject","component":"Text","text":{"@path":"subject"}},
 {"id":"grade","component":"Text","text":{"@path":"grade"}},
 {"id":"note","component":"Text","text":{"@path":"/result/details"},"variant":"caption"}]}`

var sampleResult = ResultData{Exam: "G.C.E. Advanced Level", Year: "2025(2026)", CandidateName: "Nimali Perera", Details: "Z-score 1.2",
	Subjects: []ResultSubject{{"Physics", "A"}, {"Chemistry", "B"}}}

func TestParseLayoutBindsResultOnTheServer(t *testing.T) {
	layout, err := ParseLayout([]byte(goodLayout))
	if err != nil {
		t.Fatal(err)
	}
	messages, err := layout.Bind(sampleResult)
	if err != nil || Validate(messages) != nil {
		t.Fatalf("bind: %v", err)
	}
	var out struct {
		CreateSurface struct {
			SurfaceID  string
			DataModel  map[string]any
			Components []map[string]any
		}
	}
	if err := json.Unmarshal(messages[0], &out); err != nil || !strings.HasPrefix(out.CreateSurface.SurfaceID, "exam_result_") {
		t.Fatalf("surface %v %v", out, err)
	}
	result := out.CreateSurface.DataModel["result"].(map[string]any)
	if result["name"] != "Nimali Perera" || len(result["subjects"].([]any)) != 2 {
		t.Fatalf("data model %v", result)
	}
	tree, _ := json.Marshal(out.CreateSurface.Components)
	for _, secret := range []string{"Nimali", "Physics", "Z-score", "2025"} {
		if strings.Contains(string(tree), secret) {
			t.Fatalf("component tree holds %q", secret)
		}
	}
}

func TestParseLayoutRejectsUnsafeTrees(t *testing.T) {
	var deepComps []string
	for i := 1; i < 10; i++ {
		deepComps = append(deepComps, fmt.Sprintf(`{"id":"n%d","component":"Column","children":["n%d"]}`, i, i+1))
	}
	cases := map[string]string{
		"unknown component": `{"components":[{"id":"root","component":"Column","children":["b"]},{"id":"b","component":"Button","child":"root"}]}`,
		"image":             `{"components":[{"id":"root","component":"Column","children":["b"]},{"id":"b","component":"Image","url":"https://x.test/a.png"}]}`,
		"private literal":   `{"components":[{"id":"root","component":"Column","children":["b"]},{"id":"b","component":"Text","text":"Index 12345678"}]}`,
		"long literal":      `{"components":[{"id":"root","component":"Column","children":["b"]},{"id":"b","component":"Text","text":"` + strings.Repeat("a", 61) + `"}]}`,
		"unknown path":      `{"components":[{"id":"root","component":"Column","children":["b"]},{"id":"b","component":"Text","text":{"@path":"/index"}}]}`,
		"relative outside":  `{"components":[{"id":"root","component":"Column","children":["b"]},{"id":"b","component":"Text","text":{"@path":"grade"}}]}`,
		"list as text":      `{"components":[{"id":"root","component":"Column","children":["b"]},{"id":"b","component":"Text","text":{"@path":"/result/subjects"}}]}`,
		"bad template path": `{"components":[{"id":"root","component":"Column","children":["l"]},{"id":"l","component":"List","children":{"componentId":"t","path":"/index"}},{"id":"t","component":"Text","text":"x"}]}`,
		"link":              `{"components":[{"id":"root","component":"Column","children":["b"]},{"id":"b","component":"Text","text":"Pay at www.gov-pay.example"}]}`,
		"call as text":      `{"components":[{"id":"root","component":"Column","children":["b"]},{"id":"b","component":"Text","text":{"@call":"formatString","args":{"value":"${/index}"}}}]}`,
		"extra key":         `{"components":[{"id":"root","component":"Column","children":["b"]},{"id":"b","component":"Text","text":"x","action":{}}]}`,
		"bad enum":          `{"components":[{"id":"root","component":"Column","children":[],"align":"weird"}]}`,
		"cycle":             `{"components":[{"id":"root","component":"Column","children":["a"]},{"id":"a","component":"Column","children":["root"]}]}`,
		"orphan":            `{"components":[{"id":"root","component":"Column","children":[]},{"id":"a","component":"Text","text":"x"}]}`,
		"no root":           `{"components":[{"id":"a","component":"Text","text":"x"}]}`,
		"extra top key":     `{"components":[{"id":"root","component":"Column","children":[]}],"dataModel":{"a":1}}`,
		"too deep":          `{"components":[{"id":"root","component":"Column","children":["n1"]},` + strings.Join(deepComps, ",") + `,{"id":"n10","component":"Text","text":"x"}]}`,
	}
	for name, input := range cases {
		if _, err := ParseLayout([]byte(input)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestParseLayoutCapsComponentCount(t *testing.T) {
	var ids, comps []string
	for i := 0; i < maxLayoutComponents; i++ {
		id := fmt.Sprintf("t%d", i)
		ids = append(ids, `"`+id+`"`)
		comps = append(comps, `{"id":"`+id+`","component":"Text","text":"x"}`)
	}
	input := `{"components":[{"id":"root","component":"Column","children":[` + strings.Join(ids, ",") + `]},` + strings.Join(comps, ",") + `]}`
	if _, err := ParseLayout([]byte(input)); err == nil {
		t.Fatal("accepted more than the component cap")
	}
}

func TestBindRefusesLiteralThatRepeatsAValue(t *testing.T) {
	layout, err := ParseLayout([]byte(`{"components":[{"id":"root","component":"Column","children":["a"]},{"id":"a","component":"Text","text":"Hello nimali perera"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if messages, err := layout.Bind(sampleResult); err == nil || messages != nil {
		t.Fatal("layout repeating the candidate name was bound")
	}
}

func TestResultSchemaHasNoValues(t *testing.T) {
	encoded, _ := json.Marshal(ResultSchema())
	if !strings.Contains(string(encoded), "/result/subjects") || strings.Contains(string(encoded), "Nimali") {
		t.Fatal(string(encoded))
	}
}

func TestRepeatsValueIsWholeWordAndUnicodeAware(t *testing.T) {
	for text, want := range map[string]bool{"Chart": false, "Particulars": false, "Hello Art": true, "art!": true, "ගණිතය ප්‍රතිඵල": true, "Annual": false} {
		value := "Art"
		if strings.Contains(text, "ගණිතය") {
			value = "ගණිතය"
		}
		if value == "Art" && text == "Annual" {
			value = "Ann"
		}
		if got := repeatsValue(text, value); got != want {
			t.Errorf("repeatsValue(%q, %q) = %v", text, value, got)
		}
	}
}

func TestParseLayoutCountsCharactersNotBytes(t *testing.T) {
	label := strings.Repeat("ප", maxLayoutLiteral)
	input := `{"components":[{"id":"root","component":"Column","children":["b"]},{"id":"b","component":"Text","text":"` + label + `"}]}`
	if _, err := ParseLayout([]byte(input)); err != nil {
		t.Fatal(err)
	}
}
