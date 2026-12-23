import { useState, useEffect, useCallback } from 'react'
import { api } from '../services/api'
import { hariIni, awalBulan, gram } from '../utils/format'
import Pesan from '../components/common/Pesan'
import BarisKosong from '../components/common/BarisKosong'

const JENIS = [
  ['', 'Semua'],
  ['cuci', 'Cuci'],
  ['lebur', 'Lebur'],
  ['service', 'Service'],
  ['talangan', 'Talangan'],
]
const JENIS_BATCH = [['cuci', 'Cuci'], ['lebur', 'Lebur']]
const g = (n) => (n == null ? '-' : `${gram(n)} g`)
// susut negatif berarti berat bertambah (pasang permata, patri), ditulis sebagai tambah seperti di form input berat
const susutTeks = (n) => (n == null ? '-' : n < 0 ? `+${gram(-n)} g (tambah)` : `${gram(n)} g`)
const LABEL_JENIS = { cuci: 'Cuci', lebur: 'Lebur', service: 'Service', talangan: 'Talangan' }
// warna per jenis: cuci biru, lebur oranye, service hijau, talangan abu-abu
const KELAS_JENIS = { cuci: 'tag info', lebur: 'tag warn', service: 'tag in', talangan: 'tag gray' }

const waktuTeks = (w) => new Date(w).toLocaleString('id-ID', { dateStyle: 'short', timeStyle: 'short' })

// Riwayat PJ: semua aksi cuci, lebur, service, dan talangan, terbaru di atas.
export default function RiwayatPJ() {
  const [mode, setMode] = useState('aksi') // aksi | batch
  const [buka, setBuka] = useState(null)
  const [jenis, setJenis] = useState('')
  const [dari, setDari] = useState(awalBulan())
  const [sampai, setSampai] = useState(hariIni())
  const [rows, setRows] = useState([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  const muat = useCallback(() => {
    const p = new URLSearchParams()
    if (mode === 'batch') p.set('jenis', jenis || 'cuci')
    else if (jenis) p.set('jenis', jenis)
    if (dari) p.set('dari', dari)
    if (sampai) p.set('sampai', sampai)
    setLoading(true)
    api(`${mode === 'batch' ? '/riwayat-pj/batch' : '/riwayat-pj'}?${p.toString()}`)
      .then((d) => {
        setRows(d)
        setBuka(null)
        setError('')
      })
      .catch((e) => setError(e.message))
      .finally(() => setLoading(false))
  }, [mode, jenis, dari, sampai])

  useEffect(() => {
    muat()
  }, [muat])

  return (
    <>
      <Pesan error={error} onTutup={() => setError('')} />
      <div className="card">
        <div className="form-grid">
          <div>
            <label>Tampilan</label>
            <select value={mode} onChange={(e) => { setMode(e.target.value); setRows([]); if (e.target.value === 'batch' && !['cuci', 'lebur'].includes(jenis)) setJenis('cuci') }}>
              <option value="aksi">Per aksi</option>
              <option value="batch">Per batch</option>
            </select>
          </div>
          <div>
            <label>Jenis</label>
            <select value={jenis} onChange={(e) => setJenis(e.target.value)}>
              {(mode === 'batch' ? JENIS_BATCH : JENIS).map(([k, l]) => <option key={k} value={k}>{l}</option>)}
            </select>
          </div>
          <div>
            <label>Dari tanggal</label>
            <input type="date" value={dari} onChange={(e) => setDari(e.target.value)} />
          </div>
          <div>
            <label>Sampai tanggal</label>
            <input type="date" value={sampai} onChange={(e) => setSampai(e.target.value)} />
          </div>
        </div>
        <p className="muted">Riwayat proses cuci, lebur, service, dan talangan beserta siapa yang mengerjakannya. {mode === 'batch' ? 'Per batch: klik baris untuk melihat urutan aksinya. Maksimal 200 batch terbaru.' : 'Maksimal 500 catatan terbaru.'}</p>
      </div>
      {mode === 'batch' ? (
        <div className="card table-wrap" style={{ marginTop: 16 }}>
          <table>
            <thead>
              <tr>
                <th>Batch</th><th>Tanggal</th><th>Status</th><th>Barang</th><th>Berat awal</th>
                <th>{jenis === 'lebur' ? 'Leburan kotor' : 'Berat sesudah'}</th>
                <th title={jenis === 'lebur' ? 'Berat sumber − cukim' : 'Berat awal − berat sesudah'}>Susut{jenis === 'lebur' && <span className="muted"> (sumber − cukim)</span>}</th>
                <th>{jenis === 'lebur' ? 'Cukim' : 'Pencuci'}</th><th>Dibuat oleh</th>
              </tr>
            </thead>
            <tbody>
              {rows.length === 0 && <BarisKosong kolom={9}>{loading ? 'Memuat...' : 'Belum ada batch pada periode ini'}</BarisKosong>}
              {rows.map((b) => [
                <tr key={b.id} onClick={() => setBuka(buka === b.id ? null : b.id)} style={{ cursor: 'pointer' }}>
                  <td>#{b.id}</td>
                  <td>{new Date(b.tanggal).toLocaleDateString('id-ID')}</td>
                  <td><span className={b.status === 'void' || b.status === 'batal' ? 'tag gray' : 'tag info'}>{b.status}</span></td>
                  <td>{b.jumlah}</td>
                  <td>{g(b.berat_awal)}</td>
                  <td>{g(b.berat_akhir)}</td>
                  <td className={b.susut < 0 ? 'neg' : undefined}>{susutTeks(b.susut)}</td>
                  <td>{b.jenis === 'lebur' ? (b.cukim_berat == null ? '-' : `${g(b.cukim_berat)} ${b.cukim_karat || ''}`) : (b.pencuci || '-')}</td>
                  <td>{b.pembuat || '-'}</td>
                </tr>,
                buka === b.id && (
                  <tr key={`${b.id}-aksi`}>
                    <td colSpan={9}>
                      {b.catatan && <p className="muted">Catatan: {b.catatan}</p>}
                      <b>Barang dalam batch ({b.barang.length})</b>
                      {b.barang.length === 0 ? (
                        <p className="muted">Rincian barang tidak tersedia untuk batch ini.</p>
                      ) : (
                        <table className="tetap" style={{ margin: '6px 0 12px' }}>
                          <thead>
                            <tr>
                              <th>Kode</th><th>Barang</th><th>Kadar</th>
                              <th className="num">Berat awal</th>
                              {b.jenis === 'cuci' && <><th className="num">Berat sesudah</th><th className="num">Susut</th></>}
                            </tr>
                          </thead>
                          <tbody>
                            {b.barang.map((x) => (
                              <tr key={x.id}>
                                <td>{x.item_no || '-'}</td>
                                <td>{x.item_name}</td>
                                <td>{x.karat || '-'}</td>
                                <td className="num">{g(x.berat_awal)}</td>
                                {b.jenis === 'cuci' && (
                                  <>
                                    <td className="num">{g(x.berat_akhir)}</td>
                                    <td className={x.susut < 0 ? 'num neg' : 'num'}>{susutTeks(x.susut)}</td>
                                  </>
                                )}
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      )}
                      <b>Urutan aksi</b>
                      {b.aksi.length === 0 && <p className="muted">Belum ada catatan aksi untuk batch ini.</p>}
                      {b.aksi.map((a, i) => (
                        <div key={i}>{waktuTeks(a.waktu)} · {a.aksi}{a.detail ? ` (${a.detail})` : ''} · {a.oleh || '-'}</div>
                      ))}
                    </td>
                  </tr>
                ),
              ])}
            </tbody>
          </table>
        </div>
      ) : (
      <div className="card table-wrap" style={{ marginTop: 16 }}>
        <table>
          <thead>
            <tr>
              <th>Waktu</th>
              <th>Jenis</th>
              <th>Aksi</th>
              <th>Rujukan</th>
              <th>Keterangan</th>
              <th>Oleh</th>
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 && <BarisKosong kolom={6}>{loading ? 'Memuat...' : 'Belum ada riwayat pada periode ini'}</BarisKosong>}
            {rows.map((r) => (
              <tr key={r.id}>
                <td>{waktuTeks(r.waktu)}</td>
                <td><span className={KELAS_JENIS[r.jenis] || 'tag gray'}>{LABEL_JENIS[r.jenis] || r.jenis}</span></td>
                <td>{r.aksi}</td>
                <td>#{r.ref}</td>
                <td>{r.detail || '-'}</td>
                <td>{r.oleh || '-'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      )}
    </>
  )
}
