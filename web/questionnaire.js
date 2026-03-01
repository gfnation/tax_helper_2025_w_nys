const questions = [
    // SECTION: Dependents
    {
        id: "dependents_intro",
        text: "Did you have any qualifying children or dependents in 2025?",
        type: "bool",
        fact: null
    },
    {
        id: "irs_child_count",
        condition: "dependents_intro",
        text: "How many qualifying children under age 17 lived with you for more than half the year?",
        type: "number",
        fact: "irs_qualifying_children_under17_count"
    },
    {
        id: "ny_child_under4",
        condition: "dependents_intro",
        text: "How many of those children were under age 4 on Dec 31, 2025?",
        type: "number",
        fact: "nys_children_under4_count"
    },
    {
        id: "irs_other_dependents",
        condition: "dependents_intro",
        text: "How many other dependents (older children, elderly parents, or disabled relatives) lived with you?",
        type: "number",
        fact: "irs_other_dependents_count"
    },
    {
        id: "care_expenses",
        condition: "dependents_intro",
        text: "Did you pay for child or dependent care so you could work or look for work?",
        type: "bool",
        fact: null
    },
    {
        id: "fed_child_care_expenses",
        condition: "care_expenses",
        text: "Total amount paid for child/dependent care in 2025?",
        type: "money",
        fact: "federal_child_care_expenses"
    },
    {
        id: "qualifying_care_persons_count",
        condition: "care_expenses",
        text: "Number of qualifying persons the care was provided for?",
        type: "number",
        fact: "qualifying_care_persons_count"
    },

    // SECTION: Itemized Deductions (Schedule A)
    {
        id: "deductions_intro",
        text: "Did you have significant out-of-pocket expenses (Medical, Charity, Taxes) you'd like to itemize?",
        type: "bool",
        fact: null
    },
    {
        id: "schedule_a_medical",
        condition: "deductions_intro",
        text: "Total un-reimbursed medical and dental expenses (Doctors, prescriptions, dental, etc.)?",
        type: "money",
        fact: "schedule_a_medical"
    },
    {
        id: "schedule_a_charitable_cash",
        condition: "deductions_intro",
        text: "Total CASH charitable contributions to qualified organizations?",
        type: "money",
        fact: "schedule_a_charitable_cash"
    },
    {
        id: "schedule_a_charitable_noncash",
        condition: "deductions_intro",
        text: "Total NON-CASH contributions (Goodwill, donated goods, etc.)?",
        type: "money",
        fact: "schedule_a_charitable_noncash"
    },
    {
        id: "schedule_a_salt_manual",
        condition: "deductions_intro",
        text: "Any other state/local taxes NOT on your forms (e.g., car registration, taxes paid to other states)?",
        type: "money",
        fact: "schedule_a_salt_manual"
    },
    {
        id: "schedule_a_casualty",
        condition: "deductions_intro",
        text: "Did you suffer any losses from a federally declared disaster area?",
        type: "money",
        fact: "schedule_a_casualty_loss"
    },

    // SECTION: Adjustments to Income (Schedule 1)
    {
        id: "adjustments_intro",
        text: "Did you have any common adjustments like student loans or IRA contributions?",
        type: "bool",
        fact: null
    },
    {
        id: "fed_student_loan_interest",
        condition: "adjustments_intro",
        text: "Interest paid on qualified student loans in 2025?",
        type: "money",
        fact: "fed_student_loan_interest"
    },
    {
        id: "fed_ira_contribution",
        condition: "adjustments_intro",
        text: "Total traditional IRA contributions for 2025?",
        type: "money",
        fact: "fed_ira_contribution"
    },
    {
        id: "fed_educator_expenses",
        condition: "adjustments_intro",
        text: "Are you a teacher? Total educator expenses for classroom supplies (up to $300)?",
        type: "money",
        fact: "fed_educator_expenses"
    },
    {
        id: "fed_hsa_contribution_manual",
        condition: "adjustments_intro",
        text: "Total HSA contributions made OUTSIDE of your employer's payroll?",
        type: "money",
        fact: "fed_hsa_contribution_manual"
    },
    {
        id: "fed_senior_bonus",
        text: "Are you or your spouse age 65 or older?",
        type: "bool",
        fact: "fed_senior_65_mfj_count" // Using a count fact: 0, 1, or 2
    },

    // SECTION: 2025 OBBB Act Specials
    {
        id: "obbb_intro",
        text: "Do you have items qualifying for the new 2025 'One Big Beautiful Bill' benefits?",
        type: "bool",
        fact: null
    },
    {
        id: "fed_tip_income",
        condition: "obbb_intro",
        text: "Did you earn any tip income? Enter total tips (up to $25k is now deductible)?",
        type: "money",
        fact: "fed_tip_income_deduction"
    },
    {
        id: "fed_overtime_pay",
        condition: "obbb_intro",
        text: "Did you earn overtime pay? Enter total overtime (up to 25k for MFJ is deductible)?",
        type: "money",
        fact: "fed_overtime_deduction"
    },
    {
        id: "fed_car_loan_interest",
        condition: "obbb_intro",
        text: "Interest paid on an auto loan for a NEW U.S.-assembled vehicle in 2025?",
        type: "money",
        fact: "fed_car_loan_interest"
    },

    // SECTION: NYS Specifics
    {
        id: "nys_extras",
        text: "Finally, let's check for New York State specific credits and deductions.",
        type: "bool",
        fact: null
    },
    {
        id: "nys_529_contribution",
        condition: "nys_extras",
        text: "Total contributions to New York's 529 College Savings Program in 2025?",
        type: "money",
        fact: "nys_529_contribution"
    },
    {
        id: "nys_volunteer_firefighter",
        condition: "nys_extras",
        text: "Were you a volunteer firefighter or ambulance worker for all of 2025?",
        type: "bool",
        fact: "nys_volunteer_firefighter_credit_claim"
    },
    {
        id: "nys_tuition_credit",
        condition: "nys_extras",
        text: "If you paid college tuition, do you want to claim the NY Tuition Credit (max $400)?",
        type: "bool",
        fact: "nys_college_tuition_credit_claim"
    },
    {
        id: "nys_rent_paid",
        condition: "nys_extras",
        text: "If you are a renter with low-to-moderate income, enter total rent paid for the IT-214 credit.",
        type: "money",
        fact: "nys_rent_paid_it214"
    },
    {
        id: "nys_job_expenses",
        condition: "nys_extras",
        text: "NYS allows deductions for job-related expenses (uniforms, union dues) not allowed federally. Total?",
        type: "money",
        fact: "nys_job_expenses"
    }
];

let currentStep = 0;
let answers = {};

function startInterview() {
    currentStep = 0;
    answers = {};
    document.getElementById("questionnaire-modal").showModal();
    renderQuestion();
}

function renderQuestion() {
    const content = document.getElementById("q-content");
    const progress = document.getElementById("q-progress");
    const nextBtn = document.getElementById("q-next-btn");

    // Check if we finished
    if (currentStep >= questions.length) {
        finishInterview();
        return;
    }

    const q = questions[currentStep];

    // Skip if condition not met
    if (q.condition && !answers[q.condition]) {
        currentStep++;
        renderQuestion();
        return;
    }

    progress.textContent = `${currentStep + 1} / ${questions.length}`;
    content.innerHTML = `<p style="font-size: 1.15rem; margin-bottom: 24px; color: #333; line-height: 1.5;">${q.text}</p>`;

    if (q.type === "bool") {
        content.innerHTML += `
      <div style="display: flex; gap: 12px;">
        <button class="primary" style="flex: 1;" onclick="setAnswer(true)">Yes</button>
        <button class="ghost" style="flex: 1;" onclick="setAnswer(false)">No</button>
      </div>
    `;
        nextBtn.style.display = "none";
    } else {
        const val = answers[q.id] || "";
        const placeholder = q.type === "money" ? "0.00" : "";
        content.innerHTML += `
      <div style="margin-bottom: 10px;">
        <input type="${q.type === 'number' ? 'number' : 'text'}" 
               id="q-input" 
               value="${q.type === 'money' && val ? (val / 100).toFixed(2) : val}" 
               placeholder="${placeholder}"
               autoFocus
               style="width: 100%; padding: 14px; font-size: 1.1rem; border: 1.5px solid #e0e0e0; border-radius: 10px; box-sizing: border-box;">
        ${q.type === 'money' ? '<span style="position: absolute; left: 15px; margin-top: 14px; color: #888;">$</span>' : ''}
      </div>
    `;
        // Adjust alignment if money
        if (q.type === 'money') {
            const input = document.getElementById("q-input");
            input.style.paddingLeft = "30px";
        }

        nextBtn.style.display = "block";
        nextBtn.onclick = () => {
            const input = document.getElementById("q-input");
            let val = input.value;
            if (q.type === "money") val = Math.round(Number(val) * 100);
            else if (q.type === "number") val = Number(val);
            setAnswer(val);
        };
    }

    document.getElementById("q-prev-btn").onclick = () => {
        if (currentStep > 0) {
            currentStep--;
            // Handle skipping logic in reverse too
            const prevQ = questions[currentStep];
            if (prevQ.condition && !answers[prevQ.condition]) {
                // Keep going back
                document.getElementById("q-prev-btn").click();
                return;
            }
            renderQuestion();
        }
    };
}

async function setAnswer(val) {
    const q = questions[currentStep];
    answers[q.id] = val;

    // If it's a fact, save it to the backend immediately
    if (q.fact && val !== null && val !== "" && val !== 0 && val !== false) {
        let finalVal = val;
        if (val === true) finalVal = 1;

        await fetch("/facts", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify([{
                household_id: state.householdId,
                tax_year: state.taxYear,
                fact_key: q.fact,
                value_cents: finalVal,
                source_doc_id: "interview"
            }])
        });
    }

    currentStep++;
    renderQuestion();
}

async function finishInterview() {
    document.getElementById("questionnaire-modal").close();
    notifyUser("Success", "Interview complete! Your tax return has been updated.");
    await refreshAll();
}

window.startInterview = startInterview;
window.setAnswer = setAnswer;
