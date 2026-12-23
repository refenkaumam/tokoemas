import { AnimatePresence } from 'motion/react'
import { rupiah } from '../../utils/format'
import { STATUS_LABEL, STATUS_CLASS } from '../../constants/barang'
import { hariIni } from '../../utils/format'
import { bisaPilih, bolehBaki } from '../../utils/barang'
import useAnimasiDaftar from '../../hooks/useAnimasiDaftar'
import BarisAnimasi from '../common/BarisAnimasi'
import BarisKosong from '../common/BarisKosong'

// kiriman yang diterima dalam 3 hari terakhir (sama dengan filter Baru datang di server)
const barangBaru = (r) => r.status === 'tersedia' && !!r.diterima_tgl && (new Date(hariIni()) - new Date(r.diterima_tgl)) / 86400000 <= 3

export default function TabelBarang({
  rows, pilih, onToggle, semuaDipilih, onToggleSemua, bisaVoid, bisaEdit, onBatal, onEdit, onKeterangan, onPindah, gadaiMap = {}, onGadai, onJual,
}) {
  const animasi = useAnimasiDaftar(rows.map((r) => r.id))
  return (
    <div className="table-wrap">
      <table className="kolom-kiri-tetap">
        <thead>
          <tr>
            <th className="lk1">
              <input type="checkbox" checked={semuaDipilih} onChange={onToggleSemua} />
            </th>
            <th className="lk2">No</th>
            <th className="lk3">Barang</th>
            <th>Baki</th>
            <th className="num">Berat</th>
            <th>Kondisi</th>
            <th className="num">Harga beli</th>
            <th className="num">Harga jual</th>
            <th>Keterangan</th>
            <th>Lokasi</th>
            <th>Asal</th>
            <th>Status</th>
            <th>Masuk</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {rows.length === 0 && <BarisKosong kolom="14">Belum ada barang</BarisKosong>}
          <AnimatePresence initial={false} custom={animasi.instan}>
          {rows.map((r) => (
            <BarisAnimasi key={r.id} layout={animasi.layout}>
              <td className="lk1">
                <input
                  type="checkbox"
                  checked={!!pilih[r.id]}
                  disabled={!bisaPilih(r)}
                  onChange={() => onToggle(r.id)}
                />
              </td>
              <td className="lk2">{r.item_no}</td>
              <td className="lk3">
                {bisaEdit && r.status === 'tersedia' && r.jenis !== 'hasil_lebur' ? (
                  <button type="button" className="link-barang" onClick={() => onEdit(r)} title={`${r.item_name} ${r.karat} — klik untuk edit barang`}>
                    <span className="nama-barang">{r.item_name} {r.karat}</span>
                  </button>
                ) : (r.status === 'digadai' || r.status === 'tidak_ditebus') && onGadai ? (
                  <button type="button" className="link-barang" onClick={() => onGadai(r)} title={`${r.item_name} ${r.karat} — klik untuk melihat gadai`}>
                    <span className="nama-barang">{r.item_name} {r.karat}</span>
                  </button>
                ) : r.status === 'terjual' && r.metode && onJual ? (
                  <button type="button" className="link-barang" onClick={() => onJual(r)} title={`${r.item_name} ${r.karat} — klik untuk mengubah atau membatalkan penjualan`}>
                    <span className="nama-barang">{r.item_name} {r.karat}</span>
                  </button>
                ) : (
                  <span className="nama-barang" title={`${r.item_name} ${r.karat}`}>{r.item_name} {r.karat}</span>
                )}
                {r.status === 'dikirim' && (r.tujuan_id > 0 || r.bp_nama) && (
                  <div>
                    <span className="tag out">→ {r.tujuan_id > 0 ? r.tujuan : r.bp_nama}</span>
                  </div>
                )}
                {r.talangan && (
                  <div>
                    <span className="tag warn" title="Barang milik BP lain, bukan stok kita">Talangan {r.talangan_bp}</span>
                  </div>
                )}
                {barangBaru(r) && (
                  <div>
                    <span className="tag info">Baru dari {r.diterima_dari}</span> <span className="muted">{r.diterima_tgl}</span>
                  </div>
                )}
              </td>
              <td>{r.baki_nama || '-'}</td>
              <td className="num">{r.weight_gram > 0 ? `${r.weight_gram} g` : '-'}</td>
              <td>
                <span className={r.kondisi === 'kotor' ? 'tag warn' : 'tag in'}>
                  {r.kondisi === 'kotor' ? 'Kotor' : 'Bersih'}
                </span>
              </td>
              <td className="num">{r.harga_beli > 0 ? rupiah(r.harga_beli) : '-'}</td>
              <td className="num">
                {r.harga_jual ? rupiah(r.harga_jual) : r.status === 'terjual' && r.harga_jual === 0 ? 'Gratis' : '-'}
                {r.harga_jual > 0 && r.harga_beli > 0 && (
                  <div className={r.harga_jual < r.harga_beli ? 'neg' : 'muted'}>
                    {r.harga_jual < r.harga_beli ? 'rugi' : 'untung'} {rupiah(Math.abs(r.harga_jual - r.harga_beli))}
                  </div>
                )}
                {r.tanggal_jual && <div className="muted">{r.tanggal_jual.slice(0, 10)}</div>}
                {r.metode && <div className="muted">{r.metode === 'qris' ? 'QRIS/Debit' : r.metode === 'transfer' ? 'Transfer' : 'Tunai'}</div>}
              </td>
              <td>{r.note}</td>
              <td>{r.lokasi}</td>
              <td>{r.asal}</td>
              <td>
                {r.status === 'dikirim' && r.belum_sampai ? (
                  <span className="tag out">{r.tujuan_id > 0 ? 'Belum diterima' : 'Belum sampai'}</span>
                ) : (
                  <span className={STATUS_CLASS[r.status]}>{r.status === 'dikirim' && !r.diserahkan ? 'Disiapkan (belum ke kurir)' : r.status === 'di_bp' ? `Di ${r.bp_nama}` : STATUS_LABEL[r.status]}</span>
                )}
                {r.status === 'dikirim' && (
                  <div className="muted">
                    {r.tujuan_id > 0 ? `menuju ${r.tujuan}` : r.bp_nama ? `menuju ${r.bp_nama}` : 'menuju Back Office'}
                    {r.kirim_tgl && `, ${r.kirim_tgl.slice(0, 10)}`}
                  </div>
                )}
                {r.status === 'dikirim' && r.belum_sampai && r.belum_sampai_note && (
                  <div className="muted">{r.belum_sampai_note}</div>
                )}
                {r.status === 'cuci' && (
                  <div className="muted">
                    {r.pencuci || 'Menunggu PJ mengirim ke pencuci'}
                    {r.pencuci && r.cuci_tgl && `, sejak ${r.cuci_tgl.slice(0, 10)}`}
                  </div>
                )}
                {r.status === 'digadai' && gadaiMap[r.id] && (
                  <div className={gadaiMap[r.id].terlambat ? 'neg' : 'muted'}>
                    {gadaiMap[r.id].status === 'lunas'
                      ? 'lunas, ambil di pegadaian'
                      : `sisa ${gadaiMap[r.id].sisa_bulan} bln, ${rupiah(gadaiMap[r.id].sisa)}, jatuh tempo ${gadaiMap[r.id].jatuh_tempo_berikut}${gadaiMap[r.id].terlambat ? ' (terlambat)' : ''}`}
                  </div>
                )}
                {r.status === 'hasil' && <div className="muted">dikelola di menu Lebur</div>}
                {r.status === 'kembali' && (
                  <div className="muted">
                    dari PJ, menunggu konfirmasi back office
                    {r.belum_sampai && ' (ditandai belum diterima)'}
                  </div>
                )}
              </td>
              <td>{r.entry_date.slice(0, 10)}</td>
              <td>
                {bisaEdit && r.status === 'tersedia' && r.jenis !== 'hasil_lebur' && (
                  <button type="button" className="mini" onClick={() => onEdit(r)}>
                    Edit
                  </button>
                )}
                {!bisaEdit && onKeterangan && r.status !== 'terjual' && (
                  <button type="button" className="mini" onClick={() => onKeterangan(r)}>
                    Ubah keterangan
                  </button>
                )}
                {bisaEdit && r.status === 'tersedia' && bolehBaki(r.jenis) && (
                  <button type="button" className="mini" style={{ marginLeft: 6 }} onClick={() => onPindah(r)}>
                    Pindah
                  </button>
                )}
                {r.status === 'terjual' && r.metode && onJual && (
                  <button type="button" className="mini" onClick={() => onJual(r)}>
                    Ubah penjualan
                  </button>
                )}
                {(r.status === 'digadai' || r.status === 'tidak_ditebus') && onGadai && (
                  <button type="button" className="mini" onClick={() => onGadai(r)}>
                    Gadai
                  </button>
                )}
                {bisaVoid && (r.status === 'tersedia' || r.status === 'dikirim') && (
                  <button type="button" className="mini" style={{ marginLeft: 6 }} onClick={() => onBatal(r)}>
                    Batalkan
                  </button>
                )}
              </td>
            </BarisAnimasi>
          ))}
          </AnimatePresence>
        </tbody>
      </table>
    </div>
  )
}
