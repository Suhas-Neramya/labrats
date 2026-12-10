package masking

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestDetectTable(t *testing.T) {
	cases := []struct {
		name, text string
		kind       PIIKind // empty: nothing may be found
		value      string
	}{
		{"nic old en", "My NIC is 912345678V please help", KindNIC, "912345678V"},
		{"nic old lowercase x", "nic 912345678x", KindNIC, "912345678x"},
		{"nic new en", "NIC 199123405678 expired", KindNIC, "199123405678"},
		{"nic female day 500+", "NIC 199173405678", KindNIC, "199173405678"},
		{"nic si", "මගේ ජාතික හැඳුනුම්පත 912345678V වේ", KindNIC, "912345678V"},
		{"nic ta", "என் அடையாள அட்டை 199123405678 ஆகும்", KindNIC, "199123405678"},
		{"nic bad day now masked (typo)", "NIC 913705678V", KindNIC, "913705678V"},
		{"nic bad day new now masked (typo)", "199199905678", KindNIC, "199199905678"},
		{"nic day 366 in a common year now masked (typo)", "NIC 873665678V", KindNIC, "873665678V"},
		{"nic too long now masked (typo)", "1991234056789", KindNIC, "1991234056789"},
		{"nic thirteen digits typo", "Hi My Nic is 1220934811234", KindNIC, "1220934811234"},
		{"phone mobile local", "call me on 0771234567", KindPhone, "0771234567"},
		{"phone mobile spaced", "call 077 123 4567 now", KindPhone, "077 123 4567"},
		{"phone intl", "reach +94 77 123 4567", KindPhone, "+94 77 123 4567"},
		{"phone 0094", "0094771234567", KindPhone, "0094771234567"},
		{"phone landline", "office 011-2345678", KindPhone, "011-2345678"},
		{"phone si", "මගේ දුරකථන අංකය 0712345678 වේ", KindPhone, "0712345678"},
		{"phone ta", "என் தொலைபேசி 0712345678", KindPhone, "0712345678"},
		{"phone not sri lankan", "+1 415 555 0123", "", ""},
		{"hotline is not a phone", "dial 1911 for help", "", ""},
		{"passport", "passport N1234567 lost", KindPassport, "N1234567"},
		{"passport si", "ගමන් බලපත්‍රය N1234567 වේ", KindPassport, "N1234567"},
		{"passport too short", "N123456", "", ""},
		{"index en", "my index number is 1234567", KindExamIndex, "1234567"},
		{"index short word", "Index No: 12345678", KindExamIndex, "12345678"},
		{"index si", "මගේ දර්ශක අංකය 1234567", KindExamIndex, "1234567"},
		{"index ta", "என் சுட்டெண் 1234567", KindExamIndex, "1234567"},
		{"digits without context", "there were 1234567 votes", "", ""},
		{"vehicle", "my car CAB-1234 broke", KindVehicle, "CAB-1234"},
		{"vehicle province", "WP CAB-1234", KindVehicle, "WP CAB-1234"},
		{"vehicle old", "bus 62 Sri 1234", KindVehicle, "62 Sri 1234"},
		{"vehicle si", "වාහන අංකය KV-4321 වේ", KindVehicle, "KV-4321"},
		{"tin", "my TIN is 123456789", KindTIN, "123456789"},
		{"tin si", "බදු හඳුනාගැනීමේ අංකය 123456789", KindTIN, "123456789"},
		{"tin ta", "வரி அடையாள எண் 123456789", KindTIN, "123456789"},
		{"tin no context", "ref 123456789 filed", "", ""},
		{"bank en", "account number 1234 5678 9012", KindBank, "1234 5678 9012"},
		{"bank a/c", "a/c no: 001234567890", KindBank, "001234567890"},
		{"bank si", "ගිණුම් අංකය 001234567890", KindBank, "001234567890"},
		{"bank ta", "கணக்கு எண் 001234567890", KindBank, "001234567890"},
		{"bank too short", "account number 1234", "", ""},
		{"context word inside a longer word", "Martin 123456789 and Austin 0112345678x", "", ""},
		{"index longer than usual now masked (typo)", "index number 12345678901", KindExamIndex, "12345678901"},
		{"bank stops at prose digits", "account number 1234 5678 and 55 apples", KindBank, "1234 5678"},
		{"exam term is not a plate", "GCE-2023 and OL-2023", "", ""},
		// Go's \b is ASCII-only: IDs touching Sinhala or Tamil letters, punctuation or each other must still be found.
		{"nic old glued to si suffix", "මගේ හැඳුනුම්පත 912345678Vයි", KindNIC, "912345678V"},
		{"nic new glued to si suffix", "අංකය200012345678යි", KindNIC, "200012345678"},
		{"nic new after si word, no space", "සුදු200012345678", KindNIC, "200012345678"},
		{"nic ta colon and full stop", "எண்:200012345678.", KindNIC, "200012345678"},
		{"nic ta old", "என் NIC 912345678V ஆகும்", KindNIC, "912345678V"},
		{"nic singlish", "Mage NIC eka 912345678V, kohomada?", KindNIC, "912345678V"},
		{"nic after si text and before en", "ජාතික හැඳුනුම්පත 912345678V is mine", KindNIC, "912345678V"},
		{"phone glued to si word", "දුරකථන0771234567යි", KindPhone, "0771234567"},
		{"phone ta word then number", "மொபைல் 0771234567 ஆகும்", KindPhone, "0771234567"},
		{"passport after ta text", "என் கடவுச்சீட்டு N1234567 ஆகும்", KindPassport, "N1234567"},
		{"vehicle after ta text", "என் வாகனம் CAB-1234 ஆகும்", KindVehicle, "CAB-1234"},
		// Context word, then up to two filler words, then the number.
		{"tin si filler word", "මගේ TIN අංකය 753069288. වාර්ෂික ප්\u200dරකාශය", KindTIN, "753069288"},
		{"tin ta filler word", "என் TIN எண் 498009313. ஆண்டு", KindTIN, "498009313"},
		{"tin singlish filler word", "Mage TIN eka 108444998. Annual return", KindTIN, "108444998"},
		{"tin en filler word", "my TIN number is 108444998", KindTIN, "108444998"},
		{"index singlish filler words", "Index number eka 4342456.", KindExamIndex, "4342456"},
		{"index no filler", "Index no eka 4342456", KindExamIndex, "4342456"},
		{"index si filler", "ඉන්ඩෙක්ස් අංකය මගේ 4342456", KindExamIndex, "4342456"},
		{"index ta filler", "சுட்டெண் என்னுடையது 4342456", KindExamIndex, "4342456"},
		{"tin filler needs the number to follow", "TIN eka is a tax thing, 2025 filing", "", ""},
		{"index filler stops at three words", "index of all the results 1234567", "", ""},
		{"plain question", "How do I apply for an O/L re-scrutiny in 2025(2026)?", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Detect(c.text)
			if c.kind == "" {
				if len(got) != 0 {
					t.Fatalf("found %+v in %q", got, c.text)
				}
				return
			}
			if len(got) != 1 || got[0].Kind != c.kind || c.text[got[0].Start:got[0].End] != c.value {
				t.Fatalf("Detect(%q)=%+v; want %s %q", c.text, got, c.kind, c.value)
			}
		})
	}
}

func TestOldAndNewNICShareKey(t *testing.T) {
	a, b := Detect("912345678V"), Detect("199123405678")
	if len(a) != 1 || len(b) != 1 || a[0].Key != b[0].Key {
		t.Fatalf("keys differ: %+v %+v", a, b)
	}
}

type memVault struct {
	mu   sync.Mutex
	recs map[string]Record
	err  error
}

func (v *memVault) Put(_ context.Context, r Record) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.err != nil {
		return "", v.err
	}
	for _, e := range v.recs {
		if e.Scope == r.Scope && string(e.Fingerprint) == string(r.Fingerprint) {
			return e.ID, nil
		}
	}
	if v.recs == nil {
		v.recs = map[string]Record{}
	}
	v.recs[r.ID] = r
	return r.ID, nil
}

func (v *memVault) Get(_ context.Context, id string) (Record, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	r, ok := v.recs[id]
	if !ok {
		return Record{}, ErrUnknownHandle
	}
	return r, nil
}

func newMasker(t *testing.T) (*Service, *memVault) {
	t.Helper()
	v := &memVault{}
	m, err := New(v, []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	return m, v
}

var scope = Scope{OwnerID: "owner-1", ChatID: "chat-1"}

func TestMaskReusesPlaceholderAndLinksNICForms(t *testing.T) {
	m, _ := newMasker(t)
	ctx := t.Context()
	out, err := m.Mask(ctx, scope, "old 912345678V new 199123405678 again 912345678v")
	if err != nil {
		t.Fatal(err)
	}
	ph := placeholderRE.FindAllString(out, -1)
	if len(ph) != 3 || ph[0] != ph[1] || ph[1] != ph[2] {
		t.Fatalf("want one shared placeholder, got %q", out)
	}
	if strings.Contains(out, "9123") || strings.Contains(out, "1991") {
		t.Fatalf("raw value left: %q", out)
	}
	other, _ := m.Mask(ctx, Scope{OwnerID: "owner-1", ChatID: "chat-2"}, "912345678V")
	if other == ph[0] {
		t.Fatal("placeholder reused across chats")
	}
	otherOwner, _ := m.Mask(ctx, Scope{OwnerID: "owner-2", ChatID: "chat-1"}, "912345678V")
	if otherOwner == ph[0] {
		t.Fatal("placeholder reused across owners")
	}
}

func TestMaskKeepsSurroundingTextAndKinds(t *testing.T) {
	m, _ := newMasker(t)
	out, err := m.Mask(t.Context(), scope, "NIC 912345678V and phone 0771234567.")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "NIC ⟦pii:nic:") || !strings.Contains(out, " and phone ⟦pii:phone:") || !strings.HasSuffix(out, "⟧.") {
		t.Fatalf("masked=%q", out)
	}
}

func TestPlaceholderIsRandomAndNotDerivedFromValue(t *testing.T) {
	a, _ := newMasker(t)
	b, _ := newMasker(t)
	x, _ := a.Mask(t.Context(), scope, "0771234567")
	y, _ := b.Mask(t.Context(), scope, "0771234567")
	if x == y {
		t.Fatalf("placeholders are deterministic: %q", x)
	}
	if !placeholderRE.MatchString(x) {
		t.Fatalf("bad shape %q", x)
	}
}

func TestStoredMappingIsEncrypted(t *testing.T) {
	m, v := newMasker(t)
	if _, err := m.Mask(t.Context(), scope, "NIC 912345678V"); err != nil {
		t.Fatal(err)
	}
	for _, r := range v.recs {
		if strings.Contains(string(r.Sealed), "912345678") || strings.Contains(string(r.Fingerprint), "912345678") {
			t.Fatal("plaintext in stored record")
		}
	}
}

func TestUnmaskAndUnmaskArgs(t *testing.T) {
	m, _ := newMasker(t)
	ctx := t.Context()
	out, _ := m.Mask(ctx, scope, "912345678V")
	val, err := m.Unmask(ctx, out)
	if err != nil || val.Text != "912345678V" || val.Kind != KindNIC || val.OwnerID != "owner-1" || val.ChatID != "chat-1" {
		t.Fatalf("val=%+v err=%v", val, err)
	}
	args, err := m.UnmaskArgs(ctx, map[string]any{"nic": out, "n": 3, "list": []any{"id " + out}, "nested": map[string]any{"x": out}})
	if err != nil {
		t.Fatal(err)
	}
	if args["nic"] != "912345678V" || args["n"] != 3 || args["list"].([]any)[0] != "id 912345678V" || args["nested"].(map[string]any)["x"] != "912345678V" {
		t.Fatalf("args=%v", args)
	}
	if _, err = m.Unmask(ctx, "⟦pii:nic:00000000000000000000000000000000⟧"); err == nil {
		t.Fatal("unknown handle resolved")
	}
	if _, err = m.UnmaskArgs(ctx, map[string]any{"a": "⟦pii:nic:00000000000000000000000000000000⟧"}); err == nil {
		t.Fatal("unknown placeholder in args accepted")
	}
}

func TestMaskFailsClosed(t *testing.T) {
	m, v := newMasker(t)
	v.err = errors.New("disk full")
	if out, err := m.Mask(t.Context(), scope, "NIC 912345678V"); err == nil || out != "" {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if _, err := m.Mask(t.Context(), Scope{}, "hello"); err == nil {
		t.Fatal("missing scope accepted")
	}
}
