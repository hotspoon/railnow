# Alur arsitektur dan pencarian Railnow

## Diagram arsitektur

```mermaid
flowchart LR
    U[Browser] --> V[Vercel / HTTP Handler]
    V --> H[Chi Router]
    H --> S[Service Go]
    S --> C1[(Cache Stasiun<br/>TTL 5 menit)]
    S --> C2[(Cache Metadata<br/>TTL 30 detik)]
    S --> R[Repository]
    R --> T[(Turso SQLite)]
    T --> R
    R --> S
    S --> H
    H --> U
```

## Flowchart request pencarian

```mermaid
flowchart TD
    A[Browser mengirim /api/v1/search] --> B[Handler validasi from, to, dan time]
    B -->|Tidak valid| C[400 Bad Request]
    B -->|Valid| D[Service cek cache stasiun]
    D -->|Cache tersedia| E[Gunakan daftar stasiun dari memory]
    D -->|Cache kosong atau kedaluwarsa| F[Query stasiun ke Turso]
    F --> G[Simpan hasil selama 5 menit]
    E --> H[Query keberangkatan memakai index]
    G --> H
    H --> I{Ada jadwal langsung?}
    I -->|Ya| J[Ambil metadata snapshot dari cache]
    I -->|Tidak| K[Query jadwal hari berikutnya dan opsi transit]
    K --> J
    J --> L{Metadata ada di cache?}
    L -->|Ya| M[Gunakan metadata cache]
    L -->|Tidak| N[Query metadata ke Turso]
    N --> O[Simpan metadata selama 30 detik]
    M --> P[Buat DTO response v1]
    O --> P
    P --> Q[Hitung ETag]
    Q --> R{ETag sama dengan request?}
    R -->|Ya| S[304 Not Modified]
    R -->|Tidak| T[JSON response + ETag]
```

## Cold request dan warm request

```mermaid
flowchart LR
    A[Cold request] --> B[Query stasiun]
    B --> C[Query keberangkatan]
    C --> D[Query metadata]
    D --> E[Response]

    F[Warm request] --> G[Ambil stasiun dari cache]
    G --> H[Query keberangkatan]
    H --> I[Ambil metadata dari cache]
    I --> J[Response lebih singkat]
```

## Ringkasan alur teks

1. Browser mengirim request pencarian.
2. Handler memvalidasi stasiun dan waktu.
3. Service menggunakan cache stasiun jika masih berlaku.
4. Repository mengambil jadwal dengan index database.
5. Service menggunakan cache metadata snapshot jika tersedia.
6. Transport membuat response JSON versi `v1`.
7. ETag digunakan agar response yang tidak berubah dapat membalas `304 Not Modified`.
