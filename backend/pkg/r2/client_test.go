package r2

import (
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func testClient(bucket, publicBase string) *Client {
	c := New("acct123", "AKIDTEST", "secret-test", bucket, publicBase)
	c.now = func() time.Time { return time.Date(2026, 12, 12, 1, 2, 3, 0, time.UTC) }
	return c
}

func TestEnabled(t *testing.T) {
	if testClient("public-assets", "").Enabled() != true {
		t.Fatal("client lengkap harus Enabled")
	}
	if New("", "a", "s", "b", "").Enabled() {
		t.Fatal("client tanpa account harus nonaktif")
	}
	if New("acct", "", "s", "b", "").Enabled() || New("acct", "a", "", "b", "").Enabled() || New("acct", "a", "s", "", "").Enabled() {
		t.Fatal("kredensial/bucket kosong harus nonaktif")
	}
}

func TestUploadSignsRequest(t *testing.T) {
	var gotMethod, gotPath, gotURI, gotAuth, gotHash, gotCT string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotURI = r.Method, r.URL.Path, r.RequestURI
		gotAuth = r.Header.Get("Authorization")
		gotHash = r.Header.Get("x-amz-content-sha256")
		gotCT = r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := testClient("public-assets", "https://assets.example.com")
	c.endpoint = srv.URL
	url, err := c.Upload("flowchart/a b.png", []byte("isi-uji"), "image/png", true)
	if err != nil {
		t.Fatalf("Upload error: %v", err)
	}
	if gotMethod != http.MethodPut {
		t.Fatalf("method = %s", gotMethod)
	}
	if !strings.Contains(gotURI, "a%20b.png") {
		t.Fatalf("URI tidak ter-escape benar: path=%s uri=%s", gotPath, gotURI)
	}
	wantHash := sha256Hex([]byte("isi-uji"))
	if gotHash != wantHash {
		t.Fatalf("payload hash = %s, want %s", gotHash, wantHash)
	}
	if !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 Credential=AKIDTEST/20261212/auto/s3/aws4_request") {
		t.Fatalf("Authorization salah format: %s", gotAuth)
	}
	if !strings.Contains(gotAuth, "Signature=") || !strings.Contains(gotAuth, "SignedHeaders=") {
		t.Fatalf("Authorization tidak lengkap: %s", gotAuth)
	}
	if gotCT != "image/png" || string(gotBody) != "isi-uji" {
		t.Fatalf("header/body salah: ct=%s body=%q", gotCT, gotBody)
	}
	if url != "https://assets.example.com/flowchart/a%20b.png" {
		t.Fatalf("url publik = %s", url)
	}
}

func TestPresignedDownloadAndUpload(t *testing.T) {
	c := testClient("laporan-besar", "")
	dl, err := c.SignedDownloadURL("1/397/laporan-1.pdf", 30*time.Minute, "laporan.pdf")
	if err != nil {
		t.Fatalf("SignedDownloadURL: %v", err)
	}
	u, _ := url.Parse(dl)
	q := u.Query()
	if q.Get("X-Amz-Expires") != "1800" || q.Get("X-Amz-SignedHeaders") != "host" {
		t.Fatalf("query presign salah: %s", u.RawQuery)
	}
	if sig := q.Get("X-Amz-Signature"); len(sig) != 64 {
		t.Fatalf("signature harus 64 hex, dapat %q", sig)
	} else if _, err := hex.DecodeString(sig); err != nil {
		t.Fatalf("signature bukan hex: %v", err)
	}
	if !strings.Contains(q.Get("response-content-disposition"), "laporan.pdf") {
		t.Fatalf("content-disposition hilang: %s", q.Get("response-content-disposition"))
	}

	up, err := c.SignedUploadURL("1/397/laporan-2.pdf", time.Hour)
	if err != nil {
		t.Fatalf("SignedUploadURL: %v", err)
	}
	uu, _ := url.Parse(up)
	if uu.Query().Get("X-Amz-Expires") != "3600" {
		t.Fatalf("expires upload salah: %s", uu.RawQuery)
	}
	if !strings.Contains(uu.Path, "/laporan-besar/1/397/laporan-2.pdf") {
		t.Fatalf("path upload salah: %s", uu.Path)
	}
}

func TestCleanPathRejectsTraversal(t *testing.T) {
	for _, p := range []string{"", "../x.png", "a//b.png", "/"} {
		if _, err := cleanPath(p); err == nil {
			t.Fatalf("path %q harus ditolak", p)
		}
	}
}
