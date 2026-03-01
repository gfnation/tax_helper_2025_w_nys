package ingest

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode"

	"taxhelper/internal/model"
)

type ParsedDocument struct {
	DocType     string
	Description string
	Confidence  float64
	Status      string
	Fields      map[string]any
}

type OCRResult struct {
	Text string  `json:"text"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

type boundingBox struct {
	x, y, w, h float64
}

var (
	digitPattern = regexp.MustCompile(`\d+`)
	moneyPattern = regexp.MustCompile(`[-(]?\s*\$?\s*\d[\d,]*(?:\.\d{1,2})?[\)]?`)
)

func ParseUpload(fileName string, payload []byte) []ParsedDocument {
	if strings.HasSuffix(strings.ToLower(fileName), ".zip") {
		return parseZip(payload)
	}
	return []ParsedDocument{parseSingle(fileName, payload)}
}

func parseZip(payload []byte) []ParsedDocument {
	reader, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return []ParsedDocument{{
			DocType:     "unknown",
			Description: "Unreadable zip",
			Confidence:  0.2,
			Fields:      map[string]any{},
		}}
	}

	docs := make([]ParsedDocument, 0, len(reader.File))
	for _, f := range reader.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		filePayload, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			continue
		}
		docs = append(docs, parseSingle(f.Name, filePayload))
	}
	if len(docs) == 0 {
		docs = append(docs, ParsedDocument{
			DocType:     "unknown",
			Description: "No files in zip",
			Confidence:  0.2,
			Fields:      map[string]any{},
		})
	}
	return docs
}

func parseSingle(fileName string, payload []byte) ParsedDocument {
	base := strings.ToLower(filepath.Base(fileName))

	// Attempt Native OCR on macOS first
	var ocrResults []OCRResult
	if runtime.GOOS == "darwin" && isImageOrPDF(base) {
		ocrResults = runNativeOCR(payload)
	}

	extractedText := normalizeText(extractSearchableText(base, payload))
	log.Printf("ParseUpload: %s - searchable text len=%d, ocr results=%d", fileName, len(extractedText), len(ocrResults))
	if len(ocrResults) > 0 {
		// Append OCR text to searchable text for type detection
		var ocrLines []string
		for _, r := range ocrResults {
			ocrLines = append(ocrLines, r.Text)
		}
		extractedText += " " + normalizeText(strings.Join(ocrLines, " "))
	}

	res := ParsedDocument{
		DocType:     "unknown",
		Description: fileName,
		Confidence:  0.3,
		Fields:      map[string]any{},
	}
	fields := map[string]any{}
	found := 0

	// Use OCR results for high-fidelity extraction if available
	if isW2(base, extractedText) {
		fields, found = extractW2FieldsSpatial(extractedText, ocrResults)
		if found == 0 {
			fields, found = extractW2Fields(extractedText)
		}
		if found == 0 {
			hints := extractNumericHints(base, []string{"fw", "ffed", "nyw", "nyf"}, []int64{0, 0, 0, 0})
			fields = map[string]any{
				"w2_federal_wages":       hints[0] * 100,
				"w2_federal_withholding": hints[1] * 100,
				"w2_nys_wages":           hints[2] * 100,
				"w2_nys_withholding":     hints[3] * 100,
			}
			found = nonZeroFields(fields)
		}
		res.DocType = "w2"
		res.Confidence = confidenceFromCoverage(found, 4)
		res.Fields = fields
	} else if is1099INT(base, extractedText) {
		fields, found = extract1099INTSpatial(extractedText, ocrResults)
		if found == 0 {
			fields, found = extract1099INTFields(extractedText)
		}
		if found == 0 {
			hints := extractNumericHints(base, []string{"int"}, []int64{0})
			fields = map[string]any{
				"federal_taxable_interest": hints[0] * 100,
			}
			found = nonZeroFields(fields)
		}
		res.DocType = "1099_int"
		res.Confidence = confidenceFromCoverage(found, 1)
		res.Fields = fields
	} else if is1099DIV(base, extractedText) {
		fields, found = extract1099DIVFields(extractedText)
		if found == 0 {
			hints := extractNumericHints(base, []string{"odiv", "qdiv", "cgd"}, []int64{0, 0, 0})
			fields = map[string]any{
				"federal_ordinary_dividends":         hints[0] * 100,
				"federal_qualified_dividends":        hints[1] * 100,
				"federal_capital_gain_distributions": hints[2] * 100,
			}
			found = nonZeroFields(fields)
		}
		res.DocType = "1099_div"
		res.Confidence = confidenceFromCoverage(found, 3)
		res.Fields = fields
	} else if is1098T(base, extractedText) {
		fields, found = extract1098TFields(extractedText)
		if found == 0 {
			hints := extractNumericHints(base, []string{"tuit"}, []int64{0})
			fields = map[string]any{
				"nys_college_tuition_paid": hints[0] * 100,
			}
			found = nonZeroFields(fields)
		}
		res.DocType = "1098_t"
		res.Confidence = confidenceFromCoverage(found, 1)
		res.Fields = fields
	} else if is1098(base, extractedText) {
		fields, found = extract1098Fields(extractedText)
		if found == 0 {
			hints := extractNumericHints(base, []string{"mort", "salt"}, []int64{0, 0})
			fields = map[string]any{
				"schedule_a_mortgage_interest": hints[0] * 100,
				"schedule_a_salt":              hints[1] * 100,
			}
			found = nonZeroFields(fields)
		}
		res.DocType = "1098"
		res.Confidence = confidenceFromCoverage(found, 2)
		res.Fields = fields
	} else if is1099B(base, extractedText) {
		fields, found = extract1099BSpatial(extractedText, ocrResults)
		if found == 0 {
			fields, found = extract1099BFields(extractedText)
		}
		if found == 0 {
			hints := extractNumericHints(base, []string{"stcg", "ltcg"}, []int64{0, 0})
			fields = map[string]any{
				"federal_short_term_capital_gain_loss": hints[0] * 100,
				"federal_long_term_capital_gain_loss":  hints[1] * 100,
			}
			found = nonZeroFields(fields)
		}
		res.DocType = "1099_b"
		res.Confidence = confidenceFromCoverage(found, 2)
		res.Fields = fields
	} else if is1095C(base, extractedText) {
		fields, found = extract1095CSpatial(extractedText, ocrResults)
		if found == 0 {
			fields, found = extract1095CFields(extractedText)
		}
		if found == 0 {
			hints := extractNumericHints(base, []string{"b15"}, []int64{0})
			fields = map[string]any{
				"health_premium_lowest_cost_self": hints[0] * 100,
			}
			found = nonZeroFields(fields)
		}
		res.DocType = "1095_c"
		res.Confidence = confidenceFromCoverage(found, 2)
		res.Fields = fields
	}

	if res.Confidence >= 0.85 && res.DocType != "unknown" {
		res.Status = "done"
	} else {
		res.Status = "needs_review"
	}
	return res
}

func isW2(base, text string) bool {
	return strings.Contains(base, "w2") || strings.Contains(text, "form w-2") || strings.Contains(text, "wage and tax statement")
}

func is1099INT(base, text string) bool {
	return strings.Contains(base, "1099int") || strings.Contains(base, "1099_int") || strings.Contains(base, "1099-int") || strings.Contains(text, "form 1099-int")
}

func is1099DIV(base, text string) bool {
	return strings.Contains(base, "1099div") || strings.Contains(base, "1099_div") || strings.Contains(base, "1099-div") || strings.Contains(text, "form 1099-div")
}

func is1098(base, text string) bool {
	isT := strings.Contains(base, "1098t") || strings.Contains(base, "1098-t") || strings.Contains(base, "1098_t") || strings.Contains(text, "1098-t")
	return (strings.Contains(base, "1098") && !isT) || strings.Contains(text, "form 1098") || strings.Contains(text, "mortgage interest statement")
}

func is1098T(base, text string) bool {
	return strings.Contains(base, "1098t") || strings.Contains(base, "1098_t") || strings.Contains(base, "1098-t") || strings.Contains(text, "form 1098-t") || strings.Contains(text, "tuition statement")
}

func is1099B(base, text string) bool {
	return strings.Contains(base, "1099b") || strings.Contains(base, "1099_b") || strings.Contains(base, "1099-b") || strings.Contains(text, "form 1099-b") || strings.Contains(text, "brokerage") || strings.Contains(text, "proceeds from broker")
}

func is1095C(base, text string) bool {
	return strings.Contains(base, "1095c") || strings.Contains(base, "1095_c") || strings.Contains(base, "1095-c") || strings.Contains(text, "form 1095-c") || strings.Contains(text, "employer-provided health insurance")
}

func extract1095CFields(text string) (map[string]any, int) {
	out := map[string]any{
		"health_offer_code":               findCodeAfter(text, "box 14"), // Standard codes like 1A, 1G etc - we store as int if numeric or handle as code
		"health_premium_lowest_cost_self": findMoneyAfterAny(text, []string{"box 15", "employee required contribution"}),
		"health_safe_harbor_code":         findCodeAfter(text, "box 16"),
	}
	return out, nonZeroFields(out)
}

func findCodeAfter(text, label string) string {
	idx := strings.Index(text, label)
	if idx < 0 {
		return ""
	}
	start := idx + len(label)
	end := start + 30
	if end > len(text) {
		end = len(text)
	}
	window := text[start:end]
	// Codes are usually like 1A, 2A, 2B
	m := regexp.MustCompile(`\d[A-Z]?`).FindString(window)
	return m
}

func findNumericAfter(text, label string) int64 {
	idx := strings.Index(text, label)
	if idx < 0 {
		return 0
	}
	start := idx + len(label)
	end := start + 30
	if end > len(text) {
		end = len(text)
	}
	window := text[start:end]
	m := digitPattern.FindString(window)
	if m == "" {
		return 0
	}
	v, _ := strconv.ParseInt(m, 10, 64)
	return v
}

func extractW2Fields(text string) (map[string]any, int) {
	out := map[string]any{
		"w2_federal_wages":       findMoneyAfterAny(text, []string{"box 1", "wages tips other compensation"}),
		"w2_federal_withholding": findMoneyAfterAny(text, []string{"box 2", "federal income tax withheld"}),
		"w2_nys_wages":           findMoneyAfterAny(text, []string{"box 16", "state wages tips", "state wages"}),
		"w2_nys_withholding":     findMoneyAfterAny(text, []string{"box 17", "state income tax"}),
		"w2_box12a_code":         findCodeAfter(text, "12a"),
		"w2_box12a_val":          findMoneyAfterAny(text, []string{"12a"}),
		"w2_box12b_code":         findCodeAfter(text, "12b"),
		"w2_box12b_val":          findMoneyAfterAny(text, []string{"12b"}),
		"w2_box12c_code":         findCodeAfter(text, "12c"),
		"w2_box12c_val":          findMoneyAfterAny(text, []string{"12c"}),
		"w2_box12d_code":         findCodeAfter(text, "12d"),
		"w2_box12d_val":          findMoneyAfterAny(text, []string{"12d"}),
		"w2_box14a_code":         findCodeAfter(text, "box 14"),
		"w2_box14a_val":          findMoneyAfterAny(text, []string{"box 14"}),
		"w2_box14b_code":         "", // Text fallback struggles with multiple unlabelled Box 14 slots
		"w2_box14b_val":          0,
		"w2_box14c_code":         "",
		"w2_box14c_val":          0,
	}
	return out, nonZeroFields(out)
}

func extract1099INTFields(text string) (map[string]any, int) {
	out := map[string]any{
		"federal_taxable_interest": findMoneyAfterAny(text, []string{"box 1", "interest income"}),
	}
	return out, nonZeroFields(out)
}

func extract1099DIVFields(text string) (map[string]any, int) {
	out := map[string]any{
		"federal_ordinary_dividends":         findMoneyAfterAny(text, []string{"box 1a", "total ordinary dividends"}),
		"federal_qualified_dividends":        findMoneyAfterAny(text, []string{"box 1b", "qualified dividends"}),
		"federal_capital_gain_distributions": findMoneyAfterAny(text, []string{"box 2a", "capital gain distributions"}),
	}
	return out, nonZeroFields(out)
}

func extract1098Fields(text string) (map[string]any, int) {
	out := map[string]any{
		"schedule_a_mortgage_interest": findMoneyAfterAny(text, []string{"box 1", "mortgage interest received"}),
		"schedule_a_salt":              findMoneyAfterAny(text, []string{"box 10", "property taxes", "real estate taxes"}),
	}
	return out, nonZeroFields(out)
}

func extract1098TFields(text string) (map[string]any, int) {
	out := map[string]any{
		"nys_college_tuition_paid": findMoneyAfterAny(text, []string{"box 1", "payments received for qualified tuition"}),
	}
	return out, nonZeroFields(out)
}

func extract1099BFields(text string) (map[string]any, int) {
	out := map[string]any{
		"federal_short_term_capital_gain_loss": findMoneyAfterAny(text, []string{"short-term", "st profit", "st gain"}),
		"federal_long_term_capital_gain_loss":  findMoneyAfterAny(text, []string{"long-term", "lt profit", "lt gain"}),
	}
	return out, nonZeroFields(out)
}

func extractNumericHints(base string, labels []string, defaults []int64) []int64 {
	out := make([]int64, len(defaults))
	copy(out, defaults)
	for i, label := range labels {
		pos := strings.Index(base, label)
		if pos < 0 {
			continue
		}
		sub := base[pos+len(label):]
		m := digitPattern.FindString(sub)
		if m == "" {
			continue
		}
		v, err := strconv.ParseInt(m, 10, 64)
		if err != nil {
			continue
		}
		out[i] = v
	}
	return out
}

func findMoneyAfterAny(text string, labels []string) int64 {
	for _, label := range labels {
		if v := findMoneyAfter(text, strings.ToLower(label)); v != 0 {
			return v
		}
	}
	return 0
}

func findMoneyAfter(text, label string) int64 {
	idx := strings.Index(text, label)
	if idx < 0 {
		return 0
	}

	start := idx + len(label)
	end := start + 120
	if end > len(text) {
		end = len(text)
	}
	window := text[start:end]
	m := moneyPattern.FindString(window)
	if m == "" {
		return 0
	}
	return parseMoneyToCents(m)
}

func parseMoneyToCents(raw string) int64 {
	trimmed := strings.ReplaceAll(strings.TrimSpace(raw), " ", "")
	trimmed = strings.ReplaceAll(trimmed, "$", "")
	isNegative := false
	if strings.HasPrefix(trimmed, "-") {
		isNegative = true
		trimmed = trimmed[1:]
	} else if strings.HasPrefix(trimmed, "(") && strings.HasSuffix(trimmed, ")") {
		isNegative = true
		trimmed = trimmed[1 : len(trimmed)-1]
	}

	clean := strings.ReplaceAll(trimmed, ",", "")
	if clean == "" {
		return 0
	}
	parts := strings.SplitN(clean, ".", 3)
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0
	}
	cents := whole * 100
	if len(parts) == 2 {
		frac := parts[1]
		if len(frac) == 1 {
			frac += "0"
		}
		if len(frac) > 2 {
			frac = frac[:2]
		}
		f, err := strconv.ParseInt(frac, 10, 64)
		if err == nil {
			cents += f
		}
	}
	if isNegative {
		cents = -cents
	}
	return cents
}

func nonZeroFields(fields map[string]any) int {
	count := 0
	for _, v := range fields {
		if v != nil && v != int64(0) && v != "" {
			count++
		}
	}
	return count
}

func confidenceFromCoverage(found, total int) float64 {
	if total <= 0 {
		return 0.3
	}
	return 0.4 + (0.55 * float64(found) / float64(total))
}

func normalizeText(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func extractSearchableText(fileName string, payload []byte) string {
	ext := strings.ToLower(filepath.Ext(fileName))
	if ext == ".txt" || ext == ".csv" || ext == ".json" {
		return string(payload)
	}

	// Best-effort PDF/image text extraction without external OCR dependencies:
	// pull printable runs from bytes, which works on many digitally-generated PDFs.
	return printableRuns(payload)
}

func printableRuns(payload []byte) string {
	var b strings.Builder
	run := make([]rune, 0, 64)
	flush := func() {
		if len(run) >= 4 {
			b.WriteString(string(run))
			b.WriteByte(' ')
		}
		run = run[:0]
	}

	for _, by := range payload {
		r := rune(by)
		if unicode.IsPrint(r) && r < 128 {
			run = append(run, r)
		} else {
			flush()
		}
	}
	flush()
	return b.String()
}

func runNativeOCR(payload []byte) []OCRResult {
	tmpFile, err := os.CreateTemp("", "tax_scan_*.png")
	if err != nil {
		return nil
	}
	defer os.Remove(tmpFile.Name())
	if _, err := tmpFile.Write(payload); err != nil {
		return nil
	}
	_ = tmpFile.Close()

	ocrBin := "scripts/ocr_mac_objc"
	var cmd *exec.Cmd
	if _, err := os.Stat(ocrBin); err == nil {
		log.Printf("runNativeOCR: using compiled binary %s", ocrBin)
		cmd = exec.Command(ocrBin, tmpFile.Name())
	} else if _, err := os.Stat("scripts/ocr_mac"); err == nil {
		log.Printf("runNativeOCR: using compiled binary scripts/ocr_mac")
		cmd = exec.Command("scripts/ocr_mac", tmpFile.Name())
	} else {
		log.Printf("runNativeOCR: using swift interpreter on scripts/ocr_mac.swift")
		cmd = exec.Command("swift", "scripts/ocr_mac.swift", tmpFile.Name())
	}

	log.Printf("runNativeOCR: running command for %s", tmpFile.Name())
	var out bytes.Buffer
	cmd.Stdout = &out
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		log.Printf("Native OCR failed: %v", err)
		log.Printf("Native OCR stderr: %s", stderr.String())
		return nil
	}
	log.Printf("runNativeOCR: success, output size=%d", out.Len())

	var results []OCRResult
	if out.Len() == 0 {
		return nil
	}
	if err := json.Unmarshal(out.Bytes(), &results); err != nil {
		log.Printf("runNativeOCR: failed to decode OCR JSON: %v. Raw output: %s", err, out.String())
		return nil
	}
	log.Printf("runNativeOCR: returned %d results", len(results))
	return results
}

func isImageOrPDF(fileName string) bool {
	ext := strings.ToLower(filepath.Ext(fileName))
	return ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".pdf" || ext == ".heic"
}

// SPATIAL EXTRACTION HELPERS

func extractW2FieldsSpatial(text string, ocr []OCRResult) (map[string]any, int) {
	if len(ocr) == 0 {
		return nil, 0
	}
	out := map[string]any{
		"w2_federal_wages":       findValueNearLabel(ocr, []string{"box 1", "wages tips", "compensation"}, 0.15),
		"w2_federal_withholding": findValueNearLabel(ocr, []string{"box 2", "federal income tax"}, 0.15),
		"w2_nys_wages":           findValueNearLabel(ocr, []string{"box 16", "state wages"}, 0.2),
		"w2_nys_withholding":     findValueNearLabel(ocr, []string{"box 17", "state income tax"}, 0.2),
		"w2_box12a_code":         findTextNearLabel(ocr, []string{"12a"}, 0.1),
		"w2_box12a_val":          findValueNearLabel(ocr, []string{"12a"}, 0.1),
		"w2_box12b_code":         findTextNearLabel(ocr, []string{"12b"}, 0.1),
		"w2_box12b_val":          findValueNearLabel(ocr, []string{"12b"}, 0.1),
		"w2_box12c_code":         findTextNearLabel(ocr, []string{"12c"}, 0.1),
		"w2_box12c_val":          findValueNearLabel(ocr, []string{"12c"}, 0.1),
		"w2_box12d_code":         findTextNearLabel(ocr, []string{"12d"}, 0.1),
		"w2_box12d_val":          findValueNearLabel(ocr, []string{"12d"}, 0.1),
		"w2_box14a_code":         findTextNearLabel(ocr, []string{"box 14", "14 other"}, 0.1),
		"w2_box14a_val":          findValueNearLabel(ocr, []string{"box 14", "14 other"}, 0.1),
		"w2_box14b_code":         "", // Spatial needs more complex logic for stackable boxes, handled in review
		"w2_box14b_val":          0,
		"w2_box14c_code":         "",
		"w2_box14c_val":          0,
	}
	return out, nonZeroFields(out)
}

func extract1099INTSpatial(text string, ocr []OCRResult) (map[string]any, int) {
	if len(ocr) == 0 {
		return nil, 0
	}
	out := map[string]any{
		"federal_taxable_interest": findValueNearLabel(ocr, []string{"box 1", "interest income"}, 0.15),
	}
	return out, nonZeroFields(out)
}

func extract1099BSpatial(text string, ocr []OCRResult) (map[string]any, int) {
	if len(ocr) == 0 {
		return nil, 0
	}
	out := map[string]any{
		"federal_short_term_capital_gain_loss": findValueNearLabel(ocr, []string{"short-term", "st profit"}, 0.2),
		"federal_long_term_capital_gain_loss":  findValueNearLabel(ocr, []string{"long-term", "lt profit"}, 0.2),
	}
	return out, nonZeroFields(out)
}

func extract1095CSpatial(text string, ocr []OCRResult) (map[string]any, int) {
	if len(ocr) == 0 {
		return nil, 0
	}
	out := map[string]any{
		"health_offer_code":               findTextNearLabel(ocr, []string{"box 14", "offer of coverage"}, 0.15),
		"health_premium_lowest_cost_self": findValueNearLabel(ocr, []string{"box 15", "employee required contribution"}, 0.15),
		"health_safe_harbor_code":         findTextNearLabel(ocr, []string{"box 16", "safe harbor"}, 0.15),
	}
	return out, nonZeroFields(out)
}

func findTextNearLabel(ocr []OCRResult, labels []string, maxDist float64) string {
	var labelBoxes []OCRResult
	for _, res := range ocr {
		t := strings.ToLower(res.Text)
		for _, label := range labels {
			if strings.Contains(t, label) {
				labelBoxes = append(labelBoxes, res)
				break
			}
		}
	}

	if len(labelBoxes) == 0 {
		return ""
	}

	for _, label := range labelBoxes {
		for _, other := range ocr {
			if other.Text == label.Text {
				continue
			}
			dx := other.X - (label.X + label.W)
			dy := label.Y - other.Y
			if dx >= -0.05 && dx < maxDist && mathAbs(dy) < 0.05 {
				return other.Text
			}
			if mathAbs(other.X-label.X) < 0.05 && (label.Y-other.Y) > 0 && (label.Y-other.Y) < maxDist {
				return other.Text
			}
		}
	}
	return ""
}

func findValueNearLabel(ocr []OCRResult, labels []string, maxDist float64) int64 {
	var labelBoxes []OCRResult
	for _, res := range ocr {
		t := strings.ToLower(res.Text)
		for _, label := range labels {
			if strings.Contains(t, label) {
				labelBoxes = append(labelBoxes, res)
				break
			}
		}
	}

	if len(labelBoxes) == 0 {
		return 0
	}

	// For each label box, look for currency-like strings to its right or below it
	for _, label := range labelBoxes {
		candidates := []OCRResult{}
		for _, other := range ocr {
			if other.Text == label.Text {
				continue
			}
			// Check if it's a numeric/money-like string
			if !moneyPattern.MatchString(other.Text) {
				continue
			}

			// Proximity check (right or below)
			dx := other.X - (label.X + label.W)
			dy := label.Y - other.Y // Vision Y is 0 at bottom

			// Right side check
			if dx >= -0.05 && dx < maxDist && mathAbs(dy) < 0.05 {
				candidates = append(candidates, other)
			}
			// Below check
			if mathAbs(other.X-label.X) < 0.05 && (label.Y-other.Y) > 0 && (label.Y-other.Y) < maxDist {
				candidates = append(candidates, other)
			}
		}

		if len(candidates) > 0 {
			// Pick the one with highest confidence or closest?
			// For now, first candidate that looks like money
			return parseMoneyToCents(candidates[0].Text)
		}
	}

	return 0
}

func mathAbs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func BuildFacts(householdID string, taxYear int, doc model.TaxDocument) []model.TaxFact {
	facts := make([]model.TaxFact, 0, len(doc.ExtractedFields))
	for key, value := range doc.ExtractedFields {
		var valCents int64
		switch v := value.(type) {
		case int64:
			valCents = v
		case float64:
			valCents = int64(v)
		case int:
			valCents = int64(v)
		default:
			continue
		}
		facts = append(facts, model.TaxFact{
			HouseholdID: householdID,
			TaxYear:     taxYear,
			FactKey:     key,
			ValueCents:  valCents,
			SourceDocID: doc.ID,
		})
	}
	return facts
}
