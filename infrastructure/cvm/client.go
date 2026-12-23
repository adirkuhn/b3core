package cvm

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/domain/fundamentals"
	"github.com/adirkuhn/b3core/internal/fetch"
)

// Host is the origin of the open data of the CVM.
const Host = "https://dados.cvm.gov.br"

// maxDownload is far above the largest archive, the ITR of about 30 MiB.
const maxDownload = 256 << 20

// Client downloads archives of the CVM.
type Client struct {
	host  string
	files fetch.Client
}

var _ appfundamentals.Source = Client{}

// NewClient returns a client for the given origin.
func NewClient(host string) Client {
	return Client{host: host, files: fetch.New(10*time.Minute, maxDownload)}
}

func (c Client) url(a appfundamentals.Archive) string {
	return fmt.Sprintf("%s/dados/CIA_ABERTA/DOC/%s/DADOS/%s.zip", c.host, strings.ToUpper(string(a.Document)), a.Name())
}

// Stamp implements appfundamentals.Source.
func (c Client) Stamp(ctx context.Context, a appfundamentals.Archive) (string, error) {
	stamp, err := c.files.Stamp(ctx, c.url(a))
	if errors.Is(err, fetch.ErrNotFound) {
		return "", fundamentals.ErrNotPublished
	}
	return stamp, err
}

// Statements implements appfundamentals.Source.
func (c Client) Statements(ctx context.Context, a appfundamentals.Archive) (s fundamentals.Statements, err error) {
	err = c.open(ctx, a, func(r *zip.Reader) (err error) {
		s, err = ReadStatements(r)
		return err
	})
	return s, err
}

// Register implements appfundamentals.Source.
func (c Client) Register(ctx context.Context, a appfundamentals.Archive) (companies []fundamentals.Company, err error) {
	err = c.open(ctx, a, func(r *zip.Reader) (err error) {
		companies, err = ReadRegister(r)
		return err
	})
	return companies, err
}

// open downloads an archive to a temporary file, which a zip needs to be
// read, and removes it afterwards.
func (c Client) open(ctx context.Context, a appfundamentals.Archive, read func(*zip.Reader) error) (err error) {
	file, err := os.CreateTemp("", "cvm-*.zip")
	if err != nil {
		return fmt.Errorf("temporary file: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close(), os.Remove(file.Name())) }()
	size, err := c.files.Save(ctx, c.url(a), file)
	if errors.Is(err, fetch.ErrNotFound) {
		return fundamentals.ErrNotPublished
	}
	if err != nil {
		return err
	}
	archive, err := zip.NewReader(file, size)
	if err != nil {
		return ErrNotAnArchive
	}
	return read(archive)
}
