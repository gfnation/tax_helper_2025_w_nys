package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"taxhelper/internal/model"
)

var ErrNotFound = errors.New("not found")

type persistedState struct {
	Households map[string]model.Household   `json:"households"`
	Documents  map[string]model.TaxDocument `json:"documents"`
	Facts      map[string]model.TaxFact     `json:"facts"`
	Audit      map[string]model.AuditEvent  `json:"audit"`
}

type MemoryStore struct {
	mu sync.RWMutex

	households map[string]model.Household
	documents  map[string]model.TaxDocument
	facts      map[string]model.TaxFact
	audit      map[string]model.AuditEvent

	persistPath string
	persistErr  string
}

var _ DataStore = (*MemoryStore)(nil)

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		households: make(map[string]model.Household),
		documents:  make(map[string]model.TaxDocument),
		facts:      make(map[string]model.TaxFact),
		audit:      make(map[string]model.AuditEvent),
	}
}

func NewPersistentMemoryStore(path string) (*MemoryStore, error) {
	s := NewMemoryStore()
	s.persistPath = path
	if err := s.loadFromDisk(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *MemoryStore) CreateHousehold(taxYear int, filingStatus string, nyResidentFullYear bool, nycResident bool) model.Household {
	s.mu.Lock()
	defer s.mu.Unlock()

	id := fmt.Sprintf("hh_%d", time.Now().UnixNano())
	h := model.Household{
		ID:                 id,
		TaxYear:            taxYear,
		FilingStatus:       filingStatus,
		NYResidentFullYear: nyResidentFullYear,
		NYCResident:        nycResident,
		CreatedAt:          time.Now().UTC(),
	}
	s.households[id] = h
	_ = s.persistLocked()
	return h
}

func (s *MemoryStore) GetHousehold(id string) (model.Household, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	h, ok := s.households[id]
	if !ok {
		return model.Household{}, ErrNotFound
	}
	return h, nil
}

func (s *MemoryStore) CreateDocument(doc model.TaxDocument) (model.TaxDocument, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.households[doc.HouseholdID]; !ok {
		return model.TaxDocument{}, ErrNotFound
	}
	doc.ID = fmt.Sprintf("doc_%d", time.Now().UnixNano())
	doc.CreatedAt = time.Now().UTC()
	if doc.ProcessingStatus == "" {
		doc.ProcessingStatus = "done"
	}
	if doc.ExtractedFields == nil {
		doc.ExtractedFields = map[string]any{}
	}
	s.documents[doc.ID] = doc
	_ = s.persistLocked()
	return doc, nil
}

func (s *MemoryStore) GetDocument(id string) (model.TaxDocument, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	doc, ok := s.documents[id]
	if !ok {
		return model.TaxDocument{}, ErrNotFound
	}
	return doc, nil
}

func (s *MemoryStore) UpdateDocumentStatus(id, status string) (model.TaxDocument, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, ok := s.documents[id]
	if !ok {
		return model.TaxDocument{}, ErrNotFound
	}
	doc.ProcessingStatus = status
	s.documents[id] = doc
	_ = s.persistLocked()
	return doc, nil
}

func (s *MemoryStore) UpdateDocumentFields(id string, fields map[string]any) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, ok := s.documents[id]
	if !ok {
		return ErrNotFound
	}
	doc.ExtractedFields = fields
	s.documents[id] = doc
	_ = s.persistLocked()
	return nil
}

func (s *MemoryStore) DeleteDocument(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, ok := s.documents[id]
	if !ok {
		return ErrNotFound
	}

	// Delete associated facts
	for fid, f := range s.facts {
		if f.SourceDocID == id {
			delete(s.facts, fid)
		}
	}

	// Delete document record
	delete(s.documents, id)

	// Delete physical file
	if doc.StoragePath != "" {
		_ = os.Remove(doc.StoragePath)
	}

	_ = s.persistLocked()
	return nil
}

func (s *MemoryStore) ListDocuments(householdID string, taxYear int) []model.TaxDocument {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]model.TaxDocument, 0)
	for _, d := range s.documents {
		if d.HouseholdID == householdID && d.TaxYear == taxYear {
			out = append(out, d)
		}
	}
	return out
}

func (s *MemoryStore) AddFacts(facts []model.TaxFact) ([]model.TaxFact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	out := make([]model.TaxFact, 0, len(facts))
	for _, f := range facts {
		if _, ok := s.households[f.HouseholdID]; !ok {
			return nil, ErrNotFound
		}
		id := fmt.Sprintf("fact_%d", time.Now().UnixNano())
		f.ID = id
		f.CreatedAt = now
		f.UpdatedAt = now
		s.facts[id] = f
		out = append(out, f)
	}
	_ = s.persistLocked()
	return out, nil
}

func (s *MemoryStore) DeleteFactsByDocID(docID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for id, f := range s.facts {
		if f.SourceDocID == docID {
			delete(s.facts, id)
		}
	}
	_ = s.persistLocked()
	return nil
}

func (s *MemoryStore) ListFacts(householdID string, taxYear int) []model.TaxFact {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]model.TaxFact, 0)
	for _, f := range s.facts {
		if f.HouseholdID == householdID && f.TaxYear == taxYear {
			out = append(out, f)
		}
	}
	return out
}

func (s *MemoryStore) UpdateFactValue(id string, valueCents int64) (model.TaxFact, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, ok := s.facts[id]
	if !ok {
		return model.TaxFact{}, 0, ErrNotFound
	}
	before := f.ValueCents
	f.ValueCents = valueCents
	f.UpdatedAt = time.Now().UTC()
	s.facts[id] = f
	_ = s.persistLocked()
	return f, before, nil
}

func (s *MemoryStore) AddAuditEvent(event model.AuditEvent) model.AuditEvent {
	s.mu.Lock()
	defer s.mu.Unlock()

	event.ID = fmt.Sprintf("audit_%d", time.Now().UnixNano())
	event.CreatedAt = time.Now().UTC()
	s.audit[event.ID] = event
	_ = s.persistLocked()
	return event
}

func (s *MemoryStore) ListAuditEvents(householdID string, taxYear int) []model.AuditEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]model.AuditEvent, 0)
	for _, e := range s.audit {
		if e.HouseholdID == householdID && e.TaxYear == taxYear {
			out = append(out, e)
		}
	}
	return out
}

func (s *MemoryStore) LastPersistError() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.persistErr
}

func (s *MemoryStore) persistLocked() error {
	if s.persistPath == "" {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(s.persistPath), 0o755); err != nil {
		return err
	}

	snapshot := persistedState{
		Households: s.households,
		Documents:  s.documents,
		Facts:      s.facts,
		Audit:      s.audit,
	}
	payload, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		s.persistErr = err.Error()
		return err
	}
	if err := os.WriteFile(s.persistPath, payload, 0o644); err != nil {
		s.persistErr = err.Error()
		return err
	}
	s.persistErr = ""
	return nil
}

func (s *MemoryStore) loadFromDisk() error {
	if s.persistPath == "" {
		return nil
	}
	payload, err := os.ReadFile(s.persistPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		s.persistErr = err.Error()
		return err
	}

	var snapshot persistedState
	if err := json.Unmarshal(payload, &snapshot); err != nil {
		s.persistErr = err.Error()
		return err
	}
	if snapshot.Households != nil {
		s.households = snapshot.Households
	}
	if snapshot.Documents != nil {
		s.documents = snapshot.Documents
	}
	if snapshot.Facts != nil {
		s.facts = snapshot.Facts
	}
	if snapshot.Audit != nil {
		s.audit = snapshot.Audit
	}
	s.persistErr = ""
	return nil
}
