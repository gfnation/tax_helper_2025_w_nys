package store

import (
	"os"
	"taxhelper/internal/model"
	"testing"
)

func TestSQLiteStore(t *testing.T) {
	dbPath := "test_taxhelper.db"
	defer os.Remove(dbPath)

	s, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("failed to create sqlite store: %v", err)
	}
	defer s.Close()

	// 1. Create Household
	h := s.CreateHousehold(2025, "married_filing_jointly", true, false)
	if h.ID == "" {
		t.Fatal("expected household ID to be set")
	}

	// 2. Get Household
	h2, err := s.GetHousehold(h.ID)
	if err != nil {
		t.Fatalf("failed to get household: %v", err)
	}
	if h2.FilingStatus != h.FilingStatus {
		t.Errorf("expected filing status %s, got %s", h.FilingStatus, h2.FilingStatus)
	}

	// 3. Create Document with Fields and StoragePath
	doc := model.TaxDocument{
		HouseholdID:     h.ID,
		DocType:         "w2",
		TaxYear:         2025,
		Description:     "Test W2",
		ExtractedFields: map[string]any{"w2_wages": int64(6000000)},
		StoragePath:     "/tmp/test.pdf",
	}
	doc, err = s.CreateDocument(doc)
	if err != nil {
		t.Fatalf("failed to create document: %v", err)
	}

	// 4. Get Document and Verify Fields
	doc2, err := s.GetDocument(doc.ID)
	if err != nil {
		t.Fatalf("failed to get document: %v", err)
	}
	// Note: JSON unmarshaling to map[string]any will turn integers into float64
	if val, ok := doc2.ExtractedFields["w2_wages"].(float64); !ok || int64(val) != 6000000 {
		t.Errorf("expected wages 6000000, got %v", doc2.ExtractedFields["w2_wages"])
	}
	if doc2.StoragePath != "/tmp/test.pdf" {
		t.Errorf("expected storage path /tmp/test.pdf, got %s", doc2.StoragePath)
	}

	// 5. Add Facts
	facts := []model.TaxFact{
		{
			HouseholdID: h.ID,
			TaxYear:     2025,
			FactKey:     "w2_federal_wages",
			ValueCents:  100000,
			SourceDocID: doc.ID,
		},
	}
	added, err := s.AddFacts(facts)
	if err != nil {
		t.Fatalf("failed to add facts: %v", err)
	}
	if len(added) != 1 {
		t.Fatalf("expected 1 fact, got %d", len(added))
	}

	// 6. List Facts
	listed := s.ListFacts(h.ID, 2025)
	if len(listed) != 1 {
		t.Errorf("expected 1 listed fact, got %d", len(listed))
	}

	// 7. Update Fact
	updated, before, err := s.UpdateFactValue(added[0].ID, 200000)
	if err != nil {
		t.Fatalf("failed to update fact: %v", err)
	}
	if before != 100000 {
		t.Errorf("expected before 100000, got %d", before)
	}
	if updated.ValueCents != 200000 {
		t.Errorf("expected updated 200000, got %d", updated.ValueCents)
	}

	// 8. Audit Event
	s.AddAuditEvent(model.AuditEvent{
		HouseholdID: h.ID,
		TaxYear:     2025,
		Kind:        "test",
		Message:     "test message",
	})
	audits := s.ListAuditEvents(h.ID, 2025)
	if len(audits) != 1 {
		t.Errorf("expected 1 audit event, got %d", len(audits))
	}
}
