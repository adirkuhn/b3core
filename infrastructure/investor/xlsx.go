// Package investor reads the files that B3 exports in its investor area
// ("Área do Investidor"): the trades ("Negociação") and the movements
// ("Movimentação") of a user.
package investor

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

var (
	// ErrNotAWorkbook means that the file is not an XLSX workbook.
	ErrNotAWorkbook = errors.New("investor: not an xlsx workbook")
	// ErrTooBig means that the workbook expands beyond the limits.
	ErrTooBig = errors.New("investor: workbook too big")
)

// Limits of a workbook, far above the exports of a person.
const (
	maxSheetBytes = 64 << 20
	maxRows       = 20_000
	maxColumns    = 64
	maxCell       = 1000
	// maxShared bounds the distinct texts of a workbook.
	maxShared = 200_000
)

// readSheet returns the cells of the first sheet as text, row by row.
// Numbers keep the text in the file, which XLSX writes with a dot.
func readSheet(content []byte) ([][]string, error) {
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, ErrNotAWorkbook
	}
	files := map[string]*zip.File{}
	for _, f := range archive.File {
		files[f.Name] = f
	}
	sheet := firstSheet(files)
	if files[sheet] == nil {
		return nil, ErrNotAWorkbook
	}
	var shared []string
	if f := files["xl/sharedStrings.xml"]; f != nil {
		if shared, err = readShared(f); err != nil {
			return nil, err
		}
	}
	return readRows(files[sheet], shared)
}

// open returns the content of a file of the archive, refusing one that
// expands beyond the limit.
func open(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > maxSheetBytes {
		return nil, ErrTooBig
	}
	r, err := f.Open()
	if err != nil {
		return nil, ErrNotAWorkbook
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(io.LimitReader(r, maxSheetBytes+1))
	if err != nil {
		return nil, ErrNotAWorkbook
	}
	if len(data) > maxSheetBytes {
		return nil, ErrTooBig
	}
	return data, nil
}

// firstSheet follows the workbook to its first sheet.
func firstSheet(files map[string]*zip.File) string {
	const fallback = "xl/worksheets/sheet1.xml"
	book, rels := files["xl/workbook.xml"], files["xl/_rels/workbook.xml.rels"]
	if book == nil || rels == nil {
		return fallback
	}
	var wb struct {
		Sheets []struct {
			ID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	var rs struct {
		Relationships []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if decode(book, &wb) != nil || decode(rels, &rs) != nil || len(wb.Sheets) == 0 {
		return fallback
	}
	for _, r := range rs.Relationships {
		if r.ID == wb.Sheets[0].ID {
			target := strings.TrimPrefix(r.Target, "/")
			if !strings.HasPrefix(target, "xl/") {
				target = path.Join("xl", target)
			}
			return path.Clean(target)
		}
	}
	return fallback
}

func decode(f *zip.File, target any) error {
	data, err := open(f)
	if err != nil {
		return err
	}
	return xml.Unmarshal(data, target)
}

// readShared streams the shared strings, so that a workbook of many tiny
// texts is refused before it fills the memory.
func readShared(f *zip.File) ([]string, error) {
	data, err := open(f)
	if err != nil {
		return nil, err
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var out []string
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, ErrNotAWorkbook
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "si" {
			continue
		}
		if len(out) == maxShared {
			return nil, ErrTooBig
		}
		var item struct {
			Text string `xml:"t"`
			Runs []struct {
				Text string `xml:"t"`
			} `xml:"r"`
		}
		if err := decoder.DecodeElement(&item, &start); err != nil {
			return nil, ErrNotAWorkbook
		}
		text := item.Text
		for _, r := range item.Runs {
			text += r.Text
		}
		if len(text) > maxCell {
			text = text[:maxCell]
		}
		out = append(out, text)
	}
}

type cell struct {
	Ref    string `xml:"r,attr"`
	Type   string `xml:"t,attr"`
	Value  string `xml:"v"`
	Inline string `xml:"is>t"`
}

func readRows(f *zip.File, shared []string) ([][]string, error) {
	data, err := open(f)
	if err != nil {
		return nil, err
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var rows [][]string
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return rows, nil
		}
		if err != nil {
			return nil, ErrNotAWorkbook
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "row":
			if len(rows) == maxRows {
				return nil, ErrTooBig
			}
			rows = append(rows, nil)
		case "c":
			var c cell
			if err := decoder.DecodeElement(&c, &start); err != nil || len(rows) == 0 {
				return nil, ErrNotAWorkbook
			}
			column := columnOf(c.Ref, len(rows[len(rows)-1]))
			if column >= maxColumns {
				return nil, ErrTooBig
			}
			row := rows[len(rows)-1]
			for len(row) <= column {
				row = append(row, "")
			}
			text, err := c.text(shared)
			if err != nil {
				return nil, err
			}
			row[column] = text
			rows[len(rows)-1] = row
		}
	}
}

func (c cell) text(shared []string) (string, error) {
	var text string
	switch c.Type {
	case "s":
		i, err := strconv.Atoi(strings.TrimSpace(c.Value))
		if err != nil || i < 0 || i >= len(shared) {
			return "", fmt.Errorf("%w: shared string %q", ErrNotAWorkbook, c.Value)
		}
		text = shared[i]
	case "inlineStr":
		text = c.Inline
	default:
		text = c.Value
	}
	if len(text) > maxCell {
		text = text[:maxCell]
	}
	return strings.TrimSpace(text), nil
}

// columnOf reads the letters of a reference such as C12, counting from zero,
// and returns next for a cell without one.
func columnOf(ref string, next int) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		n = n*26 + int(r-'A'+1)
		if n > maxColumns {
			return maxColumns
		}
	}
	if n == 0 {
		return next
	}
	return n - 1
}
