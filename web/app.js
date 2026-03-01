const state = {
  householdId: localStorage.getItem("household_id") || "",
  taxYear: Number(localStorage.getItem("tax_year") || "2025"),
  sections: [],
  publicUrl: "",
  pollTimer: null,
};

const householdIdEl = document.getElementById("household-id");
const blockersEl = document.getElementById("blockers");
const cardsEl = document.getElementById("summary-cards");
const docsTbody = document.querySelector("#docs-table tbody");
const breakdownTitle = document.getElementById("breakdown-title");
const breakdownTbody = document.querySelector("#breakdown-table tbody");
const auditTbody = document.querySelector("#audit-table tbody");
const explainBox = document.getElementById("explain-box");

setHouseholdLabel();
wireEvents();
if (state.householdId) {
  refreshAll();
}

function wireEvents() {
  document.getElementById("household-form").addEventListener("submit", createHousehold);
  document.getElementById("resume-form").addEventListener("submit", resumeHousehold);
  document.getElementById("manual-fact-form").addEventListener("submit", addManualFact);
  document.getElementById("refresh-btn").addEventListener("click", refreshAll);
  document.getElementById("close-qr-btn").addEventListener("click", () => document.getElementById("qr-modal").close());
  document.getElementById("cancel-review-btn").addEventListener("click", () => document.getElementById("review-modal").close());
  document.getElementById("save-review-btn").addEventListener("click", saveDocumentReview);
  const interviewBtn = document.getElementById("start-interview-btn");
  if (interviewBtn) {
    interviewBtn.addEventListener("click", () => {
      if (window.startInterview) window.startInterview();
      else alert("Interview module not loaded yet.");
    });
  }

  // Delegate desktop uploads
  document.getElementById("key-docs-list").addEventListener("change", (e) => {
    if (e.target.classList.contains("hidden-file")) {
      handleDesktopUpload(e.target);
    }
  });

  // Delegate mobile triggers
  document.getElementById("key-docs-list").addEventListener("click", (e) => {
    const btn = e.target.closest(".mobile-trigger");
    if (btn) {
      showMobileQR(btn.dataset.type);
    }
  });
}

async function createHousehold(e) {
  e.preventDefault();
  const taxYear = Number(document.getElementById("tax-year").value);
  const filingStatus = document.getElementById("filing-status").value;
  const nyResident = document.getElementById("ny-resident").checked;
  const nycResident = document.getElementById("nyc-resident").checked;

  const resp = await fetch("/households", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      tax_year: taxYear,
      filing_status: filingStatus,
      ny_resident_full_year: nyResident,
      nyc_resident: nycResident,
    }),
  });
  const data = await resp.json();
  if (!resp.ok) {
    alert(data.error || "Failed to create household");
    return;
  }

  state.householdId = data.id;
  state.taxYear = data.tax_year;
  localStorage.setItem("household_id", state.householdId);
  localStorage.setItem("tax_year", String(state.taxYear));
  setHouseholdLabel();
  await refreshAll();
}

async function resumeHousehold(e) {
  e.preventDefault();
  const id = document.getElementById("resume-household-id").value.trim();
  if (!id) return;

  const resp = await fetch(`/households/${encodeURIComponent(id)}`);
  if (!resp.ok) {
    if (resp.status === 404) {
      alert("Household not found. Please check the ID.");
    } else {
      alert("Failed to resume household.");
    }
    return;
  }

  const data = await resp.json();
  state.householdId = data.id;
  state.taxYear = data.tax_year;
  localStorage.setItem("household_id", state.householdId);
  localStorage.setItem("tax_year", String(state.taxYear));
  setHouseholdLabel();
  await refreshAll();

  // Update form inputs to match the resumed household
  document.getElementById("tax-year").value = data.tax_year;
  document.getElementById("filing-status").value = data.filing_status;
  document.getElementById("ny-resident").checked = data.ny_resident_full_year;
  document.getElementById("nyc-resident").checked = data.nyc_resident;
}

async function handleDesktopUpload(input) {
  if (!state.householdId) {
    alert("Create household first.");
    return;
  }
  if (!input.files || input.files.length === 0) return;

  const type = input.dataset.type;
  const form = new FormData();
  form.append("household_id", state.householdId);
  form.append("tax_year", String(state.taxYear));
  if (type) form.append("type_hint", type);

  for (const file of input.files) {
    // Append type hint to filename if possible or handle on backend
    // For now, let's just send the file. The ingestion engine often detects type.
    form.append("files", file);
  }

  const resp = await fetch("/ingest", { method: "POST", body: form });
  const data = await resp.json();
  if (!resp.ok) {
    alert(data.error || "Ingest failed");
  }
  input.value = "";
  await refreshAll();
}

async function addManualFact(e) {
  e.preventDefault();
  if (!state.householdId) {
    alert("Create household first.");
    return;
  }
  const key = document.getElementById("manual-fact-key").value;
  const value = Number(document.getElementById("manual-fact-value").value);
  if (!Number.isFinite(value)) {
    alert("Enter a valid amount.");
    return;
  }

  const resp = await fetch("/facts/manual", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      household_id: state.householdId,
      tax_year: state.taxYear,
      source_doc_id: "",
      facts: [{ fact_key: key, value_cents: Math.round(value * 100) }],
    }),
  });
  const data = await resp.json();
  if (!resp.ok) {
    alert(data.error || "Failed to add manual input");
    return;
  }
  await refreshAll();
}

async function refreshAll() {
  if (!state.householdId) return;
  if (!state.publicUrl) await loadConfig();
  await Promise.all([loadDocuments(), loadSummary(), loadSections(), loadAudit()]);

  if (!state.pollTimer) {
    state.pollTimer = setInterval(() => {
      // Only refresh documents and summary automatically
      loadDocuments();
      loadSummary();
    }, 5000);
  }
}

async function loadConfig() {
  const resp = await fetch("/config");
  const data = await resp.json();
  state.publicUrl = data.public_url || window.location.origin;
}

function showMobileQR(type) {
  if (!state.householdId) {
    alert("Create a household first.");
    return;
  }
  const modal = document.getElementById("qr-modal");
  const qrDiv = document.getElementById("qrcode");
  const qrTitle = document.getElementById("qr-title");

  qrDiv.innerHTML = "";
  qrTitle.textContent = `Capture ${type.toUpperCase()}`;

  const url = `${state.publicUrl}/mobile/index.html?hh=${encodeURIComponent(state.householdId)}&year=${state.taxYear}&type=${type}`;
  new QRCode(qrDiv, {
    text: url,
    width: 256,
    height: 256
  });

  modal.showModal();
}

async function loadDocuments() {
  const url = `/documents?household_id=${encodeURIComponent(state.householdId)}&tax_year=${state.taxYear}`;
  const resp = await fetch(url);
  const data = await resp.json();
  if (!resp.ok) {
    docsTbody.innerHTML = `<tr><td colspan="5">Failed to load documents</td></tr>`;
    return;
  }

  docsTbody.innerHTML = "";
  if (!data.documents.length) {
    docsTbody.innerHTML = `<tr><td colspan="5">No documents uploaded yet.</td></tr>`;
    return;
  }
  for (const d of data.documents) {
    const tr = document.createElement("tr");
    const actions = `
      <button class="small" data-review-doc-id="${escapeHtml(d.id)}">${d.processing_status === "done" ? "Edit" : "Review"}</button>
      <button class="small secondary" data-reprocess-doc-id="${escapeHtml(d.id)}">Retry Import</button>
      <button class="small danger" data-delete-doc-id="${escapeHtml(d.id)}">Delete</button>
    `;
    tr.innerHTML = `
      <td>${escapeHtml(d.description || d.id)}</td>
      <td>${escapeHtml(d.doc_type)}</td>
      <td>${statusChip(d.processing_status)}</td>
      <td>${Math.round((d.confidence || 0) * 100)}%</td>
      <td>${actions}</td>
    `;
    docsTbody.appendChild(tr);
  }

  docsTbody.querySelectorAll("button[data-review-doc-id]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const docID = btn.getAttribute("data-review-doc-id");
      const doc = data.documents.find(d => d.id === docID);
      if (doc) openReviewModal(doc);
    });
  });

  docsTbody.querySelectorAll("button[data-reprocess-doc-id]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const docID = btn.getAttribute("data-reprocess-doc-id");
      btn.disabled = true;
      btn.textContent = "Retrying...";
      await reprocessDocument(docID);
      btn.disabled = false;
      btn.textContent = "Retry Import";
    });
  });

  docsTbody.querySelectorAll("button[data-delete-doc-id]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const docID = btn.getAttribute("data-delete-doc-id");
      if (confirm("Are you sure you want to delete this document and all its associated facts?")) {
        await deleteDocument(docID);
      }
    });
  });
}

async function deleteDocument(id) {
  const resp = await fetch(`/documents/${id}`, { method: "DELETE" });
  if (resp.ok) {
    await refreshAll();
  } else {
    const data = await resp.json();
    alert(data.error || "Failed to delete document");
  }
}

async function reprocessDocument(id) {
  console.log("reprocessDocument: starting fetch for", id);
  const controller = new AbortController();
  const timeoutId = setTimeout(() => controller.abort(), 30000); // 30s timeout

  try {
    const resp = await fetch(`/documents/${id}/reprocess`, {
      method: "POST",
      signal: controller.signal
    });
    clearTimeout(timeoutId);
    console.log("reprocessDocument: response status", resp.status);
    if (resp.ok) {
      await refreshAll();
    } else {
      const data = await resp.json();
      alert(data.error || "Failed to reprocess document");
    }
  } catch (err) {
    clearTimeout(timeoutId);
    console.error("reprocessDocument error:", err);
    if (err.name === 'AbortError') {
      alert("Reprocessing timed out after 30 seconds. The server might still be working on it.");
    } else {
      alert("Failed to reprocess: " + err.message);
    }
  }
}

function openReviewModal(doc) {
  const modal = document.getElementById("review-modal");
  const fieldsDiv = document.getElementById("review-fields");
  const title = document.getElementById("review-title");

  const imgPreview = document.getElementById("review-preview-img");
  const pdfPreview = document.getElementById("review-preview-pdf");
  const placeholder = document.getElementById("review-preview-placeholder");

  title.textContent = `Review ${doc.doc_type.toUpperCase()}`;
  fieldsDiv.innerHTML = "";
  modal.dataset.docId = doc.id;

  console.log("openReviewModal: doc", JSON.parse(JSON.stringify(doc)));
  const rawExtracted = doc.extracted_fields || {};

  // Reset previews
  imgPreview.style.display = "none";
  pdfPreview.style.display = "none";
  placeholder.style.display = "block";
  placeholder.textContent = "Loading preview...";

  // Timeout safety
  const previewTimeout = setTimeout(() => {
    if (placeholder.textContent === "Loading preview...") {
      placeholder.textContent = "Preview taking too long. Check network or refresh.";
    }
  }, 10000);

  // Load preview
  const fileUrl = `/documents/${doc.id}/file`;
  const isPDF = doc.storage_path && doc.storage_path.toLowerCase().endsWith(".pdf");

  console.log("Loading preview for doc:", doc.id, "isPDF:", isPDF, "path:", doc.storage_path);

  if (isPDF) {
    pdfPreview.src = fileUrl;
    // Iframes don't always fire onload for PDFs consistently, but let's try
    pdfPreview.onload = () => {
      clearTimeout(previewTimeout);
      console.log("PDF loaded");
      pdfPreview.style.display = "block";
      placeholder.style.display = "none";
    };
    // Show anyway since it's an iframe
    setTimeout(() => {
      pdfPreview.style.display = "block";
      placeholder.style.display = "none";
      clearTimeout(previewTimeout);
    }, 1500);
  } else {
    // Set listeners BEFORE src to avoid race conditions with cache
    imgPreview.onload = () => {
      clearTimeout(previewTimeout);
      console.log("Image loaded successfully");
      imgPreview.style.display = "block";
      placeholder.style.display = "none";
    };
    imgPreview.onerror = (e) => {
      clearTimeout(previewTimeout);
      console.error("Image failed to load:", fileUrl);
      placeholder.textContent = "Preview not available (Error)";
      placeholder.style.display = "block";
      imgPreview.style.display = "none";
    };
    imgPreview.src = fileUrl;
  }

  // Define fields based on doc_type
  let fieldsToCheck = [];
  if (doc.doc_type === "w2") {
    fieldsToCheck = [
      { key: "w2_federal_wages", label: "Box 1: Wages, tips, other compensation", type: "money" },
      { key: "w2_federal_withholding", label: "Box 2: Federal income tax withheld", type: "money" },
      { key: "w2_ss_wages", label: "Box 3: Social security wages", type: "money" },
      { key: "w2_ss_tax", label: "Box 4: Social security tax withheld", type: "money" },
      { key: "w2_medicare_wages", label: "Box 5: Medicare wages and tips", type: "money" },
      { key: "w2_medicare_tax", label: "Box 6: Medicare tax withheld", type: "money" },
      { key: "w2_ss_tips", label: "Box 7: Social security tips", type: "money" },
      { key: "w2_allocated_tips", label: "Box 8: Allocated tips", type: "money" },
      { key: "w2_dependent_care", label: "Box 10: Dependent care benefits", type: "money" },
      { key: "w2_nonqualified_plans", label: "Box 11: Nonqualified plans", type: "money" },
      { key: "w2_box12a_code", label: "Box 12a: Code", type: "text" },
      { key: "w2_box12a_val", label: "Box 12a: Amount", type: "money" },
      { key: "w2_box12b_code", label: "Box 12b: Code", type: "text" },
      { key: "w2_box12b_val", label: "Box 12b: Amount", type: "money" },
      { key: "w2_box12c_code", label: "Box 12c: Code", type: "text" },
      { key: "w2_box12c_val", label: "Box 12c: Amount", type: "money" },
      { key: "w2_box12d_code", label: "Box 12d: Code", type: "text" },
      { key: "w2_box12d_val", label: "Box 12d: Amount", type: "money" },
      { key: "w2_statutory_employee", label: "Box 13: Statutory employee", type: "bool" },
      { key: "w2_retirement_plan", label: "Box 13: Retirement plan", type: "bool" },
      { key: "w2_third_party_sick_pay", label: "Box 13: Third-party sick pay", type: "bool" },
      { key: "w2_box14a_code", label: "Box 14 (1): Code", type: "text", list: "w2-box14-codes" },
      { key: "w2_box14a_val", label: "Box 14 (1): Amount", type: "money" },
      { key: "w2_box14b_code", label: "Box 14 (2): Code", type: "text", list: "w2-box14-codes" },
      { key: "w2_box14b_val", label: "Box 14 (2): Amount", type: "money" },
      { key: "w2_box14c_code", label: "Box 14 (3): Code", type: "text", list: "w2-box14-codes" },
      { key: "w2_box14c_val", label: "Box 14 (3): Amount", type: "money" },
      { key: "w2_nys_wages", label: "Box 16: State wages, tips, etc. (NY)", type: "money" },
      { key: "w2_nys_withholding", label: "Box 17: State income tax (NY)", type: "money" },
      { key: "w2_local_wages", label: "Box 18: Local wages, tips, etc.", type: "money" },
      { key: "w2_local_withholding", label: "Box 19: Local income tax", type: "money" },
      { key: "w2_locality_name", label: "Box 20: Locality name", type: "text" },
    ];
  } else if (doc.doc_type === "1099_b") {
    fieldsToCheck = [
      { key: "b_1a_description", label: "1a: Description of property", type: "text" },
      { key: "b_1b_date_acquired", label: "1b: Date acquired", type: "text" },
      { key: "b_1c_date_sold", label: "1c: Date sold or disposed", type: "text" },
      { key: "b_1d_proceeds", label: "1d: Proceeds", type: "money" },
      { key: "b_1e_cost_basis", label: "1e: Cost or other basis", type: "money" },
      { key: "b_1f_accrued_market_discount", label: "1f: Accrued market discount", type: "money" },
      { key: "b_1g_wash_sale_loss_denied", label: "1g: Wash sale loss disallowed", type: "money" },
      { key: "b_2_type", label: "2: Type (Short-term / Long-term)", type: "text" },
      { key: "federal_short_term_capital_gain_loss", label: "Calculated ST Profit/Loss", type: "money" },
      { key: "federal_long_term_capital_gain_loss", label: "Calculated LT Profit/Loss", type: "money" },
      { key: "b_4_federal_withholding", label: "4: Federal income tax withheld", type: "money" },
      { key: "b_5_noncovered_security", label: "5: Noncovered security", type: "bool" },
      { key: "b_6_gross_proceeds", label: "6: Gross proceeds", type: "bool" },
      { key: "b_7_loss_not_allowed", label: "7: Loss not allowed (1d amount)", type: "bool" },
      { key: "b_11_aggregate_profit_loss", label: "11: Aggregate profit or (loss)", type: "money" },
      { key: "b_16_state_withholding", label: "16: State income tax withheld (NY)", type: "money" },
    ];
  } else if (doc.doc_type === "1099_int") {
    fieldsToCheck = [
      { key: "federal_taxable_interest", label: "1: Interest income", type: "money" },
      { key: "int_2_early_withdrawal_penalty", label: "2: Early withdrawal penalty", type: "money" },
      { key: "int_3_interest_us_savings_bonds", label: "3: Interest on U.S. Savings Bonds", type: "money" },
      { key: "int_4_federal_withholding", label: "4: Federal income tax withheld", type: "money" },
      { key: "int_8_tax_exempt_interest", label: "8: Tax-exempt interest", type: "money" },
    ];
  } else if (doc.doc_type === "1099_div") {
    fieldsToCheck = [
      { key: "federal_ordinary_dividends", label: "1a: Total ordinary dividends", type: "money" },
      { key: "federal_qualified_dividends", label: "1b: Qualified dividends", type: "money" },
      { key: "federal_capital_gain_distributions", label: "2a: Total capital gain distr.", type: "money" },
      { key: "div_3_nontaxable_distributions", label: "3: Nontaxable distributions", type: "money" },
      { key: "div_4_federal_withholding", label: "4: Federal income tax withheld", type: "money" },
      { key: "div_7_foreign_tax_paid", label: "7: Foreign tax paid", type: "money" },
    ];
  } else if (doc.doc_type === "1098") {
    fieldsToCheck = [
      { key: "schedule_a_mortgage_interest", label: "1: Mortgage interest received", type: "money" },
      { key: "b_2_outstanding_mortgage_principal", label: "2: Outstanding mortgage principal", type: "money" },
      { key: "b_3_mortgage_origination_date", label: "3: Mortgage origination date", type: "text" },
      { key: "schedule_a_salt", label: "10: Real estate taxes (SALT)", type: "money" },
    ];
  } else if (doc.doc_type === "1098_t") {
    fieldsToCheck = [
      { key: "nys_college_tuition_paid", label: "1: Payments received for tuition", type: "money" },
      { key: "t_5_scholarships_grants", label: "5: Scholarships or grants", type: "money" },
      { key: "t_8_half_time_student", label: "8: At least half-time student", type: "bool" },
      { key: "t_9_graduate_student", label: "9: Graduate student", type: "bool" },
    ];
  } else if (doc.doc_type === "1095_c") {
    fieldsToCheck = [
      { key: "health_offer_code", label: "Box 14: Offer of Coverage (e.g. 1A, 1E)", type: "text" },
      { key: "health_premium_lowest_cost_self", label: "Box 15: Employee Required Contribution", type: "money" },
      { key: "health_safe_harbor_code", label: "Box 16: Section 4980H Safe Harbor", type: "text" },
    ];
  }

  console.log("openReviewModal: fieldsToCheck before fallback", fieldsToCheck);

  if (fieldsToCheck.length === 0 && Object.keys(rawExtracted).length > 0) {
    console.log("openReviewModal: using raw fields fallback");
    Object.keys(rawExtracted).forEach(key => {
      fieldsToCheck.push({ key: key, label: `Raw: ${key}`, type: "text" });
    });
  }

  fieldsToCheck.forEach(f => {
    const rawVal = rawExtracted[f.key];
    const label = document.createElement("label");
    label.style.display = "block";
    label.style.marginBottom = "12px";

    if (f.type === "bool") {
      const checked = rawVal === true || rawVal === "true";
      label.innerHTML = `<input type="checkbox" ${checked ? "checked" : ""} data-field-key="${f.key}" data-field-type="bool"> ${f.label}`;
    } else if (f.type === "money") {
      const val = (Number(rawVal) || 0) / 100;
      label.innerHTML = `<span class="small subtle">${f.label}</span><br><input type="number" step="0.01" value="${val.toFixed(2)}" data-field-key="${f.key}" data-field-type="money" style="width:100%;">`;
    } else {
      const val = rawVal || "";
      const listAttr = f.list ? `list="${f.list}"` : "";
      label.innerHTML = `<span class="small subtle">${f.label}</span><br><input type="text" value="${escapeHtml(val)}" data-field-key="${f.key}" data-field-type="text" ${listAttr} style="width:100%;">`;
    }
    fieldsDiv.appendChild(label);
  });

  if (fieldsToCheck.length === 0) {
    fieldsDiv.innerHTML = `<p class="subtle italic">No predefined fields for this document type.</p>`;
  }

  modal.showModal();
}

async function saveDocumentReview() {
  const modal = document.getElementById("review-modal");
  const docID = modal.dataset.docId;
  const fields = {};
  const inputs = modal.querySelectorAll("input[data-field-key]");
  inputs.forEach(input => {
    const key = input.dataset.fieldKey;
    const type = input.dataset.fieldType;
    if (type === "bool") {
      fields[key] = input.checked;
    } else if (type === "money") {
      fields[key] = Math.round(Number(input.value) * 100);
    } else {
      fields[key] = input.value;
    }
  });

  const resp = await fetch(`/documents/${encodeURIComponent(docID)}`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ fields }),
  });

  if (resp.ok) {
    modal.close();
    await refreshAll();
  } else {
    const data = await resp.json();
    alert(data.error || "Failed to save review");
  }
}

async function loadSummary() {
  const url = `/returns/summary?household_id=${encodeURIComponent(state.householdId)}&tax_year=${state.taxYear}`;
  const resp = await fetch(url);
  const data = await resp.json();
  if (!resp.ok) {
    blockersEl.classList.remove("hidden");
    blockersEl.textContent = data.error || "Failed to load summary";
    return;
  }

  const blocks = data.blockers || [];
  if (blocks.length) {
    blockersEl.classList.remove("hidden");
    blockersEl.innerHTML = `<strong>Filing blocked:</strong><br>${blocks.map(escapeHtml).join("<br>")}`;
  } else {
    blockersEl.classList.add("hidden");
    blockersEl.textContent = "";
  }
  renderRefundSummary(data);
}

function renderRefundSummary(data) {
  const refundEl = document.getElementById("refund-summary");
  refundEl.innerHTML = "";

  const fedResult = data.federal_refund_cents > 0
    ? { label: "Federal Refund", val: data.federal_refund_cents, cls: "ok" }
    : { label: "Federal Balance Due", val: Math.abs(data.federal_refund_cents), cls: "err" };

  const nysResult = data.nys_refund_cents > 0
    ? { label: "NYS Refund", val: data.nys_refund_cents, cls: "ok" }
    : { label: "NYS Balance Due", val: Math.abs(data.nys_refund_cents), cls: "err" };

  [fedResult, nysResult].forEach(res => {
    const card = document.createElement("article");
    card.className = "card highlight";
    card.innerHTML = `
      <h3>${res.label}</h3>
      <div class="money">${formatMoney(res.val)}</div>
      <span class="chip ${res.cls}">${res.cls === "ok" ? "REFUND" : "DUE"}</span>
    `;
    refundEl.appendChild(card);
  });
}

async function loadSections() {
  const url = `/sections?household_id=${encodeURIComponent(state.householdId)}&tax_year=${state.taxYear}`;
  const resp = await fetch(url);
  const data = await resp.json();
  if (!resp.ok) {
    cardsEl.innerHTML = `<div class="notice">Failed to load sections</div>`;
    return;
  }
  state.sections = data.sections || [];
  renderCards();
}

function renderCards() {
  cardsEl.innerHTML = "";
  if (!state.sections.length) {
    cardsEl.innerHTML = `<p class="subtle">No section data yet.</p>`;
    return;
  }
  state.sections.forEach((section) => {
    const card = document.createElement("article");
    card.className = "card";
    const sectionExplain = (section.annotations || []).join("\n");
    const sectionMappings = (section.form_mappings || []).join("\n");
    card.innerHTML = `
      <h3>${escapeHtml(section.title)}</h3>
      <div class="money">${formatMoney(section.total_cents)}</div>
      <span class="chip ${statusClass(section.status)}">${escapeHtml(section.status)}</span>
      <div>
        <button class="tiny ghost" data-section-explain="${escapeHtml(sectionExplain)}" data-section-map="${escapeHtml(sectionMappings)}">Explain</button>
      </div>
    `;
    card.addEventListener("click", () => renderBreakdown(section));
    card.querySelector("button[data-section-explain]").addEventListener("click", (e) => {
      e.stopPropagation();
      showExplanation(
        `Section: ${section.title}`,
        sectionExplain || "No section explanation available.",
        sectionMappings || "No form mapping available."
      );
    });
    cardsEl.appendChild(card);
  });
}

function renderBreakdown(section) {
  breakdownTitle.textContent = `${section.title} (${section.status})`;
  breakdownTbody.innerHTML = "";
  if (!section.items.length) {
    breakdownTbody.innerHTML = `<tr><td colspan="7">No items for this section.</td></tr>`;
    return;
  }
  section.items.forEach((item) => {
    const tr = document.createElement("tr");
    const inputValue = item.value_type === "count"
      ? String(Number(item.value_cents || 0))
      : (Number(item.value_cents || 0) / 100).toFixed(2);
    const editControl = item.fact_id
      ? `<div><input class="mini-input" type="number" step="${item.value_type === "count" ? "1" : "0.01"}" value="${inputValue}" data-fact-id="${escapeHtml(item.fact_id)}" data-value-type="${escapeHtml(item.value_type)}" />
         <button class="tiny" data-save-fact-id="${escapeHtml(item.fact_id)}">Save</button></div>`
      : `<span class="subtle small">Not editable</span>`;
    const formMappings = (item.form_mappings || []).join("\n");
    const explainButton = `<button class="tiny ghost" data-explain="${escapeHtml(item.explanation || "No explanation available.")}" data-map="${escapeHtml(formMappings)}">Explain</button>`;
    const sourceLink = item.storage_path
      ? `<div class="row-between" style="gap:4px;">
           <a href="/documents/${encodeURIComponent(item.source_doc_id)}/file" target="_blank" class="tiny button ghost" style="text-decoration:none;">📄 View</a>
           <button class="tiny ghost" data-review-doc-id="${escapeHtml(item.source_doc_id)}">✏️ Review Form</button>
         </div>`
      : escapeHtml(item.source_doc_id || "-");

    tr.innerHTML = `
      <td>${escapeHtml(item.label)}</td>
      <td>${formatDisplayValue(item)}</td>
      <td>${sourceLink}</td>
      <td>${escapeHtml(item.doc_type || "-")}</td>
      <td>${Math.round((item.confidence || 0) * 100)}%</td>
      <td>${explainButton}</td>
      <td>${editControl}</td>
    `;
    breakdownTbody.appendChild(tr);
  });
  breakdownTbody.querySelectorAll("button[data-review-doc-id]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const docID = btn.getAttribute("data-review-doc-id");
      // We need to fetch the document because we don't have the full object here
      const resp = await fetch(`/documents?household_id=${encodeURIComponent(state.householdId)}&tax_year=${state.taxYear}`);
      const data = await resp.json();
      const doc = data.documents.find(d => d.id === docID);
      if (doc) openReviewModal(doc);
    });
  });
  breakdownTbody.querySelectorAll("button[data-explain]").forEach((btn) => {
    btn.addEventListener("click", () => {
      showExplanation(
        "Field explanation",
        btn.getAttribute("data-explain") || "No explanation available.",
        btn.getAttribute("data-map") || "No form mapping available."
      );
    });
  });
  breakdownTbody.querySelectorAll("button[data-save-fact-id]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const factID = btn.getAttribute("data-save-fact-id");
      const input = breakdownTbody.querySelector(`input[data-fact-id="${factID}"]`);
      if (!input) return;
      const dollars = Number(input.value);
      if (!Number.isFinite(dollars)) {
        alert("Enter a valid number.");
        return;
      }
      const valueType = input.getAttribute("data-value-type");
      const valueCents = valueType === "count" ? Math.round(dollars) : Math.round(dollars * 100);
      await updateFact(factID, valueCents, "user review correction");
    });
  });
}

async function markDocumentReviewed(docID) {
  const resp = await fetch(`/documents/${encodeURIComponent(docID)}/status`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status: "done" }),
  });
  const data = await resp.json();
  if (!resp.ok) {
    alert(data.error || "Failed to mark document reviewed");
    return;
  }
  await refreshAll();
}

async function updateFact(factID, valueCents, reason) {
  const resp = await fetch(`/facts/${encodeURIComponent(factID)}`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ value_cents: valueCents, reason }),
  });
  const data = await resp.json();
  if (!resp.ok) {
    alert(data.error || "Failed to update fact");
    return;
  }
  await refreshAll();
}

async function loadAudit() {
  const url = `/audit?household_id=${encodeURIComponent(state.householdId)}&tax_year=${state.taxYear}`;
  const resp = await fetch(url);
  const data = await resp.json();
  if (!resp.ok) {
    auditTbody.innerHTML = `<tr><td colspan="5">Failed to load audit events</td></tr>`;
    return;
  }
  auditTbody.innerHTML = "";
  const events = data.events || [];
  if (events.length === 0) {
    auditTbody.innerHTML = `<tr><td colspan="5">No audit events yet.</td></tr>`;
    return;
  }
  events
    .sort((a, b) => String(b.created_at).localeCompare(String(a.created_at)))
    .forEach((e) => {
      const tr = document.createElement("tr");
      tr.innerHTML = `
        <td>${escapeHtml(e.created_at || "-")}</td>
        <td>${escapeHtml(e.kind || "-")}</td>
        <td>${escapeHtml(e.message || "-")}</td>
        <td>${formatMoney(e.before_cents)}</td>
        <td>${formatMoney(e.after_cents)}</td>
      `;
      auditTbody.appendChild(tr);
    });
}

function setHouseholdLabel() {
  householdIdEl.textContent = state.householdId || "not set";
}

function formatMoney(cents) {
  const dollars = (Number(cents || 0) / 100).toFixed(2);
  return `$${Number(dollars).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
}

function formatDisplayValue(item) {
  if (item.value_type === "count") {
    return String(Number(item.value_cents || 0));
  }
  return formatMoney(item.value_cents);
}

function escapeHtml(v) {
  return String(v || "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function statusChip(status) {
  return `<span class="chip ${statusClass(status)}">${escapeHtml(status || "unknown")}</span>`;
}

function statusClass(status) {
  if (status === "verified" || status === "done") return "ok";
  if (status === "needs_review") return "warn";
  return "err";
}

function showExplanation(title, message, mappings) {
  explainBox.classList.remove("hidden");
  explainBox.innerHTML = `<strong>${escapeHtml(title)}</strong><br><br>` +
    `<strong>How This Number Is Derived</strong><br>${escapeHtml(message).replaceAll("\n", "<br>")}<br><br>` +
    `<strong>Form Line Mapping</strong><br>${escapeHtml(mappings).replaceAll("\n", "<br>")}`;
}
