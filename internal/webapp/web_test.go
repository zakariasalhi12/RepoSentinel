package webapp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestNormalizeUsernamesTrimsAndDeduplicatesCaseInsensitively(t *testing.T) {
	got, err := normalizeUsernames([]string{" octocat ", "OCTOCAT", "", "torvalds"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"octocat", "torvalds"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeUsernames() = %#v, want %#v", got, want)
	}
}

func TestNormalizeUsernamesRejectsInvalidNames(t *testing.T) {
	for _, value := range []string{"-leading", "trailing-", "two--hyphens", "name/path", "a-very-long-github-username-that-is-over-thirty-nine"} {
		if _, err := normalizeUsernames([]string{value}); err == nil {
			t.Errorf("normalizeUsernames(%q) succeeded; want validation error", value)
		}
	}
}

func TestScanEndpointValidatesBeforeStartingScan(t *testing.T) {
	body, err := json.Marshal(scanRequest{Usernames: []string{"not/a/user"}, Commits: 25})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/scan", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()

	NewHandler().ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("validation response should not be cached")
	}
}

func TestScanEndpointRejectsForeignOrigin(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/scan", bytes.NewReader([]byte(`{"usernames":["octocat"]}`)))
	request.Header.Set("Origin", "https://attacker.example")
	response := httptest.NewRecorder()

	NewHandler().ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
	}
}

func TestIndexServesResponsivePageWithoutCaching(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	NewHandler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("index response should not be cached")
	}
	if !bytes.Contains(response.Body.Bytes(), []byte("viewport")) {
		t.Fatal("index response is missing responsive viewport metadata")
	}
	if !bytes.Contains(response.Body.Bytes(), []byte(`id="theme-toggle"`)) ||
		!bytes.Contains(response.Body.Bytes(), []byte(`:root[data-theme="dark"]`)) {
		t.Fatal("index response is missing the light/dark theme control")
	}
	if !bytes.Contains(response.Body.Bytes(), []byte("GitHub author username(s):")) {
		t.Fatal("index response is missing the commit-author username result")
	}
}
