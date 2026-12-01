package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type transaction struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Amount      int64  `json:"amount"`
	Type        string `json:"type"`
	Category    string `json:"category"`
	Date        string `json:"date"`
}

type server struct {
	mu   sync.Mutex
	path string
	data []transaction
}

func newServer(path string) (*server, error) {
	s := &server{path: path, data: []transaction{}}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if err := json.NewDecoder(file).Decode(&s.data); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read transactions: %w", err)
	}
	if s.data == nil {
		s.data = []transaction{}
	}
	return s, nil
}

func (s *server) save() error {
	data, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0600)
}

func validTransaction(t transaction) bool {
	if strings.TrimSpace(t.Description) == "" || len(t.Description) > 100 {
		return false
	}
	if t.Amount <= 0 || (t.Type != "income" && t.Type != "expense") {
		return false
	}
	if strings.TrimSpace(t.Category) == "" || len(t.Category) > 40 {
		return false
	}
	_, err := time.Parse("2006-01-02", t.Date)
	return err == nil
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if origin == "http://localhost:5173" || origin == "http://127.0.0.1:5173" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
	}
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if r.URL.Path == "/api/transactions" {
		switch r.Method {
		case http.MethodGet:
			s.mu.Lock()
			defer s.mu.Unlock()
			writeJSON(w, http.StatusOK, s.data)
		case http.MethodPost:
			s.create(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	const prefix = "/api/transactions/"
	if strings.HasPrefix(r.URL.Path, prefix) && r.Method == http.MethodDelete {
		s.remove(w, strings.TrimPrefix(r.URL.Path, prefix))
		return
	}
	http.NotFound(w, r)
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var t transaction
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&t); err != nil {
		http.Error(w, "invalid transaction", http.StatusBadRequest)
		return
	}
	if !validTransaction(t) {
		http.Error(w, "description, positive amount, type, category, and valid date are required", http.StatusBadRequest)
		return
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		http.Error(w, "could not create transaction", http.StatusInternalServerError)
		return
	}
	t.ID = hex.EncodeToString(id)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = append([]transaction{t}, s.data...)
	if err := s.save(); err != nil {
		s.data = s.data[1:]
		http.Error(w, "could not save transaction", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *server) remove(w http.ResponseWriter, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, t := range s.data {
		if t.ID == id {
			removed := t
			s.data = append(s.data[:i], s.data[i+1:]...)
			if err := s.save(); err != nil {
				s.data = append(s.data, transaction{})
				copy(s.data[i+1:], s.data[i:])
				s.data[i] = removed
				http.Error(w, "could not save transaction", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	http.Error(w, "transaction not found", http.StatusNotFound)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func main() {
	s, err := newServer("data.json")
	if err != nil {
		log.Fatal(err)
	}
	log.Println("Money Budgeting API berjalan di http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", s))
}
