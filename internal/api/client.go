package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client talks to Mastodon servers.
type Client struct {
	HTTP *http.Client
	// Scheme of the servers: "https", or "http" for the tests.
	Scheme string
}

// NewClient returns a Client of the servers over HTTPS.
func NewClient() *Client {
	return &Client{HTTP: &http.Client{Timeout: 60 * time.Second}, Scheme: "https"}
}

// URL is the URL of path (with its query) on server.
func (c *Client) URL(server, path string, query url.Values) string {
	u := c.Scheme + "://" + server + path
	if len(query) > 0 {
		sep := "?"
		if strings.Contains(u, "?") {
			sep = "&"
		}
		u += sep + query.Encode()
	}
	return u
}

// StreamingURL is the URL of the streaming API of acc (the token goes in
// the header: StreamingHeader).
func (c *Client) StreamingURL(acc Account) string {
	ws := "wss"
	if c.Scheme == "http" {
		ws = "ws"
	}
	return ws + "://" + acc.Server + "/api/v1/streaming"
}

// StreamingHeader is the header of the request of the streaming API.
func (c *Client) StreamingHeader(acc Account) http.Header {
	return http.Header{"Authorization": {"Bearer " + acc.Token}}
}

// Response is the answer of a server.
type Response struct {
	Code int
	Body []byte
}

// Do sends a request with the token of acc.
func (c *Client) Do(ctx context.Context, acc Account, method, u string, body io.Reader, contentType string) (Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return Response{}, err
	}
	if acc.Token != "" {
		req.Header.Set("Authorization", "Bearer "+acc.Token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return Response{}, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	return Response{res.StatusCode, data}, err
}

// errorOf is the error of an answer that is not 2xx.
func errorOf(res Response) error {
	if res.Code >= 200 && res.Code < 300 {
		return nil
	}
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(res.Body, &e) == nil && e.Error != "" {
		return fmt.Errorf("%d: %s", res.Code, e.Error)
	}
	return fmt.Errorf("%d: %.200s", res.Code, bytes.TrimSpace(res.Body))
}

// REST calls endpoint (a path, with its query) of the REST API with body
// as JSON (not with GET), and returns the answer decoded. An answer that is
// not 2xx is an error.
func (c *Client) REST(ctx context.Context, acc Account, method, endpoint string, body any) (any, error) {
	method = strings.ToUpper(method)
	var r io.Reader
	contentType := ""
	if method != http.MethodGet && method != http.MethodHead && body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(data)
		contentType = "application/json"
	}
	res, err := c.Do(ctx, acc, method, c.URL(acc.Server, endpoint, nil), r, contentType)
	if err != nil {
		return nil, err
	}
	if err := errorOf(res); err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, endpoint, err)
	}
	if len(bytes.TrimSpace(res.Body)) == 0 {
		return map[string]any{}, nil
	}
	var v any
	if err := json.Unmarshal(res.Body, &v); err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, endpoint, err)
	}
	return v, nil
}

// VerifyCredentials returns the username of the token.
func (c *Client) VerifyCredentials(ctx context.Context, server, token string) (string, error) {
	res, err := c.Do(ctx, Account{Server: server, Token: token}, http.MethodGet,
		c.URL(server, "/api/v1/accounts/verify_credentials", nil), nil, "")
	if err != nil {
		return "", err
	}
	if err := errorOf(res); err != nil {
		return "", fmt.Errorf("login failed: %w", err)
	}
	var cred struct {
		Username string `json:"username"`
	}
	if err := json.Unmarshal(res.Body, &cred); err != nil || cred.Username == "" {
		return "", fmt.Errorf("login failed: no username in %.200s", res.Body)
	}
	return cred.Username, nil
}

// Timeline gets the latest statuses of src, or those older than maxID.
func (c *Client) Timeline(ctx context.Context, acc Account, src Source, maxID string) ([]*Status, error) {
	q := url.Values{}
	for k, v := range src.Query {
		q[k] = v
	}
	if maxID != "" {
		q.Set("max_id", maxID)
	}
	res, err := c.Do(ctx, acc, http.MethodGet, c.URL(acc.Server, src.Path, q), nil, "")
	if err != nil {
		return nil, err
	}
	if err := errorOf(res); err != nil {
		return nil, err
	}
	statuses, err := ParseStatuses(res.Body)
	if err != nil {
		return nil, err
	}
	if tag := src.Stream.Tag; tag != "" {
		kept := statuses[:0]
		for _, s := range statuses {
			if s.HasTag(tag) {
				kept = append(kept, s)
			}
		}
		statuses = kept
	}
	return statuses, nil
}

// UploadMedia posts a file to /api/v2/media and returns the id of the
// media.
func (c *Client) UploadMedia(ctx context.Context, acc Account, name string, data []byte) (string, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", name)
	if err != nil {
		return "", err
	}
	fw.Write(data)
	mw.Close()
	res, err := c.Do(ctx, acc, http.MethodPost, c.URL(acc.Server, "/api/v2/media", nil), &body, mw.FormDataContentType())
	if err != nil {
		return "", err
	}
	if err := errorOf(res); err != nil {
		return "", fmt.Errorf("failed to upload media: %w", err)
	}
	var m struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(res.Body, &m); err != nil || m.ID == "" {
		return "", fmt.Errorf("failed to upload media: %.200s", res.Body)
	}
	return m.ID, nil
}

// Download gets a file (an image of a status: no token is sent).
func (c *Client) Download(ctx context.Context, u string) ([]byte, error) {
	res, err := c.Do(ctx, Account{}, http.MethodGet, u, nil, "")
	if err != nil {
		return nil, err
	}
	if err := errorOf(res); err != nil {
		return nil, fmt.Errorf("%s: %w", u, err)
	}
	return res.Body, nil
}
