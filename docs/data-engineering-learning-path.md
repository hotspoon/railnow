# Roadmap Belajar Data Engineering

Project Railnow sudah memiliki contoh alur data engineering yang nyata. Data diambil dari API KIP, disimpan sebagai cache mentah, dinormalisasi, divalidasi, lalu dimuat ke Turso sebagai snapshot jadwal.

## Gambaran kemampuan yang dilatih

```mermaid
flowchart LR
    A[Source API] --> B[Extract]
    B --> C[Raw cache]
    C --> D[Transform]
    D --> E[Data quality]
    E --> F[Load to database]
    F --> G[Serve application]
    G --> H[Observe and improve]
```

## Urutan belajar

### 1. Dasar database dan SQL

Pelajari tabel, primary key, foreign key, index, constraint, transaksi, isolation, dan query plan.

Latihan di project:

- Baca migration pada `db/migrations`.
- Jelaskan hubungan `stations`, `trains`, dan `schedules`.
- Bandingkan query dengan dan tanpa index memakai `EXPLAIN QUERY PLAN`.
- Ukur dampak batch insert terhadap insert satu per satu.

### 2. Extract dan integrasi API

Pelajari HTTP, pagination, rate limit, timeout, retry, idempotency, authentication, dan format JSON.

Latihan di project:

- Tambahkan backoff pada retry API.
- Simulasikan HTTP 429, timeout, dan respons JSON rusak.
- Simpan metadata request seperti waktu pengambilan dan jumlah record.

### 3. Data modeling

Pelajari normalisasi, denormalisasi, natural key, surrogate key, slowly changing data, dan schema evolution.

Latihan di project:

- Gambar ERD untuk tabel jadwal.
- Jelaskan mengapa kode stasiun dipakai sebagai key dari sumber KIP.
- Rancang perubahan schema jika API menambahkan tipe layanan baru.

### 4. ETL dan ELT

Pelajari perbedaan Extract, Transform, Load dan Extract, Load, Transform. Pahami raw data, staging, curated data, dan data lineage.

Pada pipeline KIP:

- **Extract** mengambil katalog stasiun dan jadwal.
- **Raw layer** menyimpan respons JSON di `.cache/kip`.
- **Transform** mengelompokkan record menjadi perjalanan dan pemberhentian.
- **Curated layer** menyimpan data terstruktur di Turso.

### 5. Data quality

Pelajari completeness, validity, uniqueness, consistency, freshness, dan reconciliation.

Latihan di project:

- Tambahkan pemeriksaan duplikasi perjalanan.
- Validasi urutan waktu antar pemberhentian.
- Catat jumlah record yang dibuang saat filtering.
- Buat laporan ringkas sebelum transaksi database dijalankan.

### 6. Reliability dan pipeline recovery

Pelajari checkpoint, resume, idempotent job, atomic swap, dead-letter data, dan failure recovery.

Latihan di project:

- Hentikan refresh di tengah proses lalu lanjutkan dari cache.
- Pastikan kegagalan validasi tidak mengubah timetable aktif.
- Tambahkan run ID agar setiap snapshot dapat dilacak.

### 7. Orchestration

Pelajari scheduling, dependency graph, retries, backfill, dan job state.

Latihan lanjutan:

- Jadwalkan refresh harian.
- Pisahkan job menjadi `fetch`, `validate`, dan `load`.
- Tambahkan aturan bahwa load hanya berjalan jika validation sukses.

Tools yang dapat dipelajari setelah konsep dasarnya kuat:

- cron atau Task Scheduler
- GitHub Actions
- Dagster
- Airflow
- Prefect

### 8. Observability

Pelajari structured logging, metrics, tracing, alerting, dan SLO.

Log progres yang sudah ada dapat dikembangkan menjadi metrik:

- durasi fetch per stasiun
- jumlah record per stasiun
- jumlah journey dan schedule
- jumlah record yang difilter
- durasi transform dan load
- status sukses atau gagal setiap run

### 9. Distributed systems dan warehouse

Setelah nyaman dengan pipeline lokal, pelajari message queue, object storage, partitioning, columnar format, data warehouse, dan streaming.

Urutan lanjutan yang disarankan:

1. PostgreSQL dan query tuning.
2. Object storage seperti S3.
3. Parquet dan partition berdasarkan tanggal.
4. dbt untuk transform SQL.
5. Spark atau DuckDB untuk pemrosesan analitik.
6. Kafka untuk event streaming.

## Proyek latihan bertahap

| Level | Proyek | Hasil belajar |
| --- | --- | --- |
| 1 | Import CSV jadwal ke SQLite | SQL, schema, dan transaksi |
| 2 | Refresh API KIP dengan cache | HTTP, retry, dan raw data |
| 3 | Validasi kualitas snapshot | Data quality dan failure handling |
| 4 | Jadwal refresh otomatis | Orchestration dan alerting |
| 5 | Simpan histori snapshot di Parquet | Object storage dan analytical format |
| 6 | Dashboard ketepatan waktu refresh | Metrics dan observability |

## Checklist kemampuan

- [ ] Bisa menjelaskan alur Extract, Transform, Load.
- [ ] Bisa merancang schema berdasarkan data dari API.
- [ ] Bisa membuat pipeline yang dapat diulang tanpa menggandakan data.
- [ ] Bisa menangani timeout, retry, dan data rusak.
- [ ] Bisa menulis validasi kualitas data sebelum load.
- [ ] Bisa menjelaskan bagaimana transaksi menjaga data lama tetap aman.
- [ ] Bisa mengukur durasi dan jumlah record setiap tahap.
- [ ] Bisa menjadwalkan dan memonitor pipeline.
- [ ] Bisa menelusuri asal suatu record melalui data lineage.

## Cara memakai roadmap ini

Mulai dari pipeline KIP yang sudah ada. Untuk setiap tahap, baca implementasinya, jalankan eksperimen kecil, ukur hasilnya, lalu tulis perubahan dalam test atau dokumentasi. Fokus pada satu konsep sampai dapat menjelaskan alasan desainnya, bukan hanya cara menjalankan perintahnya.
