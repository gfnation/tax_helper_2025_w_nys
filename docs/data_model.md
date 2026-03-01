# Data Model

## Core Entities

## `users`
- Authentication identity
- May belong to one or more households

## `households`
- Filing unit for a tax year
- Filing status, address state, residency context

## `tax_profiles`
- Tax-year specific profile for a household
- Dependents, spouse, carryovers, prior-year references

## `tax_documents`
- Uploaded source documents
- Type (`w2`, `1099_int`, `1098`, `unknown`), tax year, status
- Storage pointer (Active Storage)

## `document_extractions`
- Raw OCR/parser output
- Confidence, parser version, structured payload JSON

## `tax_facts`
- Canonical normalized facts
- Example: `wages_primary`, `federal_withholding`, `nys_withholding`
- Value + datatype + currency
- Provenance to document extraction and field location

## `fact_mappings`
- Defines mapping between canonical facts and jurisdiction form lines
- Columns:
  - `jurisdiction` (`federal`, `nys`)
  - `form_code`
  - `line_code`
  - `tax_year`
  - `transform_expression` (optional)

## `returns`
- One per jurisdiction per household per year
- Status (`draft`, `ready_for_review`, `approved`, `filed`)

## `return_lines`
- Materialized computed lines for forms/schedules
- Includes value, rule version, dependencies

## `calculation_runs`
- Immutable execution record
- Inputs checksum, rule pack versions, output checksum

## `optimization_runs`
- Scenario set for legal alternatives
- Chosen scenario and rationale metadata

## `review_items`
- Human confirmation tasks for low-confidence fields or conflicts

## `audit_events`
- Who changed what and when
- Required for compliance traceability

## Relationship Sketch

- `users` -> `households` (many-to-many if needed)
- `households` -> `tax_profiles` (1-to-many by year)
- `tax_profiles` -> `tax_documents` (1-to-many)
- `tax_documents` -> `document_extractions` (1-to-many)
- `document_extractions` -> `tax_facts` (1-to-many)
- `tax_profiles` -> `returns` (1-to-many by jurisdiction)
- `returns` -> `return_lines` (1-to-many)
- `returns` -> `calculation_runs` (1-to-many)
- `returns` -> `optimization_runs` (1-to-many)

## Rails Model Notes

- Use `enum` for statuses and jurisdictions.
- Use JSONB for extraction payloads and scenario metadata.
- Use immutable records for calculation outputs where possible.
- Add composite indexes:
  - `tax_facts(tax_profile_id, tax_year, fact_key)`
  - `fact_mappings(jurisdiction, tax_year, form_code, line_code)`
  - `return_lines(return_id, form_code, line_code)`

## Validation Principles

- Never persist extracted facts without provenance.
- Require tax year and jurisdiction on all computable records.
- Rule version must be recorded for every computed line.
