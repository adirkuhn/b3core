// Package fetch downloads public files from fixed hosts with strict limits.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ErrNotFound means that the server has no such file.
var ErrNotFound = errors.New("fetch: not found")

// ErrTooLarge means that the answer exceeds the limit.
var ErrTooLarge = errors.New("fetch: answer is too large")

// Client downloads files.
type Client struct {
	http  *http.Client
	limit int64
}

// New returns a client that reads at most limit bytes. It does not follow
// redirects, so a host cannot send it to another one.
func New(timeout time.Duration, limit int64) Client {
	return Client{limit: limit, http: &http.Client{
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Get returns the body of a successful answer.
func (c Client) Get(ctx context.Context, url string) (body []byte, err error) {
	err = c.read(ctx, url, func(r io.Reader) (err error) {
		body, err = ReadAll(r, c.limit)
		return err
	})
	return body, err
}

// Save writes the body of a successful answer, for files too large for the
// memory, and returns its size.
func (c Client) Save(ctx context.Context, url string, w io.Writer) (size int64, err error) {
	err = c.read(ctx, url, func(r io.Reader) (err error) {
		if size, err = io.Copy(w, io.LimitReader(r, c.limit+1)); err == nil && size > c.limit {
			return ErrTooLarge
		}
		return err
	})
	return size, err
}

func (c Client) read(ctx context.Context, url string, use func(io.Reader) error) (err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "Mozilla/5.0 (compatible; market-data-import)")
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, response.Body.Close()) }()
	if response.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch %s: status %d", request.URL.Host, response.StatusCode)
	}
	return use(response.Body)
}

// ReadAll reads everything, or fails when there is more than limit bytes.
func ReadAll(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, ErrTooLarge
	}
	return data, nil
}
