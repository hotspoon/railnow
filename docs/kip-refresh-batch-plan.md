# Rencana Implementasi Refresh KIP Berbasis Batch

## Tujuan

Mempercepat pengiriman snapshot KIP ke Turso dan membuat proses dapat dilanjutkan setelah koneksi terputus tanpa mengganggu timetable aktif.

## Arsitektur

```mermaid
flowchart TD
    A[Fetch KIP API] --> B[Raw JSON cache]
    B --> C[Normalize locally]
    C --> D[SQLite staging database]
    D --> E[Validate complete snapshot]
    E --> F[Upload batches to Turso staging tables]
    F --> G[Persist checkpoint]
    G --> F
    F --> H[Validate Turso staging]
    H --> I[Short atomic swap]
    I --> J[Active timetable updated]
```

## Tahap implementasi

1. Tambahkan database staging SQLite lokal untuk hasil normalisasi.
2. Simpan `run_id`, jumlah record, dan status validasi setiap snapshot.
3. Tambahkan tabel staging Turso untuk stations, trains, dan schedules.
4. Upload data dalam batch 500–1.000 record per transaksi.
5. Simpan checkpoint berdasarkan `run_id`, nama tabel, dan nomor batch.
6. Saat dijalankan ulang, lewati batch yang sudah berstatus selesai.
7. Validasi jumlah dan relasi data di staging Turso.
8. Lakukan swap singkat ke tabel aktif setelah semua batch selesai.
9. Pertahankan staging terakhir selama beberapa run untuk diagnosis.
10. Tambahkan test untuk retry, resume, batch duplikat, dan kegagalan sebelum swap.

## Aturan keamanan data

- Timetable aktif tidak boleh dihapus sebelum staging lengkap dan tervalidasi.
- Batch harus idempotent dengan `run_id` dan key sumber.
- Checkpoint hanya ditulis setelah transaksi batch berhasil commit.
- Kegagalan upload harus meninggalkan staging yang dapat dilanjutkan.
- Swap akhir harus tetap atomik dan singkat.

## Urutan perubahan kode

1. `cmd/refresh-kip` membuat staging lokal.
2. Normalizer menulis hasil ke staging lokal.
3. Uploader membaca staging lokal dalam batch.
4. Checkpoint disimpan di Turso.
5. Finalizer memvalidasi lalu menukar staging dengan timetable aktif.
