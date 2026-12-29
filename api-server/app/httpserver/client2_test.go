package httpserver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClient2(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"index.html": "<main>Client2</main>", "assets/app-hash.js": "export {}", "private.txt": "hidden"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	handler := http.StripPrefix("/client2", Client2(dir))
	for _, tc := range []struct {
		url         string
		code        int
		body, cache string
	}{
		{"/client2/", 200, "Client2", "no-cache"},
		{"/client2/trips/14?tab=summary", 200, "Client2", "no-cache"},
		{"/client2/assets/app-hash.js", 200, "export {}", "immutable"},
		{"/client2/assets/missing.js", 404, "", ""},
		{"/client2/assets/", 404, "", ""},
		{"/client2/private.txt", 404, "", ""},
		{"/client2/assets/../private.txt", 404, "", ""},
		{"/client2/assets/..%5Cprivate.txt", 404, "", ""},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", tc.url, nil))
		if w.Code != tc.code || !strings.Contains(w.Body.String(), tc.body) || !strings.Contains(w.Header().Get("Cache-Control"), tc.cache) {
			t.Errorf("%s: got %d %q %v", tc.url, w.Code, w.Body, w.Header())
		}
	}
}
