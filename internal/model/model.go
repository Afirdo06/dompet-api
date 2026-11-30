// Package model berisi bentuk data transaksi dan aturan validasinya.
package model

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Kind adalah jenis transaksi.
type Kind string

const (
	Income  Kind = "income"  // pemasukan
	Expense Kind = "expense" // pengeluaran
)

// Batas nilai yang diterima.
const (
	MaxAmount   = 1_000_000_000_000
	MaxCategory = 40
	MaxNote     = 200
)

// Transaction adalah satu catatan pemasukan atau pengeluaran.
type Transaction struct {
	ID        int       `json:"id"`
	Type      Kind      `json:"type"`
	Amount    int       `json:"amount"`
	Category  string    `json:"category"`
	Note      string    `json:"note,omitempty"`
	Date      time.Time `json:"date"`
	CreatedAt time.Time `json:"created_at"`
}

// Effect adalah pengaruh transaksi ke saldo: positif untuk pemasukan, negatif untuk pengeluaran.
func (t Transaction) Effect() int {
	if t.Type == Expense {
		return -t.Amount
	}
	return t.Amount
}

// Input adalah data yang dikirim klien untuk membuat atau mengubah transaksi.
type Input struct {
	Type     Kind   `json:"type"`
	Amount   int    `json:"amount"`
	Category string `json:"category"`
	Note     string `json:"note"`
	Date     string `json:"date"` // "2006-01-02" atau RFC 3339; kosong berarti sekarang
}

// ValidationError memuat daftar kesalahan per kolom.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+e.Fields[k])
	}
	return "data tidak valid (" + strings.Join(parts, "; ") + ")"
}

// ParseDate membaca tanggal "2006-01-02" (dianggap UTC) atau RFC 3339.
func ParseDate(s string) (time.Time, error) {
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("format tanggal harus YYYY-MM-DD atau RFC 3339")
	}
	return t.UTC(), nil
}

// ToTransaction memeriksa input lalu mengubahnya menjadi Transaction (ID belum diisi).
func (in Input) ToTransaction(now time.Time) (Transaction, error) {
	errs := map[string]string{}

	if in.Type != Income && in.Type != Expense {
		errs["type"] = `harus "income" atau "expense"`
	}
	if in.Amount <= 0 {
		errs["amount"] = "harus lebih dari nol"
	} else if in.Amount > MaxAmount {
		errs["amount"] = fmt.Sprintf("tidak boleh lebih dari %d", MaxAmount)
	}

	category := strings.ToLower(strings.TrimSpace(in.Category))
	switch {
	case category == "":
		errs["category"] = "wajib diisi"
	case utf8.RuneCountInString(category) > MaxCategory:
		errs["category"] = fmt.Sprintf("maksimal %d karakter", MaxCategory)
	}

	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > MaxNote {
		errs["note"] = fmt.Sprintf("maksimal %d karakter", MaxNote)
	}

	date := now.UTC()
	if strings.TrimSpace(in.Date) != "" {
		d, err := ParseDate(strings.TrimSpace(in.Date))
		if err != nil {
			errs["date"] = err.Error()
		} else {
			date = d
		}
	}

	if len(errs) > 0 {
		return Transaction{}, &ValidationError{Fields: errs}
	}
	return Transaction{
		Type:      in.Type,
		Amount:    in.Amount,
		Category:  category,
		Note:      note,
		Date:      date,
		CreatedAt: now.UTC(),
	}, nil
}
