package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"taxhelper/internal/ingest"
	"taxhelper/internal/model"
	"taxhelper/internal/store"
	"taxhelper/internal/tax"
)

type Server struct {
	store      store.DataStore
	calculator *tax.Calculator
	mux        *http.ServeMux
	publicURL  string
}

func NewServer(s store.DataStore, publicURL string) *Server {
	srv := &Server{
		store:      s,
		calculator: tax.NewCalculator(),
		mux:        http.NewServeMux(),
		publicURL:  publicURL,
	}
	srv.routes()
	return srv
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("/", http.FileServer(http.Dir("web")))
	s.mux.HandleFunc("GET /healthz", s.healthz)
	s.mux.HandleFunc("POST /households", s.createHousehold)
	s.mux.HandleFunc("GET /households/{id}", s.getHousehold)
	s.mux.HandleFunc("POST /documents", s.createDocument)
	s.mux.HandleFunc("GET /documents", s.listDocuments)
	s.mux.HandleFunc("POST /ingest", s.ingestDocuments)
	s.mux.HandleFunc("POST /facts/w2", s.addW2Facts)
	s.mux.HandleFunc("POST /facts/1099", s.add1099Facts)
	s.mux.HandleFunc("POST /facts/credits", s.addCreditFacts)
	s.mux.HandleFunc("POST /facts/manual", s.addManualFacts)
	s.mux.HandleFunc("PATCH /facts/{fact_id}", s.updateFact)
	s.mux.HandleFunc("PATCH /documents/{doc_id}", s.updateDocumentFields)
	s.mux.HandleFunc("PATCH /documents/{doc_id}/status", s.updateDocumentStatus)
	s.mux.HandleFunc("GET /documents/{doc_id}/file", s.serveDocumentFile)
	s.mux.HandleFunc("DELETE /documents/{doc_id}", s.deleteDocument)
	s.mux.HandleFunc("POST /documents/{doc_id}/reprocess", s.reprocessDocument)
	s.mux.HandleFunc("GET /audit", s.auditEvents)
	s.mux.HandleFunc("GET /sections", s.sections)
	s.mux.HandleFunc("GET /returns/summary", s.returnSummary)
	s.mux.HandleFunc("GET /config", s.config)
	s.mux.Handle("/mobile/", http.StripPrefix("/mobile/", http.FileServer(http.Dir("web/mobile"))))
}

func (s *Server) config(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"public_url": s.publicURL,
	})
}

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	if persistErr := s.store.LastPersistError(); persistErr != "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "degraded",
			"error":  persistErr,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type createHouseholdRequest struct {
	TaxYear            int    `json:"tax_year"`
	FilingStatus       string `json:"filing_status"`
	NYResidentFullYear bool   `json:"ny_resident_full_year"`
	NYCResident        bool   `json:"nyc_resident"`
}

func (s *Server) createHousehold(w http.ResponseWriter, r *http.Request) {
	var req createHouseholdRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.TaxYear < 2000 || req.TaxYear > 2100 {
		writeError(w, http.StatusBadRequest, "tax_year must be valid")
		return
	}
	if strings.TrimSpace(req.FilingStatus) == "" {
		writeError(w, http.StatusBadRequest, "filing_status is required")
		return
	}

	h := s.store.CreateHousehold(req.TaxYear, req.FilingStatus, req.NYResidentFullYear, req.NYCResident)
	writeJSON(w, http.StatusCreated, h)
}

func (s *Server) getHousehold(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	h, err := s.store.GetHousehold(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "household not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, h)
}

type createDocumentRequest struct {
	HouseholdID string `json:"household_id"`
	DocType     string `json:"doc_type"`
	TaxYear     int    `json:"tax_year"`
	Description string `json:"description"`
}

func (s *Server) createDocument(w http.ResponseWriter, r *http.Request) {
	var req createDocumentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.HouseholdID) == "" || strings.TrimSpace(req.DocType) == "" {
		writeError(w, http.StatusBadRequest, "household_id and doc_type are required")
		return
	}

	doc, err := s.store.CreateDocument(model.TaxDocument{
		HouseholdID: req.HouseholdID,
		DocType:     req.DocType,
		TaxYear:     req.TaxYear,
		Description: req.Description,
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "household not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "unable to create document")
		return
	}

	writeJSON(w, http.StatusCreated, doc)
}

func (s *Server) listDocuments(w http.ResponseWriter, r *http.Request) {
	householdID := strings.TrimSpace(r.URL.Query().Get("household_id"))
	taxYearRaw := strings.TrimSpace(r.URL.Query().Get("tax_year"))
	if householdID == "" || taxYearRaw == "" {
		writeError(w, http.StatusBadRequest, "household_id and tax_year query params are required")
		return
	}
	taxYear, err := strconv.Atoi(taxYearRaw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "tax_year must be an integer")
		return
	}

	docs := s.store.ListDocuments(householdID, taxYear)
	writeJSON(w, http.StatusOK, map[string]any{
		"count":     len(docs),
		"documents": docs,
	})
}

func (s *Server) ingestDocuments(w http.ResponseWriter, r *http.Request) {
	householdID := strings.TrimSpace(r.FormValue("household_id"))
	taxYearRaw := strings.TrimSpace(r.FormValue("tax_year"))
	typeHint := strings.TrimSpace(r.FormValue("type_hint")) // Optional hint from UI
	if householdID == "" || taxYearRaw == "" {
		writeError(w, http.StatusBadRequest, "household_id and tax_year are required")
		return
	}
	taxYear, err := strconv.Atoi(taxYearRaw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "tax_year must be an integer")
		return
	}

	if _, err := s.store.GetHousehold(householdID); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "household not found")
		return
	}

	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid multipart form")
		return
	}

	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		writeError(w, http.StatusBadRequest, "at least one file is required")
		return
	}

	uploadDir := filepath.Join("internal", "data", "uploads", householdID)
	_ = os.MkdirAll(uploadDir, 0755)

	createdDocs := make([]model.TaxDocument, 0)
	createdFacts := 0
	for _, fh := range files {
		f, err := fh.Open()
		if err != nil {
			log.Printf("ingest: unable to open file %s: %v", fh.Filename, err)
			continue
		}
		payload, err := io.ReadAll(f)
		_ = f.Close()
		if err != nil {
			log.Printf("ingest: unable to read file %s: %v", fh.Filename, err)
			continue
		}

		// Save file to disk
		storagePath := filepath.Join(uploadDir, fmt.Sprintf("%d_%s", time.Now().UnixNano(), fh.Filename))
		if err := os.WriteFile(storagePath, payload, 0644); err != nil {
			log.Printf("ingest: unable to save file to %s: %v", storagePath, err)
			// fallback: still process but without storage
			storagePath = ""
		}

		parsed := ingest.ParseUpload(fh.Filename, payload)
		for _, p := range parsed {
			// Apply type hint if document type is unknown
			if p.DocType == "unknown" && typeHint != "" {
				p.DocType = typeHint
			}

			// Convert map[string]int64 to map[string]any
			fields := make(map[string]any, len(p.Fields))
			for k, v := range p.Fields {
				fields[k] = v
			}

			doc, err := s.store.CreateDocument(model.TaxDocument{
				HouseholdID:      householdID,
				DocType:          p.DocType,
				TaxYear:          taxYear,
				Description:      p.Description,
				ProcessingStatus: p.Status,
				Confidence:       p.Confidence,
				ExtractedFields:  fields,
				StoragePath:      storagePath,
			})
			if err != nil {
				log.Printf("ingest: unable to create document record: %v", err)
				continue
			}
			createdDocs = append(createdDocs, doc)

			facts := ingest.BuildFacts(householdID, taxYear, doc)
			if len(facts) == 0 {
				continue
			}
			saved, err := s.store.AddFacts(facts)
			if err == nil {
				createdFacts += len(saved)
			}
		}
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"documents_created": len(createdDocs),
		"facts_created":     createdFacts,
		"documents":         createdDocs,
		"note":              "Document type and values are parsed from extracted text; filename hints are fallback only.",
	})
}

type addW2FactsRequest struct {
	HouseholdID         string `json:"household_id"`
	TaxYear             int    `json:"tax_year"`
	SourceDocID         string `json:"source_doc_id"`
	FederalWagesCents   int64  `json:"federal_wages_cents"`
	FederalWithholdings int64  `json:"federal_withholding_cents"`
	NYSWagesCents       int64  `json:"nys_wages_cents"`
	NYSWithholdingCents int64  `json:"nys_withholding_cents"`
}

func (s *Server) addW2Facts(w http.ResponseWriter, r *http.Request) {
	var req addW2FactsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.HouseholdID) == "" || req.TaxYear == 0 {
		writeError(w, http.StatusBadRequest, "household_id and tax_year are required")
		return
	}

	facts := []model.TaxFact{
		{
			HouseholdID: req.HouseholdID,
			TaxYear:     req.TaxYear,
			FactKey:     "w2_federal_wages",
			ValueCents:  req.FederalWagesCents,
			SourceDocID: req.SourceDocID,
		},
		{
			HouseholdID: req.HouseholdID,
			TaxYear:     req.TaxYear,
			FactKey:     "w2_federal_withholding",
			ValueCents:  req.FederalWithholdings,
			SourceDocID: req.SourceDocID,
		},
		{
			HouseholdID: req.HouseholdID,
			TaxYear:     req.TaxYear,
			FactKey:     "w2_nys_wages",
			ValueCents:  req.NYSWagesCents,
			SourceDocID: req.SourceDocID,
		},
		{
			HouseholdID: req.HouseholdID,
			TaxYear:     req.TaxYear,
			FactKey:     "w2_nys_withholding",
			ValueCents:  req.NYSWithholdingCents,
			SourceDocID: req.SourceDocID,
		},
	}

	out, err := s.store.AddFacts(facts)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "household not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "unable to save facts")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"count": len(out),
		"facts": out,
	})
}

type add1099FactsRequest struct {
	HouseholdID              string `json:"household_id"`
	TaxYear                  int    `json:"tax_year"`
	SourceDocID              string `json:"source_doc_id"`
	TaxableInterestCents     int64  `json:"taxable_interest_cents"`
	OrdinaryDividendsCents   int64  `json:"ordinary_dividends_cents"`
	QualifiedDividendsCents  int64  `json:"qualified_dividends_cents"`
	CapitalGainDistributions int64  `json:"capital_gain_distributions_cents"`
}

func (s *Server) add1099Facts(w http.ResponseWriter, r *http.Request) {
	var req add1099FactsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.HouseholdID) == "" || req.TaxYear == 0 {
		writeError(w, http.StatusBadRequest, "household_id and tax_year are required")
		return
	}

	facts := []model.TaxFact{
		{
			HouseholdID: req.HouseholdID,
			TaxYear:     req.TaxYear,
			FactKey:     "federal_taxable_interest",
			ValueCents:  req.TaxableInterestCents,
			SourceDocID: req.SourceDocID,
		},
		{
			HouseholdID: req.HouseholdID,
			TaxYear:     req.TaxYear,
			FactKey:     "federal_ordinary_dividends",
			ValueCents:  req.OrdinaryDividendsCents,
			SourceDocID: req.SourceDocID,
		},
		{
			HouseholdID: req.HouseholdID,
			TaxYear:     req.TaxYear,
			FactKey:     "federal_qualified_dividends",
			ValueCents:  req.QualifiedDividendsCents,
			SourceDocID: req.SourceDocID,
		},
		{
			HouseholdID: req.HouseholdID,
			TaxYear:     req.TaxYear,
			FactKey:     "federal_capital_gain_distributions",
			ValueCents:  req.CapitalGainDistributions,
			SourceDocID: req.SourceDocID,
		},
	}

	out, err := s.store.AddFacts(facts)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "household not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "unable to save facts")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"count": len(out),
		"facts": out,
	})
}

type addCreditFactsRequest struct {
	HouseholdID                    string `json:"household_id"`
	TaxYear                        int    `json:"tax_year"`
	SourceDocID                    string `json:"source_doc_id"`
	QualifyingChildrenUnder17Count int64  `json:"qualifying_children_under17_count"`
	ChildrenUnder4Count            int64  `json:"children_under4_count"`
	ChildrenAge4To16Count          int64  `json:"children_age_4_to_16_count"`
}

func (s *Server) addCreditFacts(w http.ResponseWriter, r *http.Request) {
	var req addCreditFactsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.HouseholdID) == "" || req.TaxYear == 0 {
		writeError(w, http.StatusBadRequest, "household_id and tax_year are required")
		return
	}
	if req.QualifyingChildrenUnder17Count < 0 || req.ChildrenUnder4Count < 0 || req.ChildrenAge4To16Count < 0 {
		writeError(w, http.StatusBadRequest, "child counts must be non-negative")
		return
	}

	facts := []model.TaxFact{
		{
			HouseholdID: req.HouseholdID,
			TaxYear:     req.TaxYear,
			FactKey:     "irs_qualifying_children_under17_count",
			ValueCents:  req.QualifyingChildrenUnder17Count,
			SourceDocID: req.SourceDocID,
		},
		{
			HouseholdID: req.HouseholdID,
			TaxYear:     req.TaxYear,
			FactKey:     "nys_children_under4_count",
			ValueCents:  req.ChildrenUnder4Count,
			SourceDocID: req.SourceDocID,
		},
		{
			HouseholdID: req.HouseholdID,
			TaxYear:     req.TaxYear,
			FactKey:     "nys_children_age4_to_16_count",
			ValueCents:  req.ChildrenAge4To16Count,
			SourceDocID: req.SourceDocID,
		},
	}

	out, err := s.store.AddFacts(facts)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "household not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "unable to save facts")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"count": len(out),
		"facts": out,
	})
}

type manualFactInput struct {
	FactKey    string `json:"fact_key"`
	ValueCents int64  `json:"value_cents"`
}

type addManualFactsRequest struct {
	HouseholdID string            `json:"household_id"`
	TaxYear     int               `json:"tax_year"`
	SourceDocID string            `json:"source_doc_id"`
	Facts       []manualFactInput `json:"facts"`
}

func (s *Server) addManualFacts(w http.ResponseWriter, r *http.Request) {
	var req addManualFactsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.HouseholdID) == "" || req.TaxYear == 0 {
		writeError(w, http.StatusBadRequest, "household_id and tax_year are required")
		return
	}
	if len(req.Facts) == 0 {
		writeError(w, http.StatusBadRequest, "facts array is required")
		return
	}

	valid := map[string]bool{
		"federal_adjustments":                   true,
		"federal_itemized_deductions":           true,
		"federal_other_nonrefundable_credits":   true,
		"federal_other_refundable_credits":      true,
		"nys_itemized_deductions":               true,
		"nys_other_nonrefundable_credits":       true,
		"nys_other_refundable_credits":          true,
		"irs_qualifying_children_under17_count": true,
		"nys_children_under4_count":             true,
		"nys_children_age4_to_16_count":         true,
		"schedule_a_mortgage_interest":          true,
		"schedule_a_salt":                       true,
		"nys_college_tuition_paid":              true,
		"federal_child_care_expenses":           true,
	}

	facts := make([]model.TaxFact, 0, len(req.Facts))
	for _, in := range req.Facts {
		key := strings.TrimSpace(in.FactKey)
		if !valid[key] {
			writeError(w, http.StatusBadRequest, "unsupported manual fact key: "+key)
			return
		}
		facts = append(facts, model.TaxFact{
			HouseholdID: req.HouseholdID,
			TaxYear:     req.TaxYear,
			FactKey:     key,
			ValueCents:  in.ValueCents,
			SourceDocID: req.SourceDocID,
		})
	}

	out, err := s.store.AddFacts(facts)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "household not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "unable to save facts")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"count": len(out),
		"facts": out,
	})
}

func (s *Server) returnSummary(w http.ResponseWriter, r *http.Request) {
	householdID := strings.TrimSpace(r.URL.Query().Get("household_id"))
	taxYearRaw := strings.TrimSpace(r.URL.Query().Get("tax_year"))
	if householdID == "" || taxYearRaw == "" {
		writeError(w, http.StatusBadRequest, "household_id and tax_year query params are required")
		return
	}

	taxYear, err := strconv.Atoi(taxYearRaw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "tax_year must be an integer")
		return
	}

	household, err := s.store.GetHousehold(householdID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "household not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "unable to load household")
		return
	}

	facts := s.store.ListFacts(householdID, taxYear)
	docs := s.store.ListDocuments(householdID, taxYear)
	summary := s.calculator.Summarize(household, facts, docs)
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) sections(w http.ResponseWriter, r *http.Request) {
	householdID := strings.TrimSpace(r.URL.Query().Get("household_id"))
	taxYearRaw := strings.TrimSpace(r.URL.Query().Get("tax_year"))
	if householdID == "" || taxYearRaw == "" {
		writeError(w, http.StatusBadRequest, "household_id and tax_year query params are required")
		return
	}
	taxYear, err := strconv.Atoi(taxYearRaw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "tax_year must be an integer")
		return
	}

	facts := s.store.ListFacts(householdID, taxYear)
	docs := s.store.ListDocuments(householdID, taxYear)
	household, err := s.store.GetHousehold(householdID)
	if err != nil {
		writeError(w, http.StatusNotFound, "household not found")
		return
	}
	summary := s.calculator.Summarize(household, facts, docs)
	sections := buildSections(facts, docs, summary)
	writeJSON(w, http.StatusOK, map[string]any{
		"sections": sections,
	})
}

type updateFactRequest struct {
	ValueCents int64  `json:"value_cents"`
	Reason     string `json:"reason"`
}

func (s *Server) updateFact(w http.ResponseWriter, r *http.Request) {
	factID := strings.TrimSpace(r.PathValue("fact_id"))
	if factID == "" {
		writeError(w, http.StatusBadRequest, "fact_id is required")
		return
	}

	var req updateFactRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		req.Reason = "manual correction from review UI"
	}

	updated, before, err := s.store.UpdateFactValue(factID, req.ValueCents)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "fact not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "unable to update fact")
		return
	}

	if updated.SourceDocID != "" {
		_, _ = s.store.UpdateDocumentStatus(updated.SourceDocID, "done")
	}
	event := s.store.AddAuditEvent(model.AuditEvent{
		HouseholdID: updated.HouseholdID,
		TaxYear:     updated.TaxYear,
		Kind:        "fact_override",
		EntityID:    updated.ID,
		Message:     req.Reason,
		BeforeCents: before,
		AfterCents:  updated.ValueCents,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"fact":  updated,
		"audit": event,
	})
}

type updateDocumentFieldsRequest struct {
	Fields map[string]any `json:"fields"`
}

func (s *Server) updateDocumentFields(w http.ResponseWriter, r *http.Request) {
	docID := strings.TrimSpace(r.PathValue("doc_id"))
	if docID == "" {
		writeError(w, http.StatusBadRequest, "doc_id is required")
		return
	}

	var req updateDocumentFieldsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	doc, err := s.store.GetDocument(docID)
	if err != nil {
		writeError(w, http.StatusNotFound, "document not found")
		return
	}

	// 1. Update document record
	if err := s.store.UpdateDocumentFields(docID, req.Fields); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update document fields")
		return
	}

	// 2. Mark as Reviewed/Done
	updatedDoc, _ := s.store.UpdateDocumentStatus(docID, "done")

	// 3. Clear and Rebuild facts
	_ = s.store.DeleteFactsByDocID(docID)
	facts := ingest.BuildFacts(doc.HouseholdID, doc.TaxYear, model.TaxDocument{
		ID:              docID,
		ExtractedFields: req.Fields,
	})
	if len(facts) > 0 {
		_, _ = s.store.AddFacts(facts)
	}

	s.store.AddAuditEvent(model.AuditEvent{
		HouseholdID: doc.HouseholdID,
		TaxYear:     doc.TaxYear,
		Kind:        "document_review",
		EntityID:    docID,
		Message:     "manual document review and correction",
	})

	writeJSON(w, http.StatusOK, updatedDoc)
}

type updateDocumentStatusRequest struct {
	Status string `json:"status"`
}

func (s *Server) updateDocumentStatus(w http.ResponseWriter, r *http.Request) {
	docID := strings.TrimSpace(r.PathValue("doc_id"))
	if docID == "" {
		writeError(w, http.StatusBadRequest, "doc_id is required")
		return
	}

	var req updateDocumentStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	req.Status = strings.ToLower(strings.TrimSpace(req.Status))
	if req.Status != "done" && req.Status != "needs_review" && req.Status != "error" {
		writeError(w, http.StatusBadRequest, "status must be one of: done, needs_review, error")
		return
	}

	doc, err := s.store.UpdateDocumentStatus(docID, req.Status)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "document not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "unable to update document status")
		return
	}

	event := s.store.AddAuditEvent(model.AuditEvent{
		HouseholdID: doc.HouseholdID,
		TaxYear:     doc.TaxYear,
		Kind:        "document_status",
		EntityID:    doc.ID,
		Message:     "document review status updated to " + req.Status,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"document": doc,
		"audit":    event,
	})
}

func (s *Server) serveDocumentFile(w http.ResponseWriter, r *http.Request) {
	docID := strings.TrimSpace(r.PathValue("doc_id"))
	if docID == "" {
		writeError(w, http.StatusBadRequest, "doc_id is required")
		return
	}

	doc, err := s.store.GetDocument(docID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "document not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "unable to load document")
		return
	}

	if doc.StoragePath == "" {
		writeError(w, http.StatusNotFound, "no stored file for this document")
		return
	}

	http.ServeFile(w, r, doc.StoragePath)
}

func (s *Server) auditEvents(w http.ResponseWriter, r *http.Request) {
	householdID := strings.TrimSpace(r.URL.Query().Get("household_id"))
	taxYearRaw := strings.TrimSpace(r.URL.Query().Get("tax_year"))
	if householdID == "" || taxYearRaw == "" {
		writeError(w, http.StatusBadRequest, "household_id and tax_year query params are required")
		return
	}
	taxYear, err := strconv.Atoi(taxYearRaw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "tax_year must be an integer")
		return
	}

	events := s.store.ListAuditEvents(householdID, taxYear)
	writeJSON(w, http.StatusOK, map[string]any{
		"count":  len(events),
		"events": events,
	})
}

func buildSections(facts []model.TaxFact, docs []model.TaxDocument, summary model.ReturnSummary) []model.SectionSummary {
	docByID := make(map[string]model.TaxDocument, len(docs))
	for _, d := range docs {
		docByID[d.ID] = d
	}

	cfg := []struct {
		id    string
		title string
		keys  []string
		total int64
		note  string
	}{
		{id: "income", title: "Income", keys: []string{"w2_federal_wages", "federal_taxable_interest", "federal_ordinary_dividends"}, total: summary.FederalAGICents, note: "Tap to review each imported income line."},
		{id: "withholding", title: "Withholding", keys: []string{"w2_federal_withholding", "w2_nys_withholding"}, total: summary.FederalWithholdingCents + summary.NYSWithholdingCents, note: "Withholding lines drive refund/balance estimates."},
		{id: "deductions", title: "Deductions", keys: []string{"federal_adjustments", "federal_itemized_deductions", "nys_itemized_deductions", "schedule_a_mortgage_interest", "schedule_a_salt"}, total: 0, note: "Includes adjustments, itemized deduction inputs, mortgage interest, and SALT."},
		{id: "credits", title: "Credits", keys: []string{"irs_qualifying_children_under17_count", "nys_children_under4_count", "nys_children_age4_to_16_count", "federal_child_care_expenses", "nys_college_tuition_paid", "federal_other_nonrefundable_credits", "federal_other_refundable_credits", "nys_other_nonrefundable_credits", "nys_other_refundable_credits"}, total: summary.FederalCTCCents + summary.FederalACTCCents + summary.FederalEITCCents + summary.NYSEmpireChildCredit + summary.NYSEarnedIncomeCreditCents + summary.NYSChildCareCreditCents, note: "Counts and additional credit inputs can be verified."},
	}

	factsByKey := make(map[string][]model.TaxFact)
	for _, f := range facts {
		factsByKey[f.FactKey] = append(factsByKey[f.FactKey], f)
	}

	out := make([]model.SectionSummary, 0, len(cfg))
	for _, c := range cfg {
		section := model.SectionSummary{
			ID:           c.id,
			Title:        c.title,
			TotalCents:   c.total,
			Status:       "verified",
			Annotations:  []string{c.note, sectionFormulaExplanation(c.id, summary)},
			FormMappings: sectionFormMappings(c.id),
		}

		var reviewNeeded bool
		for _, key := range c.keys {
			for _, fact := range factsByKey[key] {
				doc := docByID[fact.SourceDocID]
				item := model.SectionItem{
					FactID:           fact.ID,
					Label:            labelForFactKey(key),
					FactKey:          key,
					ValueType:        valueTypeForFactKey(key),
					Explanation:      fieldExplanation(key, fact, doc),
					FormMappings:     fieldFormMappings(key),
					ValueCents:       fact.ValueCents,
					SourceDocID:      fact.SourceDocID,
					DocType:          doc.DocType,
					ProcessingStatus: doc.ProcessingStatus,
					Confidence:       doc.Confidence,
					StoragePath:      doc.StoragePath,
				}
				section.Items = append(section.Items, item)
				if c.total == 0 {
					section.TotalCents += fact.ValueCents
				}
				if doc.ProcessingStatus == "needs_review" || doc.ProcessingStatus == "error" {
					reviewNeeded = true
				}
			}
		}
		if len(section.Items) == 0 {
			section.Status = "empty"
		} else if reviewNeeded {
			section.Status = "needs_review"
		}
		out = append(out, section)
	}
	return out
}

func valueTypeForFactKey(key string) string {
	switch key {
	case "irs_qualifying_children_under17_count", "nys_children_under4_count", "nys_children_age4_to_16_count":
		return "count"
	default:
		return "currency"
	}
}

func sectionFormulaExplanation(sectionID string, summary model.ReturnSummary) string {
	switch sectionID {
	case "income":
		return "Income total = Federal AGI = wages + taxable interest + ordinary dividends = " +
			centsString(summary.FederalWagesCents) + " + " +
			centsString(summary.FederalTaxableInterest) + " + " +
			centsString(summary.FederalOrdinaryDivs) + " = " +
			centsString(summary.FederalAGICents)
	case "withholding":
		total := summary.FederalWithholdingCents + summary.NYSWithholdingCents
		return "Withholding total = federal withholding + NYS withholding = " +
			centsString(summary.FederalWithholdingCents) + " + " +
			centsString(summary.NYSWithholdingCents) + " = " +
			centsString(total)
	case "credits":
		total := summary.FederalCTCCents + summary.FederalACTCCents + summary.FederalEITCCents + summary.NYSEmpireChildCredit + summary.NYSEarnedIncomeCreditCents + summary.NYSChildCareCreditCents
		return "Credits total = federal CTC + ACTC + EITC + NY child credit + NY EIC + NY Child Care = " +
			centsString(summary.FederalCTCCents) + " + " +
			centsString(summary.FederalACTCCents) + " + " +
			centsString(summary.FederalEITCCents) + " + " +
			centsString(summary.NYSEmpireChildCredit) + " + " +
			centsString(summary.NYSEarnedIncomeCreditCents) + " + " +
			centsString(summary.NYSChildCareCreditCents) + " = " +
			centsString(total)
	case "deductions":
		return "Deductions section includes manual federal adjustments and manual itemized deduction values."
	default:
		return "No explanation available."
	}
}

func fieldExplanation(key string, fact model.TaxFact, doc model.TaxDocument) string {
	base := "Imported from " + strings.ToUpper(doc.DocType) + " (" + doc.ID + ") with confidence " + fmt.Sprintf("%.0f%%", doc.Confidence*100) + "."
	if strings.TrimSpace(doc.ID) == "" {
		base = "Manual user-provided value."
	}
	switch key {
	case "w2_federal_wages":
		return base + " Maps to federal wages input."
	case "w2_federal_withholding":
		return base + " Maps to federal withholding payments."
	case "w2_nys_wages":
		return base + " Maps to NYS wages input."
	case "w2_nys_withholding":
		return base + " Maps to NYS withholding payments."
	case "federal_taxable_interest":
		return base + " Maps to Form 1040 taxable interest."
	case "federal_ordinary_dividends":
		return base + " Maps to Form 1040 ordinary dividends."
	case "irs_qualifying_children_under17_count":
		return base + " Count is used in CTC/ACTC/EITC eligibility formulas."
	case "nys_children_under4_count":
		return base + " Count is used in NY Empire State Child Credit formula."
	case "nys_children_age4_to_16_count":
		return base + " Count is used in NY Empire State Child Credit formula."
	case "federal_adjustments":
		return base + " Manual aggregate for above-the-line federal adjustments; reduces AGI."
	case "federal_itemized_deductions":
		return base + " Manual federal itemized deduction input; compared against standard deduction."
	case "nys_itemized_deductions":
		return base + " Manual NYS itemized deduction input; compared against NY standard deduction."
	case "federal_other_nonrefundable_credits":
		return base + " Manual aggregate of federal nonrefundable credits subtracted from federal tax."
	case "federal_other_refundable_credits":
		return base + " Manual aggregate of federal refundable credits added to payments."
	case "nys_other_nonrefundable_credits":
		return base + " Manual aggregate of NYS nonrefundable credits applied against NYS tax."
	case "nys_other_refundable_credits":
		return base + " Manual aggregate of NYS refundable credits added to NYS payments."
	case "schedule_a_mortgage_interest":
		return base + " Maps to federal Schedule A mortgage interest deduction."
	case "schedule_a_salt":
		return base + " Maps to federal Schedule A state and local taxes (SALT)."
	case "nys_college_tuition_paid":
		return base + " Used for calculating the NYS College Tuition Credit or deduction."
	case "federal_child_care_expenses":
		return base + " Used for both Federal and NYS Child and Dependent Care Credits."
	default:
		return base + " Value key: " + fact.FactKey
	}
}

func centsString(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s$%d.%02d", sign, cents/100, cents%100)
}

func fieldFormMappings(key string) []string {
	switch key {
	case "w2_federal_wages":
		return []string{"Federal: Form 1040 Line 1a", "NYS: IT-201 Line 1"}
	case "w2_federal_withholding":
		return []string{"Federal: Form 1040 Line 25d"}
	case "w2_nys_wages":
		return []string{"NYS: IT-201 Line 1"}
	case "w2_nys_withholding":
		return []string{"NYS: IT-201 payments/withholding lines"}
	case "federal_taxable_interest":
		return []string{"Federal: Form 1040 Line 2b", "NYS: IT-201 Line 2"}
	case "federal_ordinary_dividends":
		return []string{"Federal: Form 1040 Line 3b", "NYS: IT-201 Line 3"}
	case "federal_qualified_dividends":
		return []string{"Federal: Form 1040 Line 3a (currently blocked)"}
	case "federal_capital_gain_distributions":
		return []string{"Federal: Schedule D/1040 (currently blocked)"}
	case "irs_qualifying_children_under17_count":
		return []string{"Federal: Schedule 8812 -> Form 1040 Lines 19 and 28"}
	case "nys_children_under4_count", "nys_children_age4_to_16_count":
		return []string{"NYS: IT-213 -> IT-201 Line 63"}
	case "federal_adjustments":
		return []string{"Federal: Form 1040 Schedule 1 adjustments -> Line 10"}
	case "federal_itemized_deductions":
		return []string{"Federal: Schedule A -> Form 1040 Line 12 (when larger than standard)"}
	case "nys_itemized_deductions":
		return []string{"NYS: IT-196 -> IT-201 deduction workflow"}
	case "federal_other_nonrefundable_credits":
		return []string{"Federal: Form 1040 Line 20"}
	case "federal_other_refundable_credits":
		return []string{"Federal: Form 1040 Line 31"}
	case "nys_other_nonrefundable_credits":
		return []string{"NYS: IT-201 nonrefundable credit lines"}
	case "nys_other_refundable_credits":
		return []string{"NYS: IT-201 refundable credit/payment lines"}
	case "schedule_a_mortgage_interest":
		return []string{"Federal: Schedule A Line 8", "NYS: IT-196 Line 8"}
	case "schedule_a_salt":
		return []string{"Federal: Schedule A Line 5 (capped at $10k)", "NYS: IT-196 Line 5 (uncapped)"}
	case "nys_college_tuition_paid":
		return []string{"NYS: IT-272 -> IT-201 Line 68"}
	case "federal_child_care_expenses":
		return []string{"Federal: Form 2441", "NYS: IT-216 -> IT-201 Line 64"}
	default:
		return []string{"No mapped form line recorded"}
	}
}

func sectionFormMappings(sectionID string) []string {
	switch sectionID {
	case "income":
		return []string{
			"Federal totals feed Form 1040 Lines 1a, 2b, 3b, 11",
			"NYS totals feed IT-201 Lines 1, 2, 3",
		}
	case "withholding":
		return []string{
			"Federal withholding feeds Form 1040 Line 25d",
			"NYS withholding feeds IT-201 payment/withholding section",
		}
	case "credits":
		return []string{
			"Federal child inputs feed Schedule 8812 and Form 1040 Lines 19, 28",
			"EITC feeds Form 1040 Line 27",
			"NYS child inputs feed IT-213 and IT-201 Line 63",
		}
	case "deductions":
		return []string{
			"Federal adjustments feed Form 1040 Line 10",
			"Federal deduction uses max(standard, itemized)",
			"NYS deduction uses max(standard, itemized input)",
		}
	default:
		return []string{"No section form mapping recorded"}
	}
}

func labelForFactKey(key string) string {
	switch key {
	case "w2_federal_wages":
		return "W-2 Federal Wages"
	case "federal_taxable_interest":
		return "1099-INT Taxable Interest"
	case "federal_ordinary_dividends":
		return "1099-DIV Ordinary Dividends"
	case "w2_federal_withholding":
		return "W-2 Federal Withholding"
	case "w2_nys_withholding":
		return "W-2 NYS Withholding"
	case "irs_qualifying_children_under17_count":
		return "IRS Qualifying Children (<17)"
	case "nys_children_under4_count":
		return "NYS Children Under 4"
	case "nys_children_age4_to_16_count":
		return "NYS Children Age 4-16"
	case "federal_adjustments":
		return "Federal Adjustments (Manual Aggregate)"
	case "federal_itemized_deductions":
		return "Federal Itemized Deductions (Manual)"
	case "nys_itemized_deductions":
		return "NYS Itemized Deductions (Manual)"
	case "federal_other_nonrefundable_credits":
		return "Federal Other Nonrefundable Credits (Manual)"
	case "federal_other_refundable_credits":
		return "Federal Other Refundable Credits (Manual)"
	case "nys_other_nonrefundable_credits":
		return "NYS Other Nonrefundable Credits (Manual)"
	case "nys_other_refundable_credits":
		return "NYS Other Refundable Credits (Manual)"
	case "schedule_a_mortgage_interest":
		return "Mortgage Interest"
	case "schedule_a_salt":
		return "State and Local Taxes (SALT)"
	case "nys_college_tuition_paid":
		return "College Tuition Paid (NYS)"
	case "federal_child_care_expenses":
		return "Child Care Expenses"
	default:
		return fmt.Sprintf("Imported %s", key)
	}
}

func (s *Server) deleteDocument(w http.ResponseWriter, r *http.Request) {
	docID := r.PathValue("doc_id")
	if docID == "" {
		writeError(w, http.StatusBadRequest, "missing doc_id")
		return
	}

	err := s.store.DeleteDocument(docID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "document not found")
		} else {
			writeError(w, http.StatusInternalServerError, "failed to delete document: "+err.Error())
		}
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) reprocessDocument(w http.ResponseWriter, r *http.Request) {
	docID := r.PathValue("doc_id")
	if docID == "" {
		writeError(w, http.StatusBadRequest, "missing doc_id")
		return
	}

	log.Printf("reprocessDocument: starting for docID=%s", docID)
	doc, err := s.store.GetDocument(docID)
	if err != nil {
		log.Printf("reprocessDocument: failed to get document: %v", err)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "document not found")
		} else {
			writeError(w, http.StatusInternalServerError, "failed to load document: "+err.Error())
		}
		return
	}

	if doc.StoragePath == "" {
		writeError(w, http.StatusBadRequest, "document has no storage path")
		return
	}

	payload, err := os.ReadFile(doc.StoragePath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read document file: "+err.Error())
		return
	}

	log.Printf("reprocessDocument: read %d bytes from %s", len(payload), doc.StoragePath)

	// Re-run extraction
	log.Printf("reprocessDocument: calling ParseUpload...")
	results := ingest.ParseUpload(filepath.Base(doc.StoragePath), payload)
	log.Printf("reprocessDocument: ParseUpload returned %d results", len(results))
	if len(results) == 0 {
		writeError(w, http.StatusInternalServerError, "no extraction results")
		return
	}

	// Take first result for now
	res := results[0]

	// Update document record
	err = s.store.UpdateDocumentFields(doc.ID, res.Fields)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update document fields: "+err.Error())
		return
	}
	_, _ = s.store.UpdateDocumentStatus(doc.ID, res.Status)

	log.Printf("reprocessDocument: updated fields and status for docID=%s", doc.ID)

	// Clear and re-add facts
	log.Printf("reprocessDocument: rebuilding facts...")
	_ = s.store.DeleteFactsByDocID(doc.ID)
	facts := ingest.BuildFacts(doc.HouseholdID, doc.TaxYear, model.TaxDocument{
		ID:              doc.ID,
		ExtractedFields: res.Fields,
	})
	_, _ = s.store.AddFacts(facts)
	log.Printf("reprocessDocument: done, status=%s", res.Status)

	writeJSON(w, http.StatusOK, map[string]string{"status": res.Status})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
