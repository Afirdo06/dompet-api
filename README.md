# Dompet API

REST API pencatat keuangan pribadi (pemasukan dan pengeluaran) yang ditulis dengan **Go dan pustaka standar saja**, tanpa framework dan tanpa dependensi pihak ketiga.

[![CI](https://github.com/Afirdo06/dompet-api/actions/workflows/ci.yml/badge.svg)](https://github.com/Afirdo06/dompet-api/actions/workflows/ci.yml)

## Fitur
- CRUD transaksi, dengan filter (jenis, kategori, rentang tanggal) dan paginasi.
- Ringkasan: total pemasukan dan pengeluaran, saldo, rata-rata pengeluaran, rasio pengeluaran terhadap pemasukan, serta rincian pengeluaran per kategori.
- **Aturan saldo:** saldo tidak boleh negatif. Pengeluaran yang melebihi saldo ditolak, begitu juga mengubah atau menghapus pemasukan yang membuat saldo menjadi negatif.
- Validasi lengkap; semua kesalahan kolom dilaporkan sekaligus dalam satu respons.
- Penyimpanan ke berkas JSON secara atomik (tulis ke berkas sementara lalu rename), dengan pembatalan perubahan bila penulisan gagal.
- Bentuk error yang seragam, batas ukuran body 1 MiB, penolakan kolom JSON yang tidak dikenal, log terstruktur (`log/slog`), pemulihan dari panic, dan shutdown yang rapi.

## Struktur
```
cmd/server/          titik masuk program (konfigurasi, graceful shutdown)
internal/api/        rute HTTP, pengubah error ke status HTTP, middleware
internal/service/    aturan bisnis: saldo, filter, ringkasan
internal/store/      penyimpanan di memori + berkas JSON
internal/model/      tipe data dan validasi
internal/rupiah/     format "Rp 1.350.000"
```
Alur dependensi satu arah: `api` → `service` → `store` → `model`. Aturan bisnis tidak tahu apa pun tentang HTTP, dan penyimpanan tidak tahu apa pun tentang aturan bisnis.

## Menjalankan
Butuh Go 1.22 atau lebih baru.

```bash
go run ./cmd/server
```

Variabel lingkungan (opsional):

| Variabel | Bawaan | Keterangan |
|---|---|---|
| `ADDR` | `:8080` | alamat dengar |
| `DATA_FILE` | `data/dompet.json` | berkas penyimpanan; kosongkan agar hanya di memori |

Dengan Docker:

```bash
docker build -t dompet-api .
docker run -p 8080:8080 -v dompet-data:/data dompet-api
```

## Endpoint

| Metode | Path | Keterangan |
|---|---|---|
| `GET` | `/healthz` | cek hidup |
| `POST` | `/transactions` | buat transaksi (201) |
| `GET` | `/transactions` | daftar; query: `type`, `category`, `from`, `to`, `limit` (1-100, bawaan 20), `offset` |
| `GET` | `/transactions/{id}` | satu transaksi |
| `PUT` | `/transactions/{id}` | ganti isi transaksi |
| `DELETE` | `/transactions/{id}` | hapus (204) |
| `GET` | `/summary` | ringkasan; query: `from`, `to` |

`from` dan `to` berformat `YYYY-MM-DD` (atau RFC 3339); `to` ikut terhitung.

### Contoh

```bash
curl -X POST localhost:8080/transactions \
  -d '{"type":"income","amount":500000,"category":"gaji","date":"2026-11-01"}'

curl -X POST localhost:8080/transactions \
  -d '{"type":"expense","amount":75000,"category":"makan","note":"Makan siang"}'

curl localhost:8080/summary
```

```json
{
  "total_income": 500000,
  "income_count": 1,
  "total_expense": 75000,
  "expense_count": 1,
  "net": 425000,
  "balance": 425000,
  "balance_text": "Rp 425.000",
  "average_expense": 75000,
  "expense_ratio": 15,
  "expense_by_category": [{ "category": "makan", "total": 75000, "percent": 100 }]
}
```

### Kode status

| Status | `error.code` | Kapan |
|---|---|---|
| 400 | `bad_request` | JSON rusak, kolom tidak dikenal, ID bukan angka |
| 404 | `not_found` | transaksi tidak ada |
| 409 | `insufficient_balance` | operasi akan membuat saldo negatif |
| 413 | `too_large` | body lebih dari 1 MiB |
| 422 | `validation_error` | isi tidak valid; rincian per kolom ada di `error.fields` |

```json
{
  "error": {
    "code": "validation_error",
    "message": "data tidak valid",
    "fields": { "amount": "harus lebih dari nol", "category": "wajib diisi" }
  }
}
```

## Tes

```bash
go test -cover ./...
```

Tes mencakup validasi, aturan saldo (termasuk ubah dan hapus), ringkasan (termasuk kasus tanpa transaksi dan pembagian yang tidak boleh membuang pecahan), persistensi ke berkas, serta alur HTTP ujung ke ujung dengan `httptest`. CI menjalankannya dengan `-race`.

## Keputusan desain
- **Tanpa dependensi.** Sejak Go 1.22, `net/http` sudah mendukung metode dan parameter path (`GET /transactions/{id}`), jadi router pihak ketiga tidak diperlukan.
- **Jumlah uang disimpan sebagai `int` rupiah**, bukan `float64`, supaya tidak ada galat pembulatan. Float hanya dipakai untuk persentase dan rata-rata di ringkasan.
- **Satu mutex di lapisan service** menjaga pemeriksaan saldo dan penyimpanan tetap satu kesatuan, sehingga dua permintaan bersamaan tidak bisa sama-sama lolos dan membuat saldo negatif.
- **Penyimpanan JSON** dipilih agar proyek mudah dijalankan siapa saja. Lapisan `store` hanya dipakai lewat empat operasi kecil (`All`, `Get`, `Put`, `Delete`), jadi mudah diganti dengan MySQL atau PostgreSQL nanti.

## Lisensi
MIT, lihat [LICENSE](LICENSE).
