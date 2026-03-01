package tax

import (
	"strings"

	"taxhelper/internal/model"
)

const calcVersion = "filing-scope-mfj-w2-1099-credits-2025-v1"

type taxBracket struct {
	upperDollars int64
	rateBps      int64
}

type eitcParams struct {
	phaseInRateBps   int64
	maxCredit        int64
	earnedAtMax      int64
	phaseOutStartMFJ int64
	phaseOutRateBps  int64
}

type Calculator struct{}

func NewCalculator() *Calculator {
	return &Calculator{}
}

func (c *Calculator) Summarize(h model.Household, facts []model.TaxFact, docs []model.TaxDocument) model.ReturnSummary {
	summary := model.ReturnSummary{
		HouseholdID:        h.ID,
		TaxYear:            h.TaxYear,
		CalculationVersion: calcVersion,
		RuleReferences: []model.RuleReference{
			{
				Jurisdiction: "federal",
				Source:       "IRS Notice 2025-45 and Rev. Proc. 2024-40 (TY2025 inflation adjustments and tax brackets).",
				Notes:        "Federal ordinary income tax and EITC parameters for TY2025.",
			},
			{
				Jurisdiction: "federal",
				Source:       "IRS Child Tax Credit page (updated June 5, 2025).",
				Notes:        "CTC up to $2,200 per qualifying child; ACTC up to $1,700 per qualifying child.",
			},
			{
				Jurisdiction: "nys",
				Source:       "NYS Empire State Child Credit page and IT-201-I (2025).",
				Notes:        "TY2025 Empire State Child Credit and NYS resident MFJ tax rates.",
			},
		},
	}

	wagesFedCents, hasFedWages := sumFacts(facts, "w2_federal_wages")
	withholdingFedCents, hasFedWithholding := sumFacts(facts, "w2_federal_withholding")
	wagesNYCents, hasNYWages := sumFacts(facts, "w2_nys_wages")
	withholdingNYCents, hasNYWithholding := sumFacts(facts, "w2_nys_withholding")
	taxableInterestCents, _ := sumFacts(facts, "federal_taxable_interest")
	ordinaryDivCents, _ := sumFacts(facts, "federal_ordinary_dividends")
	qualifiedDivCents, _ := sumFacts(facts, "federal_qualified_dividends")
	capGainDistCents, _ := sumFacts(facts, "federal_capital_gain_distributions")
	stcgCents, _ := sumFacts(facts, "federal_short_term_capital_gain_loss")
	ltcgCents, _ := sumFacts(facts, "federal_long_term_capital_gain_loss")
	irsChildCountRaw, _ := sumFacts(facts, "irs_qualifying_children_under17_count")
	nyChildUnder4Raw, _ := sumFacts(facts, "nys_children_under4_count")
	nyChild4To16Raw, _ := sumFacts(facts, "nys_children_age4_to_16_count")
	federalAdjustmentsCents, _ := sumFacts(facts, "federal_adjustments")
	federalItemizedDeductionCents, _ := sumFacts(facts, "federal_itemized_deductions")
	federalOtherNonRefundableCreditsCents, _ := sumFacts(facts, "federal_other_nonrefundable_credits")
	federalOtherRefundableCreditsCents, _ := sumFacts(facts, "federal_other_refundable_credits")
	nysItemizedDeductionCents, _ := sumFacts(facts, "nys_itemized_deductions")
	nysOtherNonRefundableCreditsCents, _ := sumFacts(facts, "nys_other_nonrefundable_credits")
	nysOtherRefundableCreditsCents, _ := sumFacts(facts, "nys_other_refundable_credits")
	_, hasNYTaxOverride := sumFacts(facts, "nys_tax_before_credits_override")
	nys529ContributionCents, _ := sumFacts(facts, "nys_529_contribution")
	nysCollegeTuitionPaidCents, _ := sumFacts(facts, "nys_college_tuition_paid")
	fedChildCareExpensesCents, _ := sumFacts(facts, "federal_child_care_expenses")
	qualifyingCarePersonCountRaw, _ := sumFacts(facts, "qualifying_care_persons_count")
	qualifyingCarePersonCount := max64(0, qualifyingCarePersonCountRaw)
	volunteerFirefighterClaim, _ := sumFacts(facts, "nys_volunteer_firefighter_credit_claim")

	// Granular Adjustment Facts
	studentLoanIntCents, _ := sumFacts(facts, "fed_student_loan_interest")
	iraContribCents, _ := sumFacts(facts, "fed_ira_contribution")
	educatorExpCents, _ := sumFacts(facts, "fed_educator_expenses")
	hsaManualCents, _ := sumFacts(facts, "fed_hsa_contribution_manual")

	// OBBB Act 2025 Specifics
	tipDeductionCents, _ := sumFacts(facts, "fed_tip_income_deduction")
	overtimeDeductionCents, _ := sumFacts(facts, "fed_overtime_deduction")
	carLoanIntCents, _ := sumFacts(facts, "fed_car_loan_interest")
	senior65Count, _ := sumFacts(facts, "fed_senior_65_mfj_count")

	// NYS Specifics
	nysTuitionCreditClaim, _ := sumFacts(facts, "nys_college_tuition_credit_claim")
	nysIT214Claim, _ := sumFacts(facts, "nys_real_property_tax_credit_claim")
	nysRentPaidCents, _ := sumFacts(facts, "nys_rent_paid_it214")
	nysJobExpCents, _ := sumFacts(facts, "nys_job_expenses")

	// Itemized Facts (Spatial + Manual)
	medicalCents, _ := sumFacts(facts, "schedule_a_medical")
	saltManualCents, _ := sumFacts(facts, "schedule_a_salt_manual")
	saltAutoCents, _ := sumFacts(facts, "schedule_a_salt")
	saltCents := saltAutoCents + saltManualCents
	mortgageInterestCents, _ := sumFacts(facts, "schedule_a_mortgage_interest")
	charityCashCents, _ := sumFacts(facts, "schedule_a_charitable_cash")
	charityNonCashCents, _ := sumFacts(facts, "schedule_a_charitable_noncash")
	charityCents, charityFound := sumFacts(facts, "schedule_a_charitable")
	if !charityFound {
		charityCents = charityCashCents + charityNonCashCents
	}
	casualtyLossCents, _ := sumFacts(facts, "schedule_a_casualty_loss")

	_ = nysTuitionCreditClaim // Acknowledge for now, logic uses nysCollegeTuitionPaidCents
	_ = nysIT214Claim
	_ = nysRentPaidCents

	summary.FederalWagesCents = wagesFedCents
	summary.FederalTaxableInterest = taxableInterestCents
	summary.FederalOrdinaryDivs = ordinaryDivCents
	summary.FederalWithholdingCents = withholdingFedCents
	summary.NYSWagesCents = wagesNYCents
	summary.NYSWithholdingCents = withholdingNYCents

	for _, f := range facts {
		if f.ValueCents < 0 {
			summary.Blockers = append(summary.Blockers, "negative fact values are not supported")
			break
		}
	}

	if h.TaxYear != 2025 {
		summary.Blockers = append(summary.Blockers, "only tax_year=2025 is supported in filing-ready mode")
	}
	if h.FilingStatus != "married_filing_jointly" {
		summary.Blockers = append(summary.Blockers, "only filing_status=married_filing_jointly is supported")
	}
	if !h.NYResidentFullYear {
		summary.Blockers = append(summary.Blockers, "only full-year NY residents are supported")
	}
	if !hasFedWages || !hasFedWithholding || !hasNYWages || !hasNYWithholding {
		summary.Blockers = append(summary.Blockers, "missing required W-2 facts (wages/withholding for federal and NYS)")
	}
	if hasPendingDocumentReview(docs) {
		summary.Blockers = append(summary.Blockers, "all documents must be reviewed and marked done before filing")
	}
	if (qualifiedDivCents > 0 || capGainDistCents > 0) && !hasNYTaxOverride {
		summary.Warnings = append(summary.Warnings, "qualified dividends/capital gains detected; NYS preferential rate calculation not implemented, using standard rates")
	}

	irsChildCount := max64(0, irsChildCountRaw)
	nyChildUnder4 := max64(0, nyChildUnder4Raw)
	nyChild4To16 := max64(0, nyChild4To16Raw)

	summary.SupportedScenario = len(summary.Blockers) == 0
	summary.FilingReady = summary.SupportedScenario
	if !summary.SupportedScenario {
		return summary
	}

	// IRS/NYS forms are dollar-based; round canonical cents for line calculations.
	// IRS/NYS forms are dollar-based; round canonical cents for line calculations.
	federalWagesDollars := roundedDollars(wagesFedCents)
	federalWithholdingDollars := roundedDollars(withholdingFedCents)
	nyWagesDollars := roundedDollars(wagesNYCents)
	nyWithholdingDollars := roundedDollars(withholdingNYCents)
	taxableInterestDollars := roundedDollars(taxableInterestCents)
	ordinaryDivDollars := roundedDollars(ordinaryDivCents)
	qualifiedDivDollars := roundedDollars(qualifiedDivCents)
	capGainDistDollars := roundedDollars(capGainDistCents)
	stcgDollars := roundedDollars(stcgCents)
	ltcgDollars := roundedDollars(ltcgCents)

	federalAdjustmentsDollars := roundedDollars(federalAdjustmentsCents)
	federalItemizedDeductionDollars := roundedDollars(federalItemizedDeductionCents)
	federalOtherNonRefundableCreditsDollars := roundedDollars(federalOtherNonRefundableCreditsCents)
	federalOtherRefundableCreditsDollars := roundedDollars(federalOtherRefundableCreditsCents)
	nysItemizedDeductionDollars := roundedDollars(nysItemizedDeductionCents)
	nysOtherNonRefundableCreditsDollars := roundedDollars(nysOtherNonRefundableCreditsCents)
	nysOtherRefundableCreditsDollars := roundedDollars(nysOtherRefundableCreditsCents)

	federalAdjustmentsTotal := federalAdjustmentsDollars +
		roundedDollars(studentLoanIntCents) +
		roundedDollars(iraContribCents) +
		roundedDollars(educatorExpCents) +
		roundedDollars(hsaManualCents) +
		roundedDollars(tipDeductionCents) +
		roundedDollars(overtimeDeductionCents)

	federalAGI := max64(0, federalWagesDollars+taxableInterestDollars+ordinaryDivDollars+capGainDistDollars+stcgDollars+ltcgDollars-federalAdjustmentsTotal)
	summary.FederalAGICents = federalAGI * 100

	nys529ContributionTokens := roundedDollars(nys529ContributionCents)
	nys529ContributionDollars := min64(10_000, nys529ContributionTokens)
	nysCollegeTuitionPaidDollars := min64(10_000, roundedDollars(nysCollegeTuitionPaidCents))

	nyAGI := federalAGI + (nyWagesDollars - federalWagesDollars) - nys529ContributionDollars
	summary.NYAGICents = nyAGI * 100

	const federalStdDeductionMFJ2025 = int64(31_500)
	const nyStdDeductionMFJ2025 = int64(16_050)
	const nySpecialComputationAGIThreshold = int64(107_650)

	// Senior Bonus Deduction (OBBB Act 2025)
	var seniorBonusDeduction int64
	if senior65Count > 0 {
		baseBonus := senior65Count * 6_000
		if federalAGI > 150_000 {
			phaseOut := ((federalAGI - 150_000) * 5) / 100
			seniorBonusDeduction = max64(0, baseBonus-phaseOut)
		} else {
			seniorBonusDeduction = baseBonus
		}
	}

	federalStdDeductionUsed := federalStdDeductionMFJ2025 + seniorBonusDeduction

	medicalDollars := roundedDollars(medicalCents)
	saltDollars := roundedDollars(saltCents)
	mortgageInterestDollars := roundedDollars(mortgageInterestCents)
	charityDollars := roundedDollars(charityCents)

	// Federal Itemized: Medical (excess of 7.5% AGI) + SALT (capped at 10k) + Mortgage + Charity + OBBB Act car interest
	medicalDed := max64(0, medicalDollars-(federalAGI*75)/1000)
	saltFed := min64(10_000, saltDollars)
	fedItemizedCalculated := medicalDed + saltFed + mortgageInterestDollars + charityDollars + roundedDollars(carLoanIntCents) + roundedDollars(casualtyLossCents)
	federalDeductionUsed := max64(federalStdDeductionUsed, max64(fedItemizedCalculated, federalItemizedDeductionDollars))

	// NYS Itemized: Medical (excess of 7.5% AGI) + SALT (un-capped) + Mortgage + Charity + Job Expenses
	nyItemizedCalculated := medicalDed + saltDollars + mortgageInterestDollars + charityDollars + roundedDollars(nysJobExpCents)
	nysDeductionUsedBase := max64(nyStdDeductionMFJ2025, max64(nyItemizedCalculated, nysItemizedDeductionDollars))

	if nyAGI > nySpecialComputationAGIThreshold {
		summary.Warnings = append(summary.Warnings, "NYS AGI above $107,650; applying NY special tax computation worksheet logic.")
	}
	federalTaxable := max64(0, federalAGI-federalDeductionUsed)

	federalBrackets := []taxBracket{
		{upperDollars: 23_850, rateBps: 1000},
		{upperDollars: 96_950, rateBps: 1200},
		{upperDollars: 206_700, rateBps: 2200},
		{upperDollars: 394_600, rateBps: 2400},
		{upperDollars: 501_050, rateBps: 3200},
		{upperDollars: 751_600, rateBps: 3500},
		{upperDollars: -1, rateBps: 3700},
	}

	totalPreferentialDollars := qualifiedDivDollars + capGainDistDollars + max64(0, ltcgDollars)
	var federalTaxBeforeCredits int64
	if totalPreferentialDollars > 0 {
		federalTaxBeforeCredits = calcFederalTaxWithPreferentialRates(federalTaxable, totalPreferentialDollars, federalBrackets)
	} else {
		federalTaxBeforeCredits = progressiveTax(federalTaxable, federalBrackets)
	}

	nyBrackets := []taxBracket{
		{upperDollars: 17_150, rateBps: 400},
		{upperDollars: 23_600, rateBps: 450},
		{upperDollars: 27_900, rateBps: 525},
		{upperDollars: 161_550, rateBps: 550},
		{upperDollars: 323_200, rateBps: 600},
		{upperDollars: 2_155_350, rateBps: 685},
		{upperDollars: 5_000_000, rateBps: 965},
		{upperDollars: 25_000_000, rateBps: 1030},
		{upperDollars: -1, rateBps: 1090},
	}

	// Option A: Claim College Tuition Itemized Deduction
	nyTaxableDeductionOpt := max64(0, nyAGI-(nysDeductionUsedBase+nysCollegeTuitionPaidDollars))
	nyTaxBeforeA := calcNYTax(nyTaxableDeductionOpt, nyAGI, nyBrackets)

	// Option B: Claim College Tuition Credit
	nyTaxableCreditOpt := max64(0, nyAGI-nysDeductionUsedBase)
	nyTaxBeforeB := calcNYTax(nyTaxableCreditOpt, nyAGI, nyBrackets)

	var collegeTuitionCreditDollars int64
	if nysCollegeTuitionPaidDollars > 0 {
		collegeTuitionCreditDollars = max64(100, (nysCollegeTuitionPaidDollars*4)/100)
		collegeTuitionCreditDollars = min64(400, collegeTuitionCreditDollars) // Max is $400 for credit
	}

	var nyTaxable, nyTaxBeforeCredits, nysDeductionUsed, appliedTuitionDeductionDollars, appliedTuitionCreditDollars int64

	// Since credit is refundable, it acts as a direct payment.
	// Compare total liability before other nonrefundable/refundable credits which are constant
	if nyTaxBeforeA < (nyTaxBeforeB - collegeTuitionCreditDollars) {
		nyTaxable = nyTaxableDeductionOpt
		nyTaxBeforeCredits = nyTaxBeforeA
		nysDeductionUsed = nysDeductionUsedBase + nysCollegeTuitionPaidDollars
		appliedTuitionDeductionDollars = nysCollegeTuitionPaidDollars
		appliedTuitionCreditDollars = 0
	} else {
		nyTaxable = nyTaxableCreditOpt
		nyTaxBeforeCredits = nyTaxBeforeB
		nysDeductionUsed = nysDeductionUsedBase
		appliedTuitionDeductionDollars = 0
		appliedTuitionCreditDollars = collegeTuitionCreditDollars
	}

	ctc := calcCTC(federalAGI, irsChildCount)
	nonRefundableCTC := min64(ctc, federalTaxBeforeCredits)
	remainingCTC := max64(0, ctc-nonRefundableCTC)

	actc := calcACTC(federalWagesDollars, irsChildCount, remainingCTC)
	eitc, eitcWarn := calcEITC(federalWagesDollars, federalAGI, taxableInterestDollars+ordinaryDivDollars, irsChildCount)
	if eitcWarn != "" {
		summary.Warnings = append(summary.Warnings, eitcWarn)
	}

	federalTaxAfterCredits := max64(0, federalTaxBeforeCredits-nonRefundableCTC-federalOtherNonRefundableCreditsDollars)
	federalPayments := federalWithholdingDollars + actc + eitc + federalOtherRefundableCreditsDollars
	federalRefund := max64(0, federalPayments-federalTaxAfterCredits)
	federalDue := max64(0, federalTaxAfterCredits-federalPayments)

	nyEmpireChildCredit := calcNYSEmpireStateChildCredit(federalAGI, nyChildUnder4, nyChild4To16)

	fedChildCareCredit := calcFederalChildCareCredit(federalAGI, roundedDollars(fedChildCareExpensesCents), qualifyingCarePersonCount)
	nyChildCareCredit := calcNYSChildCareCredit(nyAGI, fedChildCareCredit)
	nyEIC := (eitc * 30) / 100

	var nyFirefighterCredit int64
	if volunteerFirefighterClaim > 0 {
		nyFirefighterCredit = 200 // Standard $200 credit for TY2025
	}

	var nysIT214Credit int64
	if nysIT214Claim > 0 || nysRentPaidCents > 0 {
		// Simplified IT-214: $150 credit for households meeting income criteria
		if federalAGI < 50_000 {
			nysIT214Credit = 150
		}
	}

	nyNetLiability := nyTaxBeforeCredits - nyEmpireChildCredit - nyFirefighterCredit - nysOtherNonRefundableCreditsDollars
	nyTaxAfterCredits := max64(0, nyNetLiability)
	nyRefund := max64(0, nyWithholdingDollars+nysOtherRefundableCreditsDollars+appliedTuitionCreditDollars+nyChildCareCredit+nyEIC+nyFirefighterCredit+nysIT214Credit-nyNetLiability)
	nyDue := max64(0, nyNetLiability-(nyWithholdingDollars+nysOtherRefundableCreditsDollars+appliedTuitionCreditDollars+nyChildCareCredit+nyEIC+nyFirefighterCredit+nysIT214Credit))

	summary.NYSEarnedIncomeCreditCents = nyEIC * 100
	summary.NYSChildCareCreditCents = nyChildCareCredit * 100

	summary.NYS529DeductionCents = nys529ContributionDollars * 100
	summary.NYSCollegeTuitionCreditCents = appliedTuitionCreditDollars * 100
	summary.NYSCollegeTuitionDeductionCents = appliedTuitionDeductionDollars * 100

	summary.FederalTaxableCents = federalTaxable * 100
	summary.FederalTaxBeforeCredits = federalTaxBeforeCredits * 100
	summary.FederalCTCCents = nonRefundableCTC * 100
	summary.FederalACTCCents = actc * 100
	summary.FederalEITCCents = eitc * 100
	summary.FederalTaxCents = federalTaxAfterCredits * 100
	summary.FederalRefundCents = federalRefund * 100
	summary.FederalBalanceDueCents = federalDue * 100

	summary.NYSTaxableCents = nyTaxable * 100
	summary.NYSTaxBeforeCredits = nyTaxBeforeCredits * 100
	summary.NYSEmpireChildCredit = nyEmpireChildCredit * 100
	summary.NYSTaxCents = nyTaxAfterCredits * 100
	summary.NYSRefundCents = nyRefund * 100
	summary.NYSBalanceDueCents = nyDue * 100

	summary.LineItems = []model.ComputationLine{
		{Jurisdiction: "federal", FormCode: "1040", LineCode: "1a", Description: "Wages, salaries, tips", ValueCents: federalWagesDollars * 100},
		{Jurisdiction: "federal", FormCode: "1040", LineCode: "2b", Description: "Taxable interest", ValueCents: taxableInterestDollars * 100},
		{Jurisdiction: "federal", FormCode: "1040", LineCode: "3b", Description: "Ordinary dividends", ValueCents: ordinaryDivDollars * 100},
		{Jurisdiction: "federal", FormCode: "1040", LineCode: "7", Description: "Capital gain or (loss)", ValueCents: (stcgDollars + ltcgDollars) * 100},
		{Jurisdiction: "federal", FormCode: "1040", LineCode: "11", Description: "Adjusted gross income (AGI)", ValueCents: federalAGI * 100},
		{Jurisdiction: "federal", FormCode: "Sch 1", LineCode: "20", Description: "IRA deduction", ValueCents: roundedDollars(iraContribCents) * 100},
		{Jurisdiction: "federal", FormCode: "Sch 1", LineCode: "21", Description: "Student loan interest deduction", ValueCents: roundedDollars(studentLoanIntCents) * 100},
		{Jurisdiction: "federal", FormCode: "OBBB", LineCode: "Tip", Description: "OBBB Act: Tip income deduction", ValueCents: roundedDollars(tipDeductionCents) * 100},
		{Jurisdiction: "federal", FormCode: "OBBB", LineCode: "OT", Description: "OBBB Act: Overtime pay deduction", ValueCents: roundedDollars(overtimeDeductionCents) * 100},
		{Jurisdiction: "federal", FormCode: "OBBB", LineCode: "SNR", Description: "OBBB Act: Senior Bonus standard deduction", ValueCents: seniorBonusDeduction * 100},
		{Jurisdiction: "federal", FormCode: "1040", LineCode: "12", Description: "Deduction used (standard or itemized)", ValueCents: federalDeductionUsed * 100},
		{Jurisdiction: "federal", FormCode: "1040", LineCode: "15", Description: "Taxable income", ValueCents: federalTaxable * 100},
		{Jurisdiction: "federal", FormCode: "1040", LineCode: "16", Description: "Tax before credits", ValueCents: federalTaxBeforeCredits * 100},
		{Jurisdiction: "federal", FormCode: "1040", LineCode: "19", Description: "Child tax credit (nonrefundable)", ValueCents: nonRefundableCTC * 100},
		{Jurisdiction: "federal", FormCode: "2441", LineCode: "9", Description: "Child and dependent care credit", ValueCents: fedChildCareCredit * 100},
		{Jurisdiction: "federal", FormCode: "1040", LineCode: "27", Description: "Earned income credit", ValueCents: eitc * 100},
		{Jurisdiction: "federal", FormCode: "1040", LineCode: "28", Description: "Additional child tax credit", ValueCents: actc * 100},
		{Jurisdiction: "federal", FormCode: "1040", LineCode: "25d", Description: "Federal income tax withheld", ValueCents: federalWithholdingDollars * 100},
		{Jurisdiction: "nys", FormCode: "IT-201", LineCode: "1", Description: "NY Wages, salaries, tips", ValueCents: nyWagesDollars * 100},
		{Jurisdiction: "nys", FormCode: "IT-201", LineCode: "33", Description: "NY Adjusted gross income", ValueCents: nyAGI * 100},
		{Jurisdiction: "nys", FormCode: "IT-201", LineCode: "34", Description: "Deduction used (standard or itemized)", ValueCents: nysDeductionUsed * 100},
		{Jurisdiction: "nys", FormCode: "IT-201", LineCode: "37", Description: "Taxable income", ValueCents: nyTaxable * 100},
		{Jurisdiction: "nys", FormCode: "IT-201", LineCode: "39", Description: "NYS tax before credits", ValueCents: nyTaxBeforeCredits * 100},
		{Jurisdiction: "nys", FormCode: "IT-201", LineCode: "30", Description: "NY 529 College Savings Program Deduction", ValueCents: nys529ContributionDollars * 100},
		{Jurisdiction: "nys", FormCode: "IT-201", LineCode: "68", Description: "College tuition credit", ValueCents: appliedTuitionCreditDollars * 100},
		{Jurisdiction: "nys", FormCode: "IT-201", LineCode: "63", Description: "Empire State Child Credit", ValueCents: nyEmpireChildCredit * 100},
		{Jurisdiction: "nys", FormCode: "IT-215", LineCode: "16", Description: "NYS Earned Income Credit", ValueCents: nyEIC * 100},
		{Jurisdiction: "nys", FormCode: "IT-216", LineCode: "14", Description: "NYS Child and Dependent Care Credit", ValueCents: nyChildCareCredit * 100},
		{Jurisdiction: "nys", FormCode: "IT-245", LineCode: "1", Description: "Volunteer Firefighter/Ambulance Credit", ValueCents: nyFirefighterCredit * 100},
		{Jurisdiction: "nys", FormCode: "IT-214", LineCode: "35", Description: "Real Property Tax Credit", ValueCents: nysIT214Credit * 100},
		{Jurisdiction: "nys", FormCode: "IT-201", LineCode: "76", Description: "NY State tax withheld", ValueCents: nyWithholdingDollars * 100},
	}

	summary.Warnings = append(summary.Warnings,
		"NYC tax is intentionally ignored.",
		"Additional non-NYC federal and NYS deductions/credits can be supplied via manual aggregate fact inputs.",
	)
	return summary
}

func calcCTC(agiDollars int64, qualifyingChildrenCount int64) int64 {
	const ctcPerChild = int64(2_200)
	const phaseOutThresholdMFJ = int64(400_000)
	const phaseOutPerThousand = int64(50)
	base := qualifyingChildrenCount * ctcPerChild
	if agiDollars <= phaseOutThresholdMFJ {
		return base
	}
	excess := agiDollars - phaseOutThresholdMFJ
	reductionUnits := (excess + 999) / 1_000
	reduction := reductionUnits * phaseOutPerThousand
	return max64(0, base-reduction)
}

func calcACTC(earnedIncomeDollars int64, qualifyingChildrenCount int64, remainingCTC int64) int64 {
	const actcPerChildCap = int64(1_700)
	const earnedIncomeThreshold = int64(2_500)
	potentialCap := qualifyingChildrenCount * actcPerChildCap
	earnedComponent := max64(0, ((earnedIncomeDollars-earnedIncomeThreshold)*15)/100)
	return min64(remainingCTC, min64(potentialCap, earnedComponent))
}

func calcEITC(earnedIncomeDollars int64, agiDollars int64, investmentIncomeDollars int64, qualifyingChildrenCount int64) (int64, string) {
	const investmentIncomeLimit = int64(11_950)
	if investmentIncomeDollars > investmentIncomeLimit {
		return 0, "EITC set to $0 because investment income exceeds TY2025 limit."
	}

	params := eitcParameters(qualifyingChildrenCount)
	phaseIn := (earnedIncomeDollars * params.phaseInRateBps) / 10_000
	prePhaseOutCredit := min64(params.maxCredit, phaseIn)
	phaseOutBaseIncome := max64(earnedIncomeDollars, agiDollars)
	if phaseOutBaseIncome <= params.phaseOutStartMFJ {
		return prePhaseOutCredit, ""
	}
	phaseOut := ((phaseOutBaseIncome - params.phaseOutStartMFJ) * params.phaseOutRateBps) / 10_000
	return max64(0, prePhaseOutCredit-phaseOut), ""
}

func eitcParameters(qualifyingChildrenCount int64) eitcParams {
	switch {
	case qualifyingChildrenCount <= 0:
		return eitcParams{
			phaseInRateBps:   765,
			maxCredit:        649,
			earnedAtMax:      8_490,
			phaseOutStartMFJ: 17_730,
			phaseOutRateBps:  765,
		}
	case qualifyingChildrenCount == 1:
		return eitcParams{
			phaseInRateBps:   3400,
			maxCredit:        4_328,
			earnedAtMax:      12_730,
			phaseOutStartMFJ: 30_470,
			phaseOutRateBps:  1598,
		}
	case qualifyingChildrenCount == 2:
		return eitcParams{
			phaseInRateBps:   4000,
			maxCredit:        7_152,
			earnedAtMax:      17_880,
			phaseOutStartMFJ: 30_470,
			phaseOutRateBps:  2106,
		}
	default:
		return eitcParams{
			phaseInRateBps:   4500,
			maxCredit:        8_046,
			earnedAtMax:      17_880,
			phaseOutStartMFJ: 30_470,
			phaseOutRateBps:  2106,
		}
	}
}

func calcNYSEmpireStateChildCredit(agiDollars int64, childrenUnder4 int64, children4To16 int64) int64 {
	const under4Credit = int64(1_000)
	const age4To16Credit = int64(330)
	const phaseOutThresholdMFJ = int64(110_000)
	const phaseOutPerThousandCents = int64(1_650)

	base := (childrenUnder4 * under4Credit) + (children4To16 * age4To16Credit)
	if agiDollars <= phaseOutThresholdMFJ {
		return base
	}

	// IT-213-I line instructions round federal AGI down to the nearest $1,000
	// before applying the per-$1,000 reduction.
	roundedAGI := (agiDollars / 1_000) * 1_000
	if roundedAGI <= phaseOutThresholdMFJ {
		return base
	}

	excess := roundedAGI - phaseOutThresholdMFJ
	units := excess / 1_000

	baseCents := base * 100
	reductionCents := units * phaseOutPerThousandCents
	creditCents := max64(0, baseCents-reductionCents)
	return roundedDollars(creditCents)
}

func sumFacts(facts []model.TaxFact, key string) (int64, bool) {
	var out int64
	var found bool
	for _, f := range facts {
		if f.FactKey == key {
			out += f.ValueCents
			found = true
		}
	}
	return out, found
}

func hasPendingDocumentReview(docs []model.TaxDocument) bool {
	for _, d := range docs {
		status := strings.ToLower(strings.TrimSpace(d.ProcessingStatus))
		if status == "" || status == "needs_review" || status == "error" {
			return true
		}
	}
	return false
}

func roundedDollars(cents int64) int64 {
	if cents >= 0 {
		return (cents + 50) / 100
	}
	return (cents - 50) / 100
}

func progressiveTax(taxableDollars int64, brackets []taxBracket) int64 {
	var tax int64
	var lower int64

	for _, b := range brackets {
		if taxableDollars <= lower {
			break
		}
		upper := b.upperDollars
		if upper < 0 {
			upper = taxableDollars
		}
		segment := min64(taxableDollars, upper) - lower
		if segment > 0 {
			tax += (segment * b.rateBps) / 10_000
		}
		lower = upper
	}
	return tax
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func calcFederalTaxWithPreferentialRates(totalTaxable int64, preferentialIncome int64, ordinaryBrackets []taxBracket) int64 {
	// TY2025 Pref Brackets for MFJ: 0% up to $98,300; 15% up to $623,050; 20% above.
	const prefZeroUpper = int64(98_300)
	const prefFifteenUpper = int64(623_050)

	// You can't have more preferential income than your total taxable income (e.g., if deductions wiped it out)
	actualPreferential := min64(totalTaxable, preferentialIncome)
	ordinaryTaxable := totalTaxable - actualPreferential

	// 1. Compute tax on the ordinary portion
	ordinaryTax := progressiveTax(ordinaryTaxable, ordinaryBrackets)

	// 2. Compute tax on the preferential portion. The brackets "stack" on top of ordinary income.
	var prefTax int64

	// How much room is left in the 0% bracket?
	zeroRoom := max64(0, prefZeroUpper-ordinaryTaxable)
	zeroTaxed := min64(actualPreferential, zeroRoom)
	remainingPrefAfterZero := actualPreferential - zeroTaxed

	if remainingPrefAfterZero > 0 {
		// How much room is left in the 15% bracket? (Stacks on top of ordinary + zeroTaxed)
		fifteenRoom := max64(0, prefFifteenUpper-(ordinaryTaxable+zeroTaxed))
		fifteenTaxed := min64(remainingPrefAfterZero, fifteenRoom)
		prefTax += (fifteenTaxed * 1500) / 10000

		remainingPrefAfterFifteen := remainingPrefAfterZero - fifteenTaxed
		if remainingPrefAfterFifteen > 0 {
			// The rest is taxed at 20%
			prefTax += (remainingPrefAfterFifteen * 2000) / 10000
		}
	}

	return ordinaryTax + prefTax
}

func calcNYTax(taxableDollars int64, agiDollars int64, brackets []taxBracket) int64 {
	baseTax := progressiveTax(taxableDollars, brackets)

	const specialThreshold = int64(107_650)
	if agiDollars <= specialThreshold || taxableDollars <= 0 {
		return baseTax
	}

	// NYS Tax Table Benefit Recapture (Simplified for common MFJ range)
	// For MFJ with AGI > 107,650, NY recaptures the benefit of the lower tax brackets.
	// This pushes the tax towards a flat rate of the highest bracket reached.

	// Identify the highest rate reached
	var topRateBps int64
	for _, b := range brackets {
		if taxableDollars > 0 {
			topRateBps = b.rateBps
		}
		if b.upperDollars < 0 || taxableDollars <= b.upperDollars {
			break
		}
	}

	// Flat tax at the top rate
	flatTax := (taxableDollars * topRateBps) / 10_000

	// The difference to be recaptured
	benefitToRecapture := flatTax - baseTax

	// Phase-in logic: Recapture occurs over a $50,000 AGI range starting at $107,650
	const phaseInRange = int64(50_000)
	excess := agiDollars - specialThreshold
	fractionBps := (excess * 10_000) / phaseInRange
	if fractionBps > 10_000 {
		fractionBps = 10_000
	}

	supplementalTax := (benefitToRecapture * fractionBps) / 10_000
	return baseTax + supplementalTax
}

func calcFederalChildCareCredit(agiDollars int64, expensesDollars int64, qualifyingPersons int64) int64 {
	if qualifyingPersons <= 0 || expensesDollars <= 0 {
		return 0
	}
	limit := int64(3000)
	if qualifyingPersons >= 2 {
		limit = 6000
	}
	eligibleExpenses := min64(expensesDollars, limit)

	// Rate ranges from 35% down to 20% based on AGI
	// 35% if AGI <= 15,000. Drops by 1% for every 2,000 until 20%
	var rateBps int64
	if agiDollars <= 15_000 {
		rateBps = 3500
	} else {
		over := agiDollars - 15_000
		steps := (over + 1999) / 2000
		rateBps = max64(2000, 3500-(steps*100))
	}

	return (eligibleExpenses * rateBps) / 10000
}

func calcNYSChildCareCredit(nyAGIDollars int64, federalCredit int64) int64 {
	if federalCredit <= 0 {
		return 0
	}

	// IT-216 Multiplier Table
	// <= 25k: 110%
	// 40k-50k: 100%
	// > 65k: 20%
	var multiplierBps int64
	switch {
	case nyAGIDollars <= 25_000:
		multiplierBps = 11000
	case nyAGIDollars <= 40_000:
		// Linear interpolation between 25k (110%) and 40k (100%)
		// 110 - (AGI - 25000) * 10 / 15000
		diff := nyAGIDollars - 25_000
		reduction := (diff * 1000) / 15_000
		multiplierBps = 11000 - reduction
	case nyAGIDollars <= 50_000:
		multiplierBps = 10000
	case nyAGIDollars <= 65_000:
		// Linear interpolation between 50k (100%) and 65k (20%)
		// 100 - (AGI - 50000) * 80 / 15000
		diff := nyAGIDollars - 50_000
		reduction := (diff * 8000) / 15_000
		multiplierBps = 10000 - reduction
	default:
		multiplierBps = 2000
	}

	return (federalCredit * multiplierBps) / 10000
}
