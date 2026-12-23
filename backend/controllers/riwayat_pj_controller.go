package controllers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"toko-emas/middleware"
	"toko-emas/utils"
)

// jenisRiwayatPJ: jenis riwayat -> syarat SQL atas audit_logs (aksi yang dicatat tiap menu).
var jenisRiwayatPJ = map[string]string{
	"cuci":     `(a.action LIKE 'cuci\_%' OR (a.action = 'void' AND a.table_name = 'washing_jobs'))`,
	"lebur":    `(a.action LIKE 'lebur%' OR a.action = 'cukim' OR (a.action = 'void' AND a.table_name = 'melt_batches'))`,
	"service":  `(a.action LIKE 'service\_%' OR (a.action = 'void' AND a.table_name = 'service_jobs'))`,
	"talangan": `a.action LIKE 'talangan%'`,
}

var labelAksiRiwayat = map[string]string{
	"cuci_antre":          "Masuk antrean cuci",
	"cuci_antre_batal":    "Ditarik dari antrean cuci (kembali ke back office)",
	"cuci_mulai":          "Pekerjaan cuci dibuat",
	"cuci_kirim":          "Dikirim ke pencuci",
	"cuci_selesai":        "Selesai cuci",
	"cuci_batal_kembali":  "Cuci dibatalkan (barang kembali ke antrean cuci)",
	"lebur_antre":         "Masuk antrean lebur",
	"lebur_antre_batal":   "Ditarik dari antrean lebur (kembali ke back office)",
	"lebur_mulai":         "Batch lebur dibuat",
	"leburan_kotor":       "Leburan kotor dicatat",
	"cukim":               "Cukim dicatat",
	"lebur_undo":          "Langkah lebur dibatalkan",
	"lebur_batal_kembali": "Lebur dibatalkan (barang kembali ke antrean lebur)",

	"service_terima":         "Service diterima di toko",
	"service_kirim_bo":       "Service dikirim ke back office",
	"service_terima_bo":      "Service diterima di back office",
	"service_belum_sampai":   "Service ditandai belum sampai",
	"service_proses":         "Service diproses",
	"service_selesai":        "Service selesai",
	"service_terima_kembali": "Hasil service diterima kembali di back office",
	"service_belum_kembali":  "Hasil service ditandai belum kembali",
	"service_oper":           "Service dioper ke toko",
	"service_terima_toko":    "Service diterima di toko",
	"service_diambil":        "Service diambil pelanggan",

	"talangan_baru":                  "Talangan masuk dicatat (langsung ke back office)",
	"talangan_keluar_baru":           "Barang kita dari BP dicatat (langsung ke back office)",
	"talangan_kirim_bo":              "Talangan dibawa ke back office",
	"talangan_belum_sampai":          "Talangan ditandai belum sampai",
	"talangan_terima_bo":             "Talangan diterima di back office",
	"talangan_koreksi_fisik":         "Berat/kadar talangan dikoreksi",
	"talangan_koreksi_harga":         "Harga talangan dikoreksi",
	"talangan_tukar_baru":            "Penukaran talangan dibuat",
	"talangan_tukar_terima_pj":       "Uang penukaran diterima PJ",
	"talangan_tukar_setor":           "Uang penukaran diserahkan ke back office",
	"talangan_tukar_transfer":        "Uang penukaran ditransfer",
	"talangan_tukar_koreksi_nominal": "Nominal penukaran dikoreksi",
}

var labelDetailRiwayat = []struct{ kunci, label string }{
	{"pencuci", "Pencuci"}, {"jumlah", "Jumlah"}, {"dikembalikan", "Dikembalikan"}, {"susut", "Susut (g)"},
	{"sisa", "Sisa"}, {"alasan", "Alasan"}, {"reason", "Alasan"}, {"note", "Catatan"}, {"catatan", "Catatan"},
	{"nominal", "Nominal"}, {"saldo", "Saldo"}, {"harga_beli", "Harga"}, {"bp", "BP"}, {"dari", "Dari status"}, {"stok_id", "Stok"},
	{"nama_barang", "Barang"}, {"queued_date", "Tanggal antre"},
}

var uangRiwayat = map[string]bool{"nominal": true, "saldo": true, "harga_beli": true}

type barisRiwayatPJ struct {
	ID     int64     `json:"id"`
	Waktu  time.Time `json:"waktu"`
	Jenis  string    `json:"jenis"`
	Aksi   string    `json:"aksi"`
	Tabel  string    `json:"tabel"`
	Ref    int64     `json:"ref"`
	Detail string    `json:"detail"`
	Oleh   string    `json:"oleh"`
}

func jenisDariAksi(action, tabel string) string {
	switch {
	case strings.HasPrefix(action, "cuci"), tabel == "washing_jobs":
		return "cuci"
	case strings.HasPrefix(action, "lebur"), action == "cukim", tabel == "melt_batches":
		return "lebur"
	case strings.HasPrefix(action, "service"), tabel == "service_jobs":
		return "service"
	}
	return "talangan"
}

// bulatRiwayat membulatkan angka non-uang ke 3 desimal dan membersihkan trailing zero,
// misalnya 0.10000000000000009 -> "0.1", -0.010000000000000009 -> "-0.01", -0.0001 -> "0".
func bulatRiwayat(x float64) string {
	v := math.Round(x*1000) / 1000
	if v == 0 { // hindari "-0"
		v = 0
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func ringkasDetail(baru sql.NullString) string {
	if !baru.Valid || baru.String == "" {
		return ""
	}
	var m map[string]interface{}
	if json.Unmarshal([]byte(baru.String), &m) != nil {
		return ""
	}
	var bagian []string
	for _, k := range labelDetailRiwayat {
		v, ada := m[k.kunci]
		if !ada || v == nil || v == "" {
			continue
		}
		switch x := v.(type) {
		case float64:
			// %v memakai notasi ilmiah mulai 1 juta (1.1885e+07), jadi angka dicetak manual
			teks := strconv.FormatFloat(x, 'f', -1, 64)
			if uangRiwayat[k.kunci] {
				teks = utils.RupiahTeks(x)
			} else {
				teks = bulatRiwayat(x)
			}
			bagian = append(bagian, k.label+": "+teks)
		case string, bool:
			bagian = append(bagian, fmt.Sprintf("%s: %v", k.label, x))
		}
	}
	return strings.Join(bagian, " · ")
}

// RiwayatPJ: riwayat gabungan aksi cuci, lebur, service, dan talangan (diambil dari jejak audit).
// Filter: jenis (cuci|lebur|service|talangan), dari, sampai (tanggal), q (cari di aksi/ref).
func RiwayatPJ(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := middleware.HanyaPeran(c, "pj", "owner", "super_admin"); !ok {
			return
		}
		var syarat []string
		if j := c.Query("jenis"); j != "" {
			s, ok := jenisRiwayatPJ[j]
			if !ok {
				c.JSON(http.StatusBadRequest, gin.H{"error": "jenis tidak dikenal"})
				return
			}
			syarat = append(syarat, s)
		} else {
			semua := make([]string, 0, len(jenisRiwayatPJ))
			for _, s := range jenisRiwayatPJ {
				semua = append(semua, s)
			}
			syarat = append(syarat, "("+strings.Join(semua, " OR ")+")")
		}
		args := []interface{}{}
		if v := c.Query("dari"); v != "" {
			syarat = append(syarat, "a.created_at >= ?")
			args = append(args, v)
		}
		if v := c.Query("sampai"); v != "" {
			syarat = append(syarat, "a.created_at < DATE_ADD(?, INTERVAL 1 DAY)")
			args = append(args, v)
		}
		q := `SELECT a.id, a.created_at, a.action, a.table_name, a.record_id, a.new_value, IFNULL(u.username,'')
		      FROM audit_logs a LEFT JOIN users u ON u.id = a.user_id
		      WHERE ` + strings.Join(syarat, " AND ") + ` ORDER BY a.id DESC LIMIT 500`
		rows, err := db.Query(q, args...)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer rows.Close()
		hasil := []barisRiwayatPJ{}
		for rows.Next() {
			var b barisRiwayatPJ
			var action string
			var baru sql.NullString
			var w sql.NullTime
			if err := rows.Scan(&b.ID, &w, &action, &b.Tabel, &b.Ref, &baru, &b.Oleh); err != nil {
				utils.Gagal(c, err)
				return
			}
			b.Waktu = w.Time
			b.Jenis = jenisDariAksi(action, b.Tabel)
			if l, ok := labelAksiRiwayat[action]; ok {
				b.Aksi = l
			} else if action == "void" {
				b.Aksi = "Dibatalkan (void)"
			} else {
				b.Aksi = strings.ReplaceAll(action, "_", " ")
			}
			b.Detail = ringkasDetail(baru)
			hasil = append(hasil, b)
		}
		c.JSON(http.StatusOK, hasil)
	}
}
