package backupdest

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

// s3Target keeps archives under a prefix in an S3-compatible bucket (AWS S3,
// Backblaze B2, MinIO, Wasabi and the like), using path-style addresses and
// signature version 4. An archive goes up in one request, so the largest
// archive is bounded by the service's single-upload limit (5 GB on AWS).
type s3Target struct {
	cfg    s3Config
	secret secretData
	http   *http.Client
	now    func() time.Time
}

type s3Config struct {
	Endpoint string // https://s3.example.test (no path)
	Region   string
	Bucket   string
	Prefix   string // "" or "famlogic/"
}

func (t *s3Target) objectURL(name string) string {
	return strings.TrimRight(t.cfg.Endpoint, "/") + "/" + t.cfg.Bucket + "/" + escapePath(t.cfg.Prefix+name)
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}

// sign adds an AWS signature version 4 Authorization header. payloadHash is
// the hex SHA-256 of the body.
func (t *s3Target) sign(req *http.Request, payloadHash string) {
	now := t.now().UTC()
	date, stamp := now.Format("20060102"), now.Format("20060102T150405Z")
	req.Header.Set("x-amz-date", stamp)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	req.Header.Set("Host", req.URL.Host)
	signed := []string{"host", "x-amz-content-sha256", "x-amz-date"}
	var canonHeaders strings.Builder
	for _, h := range signed {
		v := req.URL.Host
		if h != "host" {
			v = req.Header.Get(h)
		}
		canonHeaders.WriteString(h + ":" + strings.TrimSpace(v) + "\n")
	}
	q := req.URL.Query()
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var cq []string
	for _, k := range keys {
		vs := q[k]
		sort.Strings(vs)
		for _, v := range vs {
			cq = append(cq, awsEscape(k)+"="+awsEscape(v))
		}
	}
	canonical := strings.Join([]string{req.Method, req.URL.EscapedPath(), strings.Join(cq, "&"), canonHeaders.String(), strings.Join(signed, ";"), payloadHash}, "\n")
	scope := date + "/" + t.cfg.Region + "/s3/aws4_request"
	toSign := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + sha256Hex([]byte(canonical))
	k := hmacSHA256([]byte("AWS4"+t.secret.SecretAccessKey), date)
	k = hmacSHA256(k, t.cfg.Region)
	k = hmacSHA256(k, "s3")
	k = hmacSHA256(k, "aws4_request")
	sig := hex.EncodeToString(hmacSHA256(k, toSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+t.secret.AccessKeyID+"/"+scope+", SignedHeaders="+strings.Join(signed, ";")+", Signature="+sig)
}

func awsEscape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func (t *s3Target) do(ctx context.Context, method, rawURL string, body io.Reader, size int64, payloadHash string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = size
	}
	t.sign(req, payloadHash)
	return t.http.Do(req)
}

const emptyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func (t *s3Target) Available(ctx context.Context) (bool, string) {
	resp, err := t.do(ctx, http.MethodHead, strings.TrimRight(t.cfg.Endpoint, "/")+"/"+t.cfg.Bucket, nil, 0, emptyHash)
	if err != nil {
		return false, "cannot reach the storage service: " + unwrapNet(err).Error()
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case 200:
		return true, ""
	case 301, 400, 403:
		return false, "the storage service refused the access key, or the region is wrong for this bucket."
	case 404:
		return false, "the bucket " + t.cfg.Bucket + " does not exist there. Create it first."
	}
	return false, fmt.Sprintf("the storage service answered %d", resp.StatusCode)
}

func (t *s3Target) Put(ctx context.Context, name, local string) error {
	f, err := os.Open(local)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	resp, err := t.do(ctx, http.MethodPut, t.objectURL(name), f, size, hex.EncodeToString(h.Sum(nil)))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("the storage service refused the upload (%d) %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func (t *s3Target) Open(ctx context.Context, name string) (io.ReadCloser, error) {
	resp, err := t.do(ctx, http.MethodGet, t.objectURL(name), nil, 0, emptyHash)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("the storage service answered %d", resp.StatusCode)
	}
	return resp.Body, nil
}

type listResult struct {
	Contents []struct {
		Key string `xml:"Key"`
	} `xml:"Contents"`
	Truncated bool   `xml:"IsTruncated"`
	NextToken string `xml:"NextContinuationToken"`
}

func (t *s3Target) Names(ctx context.Context) ([]string, error) {
	var out []string
	token := ""
	for {
		q := url.Values{"list-type": {"2"}, "prefix": {t.cfg.Prefix}}
		if token != "" {
			q.Set("continuation-token", token)
		}
		u := strings.TrimRight(t.cfg.Endpoint, "/") + "/" + t.cfg.Bucket + "?" + strings.ReplaceAll(q.Encode(), "+", "%20")
		resp, err := t.do(ctx, http.MethodGet, u, nil, 0, emptyHash)
		if err != nil {
			return nil, err
		}
		var lr listResult
		err = xml.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&lr)
		resp.Body.Close()
		if resp.StatusCode != 200 || err != nil {
			return nil, fmt.Errorf("could not list the bucket (%d)", resp.StatusCode)
		}
		for _, c := range lr.Contents {
			if rest, ok := strings.CutPrefix(c.Key, t.cfg.Prefix); ok && !strings.Contains(rest, "/") {
				out = append(out, rest)
			}
		}
		if !lr.Truncated || lr.NextToken == "" {
			return out, nil
		}
		token = lr.NextToken
	}
}

func (t *s3Target) Remove(ctx context.Context, name string) error {
	resp, err := t.do(ctx, http.MethodDelete, t.objectURL(name), nil, 0, emptyHash)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("could not remove %s (%d)", name, resp.StatusCode)
	}
	return nil
}

func (t *s3Target) Close() error { return nil }
