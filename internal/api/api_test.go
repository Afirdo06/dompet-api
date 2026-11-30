package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Afirdo06/dompet-api/internal/service"
	"github.com/Afirdo06/dompet-api/internal/store"
)

func server(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.Open("")
	if err != nil {
		t.Fatal(err)
	}
	tetap := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	return New(service.New(st, func() time.Time { return tetap }), nil).Handler()
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body bukan JSON: %v\n%s", err, rec.Body.String())
	}
	return m
}

func TestAlurLengkap(t *testing.T) {
	h := server(t)

	if rec := do(t, h, "GET", "/healthz", ""); rec.Code != 200 {
		t.Fatalf("healthz = %d", rec.Code)
	}

	rec := do(t, h, "POST", "/transactions", `{"type":"income","amount":500000,"category":"Gaji","date":"2026-11-01"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d: %s", rec.Code, rec.Body)
	}
	if loc := rec.Header().Get("Location"); loc != "/transactions/1" {
		t.Errorf("Location = %q", loc)
	}
	if body := decodeBody(t, rec); body["category"] != "gaji" {
		t.Errorf("kategori harus dinormalkan ke huruf kecil: %v", body["category"])
	}

	rec = do(t, h, "POST", "/transactions", `{"type":"expense","amount":75000,"category":"makan","note":"Makan siang"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create expense = %d: %s", rec.Code, rec.Body)
	}

	rec = do(t, h, "GET", "/summary", "")
	sum := decodeBody(t, rec)
	if sum["balance"] != float64(425000) || sum["expense_ratio"] != 15.0 || sum["balance_text"] != "Rp 425.000" {
		t.Errorf("ringkasan salah: %v", sum)
	}

	rec = do(t, h, "PUT", "/transactions/2", `{"type":"expense","amount":80000,"category":"makan"}`)
	if rec.Code != 200 {
		t.Fatalf("update = %d: %s", rec.Code, rec.Body)
	}

	rec = do(t, h, "GET", "/transactions?type=expense", "")
	list := decodeBody(t, rec)
	if meta := list["meta"].(map[string]any); meta["total"] != float64(1) {
		t.Errorf("meta salah: %v", meta)
	}

	if rec = do(t, h, "DELETE", "/transactions/2", ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete = %d", rec.Code)
	}
	if rec = do(t, h, "GET", "/transactions/2", ""); rec.Code != http.StatusNotFound {
		t.Errorf("get setelah delete = %d", rec.Code)
	}
}

func TestKodeStatusError(t *testing.T) {
	h := server(t)
	do(t, h, "POST", "/transactions", `{"type":"income","amount":1000,"category":"gaji"}`)

	kasus := []struct {
		nama, method, path, body string
		status                   int
		kode                     string
	}{
		{"jumlah negatif", "POST", "/transactions", `{"type":"income","amount":-5,"category":"x"}`, 422, "validation_error"},
		{"kolom asing", "POST", "/transactions", `{"type":"income","amount":5,"category":"x","admin":true}`, 400, "bad_request"},
		{"JSON rusak", "POST", "/transactions", `{`, 400, "bad_request"},
		{"body kosong", "POST", "/transactions", ``, 400, "bad_request"},
		{"dua objek", "POST", "/transactions", `{"type":"income","amount":5,"category":"x"}{}`, 400, "bad_request"},
		{"melebihi saldo", "POST", "/transactions", `{"type":"expense","amount":9999,"category":"x"}`, 409, "insufficient_balance"},
		{"ID bukan angka", "GET", "/transactions/abc", ``, 400, "bad_request"},
		{"ID tak ada", "GET", "/transactions/77", ``, 404, "not_found"},
		{"hapus tak ada", "DELETE", "/transactions/77", ``, 404, "not_found"},
		{"limit buruk", "GET", "/transactions?limit=0", ``, 422, "validation_error"},
		{"tanggal buruk", "GET", "/summary?from=besok", ``, 422, "validation_error"},
		{"jenis filter buruk", "GET", "/transactions?type=x", ``, 422, "validation_error"},
	}
	for _, k := range kasus {
		rec := do(t, h, k.method, k.path, k.body)
		if rec.Code != k.status {
			t.Errorf("%s: status %d, ingin %d (%s)", k.nama, rec.Code, k.status, rec.Body)
			continue
		}
		errObj, _ := decodeBody(t, rec)["error"].(map[string]any)
		if errObj["code"] != k.kode {
			t.Errorf("%s: kode %v, ingin %s", k.nama, errObj["code"], k.kode)
		}
	}
}

func TestRentangTanggalInklusif(t *testing.T) {
	h := server(t)
	do(t, h, "POST", "/transactions", `{"type":"income","amount":100,"category":"a","date":"2026-11-05"}`)
	do(t, h, "POST", "/transactions", `{"type":"income","amount":100,"category":"a","date":"2026-11-06"}`)

	rec := do(t, h, "GET", "/transactions?from=2026-11-05&to=2026-11-05", "")
	meta := decodeBody(t, rec)["meta"].(map[string]any)
	if meta["total"] != float64(1) {
		t.Errorf("to harus inklusif: total = %v", meta["total"])
	}
}

func TestPanicJadi500(t *testing.T) {
	a := New(nil, nil)
	h := a.recoverer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("uji") }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 500 {
		t.Errorf("panic harus jadi 500, dapat %d", rec.Code)
	}
}
