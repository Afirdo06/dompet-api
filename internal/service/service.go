// Package service berisi aturan bisnis Dompet: saldo tidak boleh negatif, ringkasan, dan filter.
package service

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/Afirdo06/dompet-api/internal/model"
	"github.com/Afirdo06/dompet-api/internal/rupiah"
	"github.com/Afirdo06/dompet-api/internal/store"
)

// ErrNotFound diteruskan dari store agar lapisan API tidak perlu mengimpor store.
var ErrNotFound = store.ErrNotFound

// InsufficientError dikembalikan bila sebuah operasi akan membuat saldo negatif.
type InsufficientError struct {
	Balance int // saldo saat ini
	Needed  int // saldo yang dibutuhkan agar operasi valid
}

func (e *InsufficientError) Error() string {
	return fmt.Sprintf("saldo tidak cukup: saldo tersedia %s, dibutuhkan %s",
		rupiah.Format(e.Balance), rupiah.Format(e.Needed))
}

// IsInsufficient memeriksa apakah err adalah InsufficientError.
func IsInsufficient(err error) bool {
	var e *InsufficientError
	return errors.As(err, &e)
}

// Service membungkus store dengan aturan bisnis. Semua operasi tulis diserialkan
// dengan satu mutex supaya pemeriksaan saldo dan penyimpanan tidak saling menyela.
type Service struct {
	mu  sync.Mutex
	st  *store.Store
	now func() time.Time
}

// New membuat Service. now dipakai untuk tanggal bawaan dan bisa diganti saat pengujian.
func New(st *store.Store, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{st: st, now: now}
}

func balanceOf(items []model.Transaction) int {
	total := 0
	for _, t := range items {
		total += t.Effect()
	}
	return total
}

// Create menambah transaksi baru. Pengeluaran ditolak bila melebihi saldo.
func (s *Service) Create(in model.Input) (model.Transaction, error) {
	t, err := in.ToTransaction(s.now())
	if err != nil {
		return model.Transaction{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	balance := balanceOf(s.st.All())
	if after := balance + t.Effect(); after < 0 {
		return model.Transaction{}, &InsufficientError{Balance: balance, Needed: t.Amount}
	}
	return s.st.Put(t)
}

// Get mengambil satu transaksi.
func (s *Service) Get(id int) (model.Transaction, error) {
	return s.st.Get(id)
}

// Update mengganti isi transaksi. Hasil akhirnya tidak boleh membuat saldo negatif.
func (s *Service) Update(id int, in model.Input) (model.Transaction, error) {
	t, err := in.ToTransaction(s.now())
	if err != nil {
		return model.Transaction{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	old, err := s.st.Get(id)
	if err != nil {
		return model.Transaction{}, err
	}
	t.ID = id
	t.CreatedAt = old.CreatedAt

	balance := balanceOf(s.st.All())
	if after := balance - old.Effect() + t.Effect(); after < 0 {
		return model.Transaction{}, &InsufficientError{Balance: balance, Needed: balance - after}
	}
	return s.st.Put(t)
}

// Delete menghapus transaksi. Menghapus pemasukan yang sudah terpakai ditolak.
func (s *Service) Delete(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	old, err := s.st.Get(id)
	if err != nil {
		return err
	}
	balance := balanceOf(s.st.All())
	if after := balance - old.Effect(); after < 0 {
		return &InsufficientError{Balance: balance, Needed: balance - after}
	}
	return s.st.Delete(id)
}

// Filter membatasi daftar transaksi. To bersifat eksklusif (awal hari berikutnya).
type Filter struct {
	Type     model.Kind
	Category string
	From     *time.Time
	To       *time.Time
	Limit    int
	Offset   int
}

func (f Filter) match(t model.Transaction) bool {
	if f.Type != "" && t.Type != f.Type {
		return false
	}
	if f.Category != "" && t.Category != f.Category {
		return false
	}
	if f.From != nil && t.Date.Before(*f.From) {
		return false
	}
	if f.To != nil && !t.Date.Before(*f.To) {
		return false
	}
	return true
}

// List mengembalikan satu halaman transaksi yang cocok dan total yang cocok.
func (s *Service) List(f Filter) ([]model.Transaction, int) {
	var matched []model.Transaction
	for _, t := range s.st.All() {
		if f.match(t) {
			matched = append(matched, t)
		}
	}
	total := len(matched)

	if f.Offset >= total {
		return []model.Transaction{}, total
	}
	matched = matched[f.Offset:]
	if f.Limit > 0 && f.Limit < len(matched) {
		matched = matched[:f.Limit]
	}
	return matched, total
}

// CategoryTotal adalah total pengeluaran satu kategori.
type CategoryTotal struct {
	Category string  `json:"category"`
	Total    int     `json:"total"`
	Percent  float64 `json:"percent"` // dari total pengeluaran, satu desimal
}

// Summary adalah ringkasan transaksi dalam rentang tanggal.
type Summary struct {
	TotalIncome       int             `json:"total_income"`
	IncomeCount       int             `json:"income_count"`
	TotalExpense      int             `json:"total_expense"`
	ExpenseCount      int             `json:"expense_count"`
	Net               int             `json:"net"`             // pemasukan - pengeluaran dalam rentang
	Balance           int             `json:"balance"`         // saldo keseluruhan, tidak terpengaruh filter
	BalanceText       string          `json:"balance_text"`    // saldo dalam format rupiah
	AverageExpense    *float64        `json:"average_expense"` // null bila belum ada pengeluaran
	ExpenseRatio      *float64        `json:"expense_ratio"`   // persen pengeluaran dari pemasukan; null bila belum ada pemasukan
	ExpenseByCategory []CategoryTotal `json:"expense_by_category"`
}

func round1(x float64) float64 { return math.Round(x*10) / 10 }

// Summarize menghitung ringkasan untuk transaksi pada rentang [from, to).
func (s *Service) Summarize(from, to *time.Time) Summary {
	all := s.st.All()
	sum := Summary{Balance: balanceOf(all), ExpenseByCategory: []CategoryTotal{}}
	sum.BalanceText = rupiah.Format(sum.Balance)

	filter := Filter{From: from, To: to}
	perCategory := map[string]int{}
	for _, t := range all {
		if !filter.match(t) {
			continue
		}
		if t.Type == model.Income {
			sum.TotalIncome += t.Amount
			sum.IncomeCount++
		} else {
			sum.TotalExpense += t.Amount
			sum.ExpenseCount++
			perCategory[t.Category] += t.Amount
		}
	}
	sum.Net = sum.TotalIncome - sum.TotalExpense

	// Pembagian dilakukan dalam float64 sejak awal; pembagian int akan membuang pecahan.
	if sum.ExpenseCount > 0 {
		v := round1(float64(sum.TotalExpense) / float64(sum.ExpenseCount))
		sum.AverageExpense = &v
	}
	if sum.TotalIncome > 0 {
		v := round1(float64(sum.TotalExpense) / float64(sum.TotalIncome) * 100)
		sum.ExpenseRatio = &v
	}
	for c, total := range perCategory {
		sum.ExpenseByCategory = append(sum.ExpenseByCategory, CategoryTotal{
			Category: c,
			Total:    total,
			Percent:  round1(float64(total) / float64(sum.TotalExpense) * 100),
		})
	}
	sort.Slice(sum.ExpenseByCategory, func(i, j int) bool {
		a, b := sum.ExpenseByCategory[i], sum.ExpenseByCategory[j]
		if a.Total != b.Total {
			return a.Total > b.Total
		}
		return a.Category < b.Category
	})
	return sum
}
