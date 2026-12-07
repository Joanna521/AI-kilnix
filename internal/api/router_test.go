package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestStaticHandlerServesIndexAndRejectsMissingAssets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>kilnix</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	handler := staticHandler(dir)
	r.GET("/", handler)
	r.NoRoute(handler)

	cases := []struct {
		path       string
		wantStatus int
		wantBody   string
	}{
		{"/", http.StatusOK, "kilnix"},
		{"/projects/1", http.StatusOK, "kilnix"},
		{"/api/v1/unknown", http.StatusNotFound, `"error"`},
		{"/assets/missing.js", http.StatusNotFound, ""},
	}
	for _, tc := range cases {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		r.ServeHTTP(recorder, req)
		if recorder.Code != tc.wantStatus {
			t.Errorf("%s 状态码 = %d, want %d", tc.path, recorder.Code, tc.wantStatus)
		}
		if tc.wantBody != "" && !strings.Contains(recorder.Body.String(), tc.wantBody) {
			t.Errorf("%s 响应 = %q, 期望包含 %q", tc.path, recorder.Body.String(), tc.wantBody)
		}
	}
}

func TestStaticHandlerBlocksParentEscape(t *testing.T) {
	gin.SetMode(gin.TestMode)
	parent := t.TempDir()
	dist := filepath.Join(parent, "dist")
	if err := os.MkdirAll(dist, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("index"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "secret.txt"), []byte("SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.NoRoute(staticHandler(dist))
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/../secret.txt", nil)
	r.ServeHTTP(recorder, req)

	if strings.Contains(recorder.Body.String(), "SECRET") {
		t.Fatalf("静态文件服务泄露了工作区外文件: %q", recorder.Body.String())
	}
	if recorder.Code == http.StatusOK {
		t.Fatalf("越界路径不应返回 200，实际 body=%q", recorder.Body.String())
	}
}

func TestHealthReportsDegradedWhenDatabaseMissing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := Router(nil, nil, nil, nil, nil, nil, RouterOpt{})
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	r.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("health 状态码 = %d, want 503", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "degraded") {
		t.Fatalf("health body = %q", recorder.Body.String())
	}
}
