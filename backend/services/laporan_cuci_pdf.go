package services

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

// BatasKadarTua: kadar mulai tua (K). Kadar di bawahnya dihitung kadar muda di rincian laporan cuci.
// Ubah angka ini bila batas kadar muda/tua di toko berbeda.
const BatasKadarTua = 13

// BarisLaporanCuci: satu barang di laporan cuci.
type BarisLaporanCuci struct {
	Nama   string
	Kadar  string
	Jumlah int
	Berat  float64
}

// HalamanLaporanCuci: satu lembar laporan (satu pencuci, atau antrean yang belum punya pencuci).
type HalamanLaporanCuci struct {
	Judul   string // contoh: "LAPORAN CUCI (ANTREAN)"
	Tanggal time.Time
	Pencuci string
	Baris   []BarisLaporanCuci
}

var namaHari = []string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
var namaBulan = []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

// TanggalIndonesia: "Senin, 30 November 2026".
func TanggalIndonesia(t time.Time) string {
	return fmt.Sprintf("%s, %d %s %d", namaHari[t.Weekday()], t.Day(), namaBulan[t.Month()], t.Year())
}

// KelasKadar mengelompokkan kadar emas: "muda" (di bawah BatasKadarTua), "tua", atau "lain" (perak, tanpa K, atau tidak terbaca).
func KelasKadar(karat string) string {
	k := strings.ToUpper(strings.TrimSpace(karat))
	if !strings.HasSuffix(k, "K") {
		return "lain"
	}
	n, err := strconv.Atoi(strings.TrimSuffix(k, "K"))
	if err != nil || n <= 0 {
		return "lain"
	}
	if n >= BatasKadarTua {
		return "tua"
	}
	return "muda"
}

func teksGram(v float64) string {
	return strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64) + " g"
}

// BuatPDFLaporanCuci menyusun PDF laporan cuci: satu halaman (atau lebih bila barangnya panjang) per HalamanLaporanCuci.
func BuatPDFLaporanCuci(halaman []HalamanLaporanCuci, user string) *fpdf.Fpdf {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(false, 15)
	pdf.SetTitle("Laporan Cuci", false)
	tr := pdf.UnicodeTranslatorFromDescriptor("")

	wib, _ := time.LoadLocation("Asia/Jakarta")
	dicetak := time.Now().In(wib).Format("2006-01-02 15:04")

	const x0, lebar, tinggi = 15.0, 180.0, 7.0
	kol := []float64{90, 25, 30, 35} // nama barang, jumlah, kadar, berat

	pdf.SetFooterFunc(func() {
		pdf.SetY(-12)
		pdf.SetFont("Helvetica", "I", 8)
		pdf.SetTextColor(100, 100, 100)
		pdf.CellFormat(0, 5, tr(fmt.Sprintf("Dicetak oleh %s pada %s - halaman %d", user, dicetak, pdf.PageNo())), "", 0, "C", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
	})

	sel := func(x, y, w, h float64, teks, align, gaya string, isi bool) {
		pdf.SetFont("Helvetica", gaya, 10)
		if isi {
			pdf.SetFillColor(240, 240, 236)
		}
		pdf.Rect(x, y, w, h, map[bool]string{true: "FD", false: "D"}[isi])
		pdf.SetXY(x+1.5, y)
		pdf.CellFormat(w-3, h, tr(teks), "", 0, align, false, 0, "")
	}
	kepalaTabel := func() {
		y := pdf.GetY()
		x := x0
		for i, j := range []string{"NAMA BARANG", "JMLH", "KADAR", "BERAT"} {
			sel(x, y, kol[i], tinggi, j, "C", "B", true)
			x += kol[i]
		}
		pdf.SetXY(x0, y+tinggi)
	}

	for _, h := range halaman {
		pdf.AddPage()
		pdf.SetDrawColor(60, 60, 60)
		pdf.SetLineWidth(0.3)

		// kepala: judul, hari/tanggal, pencuci
		y := pdf.GetY()
		pdf.Rect(x0, y, lebar, tinggi+2, "D")
		pdf.SetFont("Helvetica", "B", 13)
		pdf.SetXY(x0, y)
		pdf.CellFormat(lebar, tinggi+2, tr(h.Judul), "", 0, "C", false, 0, "")
		y += tinggi + 2
		pdf.Rect(x0, y, lebar, tinggi+1, "D")
		pdf.SetFont("Helvetica", "", 10)
		pdf.SetXY(x0+1.5, y)
		pdf.CellFormat(lebar/2, tinggi+1, tr("HARI/TGL/TH : "+TanggalIndonesia(h.Tanggal)), "", 0, "L", false, 0, "")
		pdf.SetXY(x0+lebar/2, y)
		pdf.CellFormat(lebar/2-1.5, tinggi+1, tr("PENCUCI : "+h.Pencuci), "", 0, "L", false, 0, "")
		pdf.SetXY(x0, y+tinggi+1)

		kepalaTabel()

		var jumlah, nMuda, nTua, nLain int
		var berat, bMuda, bTua, bLain float64
		for _, b := range h.Baris {
			if pdf.GetY()+tinggi > 297-15-tinggi*6 {
				pdf.AddPage()
				kepalaTabel()
			}
			y := pdf.GetY()
			x := x0
			nilai := []string{b.Nama, strconv.Itoa(b.Jumlah), b.Kadar, teksGram(b.Berat)}
			align := []string{"L", "C", "C", "R"}
			for i, v := range nilai {
				sel(x, y, kol[i], tinggi, v, align[i], "", false)
				x += kol[i]
			}
			pdf.SetXY(x0, y+tinggi)
			jumlah += b.Jumlah
			berat += b.Berat
			switch KelasKadar(b.Kadar) {
			case "muda":
				nMuda += b.Jumlah
				bMuda += b.Berat
			case "tua":
				nTua += b.Jumlah
				bTua += b.Berat
			default:
				nLain += b.Jumlah
				bLain += b.Berat
			}
		}

		baris := func(label, kadar string, n int, g float64, tebal bool) {
			if pdf.GetY()+tinggi > 297-15 {
				pdf.AddPage()
			}
			y := pdf.GetY()
			gaya := "I" // rincian: miring supaya terlihat turunan dari TOTAL
			if tebal {
				gaya = "B"
			}
			sel(x0, y, kol[0], tinggi, label, "L", gaya, tebal)
			sel(x0+kol[0], y, kol[1], tinggi, strconv.Itoa(n), "C", gaya, tebal)
			sel(x0+kol[0]+kol[1], y, kol[2], tinggi, kadar, "C", gaya, tebal)
			sel(x0+kol[0]+kol[1]+kol[2], y, kol[3], tinggi, teksGram(g), "R", gaya, tebal)
			pdf.SetXY(x0, y+tinggi)
		}
		pdf.Ln(3)
		baris("TOTAL (semua barang / semua berat)", "", jumlah, berat, true)
		batasMuda := strconv.Itoa(BatasKadarTua - 1)
		batasTua := strconv.Itoa(BatasKadarTua)
		// baris bernilai nol disembunyikan agar ringkasan tidak ramai
		// font PDF standard (cp1252) tidak punya simbol <= / >= (≤/≥), jadi pakai <= dan >=
		if nMuda > 0 {
			baris("    TOTAL KADAR MUDA", "<= "+batasMuda+"K", nMuda, bMuda, false)
		}
		if nTua > 0 {
			baris("    TOTAL KADAR TUA", ">= "+batasTua+"K", nTua, bTua, false)
		}
		if nLain > 0 {
			baris("    TOTAL KADAR LAIN (perak / tanpa K)", "", nLain, bLain, false)
		}
	}
	return pdf
}
