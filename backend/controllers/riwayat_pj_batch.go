package controllers

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"toko-emas/middleware"
	"toko-emas/utils"
)

type aksiBatch struct {
	Waktu  time.Time `json:"waktu"`
	Aksi   string    `json:"aksi"`
	Detail string    `json:"detail"`
	Oleh   string    `json:"oleh"`
}

// barisBatch: ringkasan satu batch cuci (washing_jobs) atau lebur (melt_batches) beserta garis waktu aksinya.
type barisBatch struct {
	ID         int64       `json:"id"`
	Jenis      string      `json:"jenis"`
	Tanggal    time.Time   `json:"tanggal"`
	Status     string      `json:"status"`
	Jumlah     int         `json:"jumlah"`
	BeratAwal  float64     `json:"berat_awal"`
	BeratAkhir *float64    `json:"berat_akhir"` // cuci: berat sesudah dicuci; lebur: berat leburan kotor
	Susut      *float64    `json:"susut"`
	Pencuci    string      `json:"pencuci,omitempty"`
	Modal      *float64    `json:"modal,omitempty"`
	CukimBerat *float64    `json:"cukim_berat,omitempty"`
	CukimKarat string      `json:"cukim_karat,omitempty"`
	Catatan    string      `json:"catatan"`
	Pembuat    string      `json:"pembuat"`
	Aksi       []aksiBatch `json:"aksi"`
}

const batasBatchRiwayat = 200

// RiwayatPJBatch: riwayat per batch. Query: jenis (cuci|lebur, wajib), dari, sampai (tanggal mulai batch).
func RiwayatPJBatch(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := middleware.HanyaPeran(c, "pj", "owner", "super_admin"); !ok {
			return
		}
		jenis := c.Query("jenis")
		if jenis != "cuci" && jenis != "lebur" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "jenis harus cuci atau lebur"})
			return
		}
		syarat := []string{"1=1"}
		args := []interface{}{}
		if v := c.Query("dari"); v != "" {
			syarat = append(syarat, "b.start_date >= ?")
			args = append(args, v)
		}
		if v := c.Query("sampai"); v != "" {
			syarat = append(syarat, "b.start_date < DATE_ADD(?, INTERVAL 1 DAY)")
			args = append(args, v)
		}
		where := strings.Join(syarat, " AND ")

		var q, tabel string
		if jenis == "cuci" {
			tabel = "washing_jobs"
			q = `SELECT b.id, b.start_date, b.status, b.is_void, b.qty, b.weight_gram, b.washer_name, IFNULL(b.note,''), IFNULL(u.username,''),
			            (SELECT SUM(j.weight_after) FROM washing_job_items j WHERE j.job_id = b.id AND j.weight_after IS NOT NULL),
			            (SELECT SUM(IFNULL(j.weight_before, j.weight_system) - j.weight_after) FROM washing_job_items j WHERE j.job_id = b.id AND j.weight_after IS NOT NULL)
			     FROM washing_jobs b LEFT JOIN users u ON u.id = b.created_by
			     WHERE ` + where + ` ORDER BY b.id DESC LIMIT ?`
		} else {
			tabel = "melt_batches"
			q = `SELECT b.id, b.start_date, b.status, b.is_void, b.item_count, b.source_weight, '', IFNULL(b.note,''), IFNULL(u.username,''),
			            b.leburan_weight, b.source_weight - b.leburan_weight, b.modal, b.cukim_weight, IFNULL(b.cukim_karat,'')
			     FROM melt_batches b LEFT JOIN users u ON u.id = b.created_by
			     WHERE ` + where + ` ORDER BY b.id DESC LIMIT ?`
		}
		rows, err := db.Query(q, append(args, batasBatchRiwayat)...)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer rows.Close()

		hasil := []barisBatch{}
		urutan := map[int64]int{}
		ids := []interface{}{}
		for rows.Next() {
			b := barisBatch{Jenis: jenis, Aksi: []aksiBatch{}}
			var void bool
			var akhir, susut, modal, cukim sql.NullFloat64
			dest := []interface{}{&b.ID, &b.Tanggal, &b.Status, &void, &b.Jumlah, &b.BeratAwal, &b.Pencuci, &b.Catatan, &b.Pembuat, &akhir, &susut}
			if jenis == "lebur" {
				dest = append(dest, &modal, &cukim, &b.CukimKarat)
			}
			if err := rows.Scan(dest...); err != nil {
				utils.Gagal(c, err)
				return
			}
			if void {
				b.Status = "void"
			}
			if akhir.Valid {
				b.BeratAkhir = &akhir.Float64
			}
			if susut.Valid {
				b.Susut = &susut.Float64
			}
			if modal.Valid {
				b.Modal = &modal.Float64
			}
			if cukim.Valid {
				b.CukimBerat = &cukim.Float64
			}
			urutan[b.ID] = len(hasil)
			ids = append(ids, b.ID)
			hasil = append(hasil, b)
		}
		if err := rows.Err(); err != nil {
			utils.Gagal(c, err)
			return
		}
		if len(ids) > 0 {
			if err := isiAksiBatch(db, tabel, ids, urutan, hasil); err != nil {
				utils.Gagal(c, err)
				return
			}
		}
		c.JSON(http.StatusOK, hasil)
	}
}

// isiAksiBatch menempelkan garis waktu audit (waktu naik) ke tiap batch dalam satu query.
func isiAksiBatch(db *sql.DB, tabel string, ids []interface{}, urutan map[int64]int, hasil []barisBatch) error {
	rows, err := db.Query(`SELECT a.record_id, a.created_at, a.action, a.new_value, IFNULL(u.username,'')
		FROM audit_logs a LEFT JOIN users u ON u.id = a.user_id
		WHERE a.table_name = ? AND a.record_id IN (`+utils.Placeholders(len(ids))+`) ORDER BY a.id ASC`,
		append([]interface{}{tabel}, ids...)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ref int64
		var w sql.NullTime
		var action string
		var baru sql.NullString
		var a aksiBatch
		if err := rows.Scan(&ref, &w, &action, &baru, &a.Oleh); err != nil {
			return err
		}
		a.Waktu = w.Time
		if l, ok := labelAksiRiwayat[action]; ok {
			a.Aksi = l
		} else if action == "void" {
			a.Aksi = "Dibatalkan (void)"
		} else {
			a.Aksi = strings.ReplaceAll(action, "_", " ")
		}
		a.Detail = ringkasDetail(baru)
		if i, ok := urutan[ref]; ok {
			hasil[i].Aksi = append(hasil[i].Aksi, a)
		}
	}
	return rows.Err()
}

