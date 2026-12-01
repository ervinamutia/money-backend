package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestTransactionAPI(t *testing.T) {
	s, err := newServer(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"description":"Gaji","amount":5000000,"type":"income","category":"Gaji","date":"2026-12-01"}`)
	create := httptest.NewRequest(http.MethodPost, "/api/transactions", bytes.NewReader(body))
	created := httptest.NewRecorder()
	s.ServeHTTP(created, create)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d: %s", created.Code, http.StatusCreated, created.Body)
	}
	var saved transaction
	if err := json.Unmarshal(created.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" {
		t.Fatal("created transaction has no id")
	}

	reloaded, err := newServer(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.data) != 1 || reloaded.data[0].ID != saved.ID {
		t.Fatal("transaction was not persisted")
	}

	invalid := httptest.NewRequest(http.MethodPost, "/api/transactions", bytes.NewReader([]byte(`{"description":"","amount":0}`)))
	invalidResult := httptest.NewRecorder()
	reloaded.ServeHTTP(invalidResult, invalid)
	if invalidResult.Code != http.StatusBadRequest {
		t.Fatalf("invalid create status = %d, want %d", invalidResult.Code, http.StatusBadRequest)
	}

	remove := httptest.NewRequest(http.MethodDelete, "/api/transactions/"+saved.ID, nil)
	removed := httptest.NewRecorder()
	reloaded.ServeHTTP(removed, remove)
	if removed.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d", removed.Code, http.StatusNoContent)
	}
	if len(reloaded.data) != 0 {
		t.Fatal("transaction was not deleted")
	}
}
