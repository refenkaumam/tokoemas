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
