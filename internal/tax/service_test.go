package tax

import (
	"testing"

	"taxhelper/internal/model"
)

func TestSummarizeMFJW2Only2025Baseline(t *testing.T) {
	calc := NewCalculator()
	household := model.Household{
		ID:                 "hh_1",
		TaxYear:            2025,
		FilingStatus:       "married_filing_jointly",
		NYResidentFullYear: true,
		NYCResident:        false,
	}
	facts := []model.TaxFact{
		{FactKey: "w2_federal_wages", ValueCents: 100_000_00},
		{FactKey: "w2_federal_withholding", ValueCents: 11_000_00},
		{FactKey: "w2_nys_wages", ValueCents: 100_000_00},
		{FactKey: "w2_nys_withholding", ValueCents: 5_000_00},
		{FactKey: "irs_qualifying_children_under17_count", ValueCents: 0},
		{FactKey: "nys_children_under4_count", ValueCents: 0},
		{FactKey: "nys_children_age4_to_16_count", ValueCents: 0},
	}
	docs := []model.TaxDocument{
		{DocType: "w2", ProcessingStatus: "done"},
	}

	got := calc.Summarize(household, facts, docs)
	if !got.FilingReady {
		t.Fatalf("expected filing-ready scenario, blockers=%v", got.Blockers)
	}
	if got.FederalTaxCents != 7_743_00 {
		t.Fatalf("unexpected federal tax: %d", got.FederalTaxCents)
	}
	if got.FederalRefundCents != 3_257_00 {
		t.Fatalf("unexpected federal refund: %d", got.FederalRefundCents)
	}
	if got.NYSTaxCents != 4_283_00 {
		t.Fatalf("unexpected ny tax: %d", got.NYSTaxCents)
	}
	if got.NYSRefundCents != 717_00 {
		t.Fatalf("unexpected ny refund: %d", got.NYSRefundCents)
	}
}

func TestSummarizeWith1099AndCredits(t *testing.T) {
	calc := NewCalculator()
	household := model.Household{
		ID:                 "hh_2",
		TaxYear:            2025,
		FilingStatus:       "married_filing_jointly",
		NYResidentFullYear: true,
		NYCResident:        false,
	}
	facts := []model.TaxFact{
		{FactKey: "w2_federal_wages", ValueCents: 60_000_00},
		{FactKey: "w2_federal_withholding", ValueCents: 4_000_00},
		{FactKey: "w2_nys_wages", ValueCents: 60_000_00},
		{FactKey: "w2_nys_withholding", ValueCents: 2_500_00},
		{FactKey: "federal_taxable_interest", ValueCents: 1_000_00},
		{FactKey: "federal_ordinary_dividends", ValueCents: 500_00},
		{FactKey: "irs_qualifying_children_under17_count", ValueCents: 2},
		{FactKey: "nys_children_under4_count", ValueCents: 1},
		{FactKey: "nys_children_age4_to_16_count", ValueCents: 1},
	}
	docs := []model.TaxDocument{
		{DocType: "w2", ProcessingStatus: "done"},
		{DocType: "1099_int", ProcessingStatus: "done"},
		{DocType: "1099_div", ProcessingStatus: "done"},
	}

	got := calc.Summarize(household, facts, docs)
	if !got.FilingReady {
		t.Fatalf("expected filing-ready scenario, blockers=%v", got.Blockers)
	}

	if got.FederalAGICents != 61_500_00 {
		t.Fatalf("unexpected federal agi: %d", got.FederalAGICents)
	}
	if got.FederalTaxBeforeCredits != 3_123_00 {
		t.Fatalf("unexpected federal pre-credit tax: %d", got.FederalTaxBeforeCredits)
	}
	if got.FederalCTCCents != 3_123_00 {
		t.Fatalf("unexpected federal ctc: %d", got.FederalCTCCents)
	}
	if got.FederalACTCCents != 1_277_00 {
		t.Fatalf("unexpected federal actc: %d", got.FederalACTCCents)
	}
	if got.FederalEITCCents != 618_00 {
		t.Fatalf("unexpected federal eitc: %d", got.FederalEITCCents)
	}
	if got.FederalRefundCents != 5_895_00 {
		t.Fatalf("unexpected federal refund: %d", got.FederalRefundCents)
	}

	if got.NYSTaxBeforeCredits != 2_166_00 {
		t.Fatalf("unexpected nys pre-credit tax: %d", got.NYSTaxBeforeCredits)
	}
	if got.NYSEmpireChildCredit != 1_330_00 {
		t.Fatalf("unexpected nys child credit: %d", got.NYSEmpireChildCredit)
	}
	if got.NYSTaxCents != 836_00 {
		t.Fatalf("unexpected nys tax: %d", got.NYSTaxCents)
	}
	if got.NYSRefundCents != 1_849_00 {
		t.Fatalf("unexpected nys refund: %d", got.NYSRefundCents)
	}
}

func TestSummarizeFederalPreferentialRates(t *testing.T) {
	calc := NewCalculator()
	household := model.Household{
		ID:                 "hh_3",
		TaxYear:            2025,
		FilingStatus:       "married_filing_jointly",
		NYResidentFullYear: true,
		NYCResident:        false,
	}
	facts := []model.TaxFact{
		// 150k wages keeps ordinary tax in the 22% bracket
		{FactKey: "w2_federal_wages", ValueCents: 150_000_00},
		{FactKey: "federal_ordinary_dividends", ValueCents: 50_000_00},
		{FactKey: "federal_qualified_dividends", ValueCents: 50_000_00},
		{FactKey: "w2_federal_withholding", ValueCents: 20_000_00},
		{FactKey: "w2_nys_wages", ValueCents: 150_000_00},
		{FactKey: "w2_nys_withholding", ValueCents: 8_000_00},
	}
	docs := []model.TaxDocument{
		{DocType: "w2", ProcessingStatus: "done"},
		{DocType: "1099_div", ProcessingStatus: "done"},
	}

	got := calc.Summarize(household, facts, docs)
	if !got.FilingReady {
		t.Fatalf("expected filing ready scenario, got blockers: %v", got.Blockers)
	}

	// Total Federal Taxable = 150k + 50k - 31.5k (std deduction) = 168.5k
	// Ordinary Taxable = 118.5k
	// Ordinary Tax = (23,850 * 10%) + (73,100 * 12%) + (21,550 * 22%)
	//   = 2,385 + 8,772 + 4,741 = 15,898
	// Pref Taxable = 50k
	// Since 168.5k is > 98.3k, zero bracket is used up entirely by ordinary.
	// The 50k falls entirely in the 15% bracket.
	// Pref Tax = 50k * 15% = 7,500
	// Total tax before credits = 15,898 + 7,500 = 23,398
	if got.FederalTaxBeforeCredits != 23_398_00 {
		t.Fatalf("unexpected federal tax before credits for pref income: %d", got.FederalTaxBeforeCredits)
	}
}

func TestSummarizeBlocksUnreviewedDocuments(t *testing.T) {
	calc := NewCalculator()
	household := model.Household{
		ID:                 "hh_4",
		TaxYear:            2025,
		FilingStatus:       "married_filing_jointly",
		NYResidentFullYear: true,
		NYCResident:        false,
	}
	facts := []model.TaxFact{
		{FactKey: "w2_federal_wages", ValueCents: 60_000_00},
		{FactKey: "w2_federal_withholding", ValueCents: 4_000_00},
		{FactKey: "w2_nys_wages", ValueCents: 60_000_00},
		{FactKey: "w2_nys_withholding", ValueCents: 2_500_00},
	}
	docs := []model.TaxDocument{
		{DocType: "w2", ProcessingStatus: "needs_review"},
	}

	got := calc.Summarize(household, facts, docs)
	if got.FilingReady {
		t.Fatalf("expected filing to be blocked until docs reviewed")
	}
	if len(got.Blockers) == 0 {
		t.Fatalf("expected blockers")
	}
}

func TestSummarizeIgnoresNYCFlag(t *testing.T) {
	calc := NewCalculator()
	household := model.Household{
		ID:                 "hh_5",
		TaxYear:            2025,
		FilingStatus:       "married_filing_jointly",
		NYResidentFullYear: true,
		NYCResident:        true,
	}
	facts := []model.TaxFact{
		{FactKey: "w2_federal_wages", ValueCents: 70_000_00},
		{FactKey: "w2_federal_withholding", ValueCents: 6_000_00},
		{FactKey: "w2_nys_wages", ValueCents: 70_000_00},
		{FactKey: "w2_nys_withholding", ValueCents: 3_000_00},
	}
	docs := []model.TaxDocument{
		{DocType: "w2", ProcessingStatus: "done"},
	}

	got := calc.Summarize(household, facts, docs)
	if !got.FilingReady {
		t.Fatalf("expected filing-ready while ignoring NYC flag, blockers=%v", got.Blockers)
	}
}

func TestSummarizeAppliesManualCreditsAndDeductions(t *testing.T) {
	calc := NewCalculator()
	household := model.Household{
		ID:                 "hh_6",
		TaxYear:            2025,
		FilingStatus:       "married_filing_jointly",
		NYResidentFullYear: true,
	}
	facts := []model.TaxFact{
		{FactKey: "w2_federal_wages", ValueCents: 100_000_00},
		{FactKey: "w2_federal_withholding", ValueCents: 11_000_00},
		{FactKey: "w2_nys_wages", ValueCents: 100_000_00},
		{FactKey: "w2_nys_withholding", ValueCents: 5_000_00},
		{FactKey: "federal_adjustments", ValueCents: 2_000_00},
		{FactKey: "federal_itemized_deductions", ValueCents: 35_000_00},
		{FactKey: "federal_other_nonrefundable_credits", ValueCents: 500_00},
		{FactKey: "federal_other_refundable_credits", ValueCents: 200_00},
		{FactKey: "nys_itemized_deductions", ValueCents: 20_000_00},
		{FactKey: "nys_other_nonrefundable_credits", ValueCents: 300_00},
		{FactKey: "nys_other_refundable_credits", ValueCents: 100_00},
	}
	docs := []model.TaxDocument{
		{DocType: "w2", ProcessingStatus: "done"},
	}

	got := calc.Summarize(household, facts, docs)
	if !got.FilingReady {
		t.Fatalf("expected filing-ready, blockers=%v", got.Blockers)
	}
	if got.FederalAGICents != 98_000_00 {
		t.Fatalf("unexpected federal agi with adjustments: %d", got.FederalAGICents)
	}
	if got.FederalTaxableCents != 63_000_00 {
		t.Fatalf("unexpected federal taxable with itemized deduction: %d", got.FederalTaxableCents)
	}
	if got.FederalRefundCents <= 0 {
		t.Fatalf("expected positive federal refund after manual credits")
	}
	if got.NYSTaxableCents != 78_000_00 {
		t.Fatalf("unexpected nys taxable with itemized deduction: %d", got.NYSTaxableCents)
	}
}

func TestSummarizeNYS529Deduction(t *testing.T) {
	calc := NewCalculator()
	household := model.Household{
		ID:                 "hh_7",
		TaxYear:            2025,
		FilingStatus:       "married_filing_jointly",
		NYResidentFullYear: true,
	}
	facts := []model.TaxFact{
		{FactKey: "w2_federal_wages", ValueCents: 100_000_00},
		{FactKey: "w2_federal_withholding", ValueCents: 11_000_00},
		{FactKey: "w2_nys_wages", ValueCents: 100_000_00},
		{FactKey: "w2_nys_withholding", ValueCents: 5_000_00},
		{FactKey: "nys_529_contribution", ValueCents: 15_000_00}, // Tests cap at 10k
	}
	docs := []model.TaxDocument{{DocType: "w2", ProcessingStatus: "done"}}

	got := calc.Summarize(household, facts, docs)
	if !got.FilingReady {
		t.Fatalf("expected filing-ready, blockers=%v", got.Blockers)
	}
	// NY AGI = base 100k - max 10k 529 deduction = 90k
	if got.NYS529DeductionCents != 10_000_00 {
		t.Fatalf("unexpected NYS 529 deduction cents: %d", got.NYS529DeductionCents)
	}
	// NYS Taxable = 90k - 16,050 (std deduction) = 73,950
	if got.NYSTaxableCents != 73_950_00 {
		t.Fatalf("unexpected NYS taxable: %d", got.NYSTaxableCents)
	}
}

func TestSummarizeNYSCollegeTuition(t *testing.T) {
	calc := NewCalculator()
	household := model.Household{
		ID:                 "hh_8",
		TaxYear:            2025,
		FilingStatus:       "married_filing_jointly",
		NYResidentFullYear: true,
	}

	// Test case 1: Very high income (where deduction is better than a $400 credit)
	// Base income 100k (below 107k limit). Marginal tax rate is around 5.50%.
	// A 10k deduction saves $550. The max credit is $400. Deduction wins.
	factsHighIncome := []model.TaxFact{
		{FactKey: "w2_federal_wages", ValueCents: 100_000_00},
		{FactKey: "w2_federal_withholding", ValueCents: 11_000_00},
		{FactKey: "w2_nys_wages", ValueCents: 100_000_00},
		{FactKey: "w2_nys_withholding", ValueCents: 5_000_00},
		{FactKey: "nys_college_tuition_paid", ValueCents: 12_000_00}, // Cap at 10k
	}
	docs := []model.TaxDocument{{DocType: "w2", ProcessingStatus: "done"}}
	gotHigh := calc.Summarize(household, factsHighIncome, docs)

	if !gotHigh.FilingReady {
		t.Fatalf("expected filing ready for high income, got blockers: %v", gotHigh.Blockers)
	}

	if gotHigh.NYSCollegeTuitionCreditCents != 0 {
		t.Fatalf("expected credit to be 0 for high income, got %d", gotHigh.NYSCollegeTuitionCreditCents)
	}
	if gotHigh.NYSCollegeTuitionDeductionCents != 10_000_00 {
		t.Fatalf("expected deduction to be 10000 for high income, got %d", gotHigh.NYSCollegeTuitionDeductionCents)
	}

	// Test case 2: Low income (where 4% credit is better than a deduction)
	// Base income 50k. Marginal tax rate is around ~5.25%.
	// Wait, at 50k, 10k deduction saves 10k * 5.25% = $525. Actually, deduction might still win.
	// Let's use $500 tuition.
	// $500 tuition. Deduction saves $500 * ~5% = $25. Credit is min $100.
	factsLowIncome := []model.TaxFact{
		{FactKey: "w2_federal_wages", ValueCents: 50_000_00},
		{FactKey: "w2_federal_withholding", ValueCents: 0},
		{FactKey: "w2_nys_wages", ValueCents: 50_000_00},
		{FactKey: "w2_nys_withholding", ValueCents: 0},
		{FactKey: "nys_college_tuition_paid", ValueCents: 500_00},
	}
	gotLow := calc.Summarize(household, factsLowIncome, docs)

	if gotLow.NYSCollegeTuitionCreditCents != 100_00 { // minimum $100
		t.Fatalf("expected credit to be $100 for low tuition, got %d", gotLow.NYSCollegeTuitionCreditCents)
	}
	if gotLow.NYSCollegeTuitionDeductionCents != 0 {
		t.Fatalf("expected deduction to be 0 for low tuition, got %d", gotLow.NYSCollegeTuitionDeductionCents)
	}
}

func TestSummarizeItemizedDeductions(t *testing.T) {
	calc := NewCalculator()
	household := model.Household{
		ID:                 "hh_9",
		TaxYear:            2025,
		FilingStatus:       "married_filing_jointly",
		NYResidentFullYear: true,
	}

	// Scenario: High SALT ($20,000)
	// Federal: SALT capped at 10k. Total itemized = 10k + 5k (mortgage) = 15k.
	//   15k < 31.5k standard. Federal uses Standard (31.5k).
	// NYS: SALT is NOT capped. Total itemized = 20k + 5k = 25k.
	//   25k > 16.05k standard. NYS uses Itemized (25k).
	facts := []model.TaxFact{
		{FactKey: "w2_federal_wages", ValueCents: 100_000_00},
		{FactKey: "w2_nys_wages", ValueCents: 100_000_00},
		{FactKey: "w2_federal_withholding", ValueCents: 10_000_00},
		{FactKey: "w2_nys_withholding", ValueCents: 5_000_00},
		{FactKey: "schedule_a_salt", ValueCents: 20_000_00},
		{FactKey: "schedule_a_mortgage_interest", ValueCents: 5_000_00},
	}
	docs := []model.TaxDocument{{DocType: "w2", ProcessingStatus: "done"}}

	got := calc.Summarize(household, facts, docs)
	if !got.FilingReady {
		t.Fatalf("expected filing ready, got blockers: %v", got.Blockers)
	}

	// Verify Federal uses Standard (31,500)
	// Federal Taxable = 100,000 - 31,500 = 68,500
	if got.FederalTaxableCents != 68_500_00 {
		t.Fatalf("expected federal taxable to use standard deduction 31,500, got %d", got.FederalTaxableCents)
	}

	// Verify NYS uses Itemized (25,000)
	// NYS Taxable = 100,000 - 25,000 = 75,000
	if got.NYSTaxableCents != 75_000_00 {
		t.Fatalf("expected NYS taxable to use itemized deduction 25,000, got %d", got.NYSTaxableCents)
	}
}

func TestSummarizeNYSCredits(t *testing.T) {
	calc := NewCalculator()
	household := model.Household{
		ID:                 "hh_10",
		TaxYear:            2025,
		FilingStatus:       "married_filing_jointly",
		NYResidentFullYear: true,
	}

	// 1. Earned Income Credit Test
	// Federal EITC for 2 children at 30k income is $7,152 (max)
	factsEIC := []model.TaxFact{
		{FactKey: "w2_federal_wages", ValueCents: 30_000_00},
		{FactKey: "w2_nys_wages", ValueCents: 30_000_00},
		{FactKey: "w2_federal_withholding", ValueCents: 0},
		{FactKey: "w2_nys_withholding", ValueCents: 0},
		{FactKey: "irs_qualifying_children_under17_count", ValueCents: 2},
	}
	docs := []model.TaxDocument{{DocType: "w2", ProcessingStatus: "done"}}
	gotEIC := calc.Summarize(household, factsEIC, docs)

	expectedEIC := (7152 * 30) / 100 // 2145
	if gotEIC.NYSEarnedIncomeCreditCents != int64(expectedEIC)*100 {
		t.Fatalf("expected NYS EIC to be %d, got %d", expectedEIC*100, gotEIC.NYSEarnedIncomeCreditCents)
	}

	// 2. Child Care Credit Test (Low Income)
	// AGI 20k. Federal credit = 35% of expenses. NY credit = 110% of federal.
	factsChildCare := []model.TaxFact{
		{FactKey: "w2_federal_wages", ValueCents: 20_000_00},
		{FactKey: "w2_federal_withholding", ValueCents: 0},
		{FactKey: "w2_nys_wages", ValueCents: 20_000_00},
		{FactKey: "w2_nys_withholding", ValueCents: 0},
		{FactKey: "federal_child_care_expenses", ValueCents: 2_000_00},
		{FactKey: "qualifying_care_persons_count", ValueCents: 1},
	}
	gotCare := calc.Summarize(household, factsChildCare, docs)

	if !gotCare.FilingReady {
		t.Fatalf("expected filing ready for care test, got blockers: %v", gotCare.Blockers)
	}

	// Fed Credit = 2000 * 32% (at 20k: 15k is 35%, 17k is 34%, 19k is 33%, 21k is 32%)
	// Rate = 32% of 2000 = 640.
	// NY Credit = 110% of 640 = 704.
	expectedNYCare := int64(704)

	if gotCare.NYSChildCareCreditCents != expectedNYCare*100 {
		t.Fatalf("expected NYS Care Credit to be %d, got %d", expectedNYCare*100, gotCare.NYSChildCareCreditCents)
	}
}
func TestSummarizeWith1099B(t *testing.T) {
	calc := NewCalculator()
	household := model.Household{
		ID:                 "hh_11",
		TaxYear:            2025,
		FilingStatus:       "married_filing_jointly",
		NYResidentFullYear: true,
	}
	facts := []model.TaxFact{
		{FactKey: "w2_federal_wages", ValueCents: 100_000_00},
		{FactKey: "w2_federal_withholding", ValueCents: 11_000_00},
		{FactKey: "w2_nys_wages", ValueCents: 100_000_00},
		{FactKey: "w2_nys_withholding", ValueCents: 5_000_00},
		{FactKey: "federal_short_term_capital_gain_loss", ValueCents: 5_000_00},
		{FactKey: "federal_long_term_capital_gain_loss", ValueCents: 10_000_00},
	}
	docs := []model.TaxDocument{
		{DocType: "w2", ProcessingStatus: "done"},
		{DocType: "1099_b", ProcessingStatus: "done"},
	}

	got := calc.Summarize(household, facts, docs)
	if !got.FilingReady {
		t.Fatalf("expected filing ready, got blockers: %v", got.Blockers)
	}

	// Baseline tax without 1099-B (from TestSummarizeMFJW2Only2025Baseline) was 7,743.00
	// New AGI = 100k + 5k (st) + 10k (lt) = 115k.
	// Standard Deduction = 31.5k
	// Taxable = 115k - 31.5k = 83.5k
	// Ordinary Taxable = 83.5k - 10k(lt) = 73.5k
	// Ordinary Tax = (23,850 * 10%) + (49,650 * 12%) = 2,385 + 5,958 = 8,343
	// LTCG Tax = 10k. Stacks on 73.5k.
	// Pref Zero Bracket is 98.3k. 98.3k - 73.5k = 24.8k room in 0% bracket.
	// 10k is less than 24.8k, so LTCG tax = 0.
	// Total tax = 8,343 + 0 = 8,343.
	if got.FederalTaxBeforeCredits != 8_343_00 {
		t.Fatalf("unexpected federal tax with 1099-B gains: %d", got.FederalTaxBeforeCredits)
	}
	if got.FederalAGICents != 115_000_00 {
		t.Fatalf("unexpected federal AGI with 1099-B gains: %d", got.FederalAGICents)
	}
}
