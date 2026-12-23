package investor

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// workbook writes a small XLSX file whose first sheet holds the rows. Cells
// that look like numbers are numeric and the others shared strings.
func workbook(t *testing.T, rows [][]string) []byte {
	t.Helper()
	var shared []string
	var sheet strings.Builder
	sheet.WriteString(`<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for r, row := range rows {
		fmt.Fprintf(&sheet, `<row r="%d">`, r+1)
		for c, cell := range row {
			ref := fmt.Sprintf("%c%d", 'A'+c, r+1)
			if cell == "" {
				continue
			}
			if _, err := fmt.Sscanf(cell, "%g", new(float64)); err == nil && !strings.ContainsAny(cell, "/- ") {
				fmt.Fprintf(&sheet, `<c r="%s"><v>%s</v></c>`, ref, cell)
				continue
			}
			fmt.Fprintf(&sheet, `<c r="%s" t="s"><v>%d</v></c>`, ref, len(shared))
			shared = append(shared, cell)
		}
		sheet.WriteString(`</row>`)
	}
	sheet.WriteString(`</sheetData></worksheet>`)
	var strs strings.Builder
	strs.WriteString(`<?xml version="1.0"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	for _, s := range shared {
		fmt.Fprintf(&strs, `<si><t>%s</t></si>`, s)
	}
	strs.WriteString(`</sst>`)
	files := map[string]string{
		"xl/workbook.xml": `<?xml version="1.0"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" ` +
			`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Negociação" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="worksheet" Target="worksheets/sheet7.xml"/></Relationships>`,
		"xl/worksheets/sheet7.xml": sheet.String(),
		"xl/sharedStrings.xml":     strs.String(),
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, content := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReadSheet(t *testing.T) {
	rows := [][]string{{"Data", "Código", "Preço"}, {"05/01/2026", "", "12.5"}, {"06/01/2026", "ABCD4", "-"}}
	got, err := readSheet(workbook(t, rows))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || !slices.Equal(got[0], rows[0]) || !slices.Equal(got[1], []string{"05/01/2026", "", "12.5"}) || !slices.Equal(got[2], rows[2]) {
		t.Errorf("rows = %q", got)
	}
}

func TestReadSheetRefusesWhatIsNotAWorkbook(t *testing.T) {
	if _, err := readSheet([]byte("Data;Código\n")); !errors.Is(err, ErrNotAWorkbook) {
		t.Errorf("err = %v", err)
	}
}

func TestReadSheetRefusesAHugeSheet(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, _ := w.Create("xl/worksheets/sheet1.xml")
	// Compresses to a few kilobytes, expands past the limit.
	if _, err := f.Write(bytes.Repeat([]byte(" "), maxSheetBytes+1)); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	if _, err := readSheet(buf.Bytes()); !errors.Is(err, ErrTooBig) {
		t.Errorf("err = %v", err)
	}
}

func TestReadSheetRefusesTooManySharedStrings(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	sheet, _ := w.Create("xl/worksheets/sheet1.xml")
	_, _ = sheet.Write([]byte(`<worksheet><sheetData/></worksheet>`))
	// A few kilobytes compressed, millions of tiny strings in memory.
	shared, _ := w.Create("xl/sharedStrings.xml")
	_, _ = shared.Write([]byte(`<sst>` + strings.Repeat(`<si/>`, maxShared+1) + `</sst>`))
	_ = w.Close()
	if _, err := readSheet(buf.Bytes()); !errors.Is(err, ErrTooBig) {
		t.Errorf("err = %v", err)
	}
}
