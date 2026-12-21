import { useState, useEffect, useCallback } from 'react'
import { api } from '../services/api'
import { bisaPilih, tentukanMode, aksiUntukMode, tanpaGram, bolehBaki } from '../utils/barang'
import Pesan from '../components/common/Pesan'
import Popup from '../components/common/Popup'
import NotifBanner from '../components/barang/NotifBanner'
import FormBarangMasuk from '../components/barang/FormBarangMasuk'
import FormEditBarang from '../components/barang/FormEditBarang'
import CardGadai from '../components/barang/CardGadai'
import CardPenjualan from '../components/barang/CardPenjualan'
import PanelBaki from '../components/barang/PanelBaki'
import PindahBaki from '../components/barang/PindahBaki'
import PindahSatu from '../components/barang/PindahSatu'
import SpesifikasiBarang from '../components/barang/SpesifikasiBarang'
import FilterBarang from '../components/barang/FilterBarang'
import BarAksiBarang from '../components/barang/BarAksiBarang'
import TabelBarang from '../components/barang/TabelBarang'
import FormTukarTambah from '../components/barang/FormTukarTambah'

const LANGKAH_MUAT = 200

// kategori barang yang menunggu konfirmasi (status "Dalam perjalanan"): [kode, label]
const KATEGORI_KONFIRMASI = [
  ['cuci', 'Barang cuci'],
  ['lebur', 'Barang lebur'],
  ['cabang', 'Kiriman dari toko'],
]

export default function Barang({ me, onUbah }) {
  const isCabang = me.role === 'cabang'
  const bisaEdit = me.role === 'super_admin'
  const bisaVoid = bisaEdit

  const [locations, setLocations] = useState([])
  const [locId, setLocId] = useState(isCabang ? String(me.location_id) : '')
  const [status, setStatus] = useState('tersedia')
  const [jenisF, setJenisF] = useState('semua')
  const [asal, setAsal] = useState('semua')
  const [talanganF, setTalanganF] = useState('semua')
  const [kategoriF, setKategoriF] = useState('semua')
  const [cari, setCari] = useState('')
  const [kadar, setKadar] = useState('')
  const [beratMin, setBeratMin] = useState('')
  const [beratMax, setBeratMax] = useState('')
  const [tanggalMasukDari, setTanggalMasukDari] = useState('')
  const [tanggalMasukSampai, setTanggalMasukSampai] = useState('')
  const [data, setData] = useState({ rows: [], jumlah: 0, ditampilkan: 0, ada_lagi: false, batas: 200, total_gram: 0, total_gram_perak: 0, total_beli: 0, total_jual: 0 })
  const [batas, setBatas] = useState(LANGKAH_MUAT) // jumlah barang yang diminta; naik tiap tombol Muat lagi
  const [notif, setNotif] = useState({ menunggu: 0, belum_sampai: 0, keluar: 0 })
  const [pilih, setPilih] = useState({})
  const [error, setError] = useState('')
  const [info, setInfo] = useState('')
  const [aksi, setAksi] = useState(null)
  const [baki, setBaki] = useState({ rows: [] })
  const [bakiF, setBakiF] = useState('')
  const [editItem, setEditItem] = useState(null)
  const [ketItem, setKetItem] = useState(null)
  const [ketTeks, setKetTeks] = useState('')
  const [ketLoading, setKetLoading] = useState(false)
  const [pindahItem, setPindahItem] = useState(null)
  const [gadaiItem, setGadaiItem] = useState(null)
  const [jualItem, setJualItem] = useState(null)
  const [tukarBuka, setTukarBuka] = useState(false)
  const [gadaiMap, setGadaiMap] = useState({}) // gadai yang berjalan per id barang

  const [voidItem, setVoidItem] = useState(null)
  const [alasan, setAlasan] = useState('')
  const [loadingBatal, setLoadingBatal] = useState(false)

  async function simpanKeterangan() {
    setKetLoading(true)
    try {
      const res = await api(`/barang/${ketItem.id}/keterangan`, { method: 'PATCH', body: JSON.stringify({ note: ketTeks }) })
      setKetItem(null)
      setInfo(res.message)
      muat()
    } catch (err) {
      setKetItem(null)
      setError(err.message)
    } finally {
      setKetLoading(false)
    }
  }

  const tipeLok = (id) => (locations.find((l) => l.id === Number(id)) || {}).type
  const cabangList = locations.filter((l) => l.type === 'cabang')
  // tab oper dipecah per tujuan: tiap toko cabang dan BP
  const kategoriTab = [...KATEGORI_KONFIRMASI, ...cabangList.map((l) => [`oper_${l.id}`, `Ke ${l.name}`]), ['oper_bp', 'Ke BP']]

  useEffect(() => {
    api('/locations')
      .then((d) => {
        setLocations(d)
        const b = d.find((l) => l.type === 'back_office')
        if (!isCabang && b) setLocId(String(b.id))
      })
      .catch((e) => setError(e.message))
  }, [])

  const muat = useCallback(() => {
    if (locId === '') return
    const p = new URLSearchParams({ location_id: locId, status, limit: String(batas) })
    if (jenisF !== 'semua') p.set('jenis', jenisF)
    if (asal !== 'semua') p.set('asal', asal)
    if (talanganF !== 'semua') p.set('talangan', talanganF)
    if (status === 'dikirim' && kategoriF !== 'semua') p.set('kategori', kategoriF)
    if (bakiF) p.set('baki_id', bakiF)
    if (cari.trim()) p.set('q', cari.trim())
    if (kadar) p.set('karat', kadar)
    if (beratMin) p.set('berat_min', beratMin)
    if (beratMax) p.set('berat_max', beratMax)
    if (tanggalMasukDari) p.set('from', tanggalMasukDari)
    if (tanggalMasukSampai) p.set('to', tanggalMasukSampai)
    api(`/barang?${p.toString()}`)
      .then((d) => {
        setData(d)
        // pilihan menyimpan datanya sendiri sehingga tetap ada saat pencarian atau filter berganti
        setPilih((lama) => {
          const baru = { ...lama }
          d.rows.forEach((r) => {
            if (!lama[r.id]) return
            if (bisaPilih(r)) baru[r.id] = r
            else delete baru[r.id]
          })
          return baru
        })
      })
      .catch((e) => setError(e.message))
    api(`/baki?location_id=${locId}`).then(setBaki).catch(() => {})
    api(`/gadai?location_id=${locId}`)
      .then((d) => setGadaiMap(Object.fromEntries(d.flatMap((x) => x.barang.map((b) => [b.item_id, x])))))
      .catch(() => {})
    api('/barang/notif').then(setNotif).catch(() => {})
  }, [locId, status, kategoriF, jenisF, asal, talanganF, cari, kadar, beratMin, beratMax, tanggalMasukDari, tanggalMasukSampai, bakiF, batas])

  useEffect(() => {
    muat()
  }, [muat])

  const bisaDipilih = data.rows.filter(bisaPilih)
  const terpilih = Object.values(pilih)
  const beratTerpilih = terpilih.reduce((s, r) => s + (tanpaGram(r.jenis) ? 0 : r.weight_gram), 0)
  const adaLM = terpilih.some((r) => r.jenis === 'logam_mulia')
  const adaTanpaGram = terpilih.some((r) => tanpaGram(r.jenis))
  const semuaDipilih = bisaDipilih.length > 0 && bisaDipilih.every((r) => pilih[r.id])

  const mode = tentukanMode(terpilih, tipeLok)
  // pindah baki: semua yang dicentang boleh berbaki (perhiasan, logam mulia, susuk) dan tersedia di satu lokasi yang punya baki
  const lokasiPindah = terpilih.length > 0 && terpilih.every(
    (r) => bolehBaki(r.jenis) && r.status === 'tersedia' && r.location_id === terpilih[0].location_id,
  ) ? terpilih[0].location_id : null
  const bakiPindah = lokasiPindah ? baki.rows.filter((b) => b.location_id === lokasiPindah) : []
  // gadai: satu atau beberapa barang tersedia dari lokasi yang sama, oleh akun cabang atau Super Admin
  const bisaGadai = (isCabang || me.role === 'super_admin') && terpilih.length >= 1 && !adaTanpaGram &&
    terpilih.every((r) => r.status === 'tersedia' && r.location_id === terpilih[0].location_id)
  const aksiTersediaSemua = aksiUntukMode(mode, { isCabang, adaLM, adaTanpaGram, bisaGadai })
  const aksiTersedia = bisaEdit ? aksiTersediaSemua : aksiTersediaSemua.filter(([kode]) => kode !== 'batal_kirim')

  useEffect(() => {
    if (aksi && !aksiTersedia.some(([k]) => k === aksi)) setAksi(null)
  }, [mode, adaLM, adaTanpaGram, bisaGadai, bisaEdit])

  function toggleSemua() {
    // hanya memengaruhi barang yang sedang tampil; pilihan dari pencarian sebelumnya tetap
    const n = { ...pilih }
    bisaDipilih.forEach((r) => {
      if (semuaDipilih) delete n[r.id]
      else n[r.id] = r
    })
    setPilih(n)
  }

  function ubahPilih(id) {
    setPilih((p) => {
      if (p[id]) {
        const n = { ...p }
        delete n[id]
        return n
      }
      const r = data.rows.find((x) => x.id === id)
      return r ? { ...p, [id]: r } : p
    })
  }

  function resetPesan() {
    setError('')
    setInfo('')
  }

  // dipanggil setelah ada perubahan data: muat ulang daftar dan angka merah di menu
  function selesai() {
    muat()
    if (onUbah) onUbah()
  }

  function mulaiBatal(r) {
    setVoidItem(r)
    setAlasan('')
    resetPesan()
  }

  async function konfirmasiBatal() {
    if (!alasan.trim()) {
      setError('Alasan menghapus wajib diisi')
      return
    }
    setError('')
    setLoadingBatal(true)
    try {
      const res = await api(`/barang/void/${voidItem.id}`, {
        method: 'POST',
        body: JSON.stringify({ reason: alasan }),
      })
      setInfo(res.message)
      if (editItem && editItem.id === voidItem.id) setEditItem(null)
      setVoidItem(null)
      selesai()
    } catch (err) {
      setVoidItem(null)
      setError(err.message)
    } finally {
      setLoadingBatal(false)
    }
  }

  return (
    <div>
      <Pesan error={error} info={info} />
      {!bisaEdit && (
        <p className="muted">Barang baru tetap bisa diinput dan diproses. Edit atau pembatalan data stok yang sudah tercatat hanya bisa dilakukan Super Admin.</p>
      )}

      <NotifBanner
        notif={notif}
        isCabang={isCabang}
        onLihat={() => {
          if (!isCabang) setLocId('0')
          setStatus('dikirim')
        }}
      />

      {(isCabang || me.role === 'owner' || me.role === 'super_admin') && (
        <div style={{ margin: '12px 0' }}>
          <button type="button" className="mini primary-fill" onClick={() => { resetPesan(); setTukarBuka(true) }}>Tukar tambah</button>
        </div>
      )}
      {tukarBuka && (
        <FormTukarTambah
          me={me}
          locations={locations}
          onTutup={() => setTukarBuka(false)}
          onSelesai={(pesan) => {
            setInfo(pesan)
            selesai()
          }}
        />
      )}

      <FormBarangMasuk
        me={me}
        isCabang={isCabang}
        locations={me.role === 'owner' ? locations.filter((l) => l.type === 'back_office') : locations}
        onMulai={resetPesan}
        onSukses={({ message, lokasiId, status: statusBaru }) => {
          setBakiF('')
          setInfo(message)
          if (!isCabang) setLocId(lokasiId)
          setStatus(statusBaru)
          selesai()
        }}
        onError={setError}
      />

      {ketItem && (
        <Popup
          judul={`Ubah keterangan: ${ketItem.item_no || ''} ${ketItem.item_name}`}
          labelKonfirmasi="Simpan keterangan"
          loading={ketLoading}
          onKonfirmasi={simpanKeterangan}
          onTutup={() => setKetItem(null)}
        >
          <p className="muted">Hanya keterangan yang berubah; nama, kadar, berat, dan harga tidak terpengaruh.</p>
          <input value={ketTeks} onChange={(e) => setKetTeks(e.target.value)} maxLength={200} autoFocus />
        </Popup>
      )}

      <FilterBarang
        isCabang={isCabang}
        locations={locations}
        locId={locId}
        onLocId={(v) => {
          setLocId(v)
          setAsal('semua')
          setBakiF('')
          setPilih({})
          setBatas(LANGKAH_MUAT)
        }}
        status={status}
        onStatus={(v) => {
          setStatus(v)
          setKategoriF('semua')
          setPilih({}) // status berbeda tidak bisa diproses bersamaan
          setBatas(LANGKAH_MUAT)
        }}
        jenisF={jenisF}
        onJenis={(v) => {
          setJenisF(v)
          setBatas(LANGKAH_MUAT)
        }}
        asal={asal}
        onAsal={(v) => {
          setAsal(v)
          setBatas(LANGKAH_MUAT)
        }}
        talangan={talanganF}
        onTalangan={(v) => {
          setTalanganF(v)
          setBatas(LANGKAH_MUAT)
        }}
        cari={cari}
        onCari={(v) => {
          setCari(v)
          setBatas(LANGKAH_MUAT)
        }}
        kadar={kadar}
        beratMin={beratMin}
        beratMax={beratMax}
        tanggalMasukDari={tanggalMasukDari}
        tanggalMasukSampai={tanggalMasukSampai}
        onKadarBerat={(b) => {
          if ('kadar' in b) setKadar(b.kadar)
          if ('beratMin' in b) setBeratMin(b.beratMin)
          if ('beratMax' in b) setBeratMax(b.beratMax)
          setBatas(LANGKAH_MUAT)
        }}
        onTanggalMasuk={(b) => {
          if ('dari' in b) setTanggalMasukDari(b.dari)
          if ('sampai' in b) setTanggalMasukSampai(b.sampai)
          setBatas(LANGKAH_MUAT)
        }}
        data={data}
      />

      {status === 'dikirim' && (
        <div className="card" style={{ marginTop: 12 }}>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'center' }}>
            <span className="muted">Kategori:</span>
            <button type="button" className={kategoriF === 'semua' ? 'mini primary-fill' : 'mini'} onClick={() => { setKategoriF('semua'); setBatas(LANGKAH_MUAT) }}>
              Semua
            </button>
            {kategoriTab.map(([kode, label]) => (
              <button
                key={kode}
                type="button"
                className={kategoriF === kode ? 'mini primary-fill' : 'mini'}
                onClick={() => { setKategoriF(kode); setPilih({}); setBatas(LANGKAH_MUAT) }}
              >
                {label} ({data.kategori_jumlah?.[kode] ?? 0})
              </button>
            ))}
          </div>
        </div>
      )}

      <PanelBaki
        baki={baki.rows}
        bakiF={bakiF}
        onPilih={setBakiF}
        lokasiId={locId}
        bolehTambah={locId !== '' && locId !== '0'}
        bolehUbah={bisaEdit}
        onUbah={(pesan) => {
          resetPesan()
          setInfo(pesan)
          muat()
        }}
        onError={setError}
      />

      {editItem && (
        <FormEditBarang
          key={editItem.id}
          item={editItem}
          baki={baki.rows.filter((b) => b.location_id === editItem.location_id)}
          onSelesai={(pesan) => {
            setInfo(pesan)
            setEditItem(null)
            selesai()
          }}
          onTutup={() => setEditItem(null)}
          onHapus={bisaVoid ? mulaiBatal : undefined}
        />
      )}

      {terpilih.length > 0 && (
        <BarAksiBarang
          terpilih={terpilih}
          beratTerpilih={beratTerpilih}
          mode={mode}
          isCabang={isCabang}
          adaLM={adaLM}
          aksiTersedia={aksiTersedia}
          aksi={aksi}
          onAksi={setAksi}
          cabangList={cabangList}
          onMulai={resetPesan}
          onSelesai={(pesan) => {
            setInfo(pesan)
            setAksi(null)
            setPilih({})
            selesai()
          }}
          onError={setError}
          onBatalPilih={() => {
            setPilih({})
            setAksi(null)
          }}
        />
      )}

      {bisaEdit && bakiPindah.length > 0 && (
        <PindahBaki
          terpilih={terpilih}
          baki={bakiPindah}
          onSelesai={(pesan) => {
            resetPesan()
            setInfo(pesan)
            setPilih({})
            selesai()
          }}
          onError={setError}
        />
      )}

      {bisaEdit && pindahItem && (
        <PindahSatu
          item={pindahItem}
          baki={baki.rows.filter((b) => b.location_id === pindahItem.location_id)}
          onSelesai={(pesan) => {
            resetPesan()
            setInfo(pesan)
            setPindahItem(null)
            selesai()
          }}
          onTutup={() => setPindahItem(null)}
          onError={setError}
        />
      )}

      {gadaiItem && (
        <CardGadai
          key={gadaiItem.id}
          item={gadaiItem}
          me={me}
          onUbah={(pesan) => {
            setInfo(pesan)
            selesai()
          }}
          onTutup={() => setGadaiItem(null)}
        />
      )}

      {jualItem && (
        <CardPenjualan
          key={jualItem.id}
          item={jualItem}
          me={me}
          onUbah={(pesan) => {
            setInfo(pesan)
            selesai()
          }}
          onTutup={() => setJualItem(null)}
        />
      )}

      {voidItem && (
        <Popup
          judul={voidItem.status === 'dikirim' ? `Batalkan pengiriman ${voidItem.item_no}?` : `Hapus barang ${voidItem.item_no}?`}
          labelKonfirmasi={voidItem.status === 'dikirim' ? 'Ya, batalkan pengiriman' : 'Ya, hapus barang'}
          danger
          loading={loadingBatal}
          onKonfirmasi={konfirmasiBatal}
          onTutup={() => setVoidItem(null)}
        >
          <p className="muted">
            {voidItem.status === 'dikirim'
              ? 'Barang kembali ke stok lokasi asalnya, tidak dihapus. Periksa lagi spesifikasinya:'
              : 'Barang dihapus dari stok (salah input). Periksa lagi spesifikasinya:'}
          </p>
          <SpesifikasiBarang item={voidItem} />
          <label style={{ display: 'block', marginTop: 12 }}>Alasan menghapus</label>
          <input
            value={alasan}
            onChange={(e) => setAlasan(e.target.value)}
            placeholder="Contoh: salah input berat"
          />
        </Popup>
      )}

      <div className="card" style={{ marginTop: 16 }}>

        <TabelBarang
          rows={data.rows}
          pilih={pilih}
          onToggle={ubahPilih}
          semuaDipilih={semuaDipilih}
          onToggleSemua={toggleSemua}
          bisaVoid={bisaVoid}
          bisaEdit={bisaEdit}
          onBatal={mulaiBatal}
          gadaiMap={gadaiMap}
          onJual={bisaEdit ? (r) => {
            resetPesan()
            setJualItem(r)
          } : undefined}
          onGadai={(r) => {
            resetPesan()
            setGadaiItem(r)
          }}
          onPindah={(r) => {
            resetPesan()
            setPindahItem(r)
          }}
          onEdit={(r) => {
            resetPesan()
            setEditItem(r)
          }}
          onKeterangan={isCabang ? (r) => {
            resetPesan()
            setKetTeks(r.note || '')
            setKetItem(r)
          } : undefined}
        />
        {data.jumlah > 0 && (
          <div className="aksi-tombol" style={{ marginTop: 12, alignItems: 'center' }}>
            <span className="muted">Menampilkan {data.ditampilkan} dari {data.jumlah} barang.</span>
            {data.ada_lagi && data.batas < 2000 && (
              <button type="button" className="mini primary" onClick={() => setBatas((b) => b + LANGKAH_MUAT)}>
                Muat {LANGKAH_MUAT} lagi
              </button>
            )}
            {data.ada_lagi && data.batas >= 2000 && (
              <span className="muted">Persempit dengan filter atau pencarian untuk melihat sisanya.</span>
            )}
          </div>
        )}
      </div>
      {terpilih.length > 0 && <div className="ruang-bar-aksi" aria-hidden="true" />}
    </div>
  )
}
