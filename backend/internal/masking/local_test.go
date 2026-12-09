package masking

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeGate struct {
	score float64
	err   error
	calls []string
}

func (f *fakeGate) Score(_ context.Context, text string) (float64, error) {
	f.calls = append(f.calls, text)
	return f.score, f.err
}

// fakeExtractor finds each listed value in the text, like a model would, labelled as given.
type fakeExtractor struct {
	find  [][2]string // label, value
	spans []Span      // used as is when set
	err   error
	calls int
}

func (f *fakeExtractor) Extract(_ context.Context, text string) ([]Span, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	if f.spans != nil {
		return f.spans, nil
	}
	var out []Span
	for _, lv := range f.find {
		if i := strings.Index(text, lv[1]); i >= 0 {
			out = append(out, Span{Start: i, End: i + len(lv[1]), Label: lv[0]})
		}
	}
	return out, nil
}

func localMasker(t *testing.T, g *fakeGate, e *fakeExtractor) (Masker, *memVault) {
	t.Helper()
	s, v := newMasker(t)
	m, err := WithLocalModels(s, g, e, 0.05)
	if err != nil {
		t.Fatal(err)
	}
	return m, v
}

func TestLocalMasksNameAddressAndDOBSharingTheStore(t *testing.T) {
	e := &fakeExtractor{find: [][2]string{{"PERSON", "Nimal Perera"}, {"ADDRESS", "12 Temple Road, Kandy"}, {"DATE", "4 May 1990"}}}
	m, _ := localMasker(t, &fakeGate{score: 0.9}, e)
	in := "I am Nimal Perera of 12 Temple Road, Kandy, born 4 May 1990, NIC 912345678V."
	out, err := m.Mask(t.Context(), scope, in)
	if err != nil {
		t.Fatal(err)
	}
	bare := placeholderRE.ReplaceAllString(out, "") // random ids can contain digits such as 1990
	for _, raw := range []string{"Nimal", "Temple", "1990", "912345678"} {
		if strings.Contains(bare, raw) {
			t.Fatalf("raw %q left: %s", raw, out)
		}
	}
	holders := placeholderRE.FindAllString(out, -1)
	if len(holders) != 4 {
		t.Fatalf("placeholders=%d in %s", len(holders), out)
	}
	val, err := m.Unmask(t.Context(), holders[0])
	if err != nil || val.Text != "Nimal Perera" || val.Kind != KindName {
		t.Fatalf("val=%+v err=%v", val, err)
	}
}

func TestLocalGateBelowThresholdSkipsExtractorButKeepsLayer1(t *testing.T) {
	e := &fakeExtractor{find: [][2]string{{"PERSON", "Kamal"}}}
	m, _ := localMasker(t, &fakeGate{score: 0.01}, e)
	out, err := m.Mask(t.Context(), scope, "Kamal asks about NIC 912345678V")
	if err != nil {
		t.Fatal(err)
	}
	if e.calls != 0 || !strings.HasPrefix(out, "Kamal asks about NIC ⟦pii:nic:") {
		t.Fatalf("extractor calls=%d out=%q", e.calls, out)
	}
}

func TestLocalCleanQuestionIsUnchanged(t *testing.T) {
	m, _ := localMasker(t, &fakeGate{score: 0}, &fakeExtractor{})
	const q = "How do I apply for an O/L re-scrutiny in 2025(2026)?"
	if out, err := m.Mask(t.Context(), scope, q); err != nil || out != q {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestLocalModelsSeeTheRawTextOnceEach(t *testing.T) {
	g, e := &fakeGate{score: 1}, &fakeExtractor{}
	m, _ := localMasker(t, g, e)
	if _, err := m.Mask(t.Context(), scope, "I am Kamal, NIC 912345678V"); err != nil {
		t.Fatal(err)
	}
	if len(g.calls) != 1 || g.calls[0] != "I am Kamal, NIC 912345678V" || e.calls != 1 {
		t.Fatalf("gate calls=%q extractor calls=%d", g.calls, e.calls)
	}
}

func TestLocalLayer1TypeWinsForIDs(t *testing.T) {
	text := "my NIC is 912345678V ok"
	i := strings.Index(text, "912345678V")
	for _, label := range []string{"PHONE", "BANK_ACCOUNT", "PERSON"} {
		e := &fakeExtractor{spans: []Span{{Start: i, End: i + 10, Label: label}}}
		m, _ := localMasker(t, &fakeGate{score: 1}, e)
		out, err := m.Mask(t.Context(), scope, text)
		if err != nil || strings.Count(out, "⟦pii:") != 1 || !strings.Contains(out, "⟦pii:nic:") {
			t.Fatalf("label %s: out=%q err=%v", label, out, err)
		}
	}
}

func TestLocalWiderExtractorSpanCoversLayer1Value(t *testing.T) {
	text := "NIC 912345678V ok"
	e := &fakeExtractor{spans: []Span{{Start: 0, End: 14, Label: "NIC"}}}
	m, _ := localMasker(t, &fakeGate{score: 1}, e)
	out, err := m.Mask(t.Context(), scope, text)
	if err != nil || strings.Contains(out, "NIC") || strings.Contains(placeholderRE.ReplaceAllString(out, ""), "9123") || !strings.Contains(out, "⟦pii:nic:") || !strings.HasSuffix(out, " ok") {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestLocalOverlappingExtractorSpansBecomeOne(t *testing.T) {
	text := "Nimal Perera here"
	e := &fakeExtractor{spans: []Span{{0, 5, "PERSON"}, {0, 12, "PERSON"}, {6, 12, "PERSON"}}}
	m, _ := localMasker(t, &fakeGate{score: 1}, e)
	out, err := m.Mask(t.Context(), scope, text)
	if err != nil || strings.Count(out, "⟦pii:") != 1 || !strings.HasSuffix(out, " here") {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestLocalSamePersonGetsOnePlaceholder(t *testing.T) {
	text := "Nimal Perera met Nimal Perera"
	e := &fakeExtractor{spans: []Span{{0, 12, "PERSON"}, {17, 29, "PERSON"}}}
	m, _ := localMasker(t, &fakeGate{score: 1}, e)
	out, err := m.Mask(t.Context(), scope, text)
	h := placeholderRE.FindAllString(out, -1)
	if err != nil || len(h) != 2 || h[0] != h[1] {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestLocalNeverMasksYearLabelsOrExistingPlaceholders(t *testing.T) {
	m, _ := localMasker(t, &fakeGate{score: 1}, &fakeExtractor{})
	s := m.(*Local).Service
	id, err := s.placeholder(t.Context(), scope, Match{Kind: KindName, Key: "kamal"}, "Kamal")
	if err != nil {
		t.Fatal(err)
	}
	holder := format(KindName, id)
	text := "2025(2026) O/L results of " + holder + " please"
	e := &fakeExtractor{spans: []Span{
		{0, 10, "PASSWORD"},
		{strings.Index(text, holder), strings.Index(text, holder) + 6, "NIC"},
		{strings.Index(text, holder) + 10, strings.Index(text, holder) + 20, "PHONE"},
	}}
	m.(*Local).extractor = e
	out, err := m.Mask(t.Context(), scope, text)
	if err != nil || out != text {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestLocalIgnoresLabelsThatAreNotPersonalData(t *testing.T) {
	e := &fakeExtractor{find: [][2]string{{"ORG", "Department"}, {"TIME", "10 am"}, {"DESIGNATION", "Principal"}, {"LINK", "doenets.lk"}}}
	m, _ := localMasker(t, &fakeGate{score: 1}, e)
	const in = "Principal at Department, 10 am, doenets.lk"
	if out, err := m.Mask(t.Context(), scope, in); err != nil || out != in {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestLocalMasksNonASCIIByteOffsets(t *testing.T) {
	text := "මගේ නම කමල් පෙරේරා ය"
	name := "කමල් පෙරේරා"
	i := strings.Index(text, name)
	m, _ := localMasker(t, &fakeGate{score: 1}, &fakeExtractor{spans: []Span{{i, i + len(name), "PERSON"}}})
	out, err := m.Mask(t.Context(), scope, text)
	if err != nil || strings.Contains(out, "කමල්") || !strings.HasPrefix(out, "මගේ නම ⟦pii:name:") || !strings.HasSuffix(out, "⟧ ය") {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestLocalFailsClosed(t *testing.T) {
	text := "I am Kamal"
	for name, c := range map[string]struct {
		g *fakeGate
		e *fakeExtractor
	}{
		"gate error":         {&fakeGate{err: errors.New("503")}, &fakeExtractor{}},
		"extractor error":    {&fakeGate{score: 1}, &fakeExtractor{err: errors.New("timeout")}},
		"span past the text": {&fakeGate{score: 1}, &fakeExtractor{spans: []Span{{5, 99, "PERSON"}}}},
		"negative span":      {&fakeGate{score: 1}, &fakeExtractor{spans: []Span{{-1, 3, "PERSON"}}}},
		"empty span":         {&fakeGate{score: 1}, &fakeExtractor{spans: []Span{{3, 3, "PERSON"}}}},
		"span splits a rune": {&fakeGate{score: 1}, &fakeExtractor{spans: []Span{{0, 1, "PERSON"}}}},
	} {
		t.Run(name, func(t *testing.T) {
			in := text
			if name == "span splits a rune" {
				in = "කමල්"
			}
			m, _ := localMasker(t, c.g, c.e)
			if out, err := m.Mask(t.Context(), scope, in); err == nil || out != "" {
				t.Fatalf("out=%q err=%v", out, err)
			}
		})
	}
}

func TestLocalVaultFailureRefuses(t *testing.T) {
	e := &fakeExtractor{find: [][2]string{{"PERSON", "Kamal"}}}
	m, v := localMasker(t, &fakeGate{score: 1}, e)
	v.err = errors.New("disk full")
	if out, err := m.Mask(t.Context(), scope, "I am Kamal"); err == nil || out != "" {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestLocalResultIsCachedPerMessage(t *testing.T) {
	g := &fakeGate{score: 0}
	m, _ := localMasker(t, g, &fakeExtractor{})
	for range 3 {
		if _, err := m.Mask(t.Context(), scope, "hello there"); err != nil {
			t.Fatal(err)
		}
	}
	if len(g.calls) != 1 {
		t.Fatalf("gate called %d times", len(g.calls))
	}
}

func TestLocalCacheIsPerChat(t *testing.T) {
	g := &fakeGate{score: 0}
	m, _ := localMasker(t, g, &fakeExtractor{})
	for _, sc := range []Scope{scope, {OwnerID: scope.OwnerID, ChatID: "other"}} {
		if _, err := m.Mask(t.Context(), sc, "hello there"); err != nil {
			t.Fatal(err)
		}
	}
	if len(g.calls) != 2 {
		t.Fatalf("gate called %d times", len(g.calls))
	}
}

func TestWithLocalModelsWiring(t *testing.T) {
	s, _ := newMasker(t)
	if m, err := WithLocalModels(s, nil, nil, 0); err != nil || m != Masker(s) {
		t.Fatal("no models should return the plain service")
	}
	if _, err := WithLocalModels(s, &fakeGate{}, nil, 0); err == nil {
		t.Fatal("gate without extractor accepted")
	}
	if _, err := WithLocalModels(failingBase{}, &fakeGate{}, &fakeExtractor{}, 0); err == nil {
		t.Fatal("foreign masker accepted")
	}
	m, err := WithLocalModels(s, &fakeGate{}, &fakeExtractor{}, 7)
	if err != nil || m.(*Local).threshold != DefaultGateThreshold {
		t.Fatalf("bad threshold not replaced: %v", err)
	}
}

type failingBase struct{ Masker }

func TestLocalTouchingProtectedTextStillMasksTheRest(t *testing.T) {
	text := "Nimal Perera 2025(2026) results"
	e := &fakeExtractor{spans: []Span{{0, 23, "PERSON"}}}
	m, _ := localMasker(t, &fakeGate{score: 1}, e)
	out, err := m.Mask(t.Context(), scope, text)
	if err != nil || strings.Contains(out, "Nimal") || !strings.Contains(out, "2025(2026) results") {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestLocalRefusesTextBeyondTheModelLimit(t *testing.T) {
	m, _ := localMasker(t, &fakeGate{}, &fakeExtractor{})
	if out, err := m.Mask(t.Context(), scope, strings.Repeat("a ", MaxLocalText)); err == nil || out != "" {
		t.Fatalf("out len=%d err=%v", len(out), err)
	}
}

// Every label of the pinned extractor (tools/pii-models/pins.json) is either masked or left alone on purpose.
func TestExtractorLabelsAreAllAccountedFor(t *testing.T) {
	ignored := map[string]bool{"ACCOUNT_TYPE": true, "AGE": true, "DESIGNATION": true, "DISEASE": true, "GENDER": true,
		"LINK": true, "ORG": true, "QUALIFICATION": true, "RACE": true, "RELIGION": true, "TIME": true}
	labels := []string{"ACCOUNT_TYPE", "ADDRESS", "AGE", "BANK_ACCOUNT", "CARD_NUMBER", "DATE", "DESIGNATION", "DISEASE", "EMAIL",
		"GENDER", "LINK", "LOCATION", "NIC", "ORG", "PASSWORD", "PERSON", "PHONE", "QUALIFICATION", "RACE", "RELIGION", "TIME", "USERNAME"}
	for _, l := range labels {
		if _, masked := extractorKinds[l]; !masked && !ignored[l] {
			t.Errorf("label %s is neither masked nor deliberately ignored", l)
		}
		if _, masked := extractorKinds[l]; masked && ignored[l] {
			t.Errorf("label %s is both", l)
		}
	}
}
