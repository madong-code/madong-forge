package support

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// FileText extracts plain text and tabular rows from uploaded documents,
// mirroring PHP app/support/FileText.php.
type FileText struct{}

var fileTextExts = map[string]bool{
	"txt": true, "md": true, "csv": true, "tsv": true, "json": true, "log": true,
	"html": true, "htm": true, "docx": true, "xlsx": true, "pptx": true, "pdf": true,
}

func (FileText) Supports(ext string) bool { return fileTextExts[strings.ToLower(ext)] }

func (FileText) Extract(abs, ext string) string {
	ft := FileText{}
	ext = strings.ToLower(ext)
	raw, err := os.ReadFile(abs)
	if err != nil {
		return ""
	}
	switch ext {
	case "txt", "md", "csv", "tsv", "json", "log":
		return string(raw)
	case "html", "htm":
		text := stripHTML(string(raw))
		return strings.Join(strings.Fields(html.UnescapeString(text)), " ")
	case "docx":
		return ft.Docx(abs)
	case "pdf":
		return ft.Pdf(abs)
	case "xlsx":
		sheets := ft.XlsxSheets(abs, 5000)
		var out []string
		for _, sheet := range sheets {
			var lines []string
			for _, row := range sheet.Rows {
				lines = append(lines, strings.Join(row, "\t"))
			}
			if text := strings.TrimSpace(strings.Join(lines, "\n")); text != "" {
				out = append(out, text)
			}
		}
		return strings.TrimSpace(strings.Join(out, "\n\n"))
	case "pptx":
		return ft.Pptx(abs)
	}
	return ""
}

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

func stripHTML(s string) string {
	return htmlTagRe.ReplaceAllString(s, " ")
}

func (FileText) Docx(abs string) string {
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return ""
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return ""
		}
		raw, _ := io.ReadAll(io.LimitReader(rc, 16<<20))
		rc.Close()
		xmlText := string(raw)
		xmlText = strings.ReplaceAll(xmlText, "</w:p>", "\n")
		xmlText = regexp.MustCompile(`<w:tab[^>]*\/>`).ReplaceAllString(xmlText, "\t")
		return strings.TrimSpace(html.UnescapeString(stripHTML(xmlText)))
	}
	return ""
}

func (FileText) Pdf(abs string) string {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return ""
	}
	out, err := exec.Command("pdftotext", "-layout", abs, "-").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

type XlsxSheet struct {
	Name string
	Rows [][]string
}

func (FileText) XlsxSheets(abs string, maxRows int) []XlsxSheet {
	if maxRows <= 0 {
		maxRows = 2000
	}
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return nil
	}
	defer zr.Close()
	shared := []string{}
	sheetFiles := map[int]*zip.File{}
	for _, f := range zr.File {
		switch {
		case f.Name == "xl/sharedStrings.xml":
			if rc, err := f.Open(); err == nil {
				raw, _ := io.ReadAll(io.LimitReader(rc, 16<<20))
				rc.Close()
				var ss struct {
					SI []struct {
						Text string `xml:",chardata"`
						T    []struct {
							Text string `xml:",chardata"`
						} `xml:"t"`
					} `xml:"si"`
				}
				if xml.Unmarshal(raw, &ss) == nil {
					for _, si := range ss.SI {
						text := si.Text
						if text == "" {
							var b strings.Builder
							for _, t := range si.T {
								b.WriteString(t.Text)
							}
							text = b.String()
						}
						shared = append(shared, strings.TrimSpace(text))
					}
				}
			}
		case strings.HasPrefix(f.Name, "xl/worksheets/sheet") && strings.HasSuffix(f.Name, ".xml"):
			numStr := strings.TrimSuffix(strings.TrimPrefix(f.Name, "xl/worksheets/sheet"), ".xml")
			if idx, err := strconv.Atoi(numStr); err == nil {
				sheetFiles[idx] = f
			}
		}
	}
	indexes := make([]int, 0, len(sheetFiles))
	for idx := range sheetFiles {
		indexes = append(indexes, idx)
	}
	sort.Ints(indexes)
	if len(indexes) > 5 {
		indexes = indexes[:5]
	}
	var sheets []XlsxSheet
	for _, idx := range indexes {
		rc, err := sheetFiles[idx].Open()
		if err != nil {
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(rc, 16<<20))
		rc.Close()
		var doc struct {
			Rows []struct {
				C []struct {
					T  string `xml:"t,attr"`
					V  string `xml:"v"`
					Is struct {
						T []string `xml:"t"`
					} `xml:"is"`
				} `xml:"c"`
			} `xml:"sheetData>row"`
		}
		if xml.Unmarshal(raw, &doc) != nil {
			continue
		}
		var rows [][]string
		for _, row := range doc.Rows {
			if len(rows) >= maxRows {
				break
			}
			var cells []string
			for _, c := range row.C {
				value := c.V
				switch c.T {
				case "inlineStr":
					value = strings.Join(c.Is.T, "")
				case "s":
					if n, err := strconv.Atoi(value); err == nil && n >= 0 && n < len(shared) {
						value = shared[n]
					}
				case "b":
					if value == "1" {
						value = "TRUE"
					} else {
						value = "FALSE"
					}
				}
				cells = append(cells, strings.TrimSpace(regexp.MustCompile(`[\t\r\n]+`).ReplaceAllString(value, " ")))
			}
			if strings.Join(cells, "") != "" {
				rows = append(rows, cells)
			}
		}
		if len(rows) > 0 {
			sheets = append(sheets, XlsxSheet{Name: fmt.Sprintf("Sheet%d", idx), Rows: rows})
		}
	}
	return sheets
}

func (FileText) Pptx(abs string) string {
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return ""
	}
	defer zr.Close()
	files := map[int]*zip.File{}
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml") {
			numStr := strings.TrimSuffix(strings.TrimPrefix(f.Name, "ppt/slides/slide"), ".xml")
			if idx, err := strconv.Atoi(numStr); err == nil {
				files[idx] = f
			}
		}
	}
	indexes := make([]int, 0, len(files))
	for idx := range files {
		indexes = append(indexes, idx)
	}
	sort.Ints(indexes)
	if len(indexes) > 100 {
		indexes = indexes[:100]
	}
	var slides []string
	for _, idx := range indexes {
		rc, err := files[idx].Open()
		if err != nil {
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(rc, 8<<20))
		rc.Close()
		var doc struct {
			T []string `xml:"t"`
		}
		if xml.Unmarshal(raw, &doc) != nil {
			continue
		}
		var parts []string
		for _, text := range doc.T {
			if s := strings.TrimSpace(text); s != "" {
				parts = append(parts, s)
			}
		}
		if len(parts) > 0 {
			slides = append(slides, fmt.Sprintf("第 %d 页\n%s", idx, strings.Join(parts, "\n")))
		}
	}
	return strings.Join(slides, "\n\n")
}

type TableData struct {
	Headers   []string   `json:"headers"`
	Rows      [][]string `json:"rows"`
	TotalRows int        `json:"total_rows"`
	Truncated bool       `json:"truncated"`
	Sheet     string     `json:"sheet,omitempty"`
}

// TableRows parses CSV/TSV/XLSX/JSON into a previewable table structure.
func (FileText) TableRows(abs, ext string, maxRows int) TableData {
	ext = strings.ToLower(ext)
	empty := TableData{Headers: []string{}, Rows: [][]string{}}
	if maxRows <= 0 {
		maxRows = 500
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return empty
	}
	switch ext {
	case "csv", "tsv":
		text := strings.TrimPrefix(string(raw), "\xEF\xBB\xBF")
		delim := '\t'
		if ext == "csv" {
			delim = detectDelimiter(text)
		}
		reader := csv.NewReader(strings.NewReader(text))
		reader.Comma = delim
		reader.LazyQuotes = true
		reader.FieldsPerRecord = -1
		parsed, _ := reader.ReadAll()
		return shapeTable(parsed, maxRows)
	case "xlsx":
		sheets := (FileText{}).XlsxSheets(abs, maxRows+1)
		if len(sheets) == 0 {
			return empty
		}
		table := shapeTable(sheets[0].Rows, maxRows)
		table.Sheet = sheets[0].Name
		return table
	case "json":
		var decoded any
		if json.Unmarshal(raw, &decoded) != nil {
			return empty
		}
		var parsed [][]string
		switch v := decoded.(type) {
		case []any:
			if len(v) > 0 {
				if _, ok := v[0].(map[string]any); ok {
					seen := map[string]bool{}
					var headers []string
					for _, item := range v[:min(len(v), 50)] {
						if m, ok := item.(map[string]any); ok {
							for key := range m {
								if !seen[key] {
									seen[key] = true
									headers = append(headers, key)
								}
							}
						}
					}
					sort.Strings(headers)
					parsed = append(parsed, headers)
					for _, item := range v {
						m := MapOf(item)
						var row []string
						for _, h := range headers {
							row = append(row, scalarString(m[h]))
						}
						parsed = append(parsed, row)
					}
					return shapeTable(parsed, maxRows)
				}
			}
			parsed = append(parsed, []string{"值"})
			for _, item := range v {
				parsed = append(parsed, []string{scalarString(item)})
			}
			return shapeTable(parsed, maxRows)
		}
	}
	return empty
}

func scalarString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case map[string]any, []any:
		return JSONString(x)
	default:
		return StrOf(x)
	}
}

func detectDelimiter(raw string) rune {
	firstLine := strings.SplitN(raw, "\n", 2)[0]
	commas := strings.Count(firstLine, ",")
	tabs := strings.Count(firstLine, "\t")
	semis := strings.Count(firstLine, ";")
	if tabs > commas && tabs >= semis {
		return '\t'
	}
	if semis > commas && semis > 0 {
		return ';'
	}
	return ','
}

func shapeTable(parsed [][]string, maxRows int) TableData {
	var clean [][]string
	for _, row := range parsed {
		if strings.Join(row, "") != "" {
			clean = append(clean, row)
		}
	}
	if len(clean) == 0 {
		return TableData{Headers: []string{}, Rows: [][]string{}}
	}
	width := 0
	for _, row := range clean[:min(len(clean), 200)] {
		if len(row) > width {
			width = len(row)
		}
	}
	if width > 60 {
		width = 60
	}
	headers := make([]string, width)
	for i := 0; i < width; i++ {
		h := ""
		if i < len(clean[0]) {
			h = strings.TrimSpace(clean[0][i])
		}
		if h == "" {
			h = fmt.Sprintf("列%d", i+1)
		}
		headers[i] = h
	}
	body := clean[1:]
	rows := [][]string{}
	for _, row := range body[:min(len(body), maxRows)] {
		cells := make([]string, width)
		for i := 0; i < width; i++ {
			if i < len(row) {
				cells[i] = strings.TrimSpace(row[i])
			}
		}
		rows = append(rows, cells)
	}
	return TableData{Headers: headers, Rows: rows, TotalRows: len(body), Truncated: len(body) > maxRows}
}

// FileAnalysis converts tabular/text documents into structured summaries,
// mirroring PHP app/support/FileAnalysis.php.
type FileAnalysis struct{}

func (FileAnalysis) AnalyzeTable(name string, table TableData) string {
	lines := []string{
		"文件：" + name,
		fmt.Sprintf("数据规模：%d 行 × %d 列", table.TotalRows, len(table.Headers)),
	}
	if table.Truncated {
		lines[1] += "（超出部分已截断）"
	}
	if len(table.Headers) > 0 {
		lines = append(lines, "", "## 字段统计")
		for i, header := range table.Headers {
			var nonEmpty []string
			missing := 0
			for _, row := range table.Rows {
				v := ""
				if i < len(row) {
					v = strings.TrimSpace(row[i])
				}
				if v == "" {
					missing++
				} else {
					nonEmpty = append(nonEmpty, v)
				}
			}
			var numeric []float64
			for _, v := range nonEmpty {
				clean := strings.NewReplacer(",", "", "¥", "", "$", "", "￥", "", "%", "", " ", "").Replace(v)
				if f, err := strconv.ParseFloat(clean, 64); err == nil {
					numeric = append(numeric, f)
				}
			}
			parts := []string{fmt.Sprintf("有效 %d/%d", len(nonEmpty), len(table.Rows))}
			if missing > 0 {
				parts = append(parts, fmt.Sprintf("缺失 %d", missing))
			}
			if len(nonEmpty) > 0 && len(numeric) == len(nonEmpty) {
				var sum float64
				minV, maxV := numeric[0], numeric[0]
				for _, n := range numeric {
					sum += n
					if n < minV {
						minV = n
					}
					if n > maxV {
						maxV = n
					}
				}
				parts = append(parts, "类型=数值", "合计="+formatNum(sum), "均值="+formatNum(sum/float64(len(numeric))),
					"最小="+formatNum(minV), "最大="+formatNum(maxV))
			} else {
				freq := map[string]int{}
				for _, v := range nonEmpty {
					freq[v]++
				}
				keys := make([]string, 0, len(freq))
				for k := range freq {
					keys = append(keys, k)
				}
				sort.Slice(keys, func(a, b int) bool { return freq[keys[a]] > freq[keys[b]] })
				var top []string
				for _, k := range keys[:min(3, len(keys))] {
					top = append(top, fmt.Sprintf("%s(%d)", k, freq[k]))
				}
				parts = append(parts, "类型=文本", fmt.Sprintf("去重=%d", len(freq)))
				if len(top) > 0 {
					parts = append(parts, "高频="+strings.Join(top, "、"))
				}
			}
			label := header
			if label == "" {
				label = fmt.Sprintf("列%d", i+1)
			}
			lines = append(lines, "- "+label+"："+strings.Join(parts, "；"))
		}
	}
	sample := table.Rows[:min(5, len(table.Rows))]
	if len(table.Headers) > 0 && len(sample) > 0 {
		lines = append(lines, "", fmt.Sprintf("## 数据样例（前 %d 行）", len(sample)))
		var hs []string
		for _, h := range table.Headers {
			hs = append(hs, analysisCell(h))
		}
		lines = append(lines, "| "+strings.Join(hs, " | ")+" |")
		lines = append(lines, "| "+strings.Join(repeatStrings("---", len(table.Headers)), " | ")+" |")
		for _, row := range sample {
			var cells []string
			for i := range table.Headers {
				cell := ""
				if i < len(row) {
					cell = row[i]
				}
				cells = append(cells, analysisCell(cell))
			}
			lines = append(lines, "| "+strings.Join(cells, " | ")+" |")
		}
	}
	return strings.Join(lines, "\n")
}

func (FileAnalysis) AnalyzeText(name, text string) string {
	length := utf8.RuneCountInString(text)
	lineCount := 0
	if text != "" {
		lineCount = len(strings.Split(text, "\n"))
	}
	excerpt := text
	if excerpt == "" {
		excerpt = "（未提取到文本内容）"
	}
	runes := []rune(excerpt)
	if len(runes) > 1200 {
		excerpt = string(runes[:1200])
	}
	return strings.Join([]string{
		"文件：" + name,
		fmt.Sprintf("文本规模：%d 字符 / %d 行", length, lineCount),
		"",
		"## 内容摘录",
		excerpt,
	}, "\n")
}

func formatNum(v float64) string {
	if abs(v-float64(int64(v+0.5))) < 1e-9 && abs(v-float64(int64(v))) < 1e-9 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func analysisCell(text string) string {
	text = strings.NewReplacer("|", "\\|", "\r", " ", "\n", " ").Replace(text)
	if utf8.RuneCountInString(text) > 40 {
		return string([]rune(text)[:40]) + "…"
	}
	return text
}

func repeatStrings(s string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = s
	}
	return out
}

// DocxWriter builds a minimal valid .docx binary from plain text.
func DocxWriter(text string) []byte {
	paragraphs := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var body strings.Builder
	for _, p := range paragraphs {
		body.WriteString(`<w:p><w:r><w:t xml:space="preserve">`)
		body.WriteString(xmlEscape(p))
		body.WriteString(`</w:t></w:r></w:p>`)
	}
	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":         `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml":   `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body.String() + `</w:body></w:document>`,
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			continue
		}
		_, _ = io.WriteString(w, content)
	}
	_ = zw.Close()
	return buf.Bytes()
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

// PdfWriter builds a simple single-page PDF containing escaped Latin/UTF-8
// text lines (used for artifact exports).
func PdfWriter(title string, lines []string) []byte {
	const fontObj = `<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>`
	var stream strings.Builder
	stream.WriteString("BT /F1 11 Tf 48 760 Td 14 TL\n")
	for _, line := range lines {
		clean := strings.Map(func(r rune) rune {
			if r < 32 || r > 126 {
				return ' '
			}
			return r
		}, line)
		clean = strings.NewReplacer("\\", "\\\\", "(", "\\(", ")", "\\)").Replace(clean)
		stream.WriteString("(" + clean + ") Tj T*\n")
	}
	stream.WriteString("ET")

	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		fontObj,
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", stream.Len(), stream.String()),
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for i, obj := range objects {
		offsets[i+1] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for i := 1; i <= len(objects); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R /Info << /Title (%s) >> >>\nstartxref\n%d\n%%%%EOF\n",
		len(objects)+1, sanitizePDFLiteral(title), xref)
	return buf.Bytes()
}

func sanitizePDFLiteral(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r > 126 {
			return ' '
		}
		return r
	}, s)
	return strings.NewReplacer("\\", "\\\\", "(", "\\(", ")", "\\)").Replace(s)
}

// VideoFrames reports whether ffmpeg is available for extracting video frames.
type VideoFrames struct{}

func (VideoFrames) Available() bool {
	_, err := exec.LookPath("ffmpeg")
	return err == nil
}

func (VideoFrames) Extract(videoAbs, outDir string, maxFrames int) ([]string, error) {
	if maxFrames <= 0 {
		maxFrames = 4
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	pattern := filepath.Join(outDir, "frame_%03d.jpg")
	cmd := exec.Command("ffmpeg", "-y", "-i", videoAbs, "-vf", fmt.Sprintf("fps=1/%d,scale=640:-1", maxFrames), "-frames:v", strconv.Itoa(maxFrames), pattern)
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	matches, _ := filepath.Glob(filepath.Join(outDir, "frame_*.jpg"))
	sort.Strings(matches)
	return matches, nil
}
