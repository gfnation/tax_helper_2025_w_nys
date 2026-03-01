package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"taxhelper/internal/model"

	_ "modernc.org/sqlite"
)

type SQLiteStore struct {
	db *sql.DB
}

func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		return nil, err
	}

	s := &SQLiteStore{db: db}
	if err := s.initSchema(); err != nil {
		return nil, err
	}

	return s, nil
}

func (s *SQLiteStore) initSchema() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS households (
			id TEXT PRIMARY KEY,
			tax_year INTEGER,
			filing_status TEXT,
			ny_resident_full_year BOOLEAN,
			nyc_resident BOOLEAN,
			created_at DATETIME
		)`,
		`CREATE TABLE IF NOT EXISTS documents (
			id TEXT PRIMARY KEY,
			household_id TEXT,
			doc_type TEXT,
			tax_year INTEGER,
			description TEXT,
			processing_status TEXT,
			confidence REAL,
			extracted_fields TEXT,
			storage_path TEXT,
			created_at DATETIME,
			FOREIGN KEY(household_id) REFERENCES households(id)
		)`,
		`CREATE TABLE IF NOT EXISTS facts (
			id TEXT PRIMARY KEY,
			household_id TEXT,
			tax_year INTEGER,
			fact_key TEXT,
			value_cents INTEGER,
			source_doc_id TEXT,
			created_at DATETIME,
			updated_at DATETIME,
			FOREIGN KEY(household_id) REFERENCES households(id)
		)`,
		`CREATE TABLE IF NOT EXISTS audit (
			id TEXT PRIMARY KEY,
			household_id TEXT,
			tax_year INTEGER,
			kind TEXT,
			entity_id TEXT,
			message TEXT,
			before_cents INTEGER,
			after_cents INTEGER,
			created_at DATETIME,
			FOREIGN KEY(household_id) REFERENCES households(id)
		)`,
	}

	for _, q := range queries {
		if _, err := s.db.Exec(q); err != nil {
			return err
		}
	}

	// Migration: Add storage_path to documents if missing
	var hasStoragePath bool
	rows, err := s.db.Query("PRAGMA table_info(documents)")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var cid int
			var name, dtype string
			var notnull int
			var dflt_value any
			var pk int
			if err := rows.Scan(&cid, &name, &dtype, &notnull, &dflt_value, &pk); err == nil {
				if name == "storage_path" {
					hasStoragePath = true
				}
			}
		}
		if !hasStoragePath {
			_, _ = s.db.Exec("ALTER TABLE documents ADD COLUMN storage_path TEXT")
		}
	}

	return nil
}

func (s *SQLiteStore) CreateHousehold(taxYear int, filingStatus string, nyResidentFullYear bool, nycResident bool) model.Household {
	id := fmt.Sprintf("hh_%d", time.Now().UnixNano())
	h := model.Household{
		ID:                 id,
		TaxYear:            taxYear,
		FilingStatus:       filingStatus,
		NYResidentFullYear: nyResidentFullYear,
		NYCResident:        nycResident,
		CreatedAt:          time.Now().UTC(),
	}

	_, _ = s.db.Exec(
		`INSERT INTO households (id, tax_year, filing_status, ny_resident_full_year, nyc_resident, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		h.ID, h.TaxYear, h.FilingStatus, h.NYResidentFullYear, h.NYCResident, h.CreatedAt,
	)

	return h
}

func (s *SQLiteStore) GetHousehold(id string) (model.Household, error) {
	row := s.db.QueryRow(`SELECT id, tax_year, filing_status, ny_resident_full_year, nyc_resident, created_at FROM households WHERE id = ?`, id)
	var h model.Household
	err := row.Scan(&h.ID, &h.TaxYear, &h.FilingStatus, &h.NYResidentFullYear, &h.NYCResident, &h.CreatedAt)
	if err == sql.ErrNoRows {
		return model.Household{}, ErrNotFound
	}
	return h, err
}

func (s *SQLiteStore) DeleteFactsByDocID(docID string) error {
	_, err := s.db.Exec(`DELETE FROM facts WHERE source_doc_id = ?`, docID)
	return err
}

func (s *SQLiteStore) CreateDocument(doc model.TaxDocument) (model.TaxDocument, error) {
	_, err := s.GetHousehold(doc.HouseholdID)
	if err != nil {
		return model.TaxDocument{}, err
	}

	doc.ID = fmt.Sprintf("doc_%d", time.Now().UnixNano())
	doc.CreatedAt = time.Now().UTC()
	if doc.ProcessingStatus == "" {
		doc.ProcessingStatus = "done"
	}

	fieldsJSON, _ := json.Marshal(doc.ExtractedFields)

	_, err = s.db.Exec(
		`INSERT INTO documents (id, household_id, doc_type, tax_year, description, processing_status, confidence, extracted_fields, storage_path, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		doc.ID, doc.HouseholdID, doc.DocType, doc.TaxYear, doc.Description, doc.ProcessingStatus, doc.Confidence, string(fieldsJSON), doc.StoragePath, doc.CreatedAt,
	)

	return doc, err
}

func (s *SQLiteStore) GetDocument(id string) (model.TaxDocument, error) {
	row := s.db.QueryRow(`SELECT id, household_id, doc_type, tax_year, description, processing_status, confidence, extracted_fields, storage_path, created_at FROM documents WHERE id = ?`, id)
	var d model.TaxDocument
	var fieldsJSON string
	err := row.Scan(&d.ID, &d.HouseholdID, &d.DocType, &d.TaxYear, &d.Description, &d.ProcessingStatus, &d.Confidence, &fieldsJSON, &d.StoragePath, &d.CreatedAt)
	if err == sql.ErrNoRows {
		return model.TaxDocument{}, ErrNotFound
	}
	if err == nil {
		_ = json.Unmarshal([]byte(fieldsJSON), &d.ExtractedFields)
	}
	return d, err
}

func (s *SQLiteStore) UpdateDocumentStatus(id, status string) (model.TaxDocument, error) {
	_, err := s.db.Exec(`UPDATE documents SET processing_status = ? WHERE id = ?`, status, id)
	if err != nil {
		return model.TaxDocument{}, err
	}
	return s.GetDocument(id)
}

func (s *SQLiteStore) UpdateDocumentFields(id string, fields map[string]any) error {
	fieldsJSON, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE documents SET extracted_fields = ? WHERE id = ?`, string(fieldsJSON), id)
	return err
}

func (s *SQLiteStore) DeleteDocument(id string) error {
	doc, err := s.GetDocument(id)
	if err != nil {
		return err
	}

	// Delete associated facts
	_ = s.DeleteFactsByDocID(id)

	// Delete document record
	_, err = s.db.Exec(`DELETE FROM documents WHERE id = ?`, id)
	if err != nil {
		return err
	}

	// Delete physical file
	if doc.StoragePath != "" {
		_ = os.Remove(doc.StoragePath)
	}

	return nil
}

func (s *SQLiteStore) ListDocuments(householdID string, taxYear int) []model.TaxDocument {
	rows, err := s.db.Query(`SELECT id, household_id, doc_type, tax_year, description, processing_status, confidence, extracted_fields, storage_path, created_at FROM documents WHERE household_id = ? AND tax_year = ?`, householdID, taxYear)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var out []model.TaxDocument
	for rows.Next() {
		var d model.TaxDocument
		var fieldsJSON string
		_ = rows.Scan(&d.ID, &d.HouseholdID, &d.DocType, &d.TaxYear, &d.Description, &d.ProcessingStatus, &d.Confidence, &fieldsJSON, &d.StoragePath, &d.CreatedAt)
		_ = json.Unmarshal([]byte(fieldsJSON), &d.ExtractedFields)
		out = append(out, d)
	}
	return out
}

func (s *SQLiteStore) AddFacts(facts []model.TaxFact) ([]model.TaxFact, error) {
	now := time.Now().UTC()
	out := make([]model.TaxFact, 0, len(facts))
	for _, f := range facts {
		_, err := s.GetHousehold(f.HouseholdID)
		if err != nil {
			return nil, err
		}
		f.ID = fmt.Sprintf("fact_%d", time.Now().UnixNano())
		f.CreatedAt = now
		f.UpdatedAt = now

		_, err = s.db.Exec(
			`INSERT INTO facts (id, household_id, tax_year, fact_key, value_cents, source_doc_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			f.ID, f.HouseholdID, f.TaxYear, f.FactKey, f.ValueCents, f.SourceDocID, f.CreatedAt, f.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

func (s *SQLiteStore) ListFacts(householdID string, taxYear int) []model.TaxFact {
	rows, err := s.db.Query(`SELECT id, household_id, tax_year, fact_key, value_cents, source_doc_id, created_at, updated_at FROM facts WHERE household_id = ? AND tax_year = ?`, householdID, taxYear)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var out []model.TaxFact
	for rows.Next() {
		var f model.TaxFact
		_ = rows.Scan(&f.ID, &f.HouseholdID, &f.TaxYear, &f.FactKey, &f.ValueCents, &f.SourceDocID, &f.CreatedAt, &f.UpdatedAt)
		out = append(out, f)
	}
	return out
}

func (s *SQLiteStore) UpdateFactValue(id string, valueCents int64) (model.TaxFact, int64, error) {
	row := s.db.QueryRow(`SELECT value_cents FROM facts WHERE id = ?`, id)
	var before int64
	if err := row.Scan(&before); err != nil {
		if err == sql.ErrNoRows {
			return model.TaxFact{}, 0, ErrNotFound
		}
		return model.TaxFact{}, 0, err
	}

	_, err := s.db.Exec(`UPDATE facts SET value_cents = ?, updated_at = ? WHERE id = ?`, valueCents, time.Now().UTC(), id)
	if err != nil {
		return model.TaxFact{}, 0, err
	}

	// Fetch full fact for return
	row = s.db.QueryRow(`SELECT id, household_id, tax_year, fact_key, value_cents, source_doc_id, created_at, updated_at FROM facts WHERE id = ?`, id)
	var f model.TaxFact
	err = row.Scan(&f.ID, &f.HouseholdID, &f.TaxYear, &f.FactKey, &f.ValueCents, &f.SourceDocID, &f.CreatedAt, &f.UpdatedAt)
	return f, before, err
}

func (s *SQLiteStore) AddAuditEvent(event model.AuditEvent) model.AuditEvent {
	event.ID = fmt.Sprintf("audit_%d", time.Now().UnixNano())
	event.CreatedAt = time.Now().UTC()

	_, _ = s.db.Exec(
		`INSERT INTO audit (id, household_id, tax_year, kind, entity_id, message, before_cents, after_cents, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		event.ID, event.HouseholdID, event.TaxYear, event.Kind, event.EntityID, event.Message, event.BeforeCents, event.AfterCents, event.CreatedAt,
	)

	return event
}

func (s *SQLiteStore) ListAuditEvents(householdID string, taxYear int) []model.AuditEvent {
	out := []model.AuditEvent{}
	rows, err := s.db.Query(`SELECT id, household_id, tax_year, kind, entity_id, message, before_cents, after_cents, created_at FROM audit WHERE household_id = ? AND tax_year = ?`, householdID, taxYear)
	if err != nil {
		return out
	}
	defer rows.Close()

	for rows.Next() {
		var e model.AuditEvent
		_ = rows.Scan(&e.ID, &e.HouseholdID, &e.TaxYear, &e.Kind, &e.EntityID, &e.Message, &e.BeforeCents, &e.AfterCents, &e.CreatedAt)
		out = append(out, e)
	}
	return out
}

func (s *SQLiteStore) LastPersistError() string {
	return "" // SQLite handles its own persistence
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}
