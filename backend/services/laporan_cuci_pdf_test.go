package services

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

func TestKelasKadar(t *testing.T) {
	cases := map[string]string{
		"8K": "muda", "12K": "muda", "13K": "tua", "17K": "tua", "18K": "tua", "24K": "tua", "18k": "tua",
		"925": "lain", "999": "lain", "": "lain", "K": "lain", "XK": "lain",
	}
	for in, want := range cases {
		if got := KelasKadar(in); got != want {
			t.Errorf("KelasKadar(%q) = %s, seharusnya %s", in, got, want)
		}
	}
}

func contohHalaman(n int) []HalamanLaporanCuci {
	h := HalamanLaporanCuci{Judul: "LAPORAN CUCI (PROSES)", Tanggal: time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC), Pencuci: "Pak Adip"}
	karat := []string{"8K", "17K", "18K", "925", "16K"}
	for i := 0; i < n; i++ {
		h.Baris = append(h.Baris, BarisLaporanCuci{Nama: "BRG-00001 Cincin contoh", Kadar: karat[i%len(karat)], Jumlah: 1, Berat: 2.5 + float64(i)/10})
	}
	return []HalamanLaporanCuci{h}
}

func pdfTeks(halaman []HalamanLaporanCuci) string {
	pdf := BuatPDFLaporanCuci(halaman, "pj1")
	pdf.SetCompression(false)
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return ""
	}
	return buf.String()
}

func TestPDFLaporanCuci(t *testing.T) {
	for _, n := range []int{1, 8, 60} {
		var buf bytes.Buffer
		if err := BuatPDFLaporanCuci(contohHalaman(n), "pj1").Output(&buf); err != nil {
			t.Fatalf("n=%d: %v", n, err)
		}
		if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF")) {
			t.Errorf("n=%d: bukan PDF", n)
		}
		if out := os.Getenv("PDF_UJI_OUT"); out != "" && n == 8 {
			os.WriteFile(out, buf.Bytes(), 0o644)
		}
	}
}

func TestPDFLaporanCuciLabelRincian(t *testing.T) {
	// contohHalaman(8) memuat kadar muda (8K), tua (17K, 18K, 16K), dan lain (925)
	teks := pdfTeks(contohHalaman(8))
	for _, label := range []string{"TOTAL \\(semua barang / semua berat\\)", "TOTAL KADAR MUDA", "TOTAL KADAR TUA", "TOTAL KADAR LAIN", "<= 12K", ">= 13K"} {
		if !strings.Contains(teks, label) {
			t.Errorf("PDF tidak memuat %q", label)
		}
	}
	// teks dengan kurung di-escape oleh PDF; pastikan label rincian lain tetap utuh
	if !strings.Contains(teks, "TOTAL KADAR LAIN \\(perak / tanpa K\\)") {
		t.Error("PDF tidak memuat label kadar lain lengkap")
	}
	// font PDF cp1252 tidak punya simbol ≤/≥, jadi tidak boleh tercetak
	if strings.Contains(teks, "≤") || strings.Contains(teks, "≥") {
		t.Error("PDF memuat simbol ≤/≥ yang tidak didukung font")
	}

	// baris bernilai nol disembunyikan: hanya 8K -> hanya kadar muda yang tampil
	muda := pdfTeks(contohHalaman(1))
	if !strings.Contains(muda, "TOTAL KADAR MUDA") || strings.Contains(muda, "TOTAL KADAR TUA") || strings.Contains(muda, "TOTAL KADAR LAIN") {
		t.Error("hanya baris kadar muda yang seharusnya tampil untuk barang 8K")
	}
}

func TestTanggalIndonesia(t *testing.T) {
	if got := TanggalIndonesia(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)); got != "Senin, 30 November 2026" {
		t.Errorf("got %q", got)
	}
}
