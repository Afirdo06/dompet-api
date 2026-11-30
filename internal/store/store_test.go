package store

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Afirdo06/dompet-api/internal/model"
)

func contoh(amount int, tgl string) model.Transaction {
	d, _ := model.ParseDate(tgl)
	return model.Transaction{Type: model.Income, Amount: amount, Category: "gaji", Date: d}
}

func TestPutGetDelete(t *testing.T) {
	s, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s.Put(contoh(100, "2026-11-01"))
	b, _ := s.Put(contoh(200, "2026-11-02"))
	if a.ID != 1 || b.ID != 2 {
		t.Fatalf("ID berurutan diharapkan 1,2; dapat %d,%d", a.ID, b.ID)
	}
	if got, _ := s.Get(2); got.Amount != 200 {
		t.Errorf("Get(2).Amount = %d", got.Amount)
	}
	if err := s.Delete(1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(1); !errors.Is(err, ErrNotFound) {
		t.Errorf("setelah dihapus harus ErrNotFound, dapat %v", err)
	}
	if err := s.Delete(99); !errors.Is(err, ErrNotFound) {
		t.Errorf("hapus ID tak ada harus ErrNotFound, dapat %v", err)
	}
	if _, err := s.Put(model.Transaction{ID: 99}); !errors.Is(err, ErrNotFound) {
		t.Errorf("ubah ID tak ada harus ErrNotFound, dapat %v", err)
	}
}

func TestAllUrutanTerbaruDulu(t *testing.T) {
	s, _ := Open("")
	s.Put(contoh(1, "2026-11-01"))
	s.Put(contoh(2, "2026-11-03"))
	s.Put(contoh(3, "2026-11-02"))
	all := s.All()
	if all[0].Amount != 2 || all[1].Amount != 3 || all[2].Amount != 1 {
		t.Errorf("urutan salah: %+v", all)
	}
}

func TestPersistensi(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "dompet.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Put(contoh(100, "2026-11-01"))
	s.Put(contoh(200, "2026-11-02"))
	s.Delete(2)

	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(s2.All()); n != 1 {
		t.Fatalf("setelah dimuat ulang harus 1 transaksi, dapat %d", n)
	}
	// ID tidak boleh dipakai ulang walau transaksi terakhir sudah dihapus.
	c, _ := s2.Put(contoh(300, "2026-11-05"))
	if c.ID != 3 {
		t.Errorf("ID berikutnya harus 3, dapat %d", c.ID)
	}
}
