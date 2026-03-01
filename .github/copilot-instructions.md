# Copilot Instructions for tax_helper_2025_w_nys

This document helps a GitHub Copilot/AI agent become productive in this repository. It is **not** a general Go tutorial – focus on the structure, conventions and workflows that are unique to this codebase.

---

## 📦 Project overview

- Small Go service that mimics a tax‑prep platform for **federal + NYS 2025**.
- Only married‑filing‑jointly, full‑year NY residents, a handful of document types (W‑2, 1099‑INT, 1099‑DIV, 1098T, etc.) and credits.
- Data flows: HTTP handlers ➜ `store` (SQLite in prod, memory for tests) ➜ canonical `TaxFact` facts ➜ `tax.Calculator` returns summary.
- Ingestion pipeline (`internal/ingest`) classifies documents, extracts fields using text/filename heuristics and macOS OCR.

Refer to `docs/architecture.md` and `docs/data_model.md` for the broader product vision – the Go service is a prototype of bits of that platform.

## 🗂 Repository layout

```
cmd/server/main.go         # entrypoint, CLI flags & env vars
internal/
  httpapi/server.go        # all HTTP routes, JSON helpers
  store/                   # DataStore interface + memory/sqlite implementations/tests
  ingest/                  # parsing/filename‑hint logic and unit tests
  tax/                     # summary/calculation logic and tests
  model/                   # shared structs (Household, TaxDocument, TaxFact, ReturnSummary)
web/                       # static frontend (used by server for UI)
docs/                      # high‑level architecture & data model docs
```

## 🛠 Running & testing

1. **Run server locally:**
   ```bash
   go run ./cmd/server
   ```
   - Defaults: `PORT=8282`, `STORE_PATH=data/taxhelper.db` (SQLite). CLI flags override, e.g. `go run ./cmd/server -store-path=/tmp/foo.db`.
   - `STORE_PATH` can point to memory store during development via `store.NewPersistentMemoryStore` in tests.

2. **Tests:**
   ```bash
   go test ./...
   ```
   - Memory store is used in most tests (`internal/store/memory_test.go`).
   - Look at existing tests for patterns when adding new behavior.

3. **Environment:**
   - `PORT`, `STORE_PATH`, `PUBLIC_URL` are the only env vars of note.
   - The ingest package has OS‑specific code (`runtime.GOOS == "darwin"`) that calls `ocr_mac` helpers in `scripts/`.

## 🧩 Key conventions & patterns

- **Money is stored as `int64` cents.** All `TaxFact.ValueCents` and summary fields use cents; rounding to dollars happens in `tax/service.go`.
- **IDs** use prefixes: `hh_` for household, `doc_` for document, `fact_` for fact, `audit_` for audit events. They are generated with `time.Now().UnixNano()`.
- **Fact keys** are snake_case strings with jurisdiction prefixes (`federal_…`, `nys_…`). Look at `tax/service.go` to see dozens of keys; follow existing patterns when you add a new canonical fact.
- **HTTP handlers** live in `internal/httpapi/server.go`. New endpoints:
  1. Add a `type` for request payload
  2. Parse `json.NewDecoder(r.Body)` or `r.FormValue` (for file uploads)
  3. Validate inputs and call the store or calculator
  4. Use `writeJSON`/`writeError` helpers at bottom of file
  5. Register route in `routes()` with the `"METHOD /path"` string (e.g. `"POST /facts/w2"`).
  6. Fetch path parameters with `r.PathValue("param")` and query values via `r.URL.Query()`.

- **Store interface** (`internal/store/store.go`) hides persistence. Most business logic should depend on the interface, not concrete implementations. Use `NewMemoryStore()` for unit tests and `NewSQLiteStore()` in `cmd/server`.

- **Adding a new document type** in the ingestion pipeline:
  * Update `internal/ingest/extractor.go` with detection helpers (`isFoo`) and extraction functions. Look at existing patterns for W‑2, 1099‑INT/DIV and filename hints.
  * Adjust confidence thresholds and `ParsedDocument` fields accordingly.
  * Add unit tests in `ingest/extractor_test.go` showing sample text/file names.

- **Calculation logic** lives in `internal/tax/service.go`. It reads canonical facts (use `sumFacts` helpers), rounds to dollars, and populates a `model.ReturnSummary` with line‑by‑line items. Keep the `calcVersion` constant updated when you change formulas and add new rule references at the top of the file.
  * Facts are summed with jurisdiction/scoped keys; follow the snake_case naming and prefix conventions.
  * Blockers/warnings are appended before any math; new scenarios often require new blocker messages.
  * Write new unit tests in `tax/service_test.go` demonstrating the new rule.

- **Tests and samples**
  * `internal/store/memory_test.go` and `sqlite_test.go` exercise basic store methods; mimic their style when adding new store behaviours.
  * `tax/service_test.go` builds a minimal `Household` and slice of `TaxFact` values to assert expected summary fields; use helper functions defined in the same test file.
  * `ingest/extractor_test.go` has numerous example inputs and expected `ParsedDocument` outputs; add to it when extending parsing.

- **Data conventions**
  * `TaxFact` values are cents; `ReturnSummary` uses cents too. When converting to dollars for form‑line logic, use `roundedDollars` or `max64/min64` helpers in the calculator.
  * `ExtractedFields` on `TaxDocument` is a `map[string]any` because the parser returns heterogeneous types; tests often cast values back to `int64` with a type assertion.
  * Audit events track manual edits; use `store.AddAuditEvent()` whenever a handler changes any numerical fact or doc status.

- **General style**
  * Keep functions small and deterministic. The service package prefers pure functions and avoids side‑effects except at the final summary build step.
  * Error handling uses `if err != nil` and sometimes `errors.Is(err, store.ErrNotFound)` to translate to HTTP codes.
  * Avoid external dependencies – the only third‑party package is the `modernc.org/sqlite` driver.

---

> 💡 **Tip**: if you need deeper context, open `docs/architecture.md`/`data_model.md` or search the repo for the symbol you’re working on – the codebase is intentionally small and self‑contained.

Once you update these instructions or add new conventions, ping the user for feedback.