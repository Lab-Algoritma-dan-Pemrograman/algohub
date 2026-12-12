package r2

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Client mengakses Cloudflare R2 lewat S3 API dengan Signature V4 manual,
// mengikuti interface objectstore.Client yang sama dengan Vercel Blob dan
// Supabase Storage. Region R2 selalu "auto".
type Client struct {
	accountID  string
	accessKey  string
	secretKey  string
	bucket     string
	publicBase string
	endpoint   string
	http       *http.Client
	now        func() time.Time
}

const (
	region     = "auto"
	service    = "s3"
	maxPresign = 7 * 24 * time.Hour
)

// New membuat client R2 untuk satu bucket. publicBaseURL kosong untuk bucket
// privat (baca hanya lewat SignedDownloadURL).
func New(accountID, accessKey, secretKey, bucket, publicBaseURL string) *Client {
	accountID = strings.TrimSpace(accountID)
	return &Client{
		accountID:  accountID,
		accessKey:  strings.TrimSpace(accessKey),
		secretKey:  strings.TrimSpace(secretKey),
		bucket:     strings.TrimSpace(bucket),
		publicBase: strings.TrimRight(strings.TrimSpace(publicBaseURL), "/"),
		endpoint:   "https://" + accountID + ".r2.cloudflarestorage.com",
		http:       &http.Client{Timeout: 60 * time.Second},
		now:        time.Now,
	}
}

func (c *Client) Enabled() bool {
	return c.accountID != "" && c.accessKey != "" && c.secretKey != "" && c.bucket != ""
}

func (c *Client) Upload(path string, content []byte, contentType string, upsert bool) (string, error) {
	if !c.Enabled() {
		return "", fmt.Errorf("r2 belum dikonfigurasi")
	}
	path, err := cleanPath(path)
	if err != nil {
		return "", err
	}
	payloadHash := sha256Hex(content)
	headers := map[string]string{
		"content-type":         contentType,
		"x-amz-content-sha256": payloadHash,
	}
	if err := c.do(http.MethodPut, path, nil, headers, content, payloadHash); err != nil {
		return "", err
	}
	if c.publicBase != "" {
		return c.PublicURL(path), nil
	}
	// Bucket privat: kembalikan URL baca bertanda tangan jangka pendek.
	return c.SignedDownloadURL(path, time.Hour, "")
}

func (c *Client) PublicURL(path string) string {
	path = strings.TrimLeft(path, "/")
	if c.publicBase != "" {
		return c.publicBase + "/" + escapePath(path)
	}
	return c.objectURL(path)
}

func (c *Client) SignedUploadURL(path string, ttl time.Duration) (string, error) {
	if !c.Enabled() {
		return "", fmt.Errorf("r2 belum dikonfigurasi")
	}
	path, err := cleanPath(path)
	if err != nil {
		return "", err
	}
	return c.presign(http.MethodPut, path, ttl, nil), nil
}

func (c *Client) SignedDownloadURL(path string, ttl time.Duration, downloadName string) (string, error) {
	if !c.Enabled() {
		return "", fmt.Errorf("r2 belum dikonfigurasi")
	}
	path, err := cleanPath(path)
	if err != nil {
		return "", err
	}
	extra := map[string]string{}
	if downloadName != "" {
		extra["response-content-disposition"] = `attachment; filename="` + strings.ReplaceAll(downloadName, `"`, "") + `"`
	}
	return c.presign(http.MethodGet, path, ttl, extra), nil
}

func (c *Client) Delete(path string) error {
	if !c.Enabled() {
		return fmt.Errorf("r2 belum dikonfigurasi")
	}
	path, err := cleanPath(path)
	if err != nil {
		return err
	}
	return c.do(http.MethodDelete, path, nil, nil, nil, sha256Hex(nil))
}

func (c *Client) objectURL(path string) string {
	return c.endpoint + "/" + c.bucket + "/" + escapePath(path)
}

func (c *Client) do(method, path string, query map[string]string, headers map[string]string, body []byte, payloadHash string) error {
	endpoint := c.objectURL(path)
	if len(query) > 0 {
		endpoint += "?" + encodeQuery(query)
	}
	req, err := http.NewRequest(method, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	now := c.now().UTC()
	req.Header.Set("x-amz-date", now.Format("20060102T150405Z"))
	if _, ok := headers["x-amz-content-sha256"]; !ok {
		req.Header.Set("x-amz-content-sha256", payloadHash)
	}
	signed := map[string]string{"host": req.URL.Host}
	for k := range req.Header {
		lk := strings.ToLower(k)
		if lk == "x-amz-content-sha256" || lk == "x-amz-date" {
			signed[lk] = strings.TrimSpace(req.Header.Get(k))
		}
	}
	req.Header.Set("Authorization", c.authorization(method, path, query, signed, payloadHash, now))
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("r2 %s gagal (%d): %s", method, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

func (c *Client) presign(method, path string, ttl time.Duration, extra map[string]string) string {
	if ttl <= 0 {
		ttl = time.Hour
	}
	if ttl > maxPresign {
		ttl = maxPresign
	}
	now := c.now().UTC()
	date := now.Format("20060102")
	query := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    c.accessKey + "/" + credentialScope(date),
		"X-Amz-Date":          now.Format("20060102T150405Z"),
		"X-Amz-Expires":       fmt.Sprintf("%d", int(ttl.Seconds())),
		"X-Amz-SignedHeaders": "host",
	}
	for k, v := range extra {
		query[k] = v
	}
	sig := c.signature(method, path, query, map[string]string{"host": c.host()}, "UNSIGNED-PAYLOAD", now)
	query["X-Amz-Signature"] = sig
	return c.objectURL(path) + "?" + encodeQuery(query)
}

func (c *Client) authorization(method, path string, query map[string]string, signed map[string]string, payloadHash string, now time.Time) string {
	date := now.Format("20060102")
	sig := c.signature(method, path, query, signed, payloadHash, now)
	names := make([]string, 0, len(signed))
	for k := range signed {
		names = append(names, k)
	}
	sort.Strings(names)
	return "AWS4-HMAC-SHA256 Credential=" + c.accessKey + "/" + credentialScope(date) +
		", SignedHeaders=" + strings.Join(names, ";") + ", Signature=" + sig
}

func (c *Client) signature(method, path string, query, signed map[string]string, payloadHash string, now time.Time) string {
	date := now.Format("20060102")
	names := make([]string, 0, len(signed))
	for k := range signed {
		names = append(names, k)
	}
	sort.Strings(names)
	var canonHeaders strings.Builder
	for _, n := range names {
		canonHeaders.WriteString(n + ":" + strings.TrimSpace(signed[n]) + "\n")
	}
	canonical := strings.Join([]string{
		method,
		"/" + c.bucket + "/" + escapePath(path),
		encodeQuery(query),
		canonHeaders.String(),
		strings.Join(names, ";"),
		payloadHash,
	}, "\n")
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		now.Format("20060102T150405Z"),
		credentialScope(date),
		sha256Hex([]byte(canonical)),
	}, "\n")
	kDate := hmac256([]byte("AWS4"+c.secretKey), date)
	kRegion := hmac256(kDate, region)
	kService := hmac256(kRegion, service)
	kSigning := hmac256(kService, "aws4_request")
	return hex.EncodeToString(hmac256(kSigning, stringToSign))
}

func credentialScope(date string) string {
	return date + "/" + region + "/" + service + "/aws4_request"
}

func (c *Client) host() string {
	u, _ := url.Parse(c.endpoint)
	return u.Host
}

func hmac256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	_, _ = m.Write([]byte(data))
	return m.Sum(nil)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func escapePath(path string) string {
	parts := strings.Split(strings.TrimLeft(path, "/"), "/")
	for i, p := range parts {
		parts[i] = uriEscape(p)
	}
	return strings.Join(parts, "/")
}

// uriEscape mengikuti RFC 3986: hanya unreserved yang lolos tanpa escape.
func uriEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func encodeQuery(query map[string]string) string {
	if len(query) == 0 {
		return ""
	}
	keys := make([]string, 0, len(query))
	for k := range query {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, uriEscape(k)+"="+uriEscape(query[k]))
	}
	return strings.Join(parts, "&")
}

func cleanPath(path string) (string, error) {
	path = strings.TrimLeft(strings.TrimSpace(path), "/")
	if path == "" || strings.Contains(path, "//") || strings.Contains(path, "..") {
		return "", fmt.Errorf("path berkas tidak valid")
	}
	return path, nil
}

// contentTypeForPath dipakai tes dan pemanggil yang tidak tahu tipe berkas.
func contentTypeForPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pdf":
		return "application/pdf"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	default:
		return "application/octet-stream"
	}
}
