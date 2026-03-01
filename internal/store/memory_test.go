package store

import (
	"path/filepath"
	"testing"

	"taxhelper/internal/model"
)

func TestPersistentStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.json")

	s, err := NewPersistentMemoryStore(path)
	if err != nil {
		t.Fatalf("init store: %v", err)
	}

	h := s.CreateHousehold(2025, "married_filing_jointly", true, false)
	doc, err := s.CreateDocument(model.TaxDocument{
		HouseholdID:      h.ID,
		DocType:          "w2",
		TaxYear:          2025,
		Description:      "W-2",
		ProcessingStatus: "done",
	})
	if err != nil {
		t.Fatalf("create doc: %v", err)
	}

	facts, err := s.AddFacts([]model.TaxFact{
		{
			HouseholdID: h.ID,
			TaxYear:     2025,
			FactKey:     "w2_federal_wages",
			ValueCents:  100_000_00,
			SourceDocID: doc.ID,
		},
	})
	if err != nil {
		t.Fatalf("add facts: %v", err)
	}
	if len(facts) != 1 {
		t.Fatalf("expected 1 fact")
	}

	reloaded, err := NewPersistentMemoryStore(path)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}

	gotDocs := reloaded.ListDocuments(h.ID, 2025)
	if len(gotDocs) != 1 {
		t.Fatalf("expected 1 doc after reload, got %d", len(gotDocs))
	}
	gotFacts := reloaded.ListFacts(h.ID, 2025)
	if len(gotFacts) != 1 {
		t.Fatalf("expected 1 fact after reload, got %d", len(gotFacts))
	}
}
