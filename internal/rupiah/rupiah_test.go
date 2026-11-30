package rupiah

import "testing"

func TestFormat(t *testing.T) {
	tests := []struct {
		in   int
		want string
	}{
		{0, "Rp 0"},
		{50, "Rp 50"},
		{999, "Rp 999"},
		{1000, "Rp 1.000"},
		{75000, "Rp 75.000"},
		{500000, "Rp 500.000"},
		{1350000, "Rp 1.350.000"},
		{1000000000, "Rp 1.000.000.000"},
		{-1000, "-Rp 1.000"},
	}
	for _, tt := range tests {
		if got := Format(tt.in); got != tt.want {
			t.Errorf("Format(%d) = %q, ingin %q", tt.in, got, tt.want)
		}
	}
}
