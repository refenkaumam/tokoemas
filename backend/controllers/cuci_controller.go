package controllers

import (
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"toko-emas/middleware"
	"toko-emas/models"
	"toko-emas/services"
	"toko-emas/utils"
)

func CuciMulai(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaAdminOwner(c)
		if !ok {
			return
		}
		var req models.CuciMulaiRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "data tidak valid"})
			return
		}
		ids, _, ok := cuciIDsUnik(c, req.ItemIDs)
		if !ok {
			return
		}
		tgl, ok := utils.ParseTanggal(c, req.StartDate)
		if !ok {
			return
		}
		boID, err := services.IDBackOffice(db)
		if err != nil {
			utils.Gagal(c, err)
			return
		}

		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		items, ok := barangDiBO(c, tx, ids, boID)
		if !ok {
			return
		}
		note := strings.TrimSpace(req.Note)
		for _, id := range ids {
			it := items[id]
			result, err := tx.Exec(
				"UPDATE items SET status = 'cuci', washing_job_id = NULL WHERE id = ? AND status = 'tersedia' AND location_id = ?",
				it.ID, boID,
			)
			if err != nil {
				utils.Gagal(c, err)
				return
			}
			n, err := result.RowsAffected()
			if err != nil || n != 1 {
				utils.Gagal(c, fmt.Errorf("barang %s tidak berhasil dimasukkan ke antrean cuci", it.Name))
				return
			}
			if _, err := tx.Exec(
				"INSERT INTO washing_queue_items (item_id, queued_date, note, queued_by) VALUES (?,?,?,?)",
				it.ID, tgl, note, cl.UserID,
			); err != nil {
				utils.Gagal(c, err)
				return
			}
			services.CatatAudit(tx, middleware.Meta(c), "cuci_antre", "washing_queue_items", int64(it.ID), gin.H{
				"queued_date": tgl, "note": note,
			})
		}

		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{
			"message": fmt.Sprintf("%d barang masuk antrean cuci untuk dikelompokkan PJ", len(items)),
		})
	}
}

func CuciAntrian(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := middleware.HanyaPeran(c, "pj", "owner", "super_admin"); !ok {
			return
		}
		rows, err := db.Query(`
			SELECT i.id, IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), i.weight_gram,
			       i.origin_location_id, o.name, q.queued_date, q.note
			FROM washing_queue_items q
			JOIN items i ON i.id = q.item_id
			JOIN locations o ON o.id = i.origin_location_id
			WHERE i.is_void = FALSE AND i.status = 'cuci' AND i.washing_job_id IS NULL
			ORDER BY q.queued_date, q.created_at, i.id`)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer rows.Close()
		out := []models.CuciAntrianRow{}
		for rows.Next() {
			var r models.CuciAntrianRow
			if err := rows.Scan(&r.ID, &r.ItemNo, &r.ItemName, &r.Karat, &r.WeightGram,
				&r.OriginLocation, &r.Asal, &r.QueuedDate, &r.Note); err != nil {
				utils.Gagal(c, err)
				return
			}
			out = append(out, r)
		}
		if err := rows.Err(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}

func CuciAntrianBatal(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		_, ok := middleware.HanyaPeran(c, "pj", "owner", "super_admin")
		if !ok {
			return
		}
		var req models.CuciAntrianBatalRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "data tidak valid"})
			return
		}
		ids, args, ok := cuciIDsUnik(c, req.ItemIDs)
		if !ok {
			return
		}
		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		items, err := services.AmbilBarang(tx, ids)
		if err != nil {
			balasKesalahan(c, err)
			return
		}
		rows, err := tx.Query(
			`SELECT q.item_id FROM washing_queue_items q
			 JOIN items i ON i.id = q.item_id
			 WHERE q.item_id IN (`+utils.Placeholders(len(args))+`)
			   AND i.status = 'cuci' AND i.washing_job_id IS NULL AND i.is_void = FALSE
			 ORDER BY q.item_id FOR UPDATE`, args...)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		queued := map[int]bool{}
		for rows.Next() {
			var id int
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				utils.Gagal(c, err)
				return
			}
			queued[id] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			utils.Gagal(c, err)
			return
		}
		rows.Close()
		if len(queued) != len(ids) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ada barang yang bukan lagi dalam antrean cuci"})
			return
		}
		for _, id := range ids {
			it := items[id]
			if it.Status != "cuci" {
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("%s tidak lagi menunggu proses cuci", it.Name)})
				return
			}
			result, err := tx.Exec(
				"UPDATE items SET status = 'tersedia' WHERE id = ? AND status = 'cuci' AND washing_job_id IS NULL", id)
			if err != nil {
				utils.Gagal(c, err)
				return
			}
			n, err := result.RowsAffected()
			if err != nil || n != 1 {
				utils.Gagal(c, fmt.Errorf("barang %s tidak berhasil ditarik dari antrean cuci", it.Name))
				return
			}
			result, err = tx.Exec("DELETE FROM washing_queue_items WHERE item_id = ?", id)
			if err != nil {
				utils.Gagal(c, err)
				return
			}
			n, err = result.RowsAffected()
			if err != nil || n != 1 {
				utils.Gagal(c, fmt.Errorf("barang %s tidak berhasil dihapus dari antrean cuci", it.Name))
				return
			}
			services.CatatAudit(tx, middleware.Meta(c), "cuci_antre_batal", "items", int64(id), gin.H{"status": "tersedia"})
		}
		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("%d barang ditarik dari antrean cuci dan kembali tersedia", len(ids))})
	}
}

func CuciBuatBatch(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaPJ(c)
		if !ok {
			return
		}
		var req models.CuciBuatBatchRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "data tidak valid"})
			return
		}
		ids, args, ok := cuciIDsUnik(c, req.ItemIDs)
		if !ok {
			return
		}
		tgl, ok := utils.ParseTanggal(c, req.StartDate)
		if !ok {
			return
		}
		boID, err := services.IDBackOffice(db)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		items, err := services.AmbilBarang(tx, ids)
		if err != nil {
			balasKesalahan(c, err)
			return
		}
		rows, err := tx.Query(
			`SELECT q.item_id, q.note, i.origin_location_id
			 FROM washing_queue_items q
			 JOIN items i ON i.id = q.item_id
			 WHERE q.item_id IN (`+utils.Placeholders(len(args))+`)
			   AND i.status = 'cuci' AND i.washing_job_id IS NULL AND i.is_void = FALSE
			 ORDER BY q.item_id FOR UPDATE`, args...)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		type queuedItem struct {
			Note   string
			Origin int
		}
		queued := map[int]queuedItem{}
		for rows.Next() {
			var id int
			var q queuedItem
			if err := rows.Scan(&id, &q.Note, &q.Origin); err != nil {
				rows.Close()
				utils.Gagal(c, err)
				return
			}
			queued[id] = q
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			utils.Gagal(c, err)
			return
		}
		rows.Close()
		if len(queued) != len(ids) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ada barang yang tidak lagi dalam antrean cuci"})
			return
		}

		origin := 0
		group := make([]models.ItemRow, 0, len(ids))
		catatan := map[string]bool{}
		for _, id := range ids {
			it := items[id]
			q := queued[id]
			if it.Status != "cuci" || it.Location != boID {
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("%s tidak memenuhi syarat untuk dibentuk menjadi pekerjaan cuci", it.Name)})
				return
			}
			if origin == 0 {
				origin = q.Origin
			}
			group = append(group, it)
			if note := strings.TrimSpace(q.Note); note != "" {
				catatan[note] = true
			}
		}
		if note := strings.TrimSpace(req.Note); note != "" {
			catatan[note] = true
		}
		notes := make([]string, 0, len(catatan))
		for note := range catatan {
			notes = append(notes, note)
		}
		sort.Strings(notes)
		note := utils.BatasTeks(strings.Join(notes, "; "), 200)
		nama, berat, qty, karat := services.Ringkas(group)
		res, err := tx.Exec(
			`INSERT INTO washing_jobs (origin_location_id, item_name, weight_gram, karat, qty, washer_name, status, start_date, note, created_by)
			 VALUES (?,?,?,?,?,'','menunggu',?,?,?)`,
			origin, nama, berat, karat, qty, tgl, note, cl.UserID,
		)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		jobID, err := res.LastInsertId()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		for _, id := range ids {
			it := items[id]
			if _, err := tx.Exec(services.SQLStokItem, boID, "out", "cuci", it.Name, it.Weight, it.Karat,
				"Masuk antrean cuci", tgl, cl.UserID, it.ID); err != nil {
				utils.Gagal(c, err)
				return
			}
			result, err := tx.Exec(
				"UPDATE items SET washing_job_id = ? WHERE id = ? AND status = 'cuci' AND washing_job_id IS NULL", jobID, id)
			if err != nil {
				utils.Gagal(c, err)
				return
			}
			n, err := result.RowsAffected()
			if err != nil || n != 1 {
				utils.Gagal(c, fmt.Errorf("barang %s tidak berhasil dimasukkan ke pekerjaan cuci", it.Name))
				return
			}
			result, err = tx.Exec("DELETE FROM washing_queue_items WHERE item_id = ?", id)
			if err != nil {
				utils.Gagal(c, err)
				return
			}
			n, err = result.RowsAffected()
			if err != nil || n != 1 {
				utils.Gagal(c, fmt.Errorf("barang %s tidak berhasil dikeluarkan dari antrean cuci", it.Name))
				return
			}
		}
		services.CatatAudit(tx, middleware.Meta(c), "cuci_mulai", "washing_jobs", jobID, gin.H{
			"jumlah": len(ids), "berat": berat, "items": ids,
		})
		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{
			"id": jobID, "message": fmt.Sprintf("%d barang dibentuk menjadi pekerjaan cuci #%d", len(ids), jobID),
		})
	}
}

func cuciIDsUnik(c *gin.Context, itemIDs []int) ([]int, []interface{}, bool) {
	if len(itemIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "pilih minimal satu barang"})
		return nil, nil, false
	}
	if len(itemIDs) > 300 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "maksimal 300 barang sekali proses"})
		return nil, nil, false
	}
	ids := make([]int, 0, len(itemIDs))
	seen := map[int]bool{}
	for _, id := range itemIDs {
		if id <= 0 || seen[id] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "barang tidak valid atau dipilih lebih dari sekali"})
			return nil, nil, false
		}
		seen[id] = true
		ids = append(ids, id)
	}
	sort.Ints(ids)
	args := make([]interface{}, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	return ids, args, true
}

// ---------- PJ: KIRIM KE PENCUCI ----------

func CuciSelesaiBarangLangsung(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		_, ok := middleware.HanyaPJ(c)
		if !ok {
			return
		}
		var req models.CuciSelesaiBarangLangsungRequest
		if err := c.ShouldBindJSON(&req); err != nil || len(req.ItemIDs) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "pilih minimal satu barang"})
			return
		}
		if len(req.ItemIDs) > 300 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "maksimal 300 barang sekali proses"})
			return
		}
		tgl, ok := utils.ParseTanggal(c, req.FinishDate)
		if !ok {
			return
		}
		boID, err := services.IDBackOffice(db)
		if err != nil {
			utils.Gagal(c, err)
			return
		}

		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		items, err := services.AmbilBarang(tx, req.ItemIDs)
		if err != nil {
			balasKesalahan(c, err)
			return
		}
		for _, it := range items {
			if it.Status != "cuci" {
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("%s tidak sedang dicuci", it.Name)})
				return
			}
		}
		ids := services.Kunci(items)
		args := make([]interface{}, 0, len(ids))
		for _, id := range ids {
			args = append(args, id)
		}
		var belum int
		tx.QueryRow(
			`SELECT COUNT(*) FROM items i JOIN washing_jobs w ON w.id = i.washing_job_id
			 WHERE i.id IN (`+utils.Placeholders(len(args))+`) AND w.status <> 'proses'`, args...,
		).Scan(&belum)
		if belum > 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ada barang yang belum dikirim ke pencuci, kirim dulu"})
			return
		}

		if err := services.SelesaiCuci(tx, ids, tgl, middleware.Meta(c), boID); err != nil {
			utils.Gagal(c, err)
			return
		}
		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("%d barang selesai dicuci, kembali ke stok back office (bersih)", len(items))})
	}
}

func CucianNotif(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl := c.MustGet("claims").(*models.Claims)
		n := 0
		if cl.Role == "pj" || cl.Role == "super_admin" {
			db.QueryRow(`
				SELECT
					(SELECT COUNT(DISTINCT w.id)
					 FROM washing_jobs w
					 JOIN items i ON i.washing_job_id = w.id AND i.status = 'cuci' AND i.is_void = FALSE
					 LEFT JOIN washing_job_items x ON x.job_id = w.id AND x.item_id = i.id
					 WHERE w.is_void = FALSE AND w.status IN ('menunggu','proses')
					   AND NOT (x.weight_before IS NOT NULL OR (w.status = 'proses' AND
					        NOT EXISTS (SELECT 1 FROM washing_job_items x0 WHERE x0.job_id = w.id))))
					+ (SELECT COUNT(*) FROM washing_queue_items q
					   JOIN items i ON i.id = q.item_id
					   WHERE i.status = 'cuci' AND i.washing_job_id IS NULL AND i.is_void = FALSE)
			`).Scan(&n)
		}
		c.JSON(http.StatusOK, gin.H{"badge": n})
	}
}

// batalkan pekerjaan cuci (hanya kalau belum ada barang yang selesai)
func CuciVoid(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaPeran(c, "pj", "super_admin")
		if !ok {
			return
		}
		id, ok := utils.IDParam(c)
		if !ok {
			return
		}
		reason, ok := utils.BacaAlasan(c)
		if !ok {
			return
		}

		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		var status string
		var isVoid bool
		err = tx.QueryRow("SELECT status, is_void FROM washing_jobs WHERE id = ? FOR UPDATE", id).Scan(&status, &isVoid)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "pekerjaan cuci tidak ditemukan"})
			return
		}
		if isVoid {
			c.JSON(http.StatusBadRequest, gin.H{"error": "sudah dibatalkan"})
			return
		}
		if status == "selesai" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "cuci sudah selesai, tidak bisa dibatalkan"})
			return
		}
		var selesaiN int
		tx.QueryRow("SELECT COUNT(*) FROM items WHERE washing_job_id = ? AND status <> 'cuci' AND is_void = FALSE", id).Scan(&selesaiN)
		if selesaiN > 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "sebagian barang sudah selesai dicuci, tidak bisa dibatalkan"})
			return
		}

		ids, err := services.AmbilIDs(tx, "SELECT id FROM items WHERE washing_job_id = ? AND status = 'cuci' FOR UPDATE", id)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		for _, itemID := range ids {
			tx.Exec(`UPDATE stock_movements SET is_void = TRUE, void_reason = ?
			         WHERE item_id = ? AND category = 'cuci' AND direction = 'out' AND is_void = FALSE
			         ORDER BY id DESC LIMIT 1`, reason, itemID)
			tx.Exec("UPDATE items SET washing_job_id = NULL, belum_sampai = FALSE, belum_sampai_note = NULL WHERE id = ?", itemID)
			// kembali ke antrean cuci (status tetap 'cuci'); ke back office hanya lewat tarik dari antrean
			if _, err := tx.Exec(
				`INSERT INTO washing_queue_items (item_id, queued_date, note, queued_by) VALUES (?,CURDATE(),?,?)
				 ON DUPLICATE KEY UPDATE queued_date = VALUES(queued_date), note = VALUES(note), queued_by = VALUES(queued_by)`,
				itemID, utils.BatasTeks(fmt.Sprintf("Batal cuci #%d: %s", id, reason), 200), cl.UserID,
			); err != nil {
				utils.Gagal(c, err)
				return
			}
		}
		tx.Exec("UPDATE washing_jobs SET is_void = TRUE, void_reason = ? WHERE id = ?", reason, id)
		services.CatatAudit(tx, middleware.Meta(c), "void", "washing_jobs", int64(id), gin.H{"reason": reason})

		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "cuci dibatalkan, barang kembali ke antrean cuci"})
	}
}

// ---------- PJ: KIRIM KE PENCUCI DENGAN BERAT AWAL ----------

func CuciKirim(db *sql.DB) gin.HandlerFunc {
	return kirimCuci(db, false)
}

func CuciKirimTerpilih(db *sql.DB) gin.HandlerFunc {
	return kirimCuci(db, true)
}

func kirimCuci(db *sql.DB, banyakPekerjaan bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaPJ(c)
		if !ok {
			return
		}
		jobID := 0
		if !banyakPekerjaan {
			id, ok := utils.IDParam(c)
			if !ok {
				return
			}
			jobID = id
		}
		var req models.CuciKirimRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "data tidak valid"})
			return
		}
		if len(req.Weights) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "pilih minimal satu barang"})
			return
		}
		if len(req.Weights) > 300 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "maksimal 300 barang sekali proses"})
			return
		}
		nama := strings.TrimSpace(req.WasherName)
		if nama == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "nama pencuci wajib diisi"})
			return
		}
		tgl, ok := utils.ParseTanggal(c, req.Date)
		if !ok {
			return
		}
		timbang := make(map[int]float64, len(req.Weights))
		ids := make([]int, 0, len(req.Weights))
		for _, w := range req.Weights {
			if w.ItemID <= 0 || w.Weight <= 0 || w.Weight > 100000 {
				c.JSON(http.StatusBadRequest, gin.H{"error": "berat awal harus lebih dari 0 dan maksimal 100000 gram"})
				return
			}
			if _, ada := timbang[w.ItemID]; ada {
				c.JSON(http.StatusBadRequest, gin.H{"error": "barang yang sama tidak boleh dipilih lebih dari sekali"})
				return
			}
			timbang[w.ItemID] = w.Weight
			ids = append(ids, w.ItemID)
		}

		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		args := make([]interface{}, 0, len(ids))
		for _, id := range ids {
			args = append(args, id)
		}
		rows, err := tx.Query(
			`SELECT i.id, i.item_name, i.weight_gram, i.washing_job_id, i.status, i.is_void,
			        w.status, w.is_void, x.weight_before,
			        EXISTS (SELECT 1 FROM washing_job_items x0 WHERE x0.job_id = w.id)
			 FROM items i
			 JOIN washing_jobs w ON w.id = i.washing_job_id
			 LEFT JOIN washing_job_items x ON x.job_id = w.id AND x.item_id = i.id
			 WHERE i.id IN (`+utils.Placeholders(len(args))+`)
			 ORDER BY w.id, i.id FOR UPDATE`, args...)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		type brg struct {
			ID           int
			Name         string
			Weight       float64
			JobID        int
			ItemStatus   string
			ItemVoid     bool
			JobStatus    string
			JobVoid      bool
			WeightBefore sql.NullFloat64
			AdaRiwayat   bool
		}
		items := make([]brg, 0, len(ids))
		for rows.Next() {
			var b brg
			if err := rows.Scan(&b.ID, &b.Name, &b.Weight, &b.JobID, &b.ItemStatus, &b.ItemVoid,
				&b.JobStatus, &b.JobVoid, &b.WeightBefore, &b.AdaRiwayat); err != nil {
				rows.Close()
				utils.Gagal(c, err)
				return
			}
			items = append(items, b)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			utils.Gagal(c, err)
			return
		}
		rows.Close()
		if len(items) != len(ids) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ada barang yang tidak ditemukan atau bukan barang cuci"})
			return
		}

		pekerjaan := make(map[int][]int)
		jobIDs := make([]int, 0)
		for _, it := range items {
			if jobID > 0 && it.JobID != jobID {
				c.JSON(http.StatusBadRequest, gin.H{"error": "barang bukan bagian dari pekerjaan cuci ini"})
				return
			}
			if it.JobVoid || (it.JobStatus != "menunggu" && it.JobStatus != "proses") {
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("pekerjaan cuci %d sudah selesai atau dibatalkan", it.JobID)})
				return
			}
			legacySudahDikirim := it.JobStatus == "proses" && !it.AdaRiwayat
			if it.ItemVoid || it.ItemStatus != "cuci" || it.WeightBefore.Valid || legacySudahDikirim {
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("%s sudah dikirim atau tidak lagi menunggu", it.Name)})
				return
			}
			if _, err := tx.Exec(
				`INSERT INTO washing_job_items
				 (job_id, item_id, weight_system, weight_before, washer_name, sent_date) VALUES (?,?,?,?,?,?)
				 ON DUPLICATE KEY UPDATE weight_before = VALUES(weight_before),
				 washer_name = VALUES(washer_name), sent_date = VALUES(sent_date)`,
				it.JobID, it.ID, it.Weight, timbang[it.ID], nama, tgl,
			); err != nil {
				utils.Gagal(c, err)
				return
			}
			if _, ada := pekerjaan[it.JobID]; !ada {
				jobIDs = append(jobIDs, it.JobID)
			}
			pekerjaan[it.JobID] = append(pekerjaan[it.JobID], it.ID)
		}
		sort.Ints(jobIDs)
		for _, id := range jobIDs {
			itemIDs := pekerjaan[id]
			if _, err := tx.Exec(
				"UPDATE washing_jobs SET status = 'proses', washer_name = ?, washer_sent_date = ?, sent_by = ? WHERE id = ?",
				nama, tgl, cl.UserID, id,
			); err != nil {
				utils.Gagal(c, err)
				return
			}
			services.CatatAudit(tx, middleware.Meta(c), "cuci_kirim", "washing_jobs", int64(id), gin.H{
				"pencuci": nama, "tanggal": tgl, "barang": itemIDs,
			})
		}

		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("%d barang dikirim ke pencuci %s", len(items), nama)})
	}
}

// ---------- PJ: SELESAI CUCI DENGAN BERAT SESUDAH ----------

func CuciSelesaiBarang(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		_, ok := middleware.HanyaPJ(c)
		if !ok {
			return
		}
		var req models.CuciSelesaiBarangRequest
		if err := c.ShouldBindJSON(&req); err != nil || len(req.Items) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "pilih minimal satu barang"})
			return
		}
		if len(req.Items) > 300 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "maksimal 300 barang sekali proses"})
			return
		}
		tgl, ok := utils.ParseTanggal(c, req.FinishDate)
		if !ok {
			return
		}
		sesudah := map[int]float64{}
		args := []interface{}{}
		for _, it := range req.Items {
			if it.Weight <= 0 || it.Weight > 100000 {
				c.JSON(http.StatusBadRequest, gin.H{"error": "berat sesudah harus lebih dari 0 dan maksimal 100000 gram"})
				return
			}
			if _, ada := sesudah[it.ItemID]; !ada {
				args = append(args, it.ItemID)
			}
			sesudah[it.ItemID] = it.Weight
		}

		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		rows, err := tx.Query(
			`SELECT i.id, i.item_name, i.status, IFNULL(i.washing_job_id,0), IFNULL(w.status,''), i.weight_gram,
			        IFNULL(x.weight_before, i.weight_gram),
			        (x.weight_before IS NOT NULL OR (w.status = 'proses' AND
			         NOT EXISTS (SELECT 1 FROM washing_job_items x0 WHERE x0.job_id = w.id)))
			 FROM items i
			 LEFT JOIN washing_jobs w ON w.id = i.washing_job_id
			 LEFT JOIN washing_job_items x ON x.job_id = i.washing_job_id AND x.item_id = i.id
			 WHERE i.is_void = FALSE AND i.id IN (`+utils.Placeholders(len(args))+`) FOR UPDATE`, args...)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		type brg struct {
			ID           int
			Name         string
			Status       string
			Job          int
			JobStatus    string
			Sistem       float64
			Awal         float64
			SudahDikirim bool
		}
		list := []brg{}
		for rows.Next() {
			var b brg
			if err := rows.Scan(&b.ID, &b.Name, &b.Status, &b.Job, &b.JobStatus, &b.Sistem, &b.Awal, &b.SudahDikirim); err != nil {
				rows.Close()
				utils.Gagal(c, err)
				return
			}
			list = append(list, b)
		}
		rows.Close()
		if len(list) != len(args) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ada barang yang tidak ditemukan"})
			return
		}

		for _, b := range list {
			if b.Status != "cuci" || !b.SudahDikirim {
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("%s belum dikirim ke pencuci atau tidak sedang dicuci", b.Name)})
				return
			}
		}

		jobs := map[int]bool{}
		var totalSusut float64
		for _, b := range list {
			after := sesudah[b.ID]
			if _, err := tx.Exec(
				`INSERT INTO washing_job_items (job_id, item_id, weight_system, weight_before, weight_after) VALUES (?,?,?,?,?)
				 ON DUPLICATE KEY UPDATE weight_after = VALUES(weight_after)`,
				b.Job, b.ID, b.Sistem, b.Awal, after,
			); err != nil {
				utils.Gagal(c, err)
				return
			}
			if _, err := tx.Exec(
				`UPDATE items SET weight_gram = ?, status = 'kembali', kembali_jenis = 'cuci_selesai', kondisi = 'bersih',
				        belum_sampai = FALSE, belum_sampai_note = NULL WHERE id = ?`, after, b.ID,
			); err != nil {
				utils.Gagal(c, err)
				return
			}
			totalSusut += b.Awal - after
			jobs[b.Job] = true
		}
		// dibulatkan 3 desimal supaya audit log tidak menyimpan float panjang (0.10000000000000009), dan tidak -0
		totalSusut = bulat3(totalSusut)
		if totalSusut == 0 {
			totalSusut = 0
		}
		for job := range jobs {
			var sisa int
			tx.QueryRow("SELECT COUNT(*) FROM items WHERE washing_job_id = ? AND status = 'cuci' AND is_void = FALSE", job).Scan(&sisa)
			if sisa == 0 {
				tx.Exec("UPDATE washing_jobs SET status = 'selesai', finish_date = ? WHERE id = ?", tgl, job)
			}
			services.CatatAudit(tx, middleware.Meta(c), "cuci_selesai", "washing_jobs", int64(job), gin.H{"sisa": sisa, "susut": totalSusut})
		}

		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"message": fmt.Sprintf("%d barang selesai dicuci (susut %.3f g), dikembalikan ke back office dan menunggu konfirmasi owner", len(list), totalSusut),
		})
	}
}

// ---------- PJ: BATAL CUCI / LEBUR, BARANG MENUNGGU KONFIRMASI BACK OFFICE ----------

func CuciKembali(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaPJ(c)
		if !ok {
			return
		}
		id, ok := utils.IDParam(c)
		if !ok {
			return
		}
		var req models.CuciKembaliRequest
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Reason) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "alasan wajib diisi"})
			return
		}
		alasan := strings.TrimSpace(req.Reason)
		tgl, ok := utils.ParseTanggal(c, req.Date)
		if !ok {
			return
		}

		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		var status string
		var isVoid bool
		err = tx.QueryRow("SELECT status, is_void FROM washing_jobs WHERE id = ? FOR UPDATE", id).Scan(&status, &isVoid)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "pekerjaan cuci tidak ditemukan"})
			return
		}
		if isVoid || (status != "menunggu" && status != "proses") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "pekerjaan cuci sudah selesai atau dibatalkan"})
			return
		}

		ids, err := services.AmbilIDs(tx, "SELECT id FROM items WHERE washing_job_id = ? AND status = 'cuci' AND is_void = FALSE FOR UPDATE", id)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		if len(ids) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "tidak ada barang yang masih di pencuci"})
			return
		}
		for _, itemID := range ids {
			if _, err := tx.Exec(
				`UPDATE items SET washing_job_id = NULL, belum_sampai = FALSE, belum_sampai_note = NULL WHERE id = ?`, itemID,
			); err != nil {
				utils.Gagal(c, err)
				return
			}
			// kembali ke antrean cuci (status tetap 'cuci', lepas dari pekerjaan); ke back office hanya lewat tarik dari antrean
			if _, err := tx.Exec(
				`INSERT INTO washing_queue_items (item_id, queued_date, note, queued_by) VALUES (?,?,?,?)
				 ON DUPLICATE KEY UPDATE queued_date = VALUES(queued_date), note = VALUES(note), queued_by = VALUES(queued_by)`,
				itemID, tgl, utils.BatasTeks(fmt.Sprintf("Batal cuci #%d: %s", id, alasan), 200), cl.UserID,
			); err != nil {
				utils.Gagal(c, err)
				return
			}
		}
		if _, err := tx.Exec(
			`UPDATE washing_jobs SET status = 'batal', cancel_reason = ?, cancelled_by = ?, cancelled_date = ?, cancel_returned = ?
			 WHERE id = ?`, utils.BatasTeks(alasan, 250), cl.UserID, tgl, len(ids), id,
		); err != nil {
			utils.Gagal(c, err)
			return
		}
		services.CatatAudit(tx, middleware.Meta(c), "cuci_batal_kembali", "washing_jobs", int64(id), gin.H{"alasan": alasan, "dikembalikan": len(ids)})

		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"message": fmt.Sprintf("cuci #%d dibatalkan, %d barang kembali ke antrean cuci", id, len(ids)),
		})
	}
}

func CucianBarang(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := middleware.BolehLihatLebur(c); !ok {
			return
		}
		rows, err := db.Query(`
			SELECT i.id, IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), i.weight_gram, o.name,
			       w.id, w.status,
			       IF(x.weight_before IS NULL, '', COALESCE(NULLIF(x.washer_name,''), IFNULL(w.washer_name,''))),
			       w.start_date,
			       IF(x.weight_before IS NULL, NULL, COALESCE(x.sent_date, w.washer_sent_date)),
			       IFNULL(x.weight_before, i.weight_gram),
			       (x.weight_before IS NOT NULL OR (w.status = 'proses' AND
			        NOT EXISTS (SELECT 1 FROM washing_job_items x0 WHERE x0.job_id = w.id)))
			FROM items i
			JOIN washing_jobs w ON w.id = i.washing_job_id
			JOIN locations o ON o.id = i.origin_location_id
			LEFT JOIN washing_job_items x ON x.job_id = w.id AND x.item_id = i.id
			WHERE i.is_void = FALSE AND i.status = 'cuci' AND w.is_void = FALSE
			  AND (x.weight_before IS NOT NULL OR (w.status = 'proses' AND
			       NOT EXISTS (SELECT 1 FROM washing_job_items x0 WHERE x0.job_id = w.id)))
			ORDER BY w.id DESC, i.id`)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer rows.Close()

		out := []models.CucianBarangRow{}
		for rows.Next() {
			var r models.CucianBarangRow
			var sent sql.NullTime
			if err := rows.Scan(&r.ID, &r.ItemNo, &r.ItemName, &r.Karat, &r.WeightGram, &r.Asal,
				&r.JobID, &r.JobStatus, &r.Pencuci, &r.StartDate, &sent, &r.BeratAwal, &r.SudahDikirim); err != nil {
				utils.Gagal(c, err)
				return
			}
			r.SentDate = utils.PtrTime(sent)
			out = append(out, r)
		}
		c.JSON(http.StatusOK, out)
	}
}

// ---------- DAFTAR CUCI (dengan susut) ----------

func CuciList(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl := c.MustGet("claims").(*models.Claims)
		if !utils.TanggalOpsional(c, "from", "to") {
			return
		}
		q := `SELECT w.id, w.origin_location_id,
		             COALESCE((SELECT CASE WHEN COUNT(DISTINCT i.origin_location_id) > 1 THEN 'Campuran' ELSE MAX(o.name) END
		                       FROM items i JOIN locations o ON o.id = i.origin_location_id
		                       WHERE i.washing_job_id = w.id AND i.is_void = FALSE), l.name),
		             (SELECT COUNT(DISTINCT i.origin_location_id) > 1
		              FROM items i WHERE i.washing_job_id = w.id AND i.is_void = FALSE),
		             w.item_name, IFNULL(w.karat,''), w.weight_gram, w.qty,
		             COALESCE(NULLIF((SELECT GROUP_CONCAT(DISTINCT NULLIF(xp.washer_name,'') SEPARATOR ', ')
		                              FROM washing_job_items xp WHERE xp.job_id = w.id),''), w.washer_name),
		             w.status, w.start_date, w.finish_date, IFNULL(w.note,''),
		             (SELECT COUNT(*) FROM items i WHERE i.washing_job_id = w.id AND i.status = 'cuci' AND i.is_void = FALSE),
		             IFNULL(w.cancel_reason,''), IFNULL(w.cancel_returned,0),
		             IFNULL((SELECT SUM(x.weight_before) FROM washing_job_items x WHERE x.job_id = w.id AND x.weight_after IS NOT NULL),0),
		             IFNULL((SELECT SUM(x.weight_after) FROM washing_job_items x WHERE x.job_id = w.id),0)
		      FROM washing_jobs w JOIN locations l ON l.id = w.origin_location_id
		      WHERE w.is_void = FALSE`
		args := []interface{}{}
		if cl.Role == "cabang" {
			q += ` AND EXISTS (SELECT 1 FROM items own
			                   WHERE own.washing_job_id = w.id AND own.origin_location_id = ?
			                     AND own.is_void = FALSE)`
			args = append(args, cl.LocationID)
		}
		switch s := c.Query("status"); s {
		case "menunggu":
			q += ` AND EXISTS (
				SELECT 1 FROM items i
				LEFT JOIN washing_job_items x ON x.job_id = i.washing_job_id AND x.item_id = i.id
				WHERE i.washing_job_id = w.id AND w.status IN ('menunggu','proses')
				  AND i.status = 'cuci' AND i.is_void = FALSE
				  AND NOT (x.weight_before IS NOT NULL OR (w.status = 'proses' AND
				       NOT EXISTS (SELECT 1 FROM washing_job_items x0 WHERE x0.job_id = w.id)))
			)`
		case "proses":
			q += ` AND EXISTS (
				SELECT 1 FROM items i
				LEFT JOIN washing_job_items x ON x.job_id = i.washing_job_id AND x.item_id = i.id
				WHERE i.washing_job_id = w.id AND w.status = 'proses'
				  AND i.status = 'cuci' AND i.is_void = FALSE
				  AND (x.weight_before IS NOT NULL OR (w.status = 'proses' AND
				       NOT EXISTS (SELECT 1 FROM washing_job_items x0 WHERE x0.job_id = w.id)))
			)`
		case "selesai", "batal":
			q += " AND w.status = ?"
			args = append(args, s)
		case "aktif":
			q += " AND w.status NOT IN ('selesai','batal')"
		}
		// filter barang (nama, kadar, berat, asal) bekerja lewat barang di dalam pekerjaan
		if sy, sa := syaratBarang(c, "i", "IFNULL(x.weight_before, i.weight_gram)", "i.origin_location_id", true); sy != "" {
			q += ` AND EXISTS (SELECT 1 FROM items i LEFT JOIN washing_job_items x ON x.job_id = i.washing_job_id AND x.item_id = i.id
							   WHERE i.washing_job_id = w.id AND i.is_void = FALSE` + sy + ")"
			args = append(args, sa...)
		}
		if sy, sa := syaratTanggal(c, "w.start_date"); sy != "" {
			q += sy
			args = append(args, sa...)
		}
		if sy, sa := syaratOrang(c, "w.washer_name"); sy != "" {
			q += ` AND (IFNULL(w.washer_name,'') LIKE ? OR EXISTS (
				SELECT 1 FROM washing_job_items xp WHERE xp.job_id = w.id AND IFNULL(xp.washer_name,'') LIKE ?
			))`
			args = append(args, sa[0], sa[0])
		}
		q += " ORDER BY w.status ASC, w.id DESC LIMIT 200"

		rows, err := db.Query(q, args...)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer rows.Close()

		out := []models.CuciListRow{}
		for rows.Next() {
			var r models.CuciListRow
			var fin sql.NullTime
			if err := rows.Scan(&r.ID, &r.LocationID, &r.Cabang, &r.AsalCampuran, &r.ItemName, &r.Karat, &r.WeightGram, &r.Qty,
				&r.Washer, &r.Status, &r.StartDate, &fin, &r.Note, &r.Sisa, &r.CancelReason, &r.CancelReturned,
				&r.BeratAwalSelesai, &r.BeratSesudah); err != nil {
				utils.Gagal(c, err)
				return
			}
			r.FinishDate = utils.PtrTime(fin)
			r.Items = []models.CuciItemRow{}
			out = append(out, r)
		}
		if err := isiBarangCuci(db, out, c, c.Query("tampilkan_semua") == "true"); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}

// isiBarangCuci: isi daftar barang (nomor, nama, karat, berat awal dan sesudah) untuk tiap pekerjaan cuci.
func isiBarangCuci(db *sql.DB, jobs []models.CuciListRow, c *gin.Context, tampilkanSemua bool) error {
	if len(jobs) == 0 {
		return nil
	}
	idx, args := map[int]int{}, []interface{}{}
	for n, j := range jobs {
		idx[j.ID] = n
		args = append(args, j.ID)
	}
	syarat, argsBarang := "", []interface{}{}
	if !tampilkanSemua {
		syarat, argsBarang = syaratBarang(c, "i", "IFNULL(x.weight_before, i.weight_gram)", "i.origin_location_id", true)
	}
	cl := c.MustGet("claims").(*models.Claims)
	if cl.Role == "cabang" {
		syarat += " AND i.origin_location_id = ?"
		argsBarang = append(argsBarang, cl.LocationID)
	}
	args = append(args, argsBarang...)
	rows, err := db.Query(
		`SELECT i.washing_job_id, i.id, IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''),
			i.origin_location_id, o.name,
			IFNULL(x.weight_before, i.weight_gram), x.weight_after, i.status = 'cuci',
			(x.weight_before IS NOT NULL OR (w.status = 'proses' AND
			 NOT EXISTS (SELECT 1 FROM washing_job_items x0 WHERE x0.job_id = w.id)))
		 FROM items i
		 JOIN washing_jobs w ON w.id = i.washing_job_id
		 JOIN locations o ON o.id = i.origin_location_id
		 LEFT JOIN washing_job_items x ON x.job_id = i.washing_job_id AND x.item_id = i.id
		 WHERE i.is_void = FALSE AND i.washing_job_id IN (`+utils.Placeholders(len(idx))+`)`+syarat+` ORDER BY i.id`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var job int
		var it models.CuciItemRow
		var sesudah sql.NullFloat64
		if err := rows.Scan(&job, &it.ID, &it.ItemNo, &it.ItemName, &it.Karat, &it.OriginLocation, &it.Asal,
			&it.BeratAwal, &sesudah, &it.DiPencuci, &it.SudahDikirim); err != nil {
			return err
		}
		it.BeratSesudah = utils.PtrFloat(sesudah)
		jobs[idx[job]].Items = append(jobs[idx[job]].Items, it)
	}
	return rows.Err()
}
