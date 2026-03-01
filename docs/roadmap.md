# Roadmap

## Phase 0: Bootstrap Rails App

1. Generate Rails app with PostgreSQL.
2. Add authentication and household onboarding.
3. Configure Active Storage and background jobs.
4. Add baseline security (encryption, audit middleware, secrets setup).

## Phase 1: Document Ingestion MVP

1. Upload and classify W-2s.
2. Extract key fields:
  - wages
  - federal withholding
  - SS/Medicare wages/tax
  - NY wages and NY withholding
3. Build review queue for uncertain fields.
4. Persist canonical facts with provenance.

Exit criteria:
- User can upload both spouses' W-2s and get a validated fact set.

## Phase 2: Federal + NYS Core Compute

1. Implement federal core rules for W-2-only households.
2. Implement NYS resident return core using shared facts.
3. Build form line explainer UI.
4. Generate draft return summaries.

Exit criteria:
- Single guided flow produces both federal and NYS drafts with minimal duplicate prompts.

## Phase 3: Optimization + Additional Forms

1. Add 1099-INT, 1099-DIV, 1098 support.
2. Introduce optimization scenarios for legal elections where applicable.
3. Add discrepancy detection (federal/state consistency checks).
4. Expand line-level citation and rationale.

Exit criteria:
- Common mixed-income households can complete end-to-end with clear alternatives.

## Phase 4: Hardening + Broader Coverage

1. Expand schedule and credit coverage incrementally.
2. Add regression test suites per tax year and jurisdiction.
3. Add rule-pack diff tooling and approval process.
4. Build filing/export integration.

Exit criteria:
- Production-grade reliability and repeatable yearly updates.

## Testing Strategy

- Unit tests: every rule and transform
- Snapshot tests: form lines for known fixtures
- Property tests: invariants (e.g., sum consistency, non-negative constraints)
- Golden cases: manually verified federal/NYS household scenarios

## Delivery Strategy

- Ship by tax-year capability slices, not by complete form universe.
- Keep rule engine versioned and frozen once a filing season begins.
- Maintain explicit "supported scenarios" list in UI to avoid over-claiming coverage.
