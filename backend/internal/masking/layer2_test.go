package masking

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeModel struct {
	calls    []string // "instruction|text"
	classify string
	extract  string
	err      error
}

func (f *fakeModel) GenerateJSON(_ context.Context, instruction, text string) (string, error) {
	f.calls = append(f.calls, instruction+"|"+text)
	if f.err != nil {
		return "", f.err
	}
	if instruction == classifyInstruction {
		return f.classify, nil
	}
	return f.extract, nil
}

func layered(t *testing.T, f *fakeModel) (Masker, *memVault) {
	t.Helper()
	s, v := newMasker(t)
	m, err := WithLayer2(s, f)
	if err != nil {
		t.Fatal(err)
	}
	return m, v
}

func TestLayer2MasksNameAndAddressSharingTheStore(t *testing.T) {
	f := &fakeModel{classify: `{"sensitive":true}`,
		extract: `{"values":[{"kind":"name","text":"Nimal Perera"},{"kind":"address","text":"12 Temple Road, Kandy"},{"kind":"dob","text":"4 May 1990"}]}`}
	m, _ := layered(t, f)
	in := "I am Nimal Perera of 12 Temple Road, Kandy, born 4 May 1990, NIC 912345678V. Nimal Perera again."
	out, err := m.Mask(t.Context(), scope, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"Nimal", "Temple", "1990", "912345678"} {
		if strings.Contains(out, raw) {
			t.Fatalf("raw %q left: %s", raw, out)
		}
	}
	names := placeholderRE.FindAllString(out, -1)
	if len(names) != 5 {
		t.Fatalf("placeholders=%d in %s", len(names), out)
	}
	val, err := m.Unmask(t.Context(), names[0])
	if err != nil || val.Text != "Nimal Perera" || val.Kind != KindName {
		t.Fatalf("val=%+v err=%v", val, err)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "912345678") {
			t.Fatalf("layer 1 value reached the model: %s", c)
		}
	}
}

func TestLayer2NotSensitiveSkipsExtraction(t *testing.T) {
	f := &fakeModel{classify: `{"sensitive":false}`}
	m, _ := layered(t, f)
	out, err := m.Mask(t.Context(), scope, "How do I apply for re-scrutiny?")
	if err != nil || out != "How do I apply for re-scrutiny?" || len(f.calls) != 1 {
		t.Fatalf("out=%q err=%v calls=%d", out, err, len(f.calls))
	}
}

func TestLayer2CallCarriesOnlyInstructionAndText(t *testing.T) {
	f := &fakeModel{classify: `{"sensitive":true}`, extract: `{"values":[{"kind":"name","text":"Kamal"}]}`}
	m, _ := layered(t, f)
	if _, err := m.Mask(t.Context(), scope, "I am Kamal"); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		if !strings.HasSuffix(c, "|I am Kamal") || strings.Contains(c, scope.ChatID) || strings.Contains(c, scope.OwnerID) {
			t.Fatalf("call carries more than the text: %q", c)
		}
	}
}

func TestLayer2FailsClosed(t *testing.T) {
	for name, f := range map[string]*fakeModel{
		"error":           {err: errors.New("503")},
		"bad json":        {classify: `nope`},
		"no verdict":      {classify: `{}`},
		"bad extract":     {classify: `{"sensitive":true}`, extract: `<html>`},
		"extract failure": {classify: `{"sensitive":true}`, err: nil, extract: ``},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := layered(t, f)
			if out, err := m.Mask(t.Context(), scope, "I am Kamal"); err == nil || out != "" {
				t.Fatalf("out=%q err=%v", out, err)
			}
		})
	}
}

func TestLayer2NeverRewritesInsidePlaceholders(t *testing.T) {
	f := &fakeModel{classify: `{"sensitive":true}`, extract: `{"values":[{"kind":"other","text":"pii"},{"kind":"weird","text":"Kamal"},{"kind":"name","text":"K"}]}`}
	m, _ := layered(t, f)
	out, err := m.Mask(t.Context(), scope, "Kamal NIC 912345678V")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "⟦pii:nic:") || strings.Contains(out, "Kamal") || !strings.Contains(out, "⟦pii:other:") {
		t.Fatalf("out=%q", out)
	}
	if _, err := m.UnmaskArgs(t.Context(), map[string]any{"x": out}); err != nil {
		t.Fatal(err)
	}
}

func TestLayer2SensitiveButNothingMaskedRefuses(t *testing.T) {
	for name, extract := range map[string]string{
		"empty list":         `{"values":[]}`,
		"value not in text":  `{"values":[{"kind":"name","text":"Somebody Else"}]}`,
		"one of two missing": `{"values":[{"kind":"name","text":"Kamal"},{"kind":"name","text":"Somebody Else"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := layered(t, &fakeModel{classify: `{"sensitive":true}`, extract: extract})
			if out, err := m.Mask(t.Context(), scope, "I am Kamal"); err == nil || out != "" {
				t.Fatalf("out=%q err=%v", out, err)
			}
		})
	}
}

func TestLayer2VaultFailureRefuses(t *testing.T) {
	f := &fakeModel{classify: `{"sensitive":true}`, extract: `{"values":[{"kind":"name","text":"Kamal"}]}`}
	m, v := layered(t, f)
	v.err = errors.New("disk full")
	if out, err := m.Mask(t.Context(), scope, "I am Kamal"); err == nil || out != "" {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestLayer2ResultIsCachedPerMessage(t *testing.T) {
	f := &fakeModel{classify: `{"sensitive":false}`}
	m, _ := layered(t, f)
	for range 3 {
		if _, err := m.Mask(t.Context(), scope, "hello there"); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.calls) != 1 {
		t.Fatalf("model called %d times", len(f.calls))
	}
}

func TestWithLayer2NilModelKeepsLayer1(t *testing.T) {
	s, _ := newMasker(t)
	if m, err := WithLayer2(s, nil); err != nil || m != Masker(s) {
		t.Fatal("nil model should return the plain service")
	}
	if _, err := WithLayer2(failingBase{}, &fakeModel{}); err == nil {
		t.Fatal("foreign masker accepted")
	}
}

type failingBase struct{ Masker }

func TestLayer2ModelFromEnv(t *testing.T) {
	get := func(v string) func(string) string { return func(string) string { return v } }
	if got := Layer2ModelFromEnv(get("")); got != "gemini-3.5-flash-lite" {
		t.Fatalf("default = %q", got)
	}
	if got := Layer2ModelFromEnv(get("  custom-model ")); got != "custom-model" {
		t.Fatalf("override = %q", got)
	}
}
