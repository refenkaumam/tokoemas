package controllers

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"toko-emas/models"
)

// riwayat per batch: jenis wajib cuci/lebur, peran cabang ditolak, dan keduanya mengembalikan daftar (boleh kosong)
func TestRiwayatPJBatch(t *testing.T) {
	db := dbUji(t)
	mesin := func(role string) *gin.Engine {
		gin.SetMode(gin.TestMode)
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("claims", &models.Claims{UserID: 1, Username: "uji", Role: role})
			c.Next()
		})
		r.GET("/riwayat-pj/batch", RiwayatPJBatch(db))
		return r
	}
	if w := panggil(mesin("pj"), "GET", "/riwayat-pj/batch?jenis=service", ""); w.Code != http.StatusBadRequest {
		t.Errorf("jenis tak dikenal harus 400, dapat %d", w.Code)
	}
	if w := panggil(mesin("cabang"), "GET", "/riwayat-pj/batch?jenis=cuci", ""); w.Code != http.StatusForbidden {
		t.Errorf("cabang harus ditolak, dapat %d", w.Code)
	}
	for _, j := range []string{"cuci", "lebur"} {
		w := panggil(mesin("owner"), "GET", "/riwayat-pj/batch?jenis="+j+"&dari=2000-01-01&sampai=2100-01-01", "")
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", j, w.Code, w.Body.String())
		}
		var r []barisBatch
		jsonKe(t, w, &r)
		for _, b := range r {
			if b.Jenis != j || b.Aksi == nil {
				t.Errorf("baris batch %s tidak lengkap: %+v", j, b)
			}
		}
	}
}
