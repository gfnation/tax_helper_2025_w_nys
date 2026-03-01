package store

import (
	"taxhelper/internal/model"
)

type DataStore interface {
	CreateHousehold(taxYear int, filingStatus string, nyResidentFullYear bool, nycResident bool) model.Household
	GetHousehold(id string) (model.Household, error)

	CreateDocument(doc model.TaxDocument) (model.TaxDocument, error)
	GetDocument(id string) (model.TaxDocument, error)
	UpdateDocumentStatus(id, status string) (model.TaxDocument, error)
	UpdateDocumentFields(id string, fields map[string]any) error
	DeleteDocument(id string) error
	ListDocuments(householdID string, taxYear int) []model.TaxDocument

	AddFacts(facts []model.TaxFact) ([]model.TaxFact, error)
	DeleteFactsByDocID(docID string) error
	ListFacts(householdID string, taxYear int) []model.TaxFact
	UpdateFactValue(id string, valueCents int64) (model.TaxFact, int64, error)

	AddAuditEvent(event model.AuditEvent) model.AuditEvent
	ListAuditEvents(householdID string, taxYear int) []model.AuditEvent

	LastPersistError() string
}
