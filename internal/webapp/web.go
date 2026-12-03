package webapp

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"RepoSentinel/internal"
)

//go:embed index.html
var page []byte

const (
	maxRequestBytes = 64 * 1024
	maxUsernames    = 20
	webWorkers      = 4
)

var validUsername = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)

type scanRequest struct {
	Usernames []string `json:"usernames"`
	Commits   int      `json:"commits"`
}

type scanEvent struct {
	Type     string                 `json:"type"`
	Progress *internal.ScanProgress `json:"progress,omitempty"`
	Result   *internal.ScanResult   `json:"result,omitempty"`
}

type handler struct {
	scans chan struct{}
}

// NewHandler creates the local web UI and its streaming scan endpoint.
func NewHandler() http.Handler {
	h := &handler{scans: make(chan struct{}, 2)}
	mux := http.NewServeMux()
	mux.HandleFunc("/", h.index)
	mux.HandleFunc("/api/scan", h.scan)
	return securityHeaders(mux)
}

// ListenAndServe runs RepoSentinel's local web app.
func ListenAndServe(address string) error {
	server := &http.Server{
		Addr:              address,
		Handler:           NewHandler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      0,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	err := server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (h *handler) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(page)
}

func (h *handler) scan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !sameOrigin(r) {
		http.Error(w, "request origin is not allowed", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	var input scanRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeJSONError(w, "Invalid request body.")
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeJSONError(w, "Request body must contain one JSON object.")
		return
	}

	usernames, err := normalizeUsernames(input.Usernames)
	if err != nil {
		writeJSONError(w, err.Error())
		return
	}
	commits := input.Commits
	if commits == 0 {
		commits = 25
	}
	if commits < 1 || commits > 100 {
		writeJSONError(w, "Commits per repository must be between 1 and 100.")
		return
	}

	select {
	case h.scans <- struct{}{}:
		defer func() { <-h.scans }()
	case <-r.Context().Done():
		return
	default:
		http.Error(w, "Two scans are already running. Wait for one to finish.", http.StatusTooManyRequests)
		return
	}

	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	writer := bufio.NewWriter(w)
	flush := http.NewResponseController(w).Flush

	writeEvent := func(event scanEvent) bool {
		if err := json.NewEncoder(writer).Encode(event); err != nil {
			return false
		}
		if err := writer.Flush(); err != nil {
			return false
		}
		if err := flush(); err != nil {
			return false
		}
		return true
	}

	for _, username := range usernames {
		if r.Context().Err() != nil {
			return
		}
		scanCtx, cancel := context.WithCancel(r.Context())
		result := internal.ScanUser(scanCtx, username, internal.ScanOptions{
			Commits: commits,
			Workers: webWorkers,
		}, func(progress internal.ScanProgress) {
			if !writeEvent(scanEvent{Type: "progress", Progress: &progress}) {
				cancel()
			}
		})
		cancel()
		if !writeEvent(scanEvent{Type: "result", Result: &result}) {
			return
		}
	}
	_ = writeEvent(scanEvent{Type: "done"})
}

func normalizeUsernames(raw []string) ([]string, error) {
	if len(raw) > maxUsernames*3 {
		return nil, fmt.Errorf("Submit no more than %d usernames.", maxUsernames)
	}
	seen := make(map[string]struct{}, len(raw))
	usernames := make([]string, 0, len(raw))
	for _, username := range raw {
		username = strings.TrimSpace(username)
		if username == "" {
			continue
		}
		if len(username) > 39 || !validUsername.MatchString(username) || strings.Contains(username, "--") {
			return nil, fmt.Errorf("%q is not a valid GitHub username.", username)
		}
		key := strings.ToLower(username)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		usernames = append(usernames, username)
	}
	if len(usernames) == 0 {
		return nil, fmt.Errorf("Enter at least one GitHub username.")
	}
	if len(usernames) > maxUsernames {
		return nil, fmt.Errorf("Submit no more than %d unique usernames.", maxUsernames)
	}
	return usernames, nil
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	return strings.EqualFold(parsed.Host, r.Host) && loopbackHost(parsed.Hostname())
}

func loopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func writeJSONError(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
