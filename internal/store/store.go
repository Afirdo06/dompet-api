// Package store menyimpan transaksi di memori dan, bila diberi path, menuliskannya ke berkas JSON.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/Afirdo06/dompet-api/internal/model"
)

// ErrNotFound dikembalikan bila transaksi dengan ID tersebut tidak ada.
var ErrNotFound = errors.New("transaksi tidak ditemukan")

type snapshot struct {
	NextID       int                 `json:"next_id"`
	Transactions []model.Transaction `json:"transactions"`
}

// Store aman dipakai dari banyak goroutine.
type Store struct {
	mu     sync.RWMutex
	items  map[int]model.Transaction
	nextID int
	path   string // kosong = hanya di memori
}

// Open membuat store. Jika path tidak kosong dan berkasnya ada, isinya dimuat.
func Open(path string) (*Store, error) {
	s := &Store{items: map[int]model.Transaction{}, nextID: 1, path: path}
	if path == "" {
		return s, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("membaca %s: %w", path, err)
	}
	var snap snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, fmt.Errorf("mengurai %s: %w", path, err)
	}
	for _, t := range snap.Transactions {
		s.items[t.ID] = t
		if t.ID >= s.nextID {
			s.nextID = t.ID + 1
		}
	}
	if snap.NextID > s.nextID {
		s.nextID = snap.NextID
	}
	return s, nil
}

// All mengembalikan semua transaksi, terbaru dulu (tanggal, lalu ID).
func (s *Store) All() []model.Transaction {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Transaction, 0, len(s.items))
	for _, t := range s.items {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Date.Equal(out[j].Date) {
			return out[i].Date.After(out[j].Date)
		}
		return out[i].ID > out[j].ID
	})
	return out
}

// Get mengambil satu transaksi.
func (s *Store) Get(id int) (model.Transaction, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.items[id]
	if !ok {
		return model.Transaction{}, ErrNotFound
	}
	return t, nil
}

// Put menyimpan transaksi. ID 0 berarti transaksi baru dan akan diberi ID berikutnya.
// Jika penulisan ke berkas gagal, perubahan di memori dibatalkan.
func (s *Store) Put(t model.Transaction) (model.Transaction, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	prev, existed := s.items[t.ID]
	prevNext := s.nextID
	if t.ID == 0 {
		t.ID = s.nextID
		s.nextID++
	} else if !existed {
		return model.Transaction{}, ErrNotFound
	}
	s.items[t.ID] = t

	if err := s.flush(); err != nil {
		if existed {
			s.items[t.ID] = prev
		} else {
			delete(s.items, t.ID)
		}
		s.nextID = prevNext
		return model.Transaction{}, err
	}
	return t, nil
}

// Delete menghapus transaksi.
func (s *Store) Delete(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev, ok := s.items[id]
	if !ok {
		return ErrNotFound
	}
	delete(s.items, id)
	if err := s.flush(); err != nil {
		s.items[id] = prev
		return err
	}
	return nil
}

// flush menulis seluruh data secara atomik (tulis ke berkas sementara, lalu rename).
// Dipanggil saat s.mu sudah dikunci.
func (s *Store) flush() error {
	if s.path == "" {
		return nil
	}
	snap := snapshot{NextID: s.nextID, Transactions: make([]model.Transaction, 0, len(s.items))}
	for _, t := range s.items {
		snap.Transactions = append(snap.Transactions, t)
	}
	sort.Slice(snap.Transactions, func(i, j int) bool { return snap.Transactions[i].ID < snap.Transactions[j].ID })

	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".dompet-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}
