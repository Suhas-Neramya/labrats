package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gov-ai/backend/internal/storage/storagetest"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(Config{DataDir: t.TempDir(), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := s.Close(); e != nil {
			t.Error(e)
		}
	})
	return s
}

func TestCredentialEncryptedPrivateAndPersists(t *testing.T) {
	dir, dbURL := t.TempDir(), storagetest.DatabaseURL(t)
	s, err := Open(Config{DataDir: dir, DatabaseURL: dbURL})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	cred, err := s.createCredential("owner-a", credentialInput{ServiceID: "exams", Label: "My login", Username: "private-user", Password: "private-password"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "private-user") || strings.Contains(string(raw), "private-password") {
		t.Fatal("plaintext leaked into the vault key")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	var nonce, ciphertext []byte
	if err = db.QueryRow(`SELECT nonce, ciphertext FROM credentials WHERE id=$1`, cred.ID).Scan(&nonce, &ciphertext); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if strings.Contains(string(ciphertext), "private-user") || strings.Contains(string(ciphertext), "private-password") {
		t.Fatal("plaintext stored in the credentials table")
	}
	s, err = Open(Config{DataDir: dir, DatabaseURL: dbURL})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var gotUser, gotPass string
	err = s.WithCredential(ctx, "owner-a", cred.ID, func(user, pass string) error { gotUser, gotPass = user, pass; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if gotUser != "private-user" || gotPass != "private-password" {
		t.Fatal("credential did not survive restart")
	}
	if err = s.WithCredential(ctx, "owner-b", cred.ID, func(string, string) error { return nil }); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-owner credential access: %v", err)
	}
}

func TestCredentialTamperingAndOwnerBinding(t *testing.T) {
	s := openTestStore(t)
	c, err := s.createCredential("owner-a", credentialInput{ServiceID: "police", Label: "case", Username: "u", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	called := false
	err = s.WithCredential(context.Background(), "owner-a", c.ID, func(string, string) error { called = true; return nil })
	if err != nil || !called {
		t.Fatalf("expected callback: %v", err)
	}
	if _, err = s.db.Exec(`UPDATE credentials SET ciphertext=$1 WHERE owner=$2 AND id=$3`, []byte("tampered"), "owner-a", c.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.WithCredential(context.Background(), "owner-a", c.ID, func(string, string) error { return nil }); err == nil {
		t.Fatal("tampered ciphertext authenticated")
	}
}

func TestDocumentsAreOwnerScopedAtomicPrivateAndDeletable(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	d, err := s.CreateDocument(ctx, "owner-a", "../private.txt", "text/plain", "extracted", []byte("blob"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "private.txt" {
		t.Fatalf("unsafe name retained: %q", d.Name)
	}
	if _, err = s.blobs.Get(ctx, blobKey("owner-a", d.ID)); err != nil {
		t.Fatalf("blob missing: %v", err)
	}
	if _, _, err = s.GetDocument(ctx, "owner-b", d.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-owner read: %v", err)
	}
	if _, err = s.ListDocuments(ctx, "owner-b"); err != nil {
		t.Fatal(err)
	} else if list, _ := s.ListDocuments(ctx, "owner-b"); len(list) != 0 {
		t.Fatalf("cross-owner list: %#v", list)
	}
	got, data, err := s.GetDocument(ctx, "owner-a", d.ID)
	if err != nil || got.Text != "extracted" || string(data) != "blob" {
		t.Fatalf("get document: %#v %q %v", got, data, err)
	}
	if err = s.DeleteDocument(ctx, "owner-b", d.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-owner delete: %v", err)
	}
	if err = s.DeleteDocument(ctx, "owner-a", d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.blobs.Get(ctx, blobKey("owner-a", d.ID)); !errors.Is(err, ErrBlobNotFound) {
		t.Fatalf("blob remains: %v", err)
	}
}

func TestDocumentRejectsOversizeAndNoOwner(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.CreateDocument(context.Background(), "", "x", "text/plain", "", nil); !errors.Is(err, ErrNoOwner) {
		t.Fatalf("missing owner accepted: %v", err)
	}
	if _, err := s.CreateDocument(context.Background(), "owner", "x", "text/plain", "", make([]byte, maxDocumentBytes+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversize accepted: %v", err)
	}
}

func TestSessionCookieExpiresAndOwnerIsNotRequestControlled(t *testing.T) {
	s := openTestStore(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/owner", func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, OwnerID(r.Context())) })
	wrapped := s.SessionMiddleware(mux)
	req := httptest.NewRequest("GET", "/owner", nil)
	req.Header.Set("X-Owner-ID", "attacker")
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)
	owner1 := rec.Body.String()
	cookie := rec.Result().Cookies()[0]
	if owner1 == "" || owner1 == "attacker" || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("bad session setup: owner=%q cookie=%#v", owner1, cookie)
	}
	req = httptest.NewRequest("GET", "/owner", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)
	if rec.Body.String() != owner1 {
		t.Fatal("session did not map to same owner")
	}
	h := sha256Bytes(cookie.Value)
	if _, err := s.db.Exec(`UPDATE sessions SET expires_at=0 WHERE token_hash=$1`, h); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest("GET", "/owner", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)
	if rec.Body.String() == owner1 {
		t.Fatal("expired session was accepted")
	}
}

func sha256Bytes(value string) []byte {
	token, _ := hex.DecodeString(value)
	h := sha256.Sum256(token)
	return h[:]
}

func TestChatRoundTripAndSensitiveA2UIRejected(t *testing.T) {
	s := openTestStore(t)
	mux := http.NewServeMux()
	s.Register(mux)
	wrapped := s.SessionMiddleware(mux)
	request := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		wrapped.ServeHTTP(w, r)
		return w
	}
	first := request("GET", "/api/chats", "", nil)
	cookie := first.Result().Cookies()[0]
	body := `{"id":"chat_1","messages":[{"role":"user","content":"hello"},{"role":"assistant","content":"hi"},{"role":"user","content":"next"}],"lookup":{"id":"lookup"},"a2ui":[{"surface":"safe"}],"documentIds":["doc_1"],"updatedAt":123}`
	put := request("PUT", "/api/chats/chat_1", body, cookie)
	if put.Code != http.StatusNoContent {
		t.Fatalf("chat put status %d: %s", put.Code, put.Body.String())
	}
	get := request("GET", "/api/chats", "", cookie)
	var chats []SavedChat
	if err := json.Unmarshal(get.Body.Bytes(), &chats); err != nil || len(chats) != 1 || chats[0].ID != "chat_1" {
		t.Fatalf("chat round trip %#v, %v", chats, err)
	}
	bad := `{"id":"chat_2","messages":[{"role":"user","content":"hi"}],"a2ui":[{"dataModel":{"indexNumber":"1234"}}],"updatedAt":124}`
	put = request("PUT", "/api/chats/chat_2", bad, cookie)
	if put.Code != 400 {
		t.Fatalf("protected form data persisted: %d %s", put.Code, put.Body.String())
	}
	marked := `{"id":"chat_3","messages":[{"role":"user","content":"hi"}],"a2ui":[{"field":{"sensitive":true,"value":"private-pass"}}],"updatedAt":125}`
	put = request("PUT", "/api/chats/chat_3", marked, cookie)
	if put.Code != 400 {
		t.Fatalf("marked sensitive A2UI value persisted: %d %s", put.Code, put.Body.String())
	}
	other := request("GET", "/api/chats", "", nil)
	var otherChats []SavedChat
	if err := json.Unmarshal(other.Body.Bytes(), &otherChats); err != nil || len(otherChats) != 0 {
		t.Fatalf("cross-owner chat visibility: %#v %v", otherChats, err)
	}
	del := request("DELETE", "/api/chats/chat_1", "", nil)
	if del.Code != http.StatusNotFound {
		t.Fatalf("cross-owner delete status %d", del.Code)
	}
}

func TestCredentialHTTPReturnsMetadataOnly(t *testing.T) {
	s := openTestStore(t)
	mux := http.NewServeMux()
	s.Register(mux)
	wrapped := s.SessionMiddleware(mux)
	get := httptest.NewRecorder()
	wrapped.ServeHTTP(get, httptest.NewRequest("GET", "/api/credentials", nil))
	cookie := get.Result().Cookies()[0]
	r := httptest.NewRequest("POST", "/api/credentials", strings.NewReader(`{"serviceId":"exams","label":"Exams","username":"private-user","password":"private-pass"}`))
	r.AddCookie(cookie)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	wrapped.ServeHTTP(w, r)
	if w.Code != 201 || strings.Contains(w.Body.String(), "private-user") || strings.Contains(w.Body.String(), "private-pass") {
		t.Fatalf("unsafe credential response %d %s", w.Code, w.Body.String())
	}
}

// Saved chats keep the A2UI form the user was looking at. Every surface the
// builder emits must pass the protected-value check, so a form definition never
// carries a key the store treats as a private value.
func TestChatSavesEveryBuiltA2UISurface(t *testing.T) {
	s := openTestStore(t)
	mux := http.NewServeMux()
	s.Register(mux)
	wrapped := s.SessionMiddleware(mux)
	first := httptest.NewRecorder()
	wrapped.ServeHTTP(first, httptest.NewRequest("GET", "/api/chats", nil))
	cookie := first.Result().Cookies()[0]
	for _, name := range []string{"exam_choose_exam", "exam_choose_year", "exam_ready", "doenets_services"} {
		surface, err := os.ReadFile("../a2ui/testdata/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		body := `{"id":"chat_` + name + `","messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"form"}],"a2ui":` + string(surface) + `,"updatedAt":1}`
		r := httptest.NewRequest("PUT", "/api/chats/chat_"+name, strings.NewReader(body))
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		wrapped.ServeHTTP(w, r)
		if w.Code != http.StatusNoContent {
			t.Errorf("%s was rejected as a saved surface: %d %s", name, w.Code, w.Body.String())
		}
	}
}

func TestSavedChatHoldsOnlyPlaceholders(t *testing.T) {
	s := openTestStore(t)
	mux := http.NewServeMux()
	s.Register(mux)
	wrapped := s.SessionMiddleware(mux)
	request := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		wrapped.ServeHTTP(w, r)
		return w
	}
	cookie := request("GET", "/api/chats", "", nil).Result().Cookies()[0]
	body := `{"id":"chat_1","messages":[{"role":"user","content":"NIC 912345678V"},{"role":"assistant","content":"Call 1911"}],"updatedAt":123}`
	if put := request("PUT", "/api/chats/chat_1", body, cookie); put.Code != http.StatusNoContent {
		t.Fatalf("put %d %s", put.Code, put.Body.String())
	}
	var chats []SavedChat
	if err := json.Unmarshal(request("GET", "/api/chats", "", cookie).Body.Bytes(), &chats); err != nil || len(chats) != 1 {
		t.Fatalf("%v %v", chats, err)
	}
	user, assistant := chats[0].Messages[0].Content, chats[0].Messages[1].Content
	if strings.Contains(user, "912345678") || !strings.Contains(user, "⟦pii:nic:") || assistant != "Call 1911" {
		t.Fatalf("user=%q assistant=%q", user, assistant)
	}
	h := user[strings.Index(user, "⟦"):]
	if v, err := s.Masker().Unmask(t.Context(), h); err != nil || v.Text != "912345678V" {
		t.Fatalf("unmask %+v %v", v, err)
	}
	if del := request("DELETE", "/api/chats/chat_1", "", cookie); del.Code != http.StatusNoContent {
		t.Fatalf("delete %d", del.Code)
	}
	if _, err := s.Masker().Unmask(t.Context(), h); err == nil {
		t.Fatal("mapping outlived its chat")
	}
}

func TestMigrationsRunOnceAndSurviveReopen(t *testing.T) {
	dir, dbURL := t.TempDir(), storagetest.DatabaseURL(t)
	for i := 0; i < 2; i++ {
		s, err := Open(Config{DataDir: dir, DatabaseURL: dbURL})
		if err != nil {
			t.Fatal(err)
		}
		var n int
		if err = s.db.QueryRow(`SELECT count(*) FROM schema_migrations`).Scan(&n); err != nil || n != len(migrations) {
			t.Fatalf("applied %d of %d migrations: %v", n, len(migrations), err)
		}
		s.Close()
	}
}

func TestChatsAndDocumentsSurviveRestart(t *testing.T) {
	dir, dbURL := t.TempDir(), storagetest.DatabaseURL(t)
	s, err := Open(Config{DataDir: dir, DatabaseURL: dbURL})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	d, err := s.CreateDocument(ctx, "owner-a", "a.txt", "text/plain", "text", []byte("blob"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`INSERT INTO chats(owner,id,body,updated_at) VALUES('owner-a','c1','{"id":"c1"}',1)`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(Config{DataDir: dir, DatabaseURL: dbURL})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, data, err := s.GetDocument(ctx, "owner-a", d.ID); err != nil || string(data) != "blob" {
		t.Fatalf("document after restart: %q %v", data, err)
	}
	var n int
	if err = s.db.QueryRow(`SELECT count(*) FROM chats WHERE owner='owner-a'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("chat after restart: %d %v", n, err)
	}
}

func TestDocumentTextWithNULAndBadUTF8IsStored(t *testing.T) {
	s := openTestStore(t)
	d, err := s.CreateDocument(context.Background(), "owner-a", "bad\x00name\xff.txt", "text/plain", "a\x00b\xffc", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Text != "abc" || d.Name != "badname.txt" {
		t.Fatalf("not cleaned: %q %q", d.Text, d.Name)
	}
}

// Production wiring: the vault key comes from the environment and documents live in a
// bucket, so a new instance (a redeploy) still reads what the old one wrote.
func TestOpenWithVaultKeyAndBucketSurvivesRestart(t *testing.T) {
	if os.Getenv("STORAGE_EMULATOR_HOST") == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("STORAGE_EMULATOR_HOST is required in CI")
		}
		t.Skip("STORAGE_EMULATOR_HOST not set; run make test-backend")
	}
	ctx := context.Background()
	cfg := Config{DatabaseURL: storagetest.DatabaseURL(t), VaultKey: []byte(strings.Repeat("k", 32)), BlobBucket: "govai-test-open"}
	b, err := NewGCSBlobs(ctx, cfg.BlobBucket)
	if err != nil {
		t.Fatal(err)
	}
	if err = b.client.Bucket(cfg.BlobBucket).Create(ctx, "test", nil); err != nil && !strings.Contains(err.Error(), "409") {
		t.Fatal(err)
	}
	b.Close()
	first, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	d, err := first.CreateDocument(ctx, "owner-a", "a.txt", "text/plain", "text", []byte("blob"))
	if err != nil {
		t.Fatal(err)
	}
	first.Close()
	second, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if _, data, err := second.GetDocument(ctx, "owner-a", d.ID); err != nil || string(data) != "blob" {
		t.Fatalf("after restart: %q %v", data, err)
	}
	if _, err = Open(Config{DatabaseURL: cfg.DatabaseURL, VaultKey: []byte("short"), BlobBucket: cfg.BlobBucket}); err == nil {
		t.Fatal("short vault key accepted")
	}
}
