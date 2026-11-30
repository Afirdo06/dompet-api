package model

import (
	"strings"
	"testing"
	"time"
)

var sekarang = time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

func TestToTransactionNormalisasi(t *testing.T) {
	tx, err := Input{Type: Expense, Amount: 5000, Category: "  Makan Siang ", Note: " enak ", Date: "2026-11-02"}.ToTransaction(sekarang)
	if err != nil {
		t.Fatal(err)
	}
	if tx.Category != "makan siang" || tx.Note != "enak" {
		t.Errorf("normalisasi salah: %+v", tx)
	}
	if !tx.Date.Equal(time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("tanggal salah: %v", tx.Date)
	}
}

func TestToTransactionTanggalBawaanAdalahSekarang(t *testing.T) {
	tx, err := Input{Type: Income, Amount: 1, Category: "x"}.ToTransaction(sekarang)
	if err != nil || !tx.Date.Equal(sekarang) {
		t.Errorf("tanggal bawaan harus sekarang: %v %v", tx.Date, err)
	}
}

func TestToTransactionKesalahan(t *testing.T) {
	panjang := strings.Repeat("a", MaxCategory+1)
	kasus := map[string]struct {
		in    Input
		kolom string
	}{
		"jenis":         {Input{Type: "x", Amount: 1, Category: "a"}, "type"},
		"jumlah nol":    {Input{Type: Income, Amount: 0, Category: "a"}, "amount"},
		"jumlah besar":  {Input{Type: Income, Amount: MaxAmount + 1, Category: "a"}, "amount"},
		"kategori":      {Input{Type: Income, Amount: 1, Category: ""}, "category"},
		"kategori lama": {Input{Type: Income, Amount: 1, Category: panjang}, "category"},
		"catatan":       {Input{Type: Income, Amount: 1, Category: "a", Note: strings.Repeat("n", MaxNote+1)}, "note"},
		"tanggal":       {Input{Type: Income, Amount: 1, Category: "a", Date: "31/12/2026"}, "date"},
	}
	for nama, k := range kasus {
		_, err := k.in.ToTransaction(sekarang)
		ve, ok := err.(*ValidationError)
		if !ok {
			t.Errorf("%s: harus ValidationError, dapat %v", nama, err)
			continue
		}
		if _, ada := ve.Fields[k.kolom]; !ada {
			t.Errorf("%s: kolom %q harus ada di %v", nama, k.kolom, ve.Fields)
		}
	}
}

func TestSemuaKesalahanDilaporkanSekaligus(t *testing.T) {
	_, err := Input{}.ToTransaction(sekarang)
	ve := err.(*ValidationError)
	if len(ve.Fields) != 3 {
		t.Errorf("type, amount, category harus dilaporkan bersama: %v", ve.Fields)
	}
	if !strings.Contains(ve.Error(), "amount") {
		t.Errorf("pesan error kurang jelas: %s", ve.Error())
	}
}

func TestParseDateRFC3339(t *testing.T) {
	d, err := ParseDate("2026-11-02T10:00:00+07:00")
	if err != nil || d.Hour() != 3 {
		t.Errorf("harus dikonversi ke UTC (jam 3): %v %v", d, err)
	}
}
