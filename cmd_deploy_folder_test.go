package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
)

// dcloud deploy of a folder service: the folder is packed, its sha256 and size get an upload link, the archive goes to the link (not to the
// API) with the signed Content-Length, and the deployment names the upload_ref. A GitHub service refuses --path.
func TestDeployUploadsTheFolder(t *testing.T) {
	var mu sync.Mutex
	var got []byte
	var gotLen string
	bucket := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.Header.Get("Content-Type") != "application/gzip" {
			w.WriteHeader(400)
			return
		}
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got, gotLen = b, r.Header.Get("Content-Length")
		mu.Unlock()
	}))
	defer bucket.Close()
	f := newFakeAPI(t)
	f.on("GET /v1/cloud/services/svc_1/settings", map[string]any{"source": "dispra_yaml", "source_kind": "upload"})
	f.on("POST /v1/cloud/services/svc_1/uploads", func(r *http.Request) (int, any) {
		return 201, map[string]any{"upload_ref": "uploads/svc_1/x.tar.gz", "upload_url": bucket.URL + "/b/uploads/svc_1/x.tar.gz", "method": "PUT",
			"headers": map[string]string{"Content-Type": "application/gzip", "Content-Length": "0"}}
	})
	f.on("POST /v1/cloud/services/svc_1/deployments", map[string]any{"dep": "dep_1", "status": "accepted"})

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM nginx:1.27-alpine\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*.log\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "debug.log"), []byte("x"), 0o644)
	code, out, errOut := f.dcloud(t, "deploy", "api", "--path", dir)
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	up := f.body(t, "POST /v1/cloud/services/svc_1/uploads", 0)
	sum := sha256.Sum256(got)
	if up["sha256"] != hex.EncodeToString(sum[:]) || up["size_bytes"] != float64(len(got)) || gotLen != strconv.Itoa(len(got)) {
		t.Fatalf("upload %v; bucket got %d bytes (Content-Length %s)", up, len(got), gotLen)
	}
	if d := f.body(t, "POST /v1/cloud/services/svc_1/deployments", 0); d["upload_ref"] != "uploads/svc_1/x.tar.gz" || d["action"] != "deploy" {
		t.Fatalf("deploy body %v", d)
	}

	// a GitHub service: no folder upload
	g := newFakeAPI(t)
	g.on("GET /v1/cloud/services/svc_1/settings", map[string]any{"source": "git", "source_kind": "repo"})
	if code, _, errOut := g.dcloud(t, "deploy", "api", "--path", dir); code == 0 || len(g.called("POST /v1/cloud/services/svc_1/uploads")) != 0 {
		t.Fatalf("a GitHub service must refuse --path: exit %d %s", code, errOut)
	}
}
