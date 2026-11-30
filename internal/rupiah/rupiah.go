// Package rupiah memformat bilangan bulat menjadi teks rupiah, misalnya "Rp 1.350.000".
package rupiah

import (
	"strconv"
	"strings"
)

// Format mengubah jumlah rupiah menjadi teks dengan pemisah ribuan titik.
// Jumlah negatif diberi tanda minus di depan: "-Rp 1.000".
func Format(jumlah int) string {
	negatif := jumlah < 0
	digit := strconv.FormatInt(abs(int64(jumlah)), 10)

	var b strings.Builder
	for i, r := range digit {
		if i > 0 && (len(digit)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}

	if negatif {
		return "-Rp " + b.String()
	}
	return "Rp " + b.String()
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
