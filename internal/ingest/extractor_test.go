package ingest

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestParseSingleW2FromText(t *testing.T) {
	payload := []byte(`
Form W-2 Wage and Tax Statement
Box 1 Wages, tips, other compensation 100000.00
Box 2 Federal income tax withheld 11000.00
Box 16 State wages, tips, etc. 100000.00
Box 17 State income tax 5000.00
`)

	docs := ParseUpload("w2_upload.pdf", payload)
	if len(docs) != 1 {
		t.Fatalf("expected 1 doc, got %d", len(docs))
	}
	got := docs[0]
	if got.DocType != "w2" {
		t.Fatalf("unexpected doc type: %s", got.DocType)
	}
	if got.Fields["w2_federal_wages"] != 10000000 {
		t.Fatalf("bad fed wages: %d", got.Fields["w2_federal_wages"])
	}
	if got.Fields["w2_federal_withholding"] != 1100000 {
		t.Fatalf("bad fed withholding: %d", got.Fields["w2_federal_withholding"])
	}
	if got.Fields["w2_nys_wages"] != 10000000 {
		t.Fatalf("bad nys wages: %d", got.Fields["w2_nys_wages"])
	}
	if got.Fields["w2_nys_withholding"] != 500000 {
		t.Fatalf("bad nys withholding: %d", got.Fields["w2_nys_withholding"])
	}
}

func TestParse1099DIVFromText(t *testing.T) {
	payload := []byte(`
Form 1099-DIV
1a Total ordinary dividends 600.00
1b Qualified dividends 0.00
2a Capital gain distributions 0.00
`)
	docs := ParseUpload("div.pdf", payload)
	got := docs[0]
	if got.DocType != "1099_div" {
		t.Fatalf("unexpected doc type: %s", got.DocType)
	}
	if got.Fields["federal_ordinary_dividends"] != 60000 {
		t.Fatalf("bad ordinary dividends: %d", got.Fields["federal_ordinary_dividends"])
	}
}

func TestParseZip(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("w2_a.txt")
	if err != nil {
		t.Fatalf("create zip entry: %v", err)
	}
	_, _ = w.Write([]byte("Form W-2 Box 1 70000.00 Box 2 8000.00 Box 16 70000.00 Box 17 3200.00"))
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}

	docs := ParseUpload("batch.zip", buf.Bytes())
	if len(docs) != 1 {
		t.Fatalf("expected 1 parsed doc, got %d", len(docs))
	}
	if docs[0].DocType != "w2" {
		t.Fatalf("unexpected doc type in zip: %s", docs[0].DocType)
	}
}

func TestParse1098FromText(t *testing.T) {
	payload := []byte(`
Form 1098 Mortgage Interest Statement
Box 1 Mortgage interest received 8500.00
Box 10 Real estate taxes 4200.00
`)
	docs := ParseUpload("1098_statement.pdf", payload)
	got := docs[0]
	if got.DocType != "1098" {
		t.Fatalf("unexpected doc type: %s", got.DocType)
	}
	if got.Fields["schedule_a_mortgage_interest"] != 850000 {
		t.Fatalf("bad mortgage interest: %d", got.Fields["schedule_a_mortgage_interest"])
	}
	if got.Fields["schedule_a_salt"] != 420000 {
		t.Fatalf("bad property taxes: %d", got.Fields["schedule_a_salt"])
	}
}

func TestParse1098TFromText(t *testing.T) {
	payload := []byte(`
Form 1098-T Tuition Statement
Box 1 Payments received for qualified tuition 5000.00
`)
	docs := ParseUpload("tuition.pdf", payload)
	got := docs[0]
	if got.DocType != "1098_t" {
		t.Fatalf("unexpected doc type: %s", got.DocType)
	}
	if got.Fields["nys_college_tuition_paid"] != 500000 {
		t.Fatalf("bad tuition: %d", got.Fields["nys_college_tuition_paid"])
	}
}

func TestParse1099BFromText(t *testing.T) {
	payload := []byte(`
Form 1099-B Proceeds From Broker
Short-term gain 1500.00
Long-term gain 2500.00
`)
	docs := ParseUpload("brokerage.pdf", payload)
	got := docs[0]
	if got.DocType != "1099_b" {
		t.Fatalf("unexpected doc type: %s", got.DocType)
	}
	if got.Fields["federal_short_term_capital_gain_loss"] != 150000 {
		t.Fatalf("bad stcg: %d", got.Fields["federal_short_term_capital_gain_loss"])
	}
	if got.Fields["federal_long_term_capital_gain_loss"] != 250000 {
		t.Fatalf("bad ltcg: %d", got.Fields["federal_long_term_capital_gain_loss"])
	}
}

func TestParse1099BWithLoss(t *testing.T) {
	payload := []byte(`
Form 1099-B
Short-term -500.00
Long-term (1000.00)
`)
	docs := ParseUpload("brokerage_loss.pdf", payload)
	got := docs[0]
	if got.Fields["federal_short_term_capital_gain_loss"] != -50000 {
		t.Fatalf("bad stloss: %d", got.Fields["federal_short_term_capital_gain_loss"])
	}
	if got.Fields["federal_long_term_capital_gain_loss"] != -100000 {
		t.Fatalf("bad ltloss: %d", got.Fields["federal_long_term_capital_gain_loss"])
	}
}
