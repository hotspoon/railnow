# Pipeline Normalisasi Timetable

KIP, KCI, dan snapshot CSV tidak boleh menulis langsung ke tabel aktif dengan aturan masing-masing. Semua sumber melewati kontrak timetable kanonik yang sama.

```mermaid
flowchart LR
    A[KIP API] --> D[Source adapter]
    B[KCI API] --> D
    C[CSV atau mirror JSON] --> D
    D --> E[Canonical snapshot]
    E --> F[Quality gates]
    F --> G[Local staging SQLite]
    G --> H[Turso staging batches]
    H --> I[Atomic swap]
```

## Kontrak kanonik

- Kode stasiun berasal dari source key yang stabil.
- Nama stasiun memakai display name yang sama untuk semua sumber.
- Rute disimpan dengan format `Asal → Tujuan`.
- Perjalanan dikelompokkan dengan identitas sumber dan rute, sehingga dua rute dengan nomor sumber yang sama tidak tercampur.
- Waktu disimpan dalam format `HH:MM`.
- Stop diurutkan secara kronologis dan mendukung perjalanan yang melewati tengah malam.
- Setiap stop memiliki `arrival`, `departure`, `sequence`, dan penanda estimasi yang konsisten.

## Batas kesetaraan

Normalisasi menyamakan bentuk data dan semantik kolom. Snapshot 6 Oktober tetap merupakan snapshot historis. Jumlah perjalanan dan waktu tidak akan sama dengan snapshot baru jika jadwal operasional atau isi sumber berubah.

Sebelum load, quality gates membandingkan jumlah stasiun, perjalanan, stop, duplikasi source key, stop tanpa relasi, dan urutan waktu. Snapshot yang gagal tidak boleh masuk ke swap.
