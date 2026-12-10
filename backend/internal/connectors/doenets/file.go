package doenets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

const maxFileBody = 20 << 20

var fileSlots = make(chan struct{}, 4)

var documentTypes = map[string]string{
	"pdf":  "application/pdf",
	"doc":  "application/msword",
	"docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"xls":  "application/vnd.ms-excel",
	"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	"ppt":  "application/vnd.ms-powerpoint",
	"pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
}

func officialResourceURL(raw string) (*url.URL, string, error) {
	if len(raw) == 0 || len(raw) > 4096 || strings.ContainsAny(raw, "\\\r\n\t\x00") {
		return nil, "", errors.New("url must be a valid official document URL")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || u.Scheme != "https" || (u.Host != officialHost && u.Host != "www."+officialHost) {
		return nil, "", errors.New("url must be an HTTPS DoE document URL")
	}
	escaped := strings.ToLower(u.EscapedPath())
	if strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") || strings.Contains(escaped, "%25") || strings.ContainsAny(u.Path, "\\\r\n\t\x00") || !strings.HasPrefix(u.Path, "/images/resources/") || path.Clean(u.Path) != u.Path || strings.Contains(u.Path, "//") {
		return nil, "", errors.New("url path must be an official /images/resources/ file path")
	}
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(u.Path), "."))
	if _, ok := documentTypes[ext]; !ok {
		return nil, "", errors.New("file type is not an allowed document format")
	}
	return u, ext, nil
}

func (c *Client) serveFile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(query["url"]) != 1 || (len(query["download"]) > 1) {
		writeError(w, http.StatusBadRequest, "provide one url parameter and an optional download=1")
		return
	}
	download := false
	if values, present := query["download"]; present {
		value := values[0]
		if value != "1" {
			writeError(w, http.StatusBadRequest, "download must be 1 when specified")
			return
		}
		download = true
	}
	u, ext, err := officialResourceURL(query.Get("url"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !download && ext != "pdf" {
		writeError(w, http.StatusBadRequest, "inline preview is available for PDF files only")
		return
	}
	select {
	case fileSlots <- struct{}{}:
		defer func() { <-fileSlots }()
	default:
		writeError(w, http.StatusTooManyRequests, "DoE file service is busy; try again shortly")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid document URL")
		return
	}
	req.Header.Set("Accept", "application/pdf, application/octet-stream, application/msword, application/vnd.openxmlformats-officedocument.wordprocessingml.document, application/vnd.ms-excel, application/vnd.openxmlformats-officedocument.spreadsheetml.sheet, application/vnd.ms-powerpoint, application/vnd.openxmlformats-officedocument.presentationml.presentation")
	// Do not inherit a caller's Cookie, Authorization, Referer or any other request header.
	httpClient := *c.HTTP
	httpClient.Jar = nil
	httpClient.Timeout = 8 * time.Second
	httpClient.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 3 || !validOfficialResourceTarget(next.URL) {
			return errors.New("official document redirect denied")
		}
		return nil
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "DoE document request failed: "+err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("DoE document source returned HTTP %d", resp.StatusCode))
		return
	}
	if resp.ContentLength > maxFileBody {
		writeError(w, http.StatusRequestEntityTooLarge, "DoE document exceeds the 20 MiB limit")
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFileBody+1))
	if err != nil {
		writeError(w, http.StatusBadGateway, "DoE document body could not be read")
		return
	}
	if len(body) > maxFileBody {
		writeError(w, http.StatusRequestEntityTooLarge, "DoE document exceeds the 20 MiB limit")
		return
	}
	contentType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	expectedType := documentTypes[ext]
	if err != nil || (contentType != expectedType && contentType != "application/octet-stream") || hasHTMLPrefix(body) || (ext == "pdf" && !hasPDFSignature(body)) {
		writeError(w, http.StatusBadGateway, "DoE document type did not match the requested file")
		return
	}
	name := safeFilename(path.Base(u.Path), ext)
	disposition := "inline"
	if download {
		disposition = "attachment"
	}
	formattedDisposition := mime.FormatMediaType(disposition, map[string]string{"filename": name})
	if formattedDisposition == "" {
		writeError(w, http.StatusBadGateway, "DoE document filename is invalid")
		return
	}
	w.Header().Set("Content-Type", expectedType)
	w.Header().Set("Content-Disposition", formattedDisposition)
	w.Header().Set("Content-Length", fmt.Sprint(len(body)))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func validOfficialResourceTarget(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || (u.Host != officialHost && u.Host != "www."+officialHost) || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(u.Path, "\\\r\n\t\x00") {
		return false
	}
	escaped := strings.ToLower(u.EscapedPath())
	return strings.HasPrefix(u.Path, "/images/resources/") && path.Clean(u.Path) == u.Path && !strings.Contains(u.Path, "//") && !strings.Contains(escaped, "%2f") && !strings.Contains(escaped, "%5c") && !strings.Contains(escaped, "%25")
}

func safeFilename(name, ext string) string {
	name = strings.TrimSpace(name)
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' {
			return -1
		}
		return r
	}, name)
	if name == "" || name == "." || name == ".." {
		name = "document." + ext
	}
	if len(name) > 180 {
		runes := []rune(name)
		for len(name) > 180 {
			runes = runes[:len(runes)-1]
			name = string(runes)
		}
	}
	return name
}

func hasPDFSignature(body []byte) bool { return len(body) >= 5 && string(body[:5]) == "%PDF-" }

func hasHTMLPrefix(body []byte) bool {
	prefix := strings.ToLower(strings.TrimSpace(string(body[:min(len(body), 512)])))
	return strings.HasPrefix(prefix, "<!doctype html") || strings.HasPrefix(prefix, "<html") || strings.HasPrefix(prefix, "<svg")
}
