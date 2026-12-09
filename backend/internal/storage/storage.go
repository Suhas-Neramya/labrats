package storage

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gov-ai/backend/internal/masking"
	_ "modernc.org/sqlite"
)

const (
	maxDocumentBytes = 10 << 20
	maxChatBytes     = 1 << 20
	sessionCookie    = "govai_session"
	sessionAge       = 30 * 24 * time.Hour
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid data")
	ErrNoOwner  = errors.New("owner session required")
	ErrTooLarge = errors.New("data exceeds size limit")
	chatIDRE    = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
	serviceIDs  = map[string]bool{"exams": true, "ird": true, "police": true, "registrar": true}
)

type Store struct {
	db      *sql.DB
	root    string
	docsDir string
	key     []byte
	masker  *masking.Service
}

type Document struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	MIME      string `json:"mime"`
	Size      int64  `json:"size"`
	Text      string `json:"text"`
	CreatedAt int64  `json:"createdAt"`
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type SavedChat struct {
	ID          string            `json:"id"`
	Messages    []ChatMessage     `json:"messages"`
	Lookup      json.RawMessage   `json:"lookup,omitempty"`
	A2UI        []json.RawMessage `json:"a2ui,omitempty"`
	DocumentIDs []string          `json:"documentIds,omitempty"`
	UpdatedAt   int64             `json:"updatedAt"`
}

type Credential struct {
	ID string `json:"id"`
	// Handle is the unguessable reference connectors resolve (see credential_handles.go).
	Handle    string `json:"handle"`
	ServiceID string `json:"serviceId"`
	Label     string `json:"label"`
	CreatedAt int64  `json:"createdAt"`
}

type sessionOwnerKey struct{}

func Open(dir string) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, fmt.Errorf("storage directory is required")
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	if err = os.Chmod(root, 0700); err != nil {
		return nil, err
	}
	key, err := loadOrCreateKey(filepath.Join(root, "vault.key"))
	if err != nil {
		return nil, err
	}
	docsDir := filepath.Join(root, "documents")
	if err = os.MkdirAll(docsDir, 0700); err != nil {
		return nil, err
	}
	if err = os.Chmod(docsDir, 0700); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(root, "govai.sqlite")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(`PRAGMA synchronous=FULL`); err != nil {
		db.Close()
		return nil, err
	}
	if err = migrate(db); err == nil {
		err = migratePlaceholders(db)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	if err = migrateJobs(db); err != nil {
		db.Close()
		return nil, err
	}
	if err = os.Chmod(dbPath, 0600); err != nil {
		db.Close()
		return nil, err
	}
	masker, err := masking.New(placeholderVault{db}, key)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, root: root, docsDir: docsDir, key: key, masker: masker}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func migrate(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS sessions (
		token_hash BLOB PRIMARY KEY, owner TEXT NOT NULL, expires_at INTEGER NOT NULL
	);
	CREATE INDEX IF NOT EXISTS sessions_expiry ON sessions(expires_at);
	CREATE TABLE IF NOT EXISTS chats (
		owner TEXT NOT NULL, id TEXT NOT NULL, body BLOB NOT NULL, updated_at INTEGER NOT NULL,
		PRIMARY KEY(owner,id)
	);
	CREATE TABLE IF NOT EXISTS documents (
		owner TEXT NOT NULL, id TEXT NOT NULL, name TEXT NOT NULL, mime TEXT NOT NULL,
		size INTEGER NOT NULL, text TEXT NOT NULL, created_at INTEGER NOT NULL,
		PRIMARY KEY(owner,id)
	);
	CREATE TABLE IF NOT EXISTS credentials (
		owner TEXT NOT NULL, id TEXT NOT NULL, service_id TEXT NOT NULL, label TEXT NOT NULL,
		created_at INTEGER NOT NULL, nonce BLOB NOT NULL, ciphertext BLOB NOT NULL,
		PRIMARY KEY(owner,id)
	);`)
	return err
}

func loadOrCreateKey(path string) ([]byte, error) {
	key, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, err
		}
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e == nil {
			_, e = f.Write(key)
			if e == nil {
				e = f.Sync()
			}
			closeErr := f.Close()
			if e == nil {
				e = closeErr
			}
			if e != nil {
				os.Remove(path)
				return nil, e
			}
			return key, nil
		}
		if !errors.Is(e, os.ErrExist) {
			return nil, e
		}
		key, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("vault key permissions must be 0600")
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("invalid vault key file")
	}
	return key, nil
}

func OwnerID(ctx context.Context) string {
	id, _ := ctx.Value(sessionOwnerKey{}).(string)
	return id
}

func (s *Store) SessionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		owner := ""
		if c, err := r.Cookie(sessionCookie); err == nil && len(c.Value) >= 40 {
			if token, decodeErr := hex.DecodeString(c.Value); decodeErr == nil {
				h := sha256.Sum256(token)
				_ = s.db.QueryRow(`SELECT owner FROM sessions WHERE token_hash=? AND expires_at>?`, h[:], time.Now().Unix()).Scan(&owner)
			}
		}
		if owner == "" {
			token := make([]byte, 32)
			if _, err := rand.Read(token); err != nil {
				http.Error(w, "session unavailable", 500)
				return
			}
			owner = randomID()
			h := sha256.Sum256(token)
			if _, err := s.db.Exec(`INSERT INTO sessions(token_hash,owner,expires_at) VALUES(?,?,?)`, h[:], owner, time.Now().Add(sessionAge).Unix()); err != nil {
				http.Error(w, "session unavailable", 500)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: hex.EncodeToString(token), Path: "/", HttpOnly: true, Secure: scheme(r) == "https", SameSite: http.SameSiteStrictMode, MaxAge: int(sessionAge.Seconds())})
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionOwnerKey{}, owner)))
	})
}

func randomID() string {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

func owner(ctx context.Context) (string, error) {
	id := OwnerID(ctx)
	if id == "" {
		return "", ErrNoOwner
	}
	return id, nil
}

func (s *Store) Register(mux *http.ServeMux) {
	mux.HandleFunc("/api/chats", s.handleChats)
	mux.HandleFunc("/api/chats/", s.handleChat)
	mux.HandleFunc("/api/credentials", s.handleCredentials)
	mux.HandleFunc("/api/credentials/", s.handleCredential)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func safeWrite(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" {
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		return strings.EqualFold(origin, scheme(r)+"://"+r.Host)
	}
	return true
}
func scheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	if strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		return "https"
	}
	return "http"
}

func decodeBody(w http.ResponseWriter, r *http.Request, max int64, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, max)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return ErrInvalid
	}
	return nil
}

func (s *Store) handleChats(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/chats" {
		http.NotFound(w, r)
		return
	}
	id, err := owner(r.Context())
	if err != nil {
		fail(w, 401, "session required")
		return
	}
	switch r.Method {
	case http.MethodGet:
		rows, e := s.db.Query(`SELECT body FROM chats WHERE owner=? ORDER BY updated_at DESC`, id)
		if e != nil {
			fail(w, 500, "storage unavailable")
			return
		}
		defer rows.Close()
		chats := []SavedChat{}
		for rows.Next() {
			var raw []byte
			if rows.Scan(&raw) != nil {
				fail(w, 500, "storage unavailable")
				return
			}
			var c SavedChat
			if json.Unmarshal(raw, &c) != nil {
				fail(w, 500, "stored chat invalid")
				return
			}
			chats = append(chats, c)
		}
		if rows.Err() != nil {
			fail(w, 500, "storage unavailable")
			return
		}
		writeJSON(w, 200, chats)
	default:
		w.Header().Set("Allow", "GET")
		fail(w, 405, "method not allowed")
	}
}

func (s *Store) handleChat(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/api/chats/") {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/chats/")
	ownerID, e := owner(r.Context())
	if e != nil {
		fail(w, 401, "session required")
		return
	}
	if !chatIDRE.MatchString(id) {
		fail(w, 400, "invalid chat id")
		return
	}
	if r.Method == http.MethodPut {
		if !safeWrite(r) {
			fail(w, 403, "same-origin request required")
			return
		}
		var c SavedChat
		if e = decodeBody(w, r, maxChatBytes, &c); e != nil || c.ID != id {
			fail(w, 400, "invalid chat payload")
			return
		}
		if e = validateChat(c); e != nil {
			fail(w, 400, e.Error())
			return
		}
		if c.Messages, e = s.maskUserMessages(r.Context(), ownerID, c.ID, c.Messages); e != nil {
			fail(w, 500, "could not protect chat")
			return
		}
		body, marshalErr := json.Marshal(c)
		if marshalErr != nil {
			fail(w, 400, "invalid chat payload")
			return
		}
		_, e = s.db.Exec(`INSERT INTO chats(owner,id,body,updated_at) VALUES(?,?,?,?) ON CONFLICT(owner,id) DO UPDATE SET body=excluded.body,updated_at=excluded.updated_at`, ownerID, c.ID, body, c.UpdatedAt)
		if e != nil {
			fail(w, 500, "storage unavailable")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodDelete {
		w.Header().Set("Allow", "PUT, DELETE")
		fail(w, 405, "method not allowed")
		return
	}
	if !safeWrite(r) {
		fail(w, 403, "same-origin request required")
		return
	}
	if _, e = s.db.Exec(`DELETE FROM pii_placeholders WHERE owner=? AND chat=?`, ownerID, id); e != nil {
		fail(w, 500, "storage unavailable")
		return
	}
	res, e := s.db.Exec(`DELETE FROM chats WHERE owner=? AND id=?`, ownerID, id)
	if e != nil {
		fail(w, 500, "storage unavailable")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validateChat(c SavedChat) error {
	if !chatIDRE.MatchString(c.ID) || c.UpdatedAt <= 0 || len(c.Messages) == 0 || len(c.Messages) > 100 || len(c.DocumentIDs) > 3 || len(c.A2UI) > 100 {
		return ErrInvalid
	}
	for i, m := range c.Messages {
		want := "user"
		if i%2 == 1 {
			want = "assistant"
		}
		if m.Role != want || strings.TrimSpace(m.Content) == "" || len(m.Content) > 8000 {
			return fmt.Errorf("invalid message history")
		}
	}
	if len(c.Lookup) > 0 && !json.Valid(c.Lookup) {
		return ErrInvalid
	}
	if len(c.Lookup) > 0 {
		var lookup any
		if json.Unmarshal(c.Lookup, &lookup) != nil || containsSensitiveKey(lookup) {
			return fmt.Errorf("protected lookup values cannot be saved in chat history")
		}
	}
	for _, raw := range c.A2UI {
		if len(raw) > 65536 || !json.Valid(raw) {
			return ErrInvalid
		}
		var value any
		if json.Unmarshal(raw, &value) != nil || containsSensitiveKey(value) || containsMarkedSensitiveValue(value) {
			return fmt.Errorf("protected form values cannot be saved in chat history")
		}
	}
	for _, id := range c.DocumentIDs {
		if !chatIDRE.MatchString(id) {
			return ErrInvalid
		}
	}
	return nil
}

func isSensitiveKey(key string) bool {
	normalized := strings.ToLower(strings.NewReplacer("-", "", "_", "", " ", "").Replace(key))
	return strings.Contains(normalized, "password") || strings.Contains(normalized, "username") ||
		strings.Contains(normalized, "indexnumber") || normalized == "nic" ||
		strings.Contains(normalized, "secret") || strings.Contains(normalized, "token") ||
		strings.Contains(normalized, "credential") || strings.Contains(normalized, "protectedvalue")
}

func containsSensitiveKey(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if isSensitiveKey(k) || containsSensitiveKey(val) {
				return true
			}
		}
	case []any:
		for _, val := range x {
			if containsSensitiveKey(val) {
				return true
			}
		}
	}
	return false
}

func containsMarkedSensitiveValue(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		marked := x["sensitive"] == true || x["isSensitive"] == true || x["protected"] == true ||
			strings.EqualFold(fmt.Sprint(x["sensitivity"]), "sensitive")
		if marked {
			for _, key := range []string{"value", "values", "data", "dataModel", "actionData", "payload"} {
				if value, exists := x[key]; exists && value != nil {
					return true
				}
			}
		}
		for _, value := range x {
			if containsMarkedSensitiveValue(value) {
				return true
			}
		}
	case []any:
		for _, value := range x {
			if containsMarkedSensitiveValue(value) {
				return true
			}
		}
	}
	return false
}

type credentialInput struct {
	ServiceID string `json:"serviceId"`
	Label     string `json:"label"`
	Username  string `json:"username"`
	Password  string `json:"password"`
}

func (in credentialInput) valid() bool {
	return serviceIDs[in.ServiceID] && in.Label != "" && len(in.Label) <= 100 && in.Username != "" && len(in.Username) <= 1024 && in.Password != "" && len(in.Password) <= 4096
}

func (s *Store) handleCredentials(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/credentials" {
		http.NotFound(w, r)
		return
	}
	id, e := owner(r.Context())
	if e != nil {
		fail(w, 401, "session required")
		return
	}
	switch r.Method {
	case http.MethodGet:
		rows, e := s.db.Query(`SELECT id,service_id,label,created_at FROM credentials WHERE owner=? ORDER BY created_at DESC`, id)
		if e != nil {
			fail(w, 500, "storage unavailable")
			return
		}
		defer rows.Close()
		list := []Credential{}
		for rows.Next() {
			var c Credential
			if rows.Scan(&c.ID, &c.ServiceID, &c.Label, &c.CreatedAt) != nil {
				fail(w, 500, "storage unavailable")
				return
			}
			c.Handle = handleFor(c.ID)
			list = append(list, c)
		}
		if rows.Err() != nil {
			fail(w, 500, "storage unavailable")
			return
		}
		writeJSON(w, 200, list)
	case http.MethodPost:
		if !safeWrite(r) {
			fail(w, 403, "same-origin request required")
			return
		}
		var in credentialInput
		if e = decodeBody(w, r, 16<<10, &in); e != nil {
			fail(w, 400, "invalid protected credential payload")
			return
		}
		in.ServiceID = strings.TrimSpace(in.ServiceID)
		in.Label = strings.TrimSpace(in.Label)
		if !in.valid() {
			fail(w, 400, "service, label, username and password are required")
			return
		}
		c, e := s.createCredential(id, in)
		if e != nil {
			fail(w, 500, "protected storage unavailable")
			return
		}
		writeJSON(w, 201, c)
	default:
		w.Header().Set("Allow", "GET, POST")
		fail(w, 405, "method not allowed")
	}
}
func (s *Store) handleCredential(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/api/credentials/") {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/credentials/")
	ownerID, e := owner(r.Context())
	if e != nil {
		fail(w, 401, "session required")
		return
	}
	if !chatIDRE.MatchString(id) {
		fail(w, 400, "invalid credential id")
		return
	}
	if r.Method != http.MethodDelete {
		w.Header().Set("Allow", "DELETE")
		fail(w, 405, "method not allowed")
		return
	}
	if !safeWrite(r) {
		fail(w, 403, "same-origin request required")
		return
	}
	switch e = s.DeleteSecret(r.Context(), ownerID, secretHandlePrefix+id); {
	case errors.Is(e, ErrNotFound):
		http.NotFound(w, r)
		return
	case e != nil:
		fail(w, 500, "protected storage unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Store) createCredential(ownerID string, in credentialInput) (Credential, error) {
	if ownerID == "" {
		return Credential{}, ErrNoOwner
	}
	c := Credential{ID: randomID(), ServiceID: in.ServiceID, Label: in.Label, CreatedAt: time.Now().UnixMilli()}
	if c.ID == "" {
		return Credential{}, errors.New("random source unavailable")
	}
	c.Handle = handleFor(c.ID)
	block, e := aes.NewCipher(s.key)
	if e != nil {
		return Credential{}, e
	}
	gcm, e := cipher.NewGCM(block)
	if e != nil {
		return Credential{}, e
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, e = rand.Read(nonce); e != nil {
		return Credential{}, e
	}
	plain, e := json.Marshal([]string{in.Username, in.Password})
	if e != nil {
		return Credential{}, e
	}
	cipherText := gcm.Seal(nil, nonce, plain, credentialAAD(ownerID, c.ID, c.ServiceID))
	for i := range plain {
		plain[i] = 0
	}
	_, e = s.db.Exec(`INSERT INTO credentials(owner,id,service_id,label,created_at,nonce,ciphertext) VALUES(?,?,?,?,?,?,?)`, ownerID, c.ID, c.ServiceID, c.Label, c.CreatedAt, nonce, cipherText)
	return c, e
}
func credentialAAD(ownerID, id, serviceID string) []byte {
	return []byte(ownerID + "\x00" + id + "\x00" + serviceID)
}

// WithCredential exposes a decrypted value only to trusted connector code.
func (s *Store) WithCredential(ctx context.Context, ownerID, id string, fn func(username, password string) error) error {
	if ownerID == "" || fn == nil {
		return ErrNoOwner
	}
	var service string
	var nonce, ciphertext []byte
	e := s.db.QueryRowContext(ctx, `SELECT service_id,nonce,ciphertext FROM credentials WHERE owner=? AND id=?`, ownerID, id).Scan(&service, &nonce, &ciphertext)
	if errors.Is(e, sql.ErrNoRows) {
		return ErrNotFound
	}
	if e != nil {
		return e
	}
	block, e := aes.NewCipher(s.key)
	if e != nil {
		return e
	}
	gcm, e := cipher.NewGCM(block)
	if e != nil {
		return e
	}
	plain, e := gcm.Open(nil, nonce, ciphertext, credentialAAD(ownerID, id, service))
	if e != nil {
		return fmt.Errorf("credential authentication failed")
	}
	defer func() {
		for i := range plain {
			plain[i] = 0
		}
	}()
	var values []string
	if json.Unmarshal(plain, &values) != nil || len(values) != 2 {
		return fmt.Errorf("credential payload invalid")
	}
	return fn(values[0], values[1])
}

func (s *Store) CreateDocument(ctx context.Context, ownerID, name, mimeType, text string, data []byte) (Document, error) {
	if ownerID == "" {
		return Document{}, ErrNoOwner
	}
	if len(data) > maxDocumentBytes {
		return Document{}, ErrTooLarge
	}
	name = strings.TrimSpace(filepath.Base(name))
	if name == "" || name == "." || len(name) > 255 || len(text) > 2*maxDocumentBytes {
		return Document{}, ErrInvalid
	}
	media, _, e := mime.ParseMediaType(mimeType)
	if e != nil || media == "" {
		return Document{}, ErrInvalid
	}
	id := randomID()
	if id == "" {
		return Document{}, errors.New("random source unavailable")
	}
	d := Document{ID: id, Name: name, MIME: media, Size: int64(len(data)), Text: text, CreatedAt: time.Now().UnixMilli()}
	path := filepath.Join(s.docsDir, id+".blob")
	temp, e := os.CreateTemp(s.docsDir, ".upload-*")
	if e != nil {
		return Document{}, e
	}
	tmp := temp.Name()
	defer os.Remove(tmp)
	if e = temp.Chmod(0600); e != nil {
		temp.Close()
		return Document{}, e
	}
	if _, e = temp.Write(data); e != nil {
		temp.Close()
		return Document{}, e
	}
	if e = temp.Sync(); e != nil {
		temp.Close()
		return Document{}, e
	}
	if e = temp.Close(); e != nil {
		return Document{}, e
	}
	if e = os.Rename(tmp, path); e != nil {
		return Document{}, e
	}
	_, e = s.db.ExecContext(ctx, `INSERT INTO documents(owner,id,name,mime,size,text,created_at) VALUES(?,?,?,?,?,?,?)`, ownerID, d.ID, d.Name, d.MIME, d.Size, d.Text, d.CreatedAt)
	if e != nil {
		os.Remove(path)
		return Document{}, e
	}
	return d, nil
}
func (s *Store) GetDocument(ctx context.Context, ownerID, id string) (Document, []byte, error) {
	if ownerID == "" {
		return Document{}, nil, ErrNoOwner
	}
	var d Document
	e := s.db.QueryRowContext(ctx, `SELECT id,name,mime,size,text,created_at FROM documents WHERE owner=? AND id=?`, ownerID, id).Scan(&d.ID, &d.Name, &d.MIME, &d.Size, &d.Text, &d.CreatedAt)
	if errors.Is(e, sql.ErrNoRows) {
		return Document{}, nil, ErrNotFound
	}
	if e != nil {
		return Document{}, nil, e
	}
	data, e := os.ReadFile(filepath.Join(s.docsDir, d.ID+".blob"))
	if e != nil {
		return Document{}, nil, e
	}
	if int64(len(data)) != d.Size {
		return Document{}, nil, fmt.Errorf("document blob size mismatch")
	}
	return d, data, nil
}
func (s *Store) ListDocuments(ctx context.Context, ownerID string) ([]Document, error) {
	if ownerID == "" {
		return nil, ErrNoOwner
	}
	rows, e := s.db.QueryContext(ctx, `SELECT id,name,mime,size,text,created_at FROM documents WHERE owner=? ORDER BY created_at DESC`, ownerID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Document{}
	for rows.Next() {
		var d Document
		if e = rows.Scan(&d.ID, &d.Name, &d.MIME, &d.Size, &d.Text, &d.CreatedAt); e != nil {
			return nil, e
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
func (s *Store) DeleteDocument(ctx context.Context, ownerID, id string) error {
	if ownerID == "" {
		return ErrNoOwner
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	res, e := tx.ExecContext(ctx, `DELETE FROM documents WHERE owner=? AND id=?`, ownerID, id)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	e = os.Remove(filepath.Join(s.docsDir, id+".blob"))
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	return e
}
