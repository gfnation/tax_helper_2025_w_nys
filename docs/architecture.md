# Architecture

## Product Goal

Build a tax preparation platform that minimizes repeated work between federal and NYS filings while maximizing legal outcomes through transparent, rule-driven calculations.

## Non-Negotiables

- Accuracy and traceability over speed
- Every computed value must be explainable (source document, rule, and calculation path)
- Human review gate before filing
- Security and privacy by default (PII encryption, least privilege, audit logs)

## High-Level Flow

1. User creates household profile (tax year, filing status, dependents).
2. User uploads documents (W-2, 1099, 1098, K-1, prior returns, etc.).
3. System classifies each document and extracts fields.
4. Extracted fields are normalized into canonical tax facts.
5. Federal engine computes federal forms and schedules.
6. NYS engine consumes canonical facts and federal outputs, then computes NYS forms.
7. Optimization engine compares legal alternatives (e.g., filing statuses, elective treatments where permitted).
8. User sees a guided review with explanations and missing-data prompts.
9. System generates filing package and export artifacts.

## Rails-Oriented Components

- `Web App (Rails)`:
  - Authentication, household setup, uploads, review UI
  - Admin/rules tooling
- `Background Jobs (Sidekiq/ActiveJob)`:
  - OCR, extraction, classification, rule execution
- `Document Store`:
  - Active Storage (S3-compatible in production)
- `Relational DB (PostgreSQL)`:
  - Canonical facts, returns, calculations, audit trails
- `Rule Engine`:
  - Versioned federal and NYS rules, effective by tax year
- `Optimization Service`:
  - Scenario exploration with legal constraints

## Ingestion + Extraction Pipeline

1. Upload saved to `tax_documents`.
2. Classification model predicts document type and year.
3. OCR and parser extract candidate fields.
4. Confidence scoring:
  - High confidence -> auto-accept
  - Medium/low -> user confirmation queue
5. Canonical mapper writes `tax_facts` entries.
6. Provenance links retained: each tax fact references source document location.

## Federal to NYS Reuse Strategy

- Maintain a canonical intermediate representation (`tax_facts`) independent of form layout.
- Federal and NYS engines read the same facts; NYS engine additionally references specific federal outputs when required by NYS forms.
- Mapping table tracks:
  - Canonical fact ID
  - Federal line(s)
  - NYS line(s)
  - Year-specific transforms and exceptions

This avoids duplicate user entry and makes state behavior explicit.

## Calculation Engine Strategy

- Rule sets are versioned by tax year and jurisdiction:
  - `federal_2025_vX`
  - `nys_2025_vY`
- Each rule includes:
  - Inputs required
  - Formula or logic
  - Citations/authority references
  - Effective dates
- Computation graph ensures deterministic ordering and dependency resolution.

## Optimization Strategy (Largest Legal Refund / Lowest Legal Liability)

- Run constrained scenarios where elections are legally variable.
- Score each scenario on:
  - Refund / liability
  - Compliance confidence
  - Missing-data risk
- Return best valid scenario and alternatives with delta explanations.

Important: avoid "black box maximize refund" behavior. The output should explain why a choice is legal and better.

## Security + Compliance Baseline

- Encrypt data at rest and in transit
- Separate encryption keys for document blobs and tax facts
- Full audit logging for field edits and rule changes
- Signed calculation snapshots for filing traceability
- Retention/deletion controls and user export rights

## MVP Boundary (Realistic)

A true "all federal and NYS edge cases" engine is multi-season work. MVP should target:

- Married filing jointly + common income docs (W-2, 1099-INT, 1099-DIV, 1098 mortgage)
- Core federal + NYS resident flows
- Guided missing-data workflow
- Transparent calculations and line-level explanations

Then progressively expand schedules, credits, and uncommon forms.
