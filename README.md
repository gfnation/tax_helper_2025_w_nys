# Tax Helper (Federal + NYS) - Go

This repository now contains a runnable Go API for a tax-prep system that:

- Ingests household + document metadata
- Stores canonical tax facts from uploaded document extraction
- Reuses shared facts for both federal and NYS calculations
- Returns a unified federal/NYS summary response with filing-readiness blockers

Current filing-ready scope is strict:

- Tax year 2025 only
- `married_filing_jointly`
- Full-year NY resident
- NYC is ignored in current calculations
- Income docs: W-2, 1099-INT, 1099-DIV (ordinary dividends only)
- Credits: federal CTC/ACTC/EITC and NY Empire State Child Credit
- Additional non-NYC federal/NYS deductions and credits can be entered as manual aggregate facts
- Blocked: qualified dividends, capital gains, itemized deductions, and most other schedules/credits

## Run

```bash
go run ./cmd/server
```

Server starts on `:8282` by default (`PORT` env var supported).
Open the UI at `http://localhost:8282`.
Data persists to a SQLite database at `data/taxhelper.db` by default (`STORE_PATH` env var supported).

## API Flow

1. Create household:

```bash
curl -sS -X POST http://localhost:8080/households \
  -H "Content-Type: application/json" \
  -d '{
    "tax_year":2025,
    "filing_status":"married_filing_jointly",
    "ny_resident_full_year":true,
    "nyc_resident":false
  }'
```

2. Create W-2 document record:

```bash
curl -sS -X POST http://localhost:8080/documents \
  -H "Content-Type: application/json" \
  -d '{"household_id":"hh_...","doc_type":"w2","tax_year":2025,"description":"Spouse A W-2"}'
```

3. Add canonical W-2 facts (from OCR/parser output):

```bash
curl -sS -X POST http://localhost:8080/facts/w2 \
  -H "Content-Type: application/json" \
  -d '{
    "household_id":"hh_...",
    "tax_year":2025,
    "source_doc_id":"doc_...",
    "federal_wages_cents":8000000,
    "federal_withholding_cents":900000,
    "nys_wages_cents":8000000,
    "nys_withholding_cents":400000
  }'
```

4. Add 1099 facts (taxable interest + dividends):

```bash
curl -sS -X POST http://localhost:8080/facts/1099 \
  -H "Content-Type: application/json" \
  -d '{
    "household_id":"hh_...",
    "tax_year":2025,
    "source_doc_id":"doc_...",
    "taxable_interest_cents":100000,
    "ordinary_dividends_cents":50000,
    "qualified_dividends_cents":0,
    "capital_gain_distributions_cents":0
  }'
```

5. Add child-credit facts:

```bash
curl -sS -X POST http://localhost:8080/facts/credits \
  -H "Content-Type: application/json" \
  -d '{
    "household_id":"hh_...",
    "tax_year":2025,
    "qualifying_children_under17_count":2,
    "children_under4_count":1,
    "children_age_4_to_16_count":1
  }'
```

6. Add manual aggregate deductions/credits (optional):

```bash
curl -sS -X POST http://localhost:8080/facts/manual \
  -H "Content-Type: application/json" \
  -d '{
    "household_id":"hh_...",
    "tax_year":2025,
    "facts":[
      {"fact_key":"federal_adjustments","value_cents":250000},
      {"fact_key":"federal_itemized_deductions","value_cents":3500000},
      {"fact_key":"federal_other_nonrefundable_credits","value_cents":50000},
      {"fact_key":"federal_other_refundable_credits","value_cents":30000},
      {"fact_key":"nys_itemized_deductions","value_cents":1800000},
      {"fact_key":"nys_other_nonrefundable_credits","value_cents":25000},
      {"fact_key":"nys_other_refundable_credits","value_cents":10000}
    ]
  }'
```

7. Get federal + NYS summary and filing-readiness signals:

```bash
curl -sS "http://localhost:8080/returns/summary?household_id=hh_...&tax_year=2025"
```

## UI Workflow

1. Create household profile in the top panel.
2. Upload documents one-by-one or select multiple files (zip supported).
3. Review processing queue statuses (`done`, `needs_review`, `error`).
4. Check section totals (Income, Withholding, Credits).
5. Click a section card for line-by-line breakdown with source document IDs and confidence.
6. Use inline edits in the breakdown table to correct any imported value.
7. Mark documents as reviewed from the processing queue.
8. Confirm the audit trail records every manual change before filing.

## Readiness Controls

- Filing is blocked unless all uploaded docs are in `done` status.
- Any manual value correction writes an audit event and marks its source document as reviewed.
- You can fetch the audit feed with:

```bash
curl -sS "http://localhost:8080/audit?household_id=hh_...&tax_year=2025"
```

## Extraction Behavior

The upload parser now attempts text-based extraction first:

- Detects W-2 / 1099-INT / 1099-DIV forms from extracted text and filename hints.
- Parses common line labels and nearby amounts (e.g., W-2 Box 1/2/16/17, 1099-DIV 1a/1b/2a).
- Falls back to filename token parsing only if text extraction yields no usable values.

In this local environment, OCR binaries like `tesseract`/`pdftotext` were not available, so image-heavy scans may still require manual review.

### Filename Fallback Tokens

- W-2:
  - `fw` = federal wages (dollars)
  - `ffed` = federal withholding (dollars)
  - `nyw` = NY wages (dollars)
  - `nyf` = NY withholding (dollars)
  - Example:
    - `w2_fw100000_ffed11000_nyw100000_nyf5000.pdf`
- 1099-INT:
  - `int` = taxable interest dollars
  - Example:
    - `1099int_int1200.pdf`
- 1099-DIV:
  - `odiv` = ordinary dividends dollars
  - `qdiv` = qualified dividends dollars (currently blocks filing-ready)
  - `cgd` = capital gain distributions dollars (currently blocks filing-ready)
  - Example:
    - `1099div_odiv600_qdiv0_cgd0.pdf`

## Repository Layout

- `cmd/server/main.go`: app entrypoint
- `internal/httpapi/server.go`: HTTP handlers and routes
- `internal/store/memory.go`: in-memory data store
- `internal/model/model.go`: domain models
- `internal/tax/service.go`: shared federal/NYS summary calculator
- `docs/architecture.md`: target production architecture
- `docs/data_model.md`: normalized tax data model
- `docs/roadmap.md`: phased roadmap

## Next Build Steps

2. Add real file upload + OCR/extraction pipeline.
3. Implement tax-year versioned federal and NYS rule packs.
4. Add optimization scenarios with legal constraint checks.
