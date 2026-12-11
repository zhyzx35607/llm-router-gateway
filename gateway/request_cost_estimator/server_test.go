package request_cost_estimator

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesEmbeddedEstimatorAssets(t *testing.T) {
	handler := NewHandler()
	tests := []struct {
		path        string
		contentType string
		contains    string
	}{
		{"/request-cost-estimator/", "text/html; charset=utf-8", "提示词费用估算"},
		{"/request-cost-estimator/app.js", "text/javascript; charset=utf-8", "/dashboard/api/request-cost-estimator/estimate"},
		{"/request-cost-estimator/app.css", "text/css; charset=utf-8", ".model-card"},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
			if response.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d", test.path, response.Code)
			}
			if got := response.Header().Get("Content-Type"); got != test.contentType {
				t.Fatalf("GET %s content type = %q", test.path, got)
			}
			if !strings.Contains(response.Body.String(), test.contains) {
				t.Fatalf("GET %s body does not contain %q", test.path, test.contains)
			}
		})
	}
}

func TestHandlerSupportsHeadAndRejectsOtherMethodsAndUnknownAssets(t *testing.T) {
	handler := NewHandler()
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantBody   bool
	}{
		{"head", http.MethodHead, "/request-cost-estimator/", http.StatusOK, false},
		{"unsupported method", http.MethodPost, "/request-cost-estimator/", http.StatusMethodNotAllowed, true},
		{"missing asset", http.MethodGet, "/request-cost-estimator/missing.js", http.StatusNotFound, true},
		{"traversal", http.MethodGet, "/request-cost-estimator/../README.md", http.StatusNotFound, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
			if response.Code != test.wantStatus {
				t.Fatalf("%s %s status = %d", test.method, test.path, response.Code)
			}
			if (response.Body.Len() > 0) != test.wantBody {
				t.Fatalf("%s %s body length = %d", test.method, test.path, response.Body.Len())
			}
			if test.method == http.MethodPost && response.Header().Get("Allow") != "GET, HEAD" {
				t.Fatalf("Allow header = %q", response.Header().Get("Allow"))
			}
		})
	}
}
