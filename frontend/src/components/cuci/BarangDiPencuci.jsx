import { useEffect, useState } from 'react'
import { api, unduh } from '../../services/api'
import { Download } from 'lucide-react'
import { hariIni, gram, toggleId } from '../../utils/format'
import { STATUS_CUCI } from '../../constants/cuci'
import { AnimatePresence } from 'motion/react'
import useAnimasiDaftar from '../../hooks/useAnimasiDaftar'
import AngkaBerjalan from '../common/AngkaBerjalan'
import BarisAnimasi from '../common/BarisAnimasi'
import BarisKosong from '../common/BarisKosong'
import Spinner from '../common/Spinner'

const formatGram = (v) => String(gram(v))
// berat bisa bertambah setelah cuci (pasang permata, patri), jadi susut negatif ditulis sebagai tambah
const teksSusut = (awal, sesudah) => (awal - sesudah < 0 ? `+${gram(sesudah - awal)} g (tambah)` : `${gram(awal - sesudah)} g`)
// koma desimal Indonesia (2,04) dibaca sebagai titik; format ganda seperti 1.2.3 atau 2,0,4 ditolak
const normalBerat = (v) => String(v ?? '').trim().replace(',', '.')
const polaBerat = /^\d+(\.\d+)?$/
const parseBerat = (v) => {
  const s = normalBerat(v)
  return polaBerat.test(s) ? Number(s) : NaN
}
const galatBerat = (v) => {
  const s = normalBerat(v)
  if (s === '') return 'Isi berat sesudah lebih dari 0 dan maksimal 100000 g'
  if (!polaBerat.test(s)) return 'Format berat tidak valid (pakai angka, contoh 2,04 atau 2.04)'
  const n = Number(s)
  if (n <= 0) return 'Berat sesudah harus lebih dari 0'
  if (n > 100000) return 'Berat sesudah maksimal 100000 g'
  return ''
}
const KUNCI_SEMENTARA = 'cuci-berat-sementara'

// penyimpanan sementara berat yang sudah diinput disimpan di browser supaya tidak hilang saat halaman dimuat ulang
function bacaSementara() {
  try {
    const d = JSON.parse(localStorage.getItem(KUNCI_SEMENTARA))
    if (d && Array.isArray(d.antrian) && d.sementara && typeof d.sementara === 'object') return d
  } catch {
    // abaikan bila penyimpanan tidak tersedia atau isinya rusak
  }
  return { antrian: null, sementara: {} }
}

// Kartu "Barang di Pencuci": daftar barang, pilih yang sudah kembali, isi berat sesudah satu per satu (Next),
// lalu selesai cuci. Barang yang sudah diinput masuk penyimpanan sementara (bisa diedit) dan hilang dari daftar.
// onMulai: bersihkan pesan; onSelesai(message): setelah tersimpan; onError(msg).
export default function BarangDiPencuci({ items, fp, statusF, locations, bisaCatat, onMulai, onSelesai, onError }) {
  const awal = useState(bacaSementara)[0]
  const [loading, setLoading] = useState(false)
  const [pilih, setPilih] = useState({})
  const [tglItem, setTglItem] = useState(hariIni())
  const [antrian, setAntrian] = useState(awal.antrian) // id barang yang sedang diinput beratnya (null = tidak sedang input)
  const [sementara, setSementara] = useState(awal.sementara) // id -> berat sesudah yang sudah diinput
  const [nilai, setNilai] = useState('') // isian barang yang sedang giliran
  const [editId, setEditId] = useState(null) // barang yang diinput ulang dari penyimpanan sementara
  const [pilihId, setPilihId] = useState(null) // barang yang dipilih PJ untuk diinput lebih dulu (null = urutan daftar)
  const [galat, setGalat] = useState('')

  const sedangInput = antrian !== null
  const siapCuci = (r) => r.job_status === 'proses' && r.sudah_dikirim
  const dalamAntrian = sedangInput ? items.filter((r) => antrian.includes(r.id) && siapCuci(r)) : []
  const sudahDiinput = dalamAntrian.filter((r) => sementara[r.id] !== undefined)
  const belumDiinput = dalamAntrian.filter((r) => sementara[r.id] === undefined)
  const giliran = editId !== null ? dalamAntrian.find((r) => r.id === editId) : belumDiinput.find((r) => r.id === pilihId) || belumDiinput[0]
  const barangLain = giliran ? belumDiinput.filter((r) => r.id !== giliran.id) : []
  const selesaiInput = sedangInput && dalamAntrian.length > 0 && belumDiinput.length === 0 && editId === null

  // memakai filter yang sama dengan Daftar Cuci di atas; barang yang sudah diinput beratnya disembunyikan
  const tampilItems = items.filter((r) => {
    if (sedangInput && sementara[r.id] !== undefined && antrian.includes(r.id)) return false
    const s = fp.q.trim().toLowerCase()
    const orang = fp.orang.trim().toLowerCase()
    const asal = locations.find((l) => String(l.id) === fp.asal)
    const mulai = r.start_date.slice(0, 10)
    return (
      (!s || r.item_name.toLowerCase().includes(s) || (r.item_no || '').toLowerCase().includes(s)) &&
      (!fp.karats?.length || fp.karats.includes(r.karat)) &&
      (!fp.berat_min || r.berat_awal >= Number(fp.berat_min)) &&
      (!fp.berat_max || r.berat_awal <= Number(fp.berat_max)) &&
      (!asal || r.asal === asal.name) &&
      (!fp.dari || mulai >= fp.dari) &&
      (!fp.sampai || mulai <= fp.sampai) &&
      (!orang || (r.washer_name || '').toLowerCase().includes(orang)) &&
      (!['menunggu', 'proses'].includes(statusF) || r.job_status === statusF)
    )
  })
  const bisaDipilih = tampilItems.filter(siapCuci)
  const terpilih = items.filter((r) => pilih[r.id] && siapCuci(r))
  const semuaDipilih = bisaDipilih.length > 0 && bisaDipilih.every((r) => pilih[r.id])
  const animasi = useAnimasiDaftar(tampilItems.map((r) => r.id))

  const totalAwal = sudahDiinput.reduce((s, r) => s + r.berat_awal, 0)
  const totalSesudah = sudahDiinput.reduce((s, r) => {
    const n = parseBerat(sementara[r.id])
    return s + (Number.isFinite(n) ? n : 0)
  }, 0)

  // simpan penyimpanan sementara di browser
  useEffect(() => {
    try {
      if (antrian === null) localStorage.removeItem(KUNCI_SEMENTARA)
      else localStorage.setItem(KUNCI_SEMENTARA, JSON.stringify({ antrian, sementara }))
    } catch {
      // abaikan bila penyimpanan tidak tersedia
    }
  }, [antrian, sementara])

  // input berhenti sendiri bila semua barangnya sudah tidak ada di pencuci (misalnya sudah diselesaikan dari perangkat lain)
  useEffect(() => {
    if (sedangInput && items.length > 0 && dalamAntrian.length === 0) {
      setAntrian(null)
      setSementara({})
      setEditId(null)
    }
  }, [items, sedangInput, dalamAntrian.length])

  // isian giliran: bawa nilai yang tersimpan saat mengedit, kosong untuk barang baru
  const idGiliran = giliran ? giliran.id : null
  useEffect(() => {
    setNilai(idGiliran !== null && sementara[idGiliran] !== undefined ? sementara[idGiliran] : '')
    setGalat('')
    // sementara sengaja tidak jadi dependensi: isian hanya disetel saat giliran berganti
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [idGiliran])

  function toggleSemua() {
    if (semuaDipilih) {
      setPilih({})
    } else {
      const n = {}
      bisaDipilih.forEach((r) => (n[r.id] = true))
      setPilih(n)
    }
  }

  async function unduhLaporan() {
    try {
      await unduh('/cuci/laporan/pdf?bagian=proses', `laporan_cuci_proses_${hariIni()}.pdf`)
    } catch (err) {
      onError(err.message)
    }
  }

  function mulaiInput() {
    onMulai()
    setAntrian(terpilih.map((r) => r.id))
    setSementara({})
    setEditId(null)
    setPilihId(null)
    setPilih({})
  }

  function batalInput() {
    setAntrian(null)
    setSementara({})
    setEditId(null)
    setPilihId(null)
    setGalat('')
  }

  const beratValid = (r, v) => {
    const n = parseBerat(v)
    return Number.isFinite(n) && n > 0 && n <= 100000
  }

  const butuhKonfirmasiNaik = (r, n) => n > r.berat_awal * 1.2

  // Next: simpan berat barang yang sedang giliran ke penyimpanan sementara lalu lanjut ke barang berikutnya
  function lanjut(e) {
    e.preventDefault()
    if (!giliran) return
    const g = galatBerat(nilai)
    if (g) {
      setGalat(g)
      return
    }
    const n = parseBerat(nilai)
    if (butuhKonfirmasiNaik(giliran, n) &&
        !window.confirm(`Berat sesudah ${giliran.item_no} ${giliran.item_name} naik lebih dari 20% dari berat awal (${gram(giliran.berat_awal)} g → ${gram(n)} g). Lanjut simpan?`)) {
      return
    }
    setGalat('')
    setSementara((p) => ({ ...p, [giliran.id]: String(n) }))
    setEditId(null)
    setPilihId(null)
  }

  function ubahSementara(r, v) {
    setSementara((p) => ({ ...p, [r.id]: v }))
  }

  // input ulang: berat lama tetap tersimpan di penyimpanan sementara (ikut total) sampai diganti lewat Next
  function keluarkanDariSementara(r) {
    setPilihId(null)
    setEditId(r.id)
  }

  function batalInputUlang() {
    setEditId(null)
    setPilihId(null)
  }

  // pindah ke barang lain yang belum diinput; barang yang sedang diinput ulang tetap memakai berat lamanya
  function pilihBarangLain(id) {
    setEditId(null)
    setPilihId(id)
  }

  async function selesaiBarang(e) {
    e.preventDefault()
    if (editId !== null) return
    const salah = sudahDiinput.find((r) => !beratValid(r, sementara[r.id]))
    if (salah) {
      onError(`Berat sesudah ${salah.item_name} tidak valid (harus lebih dari 0 dan maksimal 100000 g)`)
      return
    }
    const naik = sudahDiinput.find((r) => butuhKonfirmasiNaik(r, parseBerat(sementara[r.id])))
    if (naik && !window.confirm(`Berat sesudah ${naik.item_no} ${naik.item_name} naik lebih dari 20% dari berat awal (${gram(naik.berat_awal)} g → ${gram(parseBerat(sementara[naik.id]))} g). Tetap simpan?`)) {
      return
    }
    onMulai()
    setLoading(true)
    try {
      const res = await api('/cucian/selesai', {
        method: 'POST',
        body: JSON.stringify({
          finish_date: tglItem,
          items: sudahDiinput.map((r) => ({ item_id: r.id, weight_after: parseBerat(sementara[r.id]) })),
        }),
      })
      batalInput()
      onSelesai(res.message)
    } catch (err) {
      onError(err.message)
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="card" style={{ marginTop: 16 }}>
      <h3>Barang di Pencuci</h3>
      <p className="muted">
        {bisaCatat
          ? 'Centang barang yang sudah dikembalikan pencuci, lalu klik Mulai input berat. Berat sesudah cuci diisi satu per satu (klik Next untuk lanjut); susut tercatat otomatis. Barang yang belum dikirim ke pencuci belum bisa dipilih.'
          : 'Daftar barang yang sedang dalam proses cuci.'}
      </p>

      <p className="muted">Mengikuti filter di Daftar Cuci di atas. {tampilItems.length} barang.</p>
      {items.some(siapCuci) && (
        <button type="button" className="mini" onClick={unduhLaporan} style={{ marginBottom: 10, display: 'inline-flex', alignItems: 'center', gap: 6 }}>
          <Download size={14} aria-hidden="true" />
          Unduh laporan PDF (per pencuci)
        </button>
      )}

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              {bisaCatat && (
                <th>
                  <input type="checkbox" checked={semuaDipilih} disabled={sedangInput} onChange={toggleSemua} />
                </th>
              )}
              <th>No</th>
              <th>Barang</th>
              <th className="num">Berat awal</th>
              <th>Asal</th>
              <th>Pencuci</th>
              <th>Cuci</th>
            </tr>
          </thead>
          <tbody>
            {tampilItems.length === 0 && <BarisKosong kolom="7">Tidak ada barang yang sedang dicuci</BarisKosong>}
            <AnimatePresence initial={false} custom={animasi.instan}>
            {tampilItems.map((r) => (
              <BarisAnimasi key={r.id} layout={animasi.layout}>
                {bisaCatat && (
                  <td>
                    <input
                      type="checkbox"
                      checked={!!pilih[r.id]}
                      disabled={sedangInput || !siapCuci(r)}
                      onChange={() => setPilih((p) => toggleId(p, r.id))}
                    />
                  </td>
                )}
                <td>{r.item_no}</td>
                <td>{r.item_name} {r.karat}</td>
                <td className="num">{r.job_status === 'proses' ? `${gram(r.berat_awal)} g` : <span className="muted">belum ditimbang</span>}</td>
                <td>{r.asal}</td>
                <td>{r.washer_name || <span className="muted">Belum dikirim</span>}</td>
                <td>
                  <span className={STATUS_CUCI[r.job_status][1]}>{STATUS_CUCI[r.job_status][0]}</span>
                  <div className="muted">#{r.job_id}</div>
                </td>
              </BarisAnimasi>
            ))}
            </AnimatePresence>
          </tbody>
        </table>
      </div>

      {bisaCatat && !sedangInput && terpilih.length > 0 && (
        <div className="panel-aksi">
          <div><b>{terpilih.length}</b> barang dipilih.</div>
          <button type="button" onClick={mulaiInput}>Mulai input berat ({terpilih.length} barang)</button>
        </div>
      )}

      {bisaCatat && sedangInput && giliran && (
        <form className="panel-aksi" onSubmit={lanjut}>
          <div>
            <b>Barang {sudahDiinput.length + (editId !== null ? 0 : 1)} dari {dalamAntrian.length}</b>
            {editId !== null && <span className="muted"> (input ulang)</span>}
          </div>
          <div style={{ fontSize: 16, margin: '8px 0' }}>
            <b>{giliran.item_no} {giliran.item_name} {giliran.karat}</b>
            <span className="muted"> · berat awal {gram(giliran.berat_awal)} g · {giliran.asal}</span>
          </div>
          {barangLain.length > 0 && (
            <div style={{ marginBottom: 8 }}>
              <div className="muted">Klik barang lain kalau mau diinput lebih dulu ({barangLain.length} barang lagi):</div>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', marginTop: 4 }}>
                {barangLain.map((r) => (
                  <button key={r.id} type="button" className="mini" onClick={() => pilihBarangLain(r.id)}>
                    {r.item_no} {r.item_name} {r.karat} · {gram(r.berat_awal)} g
                  </button>
                ))}
              </div>
            </div>
          )}
          <div className="form-grid">
            <div>
              <label>Berat sesudah cuci (g)</label>
              <input
                key={giliran.id}
                type="text"
                inputMode="decimal"
                value={nilai}
                onChange={(e) => setNilai(e.target.value)}
                placeholder={`berat awal ${gram(giliran.berat_awal)}`}
                autoFocus
              />
            </div>
            <div>
              <label>Susut</label>
              <div className="muted" style={{ paddingTop: 10 }}>
                {nilai !== '' ? teksSusut(giliran.berat_awal, Number.isFinite(parseBerat(nilai)) ? parseBerat(nilai) : 0) : '-'}
                {Number.isFinite(parseBerat(nilai)) && butuhKonfirmasiNaik(giliran, parseBerat(nilai)) && <div style={{ color: 'var(--err-text)' }}>Naik lebih dari 20%, cek lagi angkanya</div>}
              </div>
            </div>
          </div>
          {galat && <p className="muted" style={{ color: 'var(--err-text)' }}>{galat}</p>}
          <div className="aksi-tombol">
            <button type="submit">{editId !== null ? 'Simpan perubahan' : belumDiinput.length <= 1 ? 'Next (barang terakhir)' : 'Next'}</button>
            {editId !== null && <button type="button" className="mini" onClick={batalInputUlang}>Batal input ulang</button>}
            <button type="button" className="mini" onClick={batalInput}>Batalkan input berat</button>
          </div>
        </form>
      )}

      {bisaCatat && sedangInput && sudahDiinput.length > 0 && (
        <form className="panel-aksi" onSubmit={selesaiBarang} style={{ marginTop: 12 }}>
          <div>
            <b>Penyimpanan sementara</b> ({sudahDiinput.length} barang sudah diinput). Berat masih bisa diedit sebelum Selesai cuci.
          </div>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Barang</th>
                  <th className="num">Berat awal</th>
                  <th>Berat sesudah (g)</th>
                  <th className="num">Susut</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                {sudahDiinput.map((r) => {
                  const n = parseBerat(sementara[r.id])
                  const susut = r.berat_awal - (Number.isFinite(n) ? n : 0)
                  return (
                    <tr key={r.id}>
                      <td>{r.item_no} {r.item_name} {r.karat}</td>
                      <td className="num">{gram(r.berat_awal)} g</td>
                      <td>
                        <input
                          type="text"
                          inputMode="decimal"
                          value={sementara[r.id]}
                          onChange={(e) => ubahSementara(r, e.target.value)}
                          onKeyDown={(e) => {
                            if (e.key === 'Enter') e.preventDefault()
                          }}
                        />
                      </td>
                      <td className={susut < 0 ? 'num neg' : 'num'}>{teksSusut(r.berat_awal, Number.isFinite(n) ? n : 0)}</td>
                      <td>
                        <button type="button" className="mini" onClick={() => keluarkanDariSementara(r)} disabled={editId === r.id}>Input ulang</button>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
          <div className="total-bar">
            <span>
              Total: <b><AngkaBerjalan nilai={totalAwal} format={formatGram} /></b> g jadi{' '}
              <b className="utama"><AngkaBerjalan nilai={totalSesudah} format={formatGram} /></b> g, susut{' '}
              <b><AngkaBerjalan nilai={totalAwal - totalSesudah} format={formatGram} /></b> g.
            </span>
          </div>
          {selesaiInput ? (
            <>
              <p className="muted" style={{ marginTop: 8 }}>
                Semua barang sudah diinput. Barang dikembalikan ke back office dengan berat terbaru dan kondisi bersih, lalu menunggu konfirmasi owner.
              </p>
              <div className="form-grid">
                <div>
                  <label>Tanggal selesai</label>
                  <input type="date" value={tglItem} onChange={(e) => setTglItem(e.target.value)} required />
                </div>
              </div>
              <div className="aksi-tombol">
                <button disabled={loading}>{loading ? <><Spinner />Memproses...</> : 'Selesai cuci'}</button>
                <button type="button" className="mini" onClick={batalInput} disabled={loading}>Batalkan input berat</button>
              </div>
            </>
          ) : (
            <p className="muted" style={{ marginTop: 8 }}>
              Tombol Selesai cuci muncul setelah semua barang yang dicentang diinput ({belumDiinput.length} barang lagi).
            </p>
          )}
        </form>
      )}
    </div>
  )
}
