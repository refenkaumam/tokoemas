package controllers

import (
	"database/sql"
	"testing"
)

// angka besar tidak boleh jadi notasi ilmiah; uang diformat rupiah
func TestRingkasDetailAngkaBesar(t *testing.T) {
	got := ringkasDetail(sql.NullString{Valid: true, String: `{"nominal":11885000,"susut":2.5,"jumlah":3}`})
	want := "Jumlah: 3 · Susut (g): 2.5 · Nominal: Rp 11.885.000"
	if got != want {
		t.Errorf("dapat %q, mau %q", got, want)
	}
}

// angka non-uang dibulatkan 3 desimal: float panjang dibersihkan, trailing zero dihapus, -0 jadi 0
func TestRingkasDetailPembulatan(t *testing.T) {
	cases := []struct{ masuk, mau string }{
		{`{"susut":0.10000000000000009}`, "Susut (g): 0.1"},
		{`{"susut":-0.010000000000000009}`, "Susut (g): -0.01"},
		{`{"susut":-0.0001}`, "Susut (g): 0"},
	}
	for _, c := range cases {
		if got := ringkasDetail(sql.NullString{Valid: true, String: c.masuk}); got != c.mau {
			t.Errorf("ringkasDetail(%s) = %q, mau %q", c.masuk, got, c.mau)
		}
	}
}
