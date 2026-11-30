package service

import (
	"testing"
	"time"

	"github.com/Afirdo06/dompet-api/internal/model"
	"github.com/Afirdo06/dompet-api/internal/store"
)

func baru(t *testing.T) *Service {
	t.Helper()
	st, err := store.Open("")
	if err != nil {
		t.Fatal(err)
	}
	tetap := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	return New(st, func() time.Time { return tetap })
}

func masuk(t *testing.T, s *Service, amount int, cat, date string) model.Transaction {
	t.Helper()
	tx, err := s.Create(model.Input{Type: model.Income, Amount: amount, Category: cat, Date: date})
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func keluar(s *Service, amount int, cat, date string) (model.Transaction, error) {
	return s.Create(model.Input{Type: model.Expense, Amount: amount, Category: cat, Date: date})
}

func TestPengeluaranTidakBolehMelebihiSaldo(t *testing.T) {
	s := baru(t)
	masuk(t, s, 500000, "gaji", "")
	if _, err := keluar(s, 75000, "makan", ""); err != nil {
		t.Fatalf("pengeluaran wajar harus lolos: %v", err)
	}
	_, err := keluar(s, 999999999, "makan", "")
	if !IsInsufficient(err) {
		t.Fatalf("harus InsufficientError, dapat %v", err)
	}
	if sum := s.Summarize(nil, nil); sum.Balance != 425000 {
		t.Errorf("saldo harus tetap 425000, dapat %d", sum.Balance)
	}
}

func TestValidasi(t *testing.T) {
	s := baru(t)
	kasus := map[string]model.Input{
		"jumlah nol":      {Type: model.Income, Amount: 0, Category: "gaji"},
		"jumlah negatif":  {Type: model.Income, Amount: -100, Category: "gaji"},
		"jenis salah":     {Type: "lain", Amount: 100, Category: "gaji"},
		"kategori kosong": {Type: model.Income, Amount: 100, Category: "  "},
		"tanggal salah":   {Type: model.Income, Amount: 100, Category: "gaji", Date: "kemarin"},
	}
	for nama, in := range kasus {
		_, err := s.Create(in)
		if _, ok := err.(*model.ValidationError); !ok {
			t.Errorf("%s: harus ValidationError, dapat %v", nama, err)
		}
	}
	// Pengeluaran negatif tidak boleh lolos hanya karena "tidak melebihi saldo".
	masuk(t, s, 1000, "gaji", "")
	if _, err := keluar(s, -50000, "makan", ""); err == nil || IsInsufficient(err) {
		t.Errorf("pengeluaran negatif harus ditolak sebagai validasi, dapat %v", err)
	}
}

func TestUpdateDanDeleteMenjagaSaldo(t *testing.T) {
	s := baru(t)
	gaji := masuk(t, s, 1000, "gaji", "")
	if _, err := keluar(s, 800, "sewa", ""); err != nil {
		t.Fatal(err)
	}

	if err := s.Delete(gaji.ID); !IsInsufficient(err) {
		t.Errorf("menghapus pemasukan yang sudah terpakai harus ditolak, dapat %v", err)
	}
	_, err := s.Update(gaji.ID, model.Input{Type: model.Income, Amount: 500, Category: "gaji"})
	if !IsInsufficient(err) {
		t.Errorf("menurunkan pemasukan di bawah pengeluaran harus ditolak, dapat %v", err)
	}
	naik, err := s.Update(gaji.ID, model.Input{Type: model.Income, Amount: 2000, Category: "gaji"})
	if err != nil {
		t.Fatal(err)
	}
	if naik.ID != gaji.ID || !naik.CreatedAt.Equal(gaji.CreatedAt) {
		t.Errorf("ID dan waktu dibuat harus dipertahankan: %+v", naik)
	}
	if _, err := s.Update(999, model.Input{Type: model.Income, Amount: 1, Category: "x"}); err != ErrNotFound {
		t.Errorf("ubah ID tak ada harus ErrNotFound, dapat %v", err)
	}
}

func TestRingkasan(t *testing.T) {
	s := baru(t)
	masuk(t, s, 500000, "gaji", "2026-11-01")
	keluar(s, 75000, "makan", "2026-11-02")

	sum := s.Summarize(nil, nil)
	if sum.TotalIncome != 500000 || sum.TotalExpense != 75000 || sum.Balance != 425000 {
		t.Fatalf("total salah: %+v", sum)
	}
	if sum.ExpenseRatio == nil || *sum.ExpenseRatio != 15.0 {
		t.Errorf("rasio harus 15.0, dapat %v", sum.ExpenseRatio)
	}
	if sum.AverageExpense == nil || *sum.AverageExpense != 75000 {
		t.Errorf("rata-rata harus 75000, dapat %v", sum.AverageExpense)
	}
	if sum.BalanceText != "Rp 425.000" {
		t.Errorf("BalanceText = %q", sum.BalanceText)
	}
	if len(sum.ExpenseByCategory) != 1 || sum.ExpenseByCategory[0].Percent != 100 {
		t.Errorf("rincian kategori salah: %+v", sum.ExpenseByCategory)
	}
}

func TestRingkasanKosong(t *testing.T) {
	sum := baru(t).Summarize(nil, nil)
	if sum.ExpenseRatio != nil || sum.AverageExpense != nil {
		t.Errorf("tanpa transaksi, rasio dan rata-rata harus null: %+v", sum)
	}
	if sum.ExpenseByCategory == nil {
		t.Error("ExpenseByCategory harus [] bukan null")
	}
}

func TestRasioTidakTerbuangPecahan(t *testing.T) {
	s := baru(t)
	masuk(t, s, 3, "gaji", "")
	keluar(s, 1, "makan", "")
	if r := s.Summarize(nil, nil).ExpenseRatio; r == nil || *r != 33.3 {
		t.Errorf("1 dari 3 harus 33.3%%, dapat %v", r)
	}
}

func TestListFilterDanHalaman(t *testing.T) {
	s := baru(t)
	masuk(t, s, 1000000, "gaji", "2026-10-01")
	keluar(s, 100, "makan", "2026-10-05")
	keluar(s, 200, "makan", "2026-11-05")
	keluar(s, 300, "transport", "2026-11-06")

	items, total := s.List(Filter{Type: model.Expense})
	if total != 3 || len(items) != 3 {
		t.Errorf("harus 3 pengeluaran, dapat total=%d len=%d", total, len(items))
	}
	items, _ = s.List(Filter{Category: "makan"})
	if len(items) != 2 {
		t.Errorf("kategori makan harus 2, dapat %d", len(items))
	}

	dari, _ := model.ParseDate("2026-11-01")
	items, total = s.List(Filter{From: &dari})
	if total != 2 {
		t.Errorf("sejak 1 Nov harus 2, dapat %d", total)
	}

	items, total = s.List(Filter{Limit: 1, Offset: 1})
	if total != 4 || len(items) != 1 {
		t.Errorf("halaman salah: total=%d len=%d", total, len(items))
	}
	items, _ = s.List(Filter{Offset: 50})
	if items == nil || len(items) != 0 {
		t.Errorf("offset melewati akhir harus [] kosong, dapat %v", items)
	}
}
