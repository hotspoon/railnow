# Pipeline Refresh Jadwal KIP

Pipeline ini mengambil snapshot jadwal dari API KAI Commuter, menormalisasi datanya, memvalidasi hasilnya, lalu mengganti timetable di Turso secara atomik.

```mermaid
flowchart TD
    A[Mulai refresh-kip] --> B[Ambil katalog stasiun KIP]
    B --> C[Filter stasiun aktif Jabodetabek dan Merak]
    C --> D{Untuk setiap stasiun}
    D --> E{Ada cache JSON yang valid?}
    E -- Ya --> F[Gunakan respons dari cache]
    E -- Tidak --> G[Request API jadwal stasiun]
    G --> H[Simpan respons JSON ke .cache/kip]
    F --> I[Kumpulkan seluruh respons]
    H --> I
    I --> J[Normalisasi per perjalanan kereta]
    J --> K[Filter layanan non-penumpang]
    K --> L[Validasi jumlah stasiun, perjalanan, dan pemberhentian]
    L --> M{Validasi berhasil?}
    M -- Tidak --> N[Batalkan proses dan pertahankan timetable lama]
    M -- Ya --> O{Mode dry-run?}
    O -- Ya --> P[Selesai tanpa mengubah Turso]
    O -- Tidak --> Q[Buka satu transaksi Turso]
    Q --> R[Update stasiun]
    R --> S[Hapus timetable lama]
    S --> T[Insert perjalanan dan schedule baru]
    T --> U[Update metadata snapshot]
    U --> V[Commit transaksi]
    V --> W[Timetable Turso diperbarui]
```

## Istilah tiap tahap

| Tahap | Istilah | Keterangan |
| --- | --- | --- |
| 1 | Extract / fetching | Mengambil katalog stasiun dan jadwal dari API KIP. |
| 2 | Cache | Menyimpan JSON mentah agar proses dapat dilanjutkan tanpa mengunduh ulang respons yang sudah berhasil. |
| 3 | Transform / normalization | Mengelompokkan record API menjadi perjalanan kereta dengan urutan pemberhentian. |
| 4 | Filtering | Mengeluarkan layanan yang ditandai bukan untuk penumpang. |
| 5 | Validation | Memastikan snapshot memiliki stasiun, perjalanan, dan pemberhentian yang masuk akal. |
| 6 | Load / ingestion | Menulis snapshot tervalidasi ke Turso. |
| 7 | Atomic replacement | Timetable lama diganti dalam satu transaksi. Jika proses gagal sebelum commit, data aktif tetap dipertahankan. |

## Mode eksekusi

```mermaid
flowchart LR
    A[refresh-kip -dry-run] --> B[Fetch]
    B --> C[Transform]
    C --> D[Validate]
    D --> E[Berhenti tanpa write ke Turso]

    F[refresh-kip] --> G[Fetch]
    G --> H[Transform]
    H --> I[Validate]
    I --> J[Load ke Turso]
    J --> K[Commit snapshot baru]
```

Perintah tanpa `-dry-run` adalah tahap **load atau data ingestion**. Proses tersebut tidak melakukan deploy aplikasi, karena aplikasi membaca data jadwal dari database Turso saat menerima request.
