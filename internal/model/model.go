package model

import "time"

type Household struct {
	ID                 string    `json:"id"`
	TaxYear            int       `json:"tax_year"`
	FilingStatus       string    `json:"filing_status"`
	NYResidentFullYear bool      `json:"ny_resident_full_year"`
	NYCResident        bool      `json:"nyc_resident"`
	CreatedAt          time.Time `json:"created_at"`
}

type TaxDocument struct {
	ID               string         `json:"id"`
	HouseholdID      string         `json:"household_id"`
	DocType          string         `json:"doc_type"`
	TaxYear          int            `json:"tax_year"`
	Description      string         `json:"description"`
	ProcessingStatus string         `json:"processing_status"`
	Confidence       float64        `json:"confidence"`
	ExtractedFields  map[string]any `json:"extracted_fields"`
	StoragePath      string         `json:"storage_path"`
	CreatedAt        time.Time      `json:"created_at"`
}

type TaxFact struct {
	ID          string    `json:"id"`
	HouseholdID string    `json:"household_id"`
	TaxYear     int       `json:"tax_year"`
	FactKey     string    `json:"fact_key"`
	ValueCents  int64     `json:"value_cents"`
	SourceDocID string    `json:"source_doc_id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ReturnSummary struct {
	HouseholdID                     string            `json:"household_id"`
	TaxYear                         int               `json:"tax_year"`
	SupportedScenario               bool              `json:"supported_scenario"`
	FilingReady                     bool              `json:"filing_ready"`
	Blockers                        []string          `json:"blockers"`
	Warnings                        []string          `json:"warnings"`
	FederalWagesCents               int64             `json:"federal_wages_cents"`
	FederalTaxableInterest          int64             `json:"federal_taxable_interest_cents"`
	FederalOrdinaryDivs             int64             `json:"federal_ordinary_dividends_cents"`
	FederalAGICents                 int64             `json:"federal_agi_cents"`
	NYAGICents                      int64             `json:"nys_agi_cents"`
	FederalWithholdingCents         int64             `json:"federal_withholding_cents"`
	FederalTaxableCents             int64             `json:"federal_taxable_cents"`
	FederalTaxBeforeCredits         int64             `json:"federal_tax_before_credits_cents"`
	FederalCTCCents                 int64             `json:"federal_ctc_cents"`
	FederalACTCCents                int64             `json:"federal_actc_cents"`
	FederalEITCCents                int64             `json:"federal_eitc_cents"`
	FederalTaxCents                 int64             `json:"federal_tax_cents"`
	FederalRefundCents              int64             `json:"federal_refund_cents"`
	FederalBalanceDueCents          int64             `json:"federal_balance_due_cents"`
	NYSWagesCents                   int64             `json:"nys_wages_cents"`
	NYSWithholdingCents             int64             `json:"nys_withholding_cents"`
	NYSTaxableCents                 int64             `json:"nys_taxable_cents"`
	NYS529DeductionCents            int64             `json:"nys_529_deduction_cents"`
	NYSCollegeTuitionCreditCents    int64             `json:"nys_college_tuition_credit_cents"`
	NYSCollegeTuitionDeductionCents int64             `json:"nys_college_tuition_deduction_cents"`
	NYSTaxBeforeCredits             int64             `json:"nys_tax_before_credits_cents"`
	NYSEmpireChildCredit            int64             `json:"nys_empire_state_child_credit_cents"`
	NYSTaxCents                     int64             `json:"nys_tax_cents"`
	NYSEarnedIncomeCreditCents      int64             `json:"nys_earned_income_credit_cents"`
	NYSChildCareCreditCents         int64             `json:"nys_child_care_credit_cents"`
	NYSRefundCents                  int64             `json:"nys_refund_cents"`
	NYSBalanceDueCents              int64             `json:"nys_balance_due_cents"`
	LineItems                       []ComputationLine `json:"line_items"`
	CalculationVersion              string            `json:"calculation_version"`
	RuleReferences                  []RuleReference   `json:"rule_references"`
}

type ComputationLine struct {
	Jurisdiction string `json:"jurisdiction"`
	FormCode     string `json:"form_code"`
	LineCode     string `json:"line_code"`
	Description  string `json:"description"`
	ValueCents   int64  `json:"value_cents"`
}

type RuleReference struct {
	Jurisdiction string `json:"jurisdiction"`
	Source       string `json:"source"`
	Notes        string `json:"notes"`
}

type SectionSummary struct {
	ID           string        `json:"id"`
	Title        string        `json:"title"`
	TotalCents   int64         `json:"total_cents"`
	Status       string        `json:"status"`
	Items        []SectionItem `json:"items"`
	Annotations  []string      `json:"annotations"`
	FormMappings []string      `json:"form_mappings"`
}

type SectionItem struct {
	FactID           string   `json:"fact_id"`
	Label            string   `json:"label"`
	FactKey          string   `json:"fact_key"`
	ValueType        string   `json:"value_type"`
	Explanation      string   `json:"explanation"`
	FormMappings     []string `json:"form_mappings"`
	ValueCents       int64    `json:"value_cents"`
	SourceDocID      string   `json:"source_doc_id"`
	DocType          string   `json:"doc_type"`
	ProcessingStatus string   `json:"processing_status"`
	Confidence       float64  `json:"confidence"`
	StoragePath      string   `json:"storage_path"`
}

type AuditEvent struct {
	ID          string    `json:"id"`
	HouseholdID string    `json:"household_id"`
	TaxYear     int       `json:"tax_year"`
	Kind        string    `json:"kind"`
	EntityID    string    `json:"entity_id"`
	Message     string    `json:"message"`
	BeforeCents int64     `json:"before_cents"`
	AfterCents  int64     `json:"after_cents"`
	CreatedAt   time.Time `json:"created_at"`
}
