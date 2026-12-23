# Rencana implementasi Railnow

Dokumen ini mencatat progres penguatan aplikasi jadwal tanpa mengganti framework.

## Tahap 1 — Data dan backend

Status: selesai

- [x] Kontrak status jadwal dipusatkan untuk `available`, `stale`, `no_service`, `error`, dan `unknown`.
- [x] Validasi umur snapshot jadwal menggunakan batas freshness 30 hari.
- [x] Request ID, logging, recovery, dan timeout 10 detik ditambahkan ke router.
- [x] Index query jadwal sudah tersedia pada migration database.
- [x] Index komposit destination lookup ditambahkan untuk mempercepat join rute.
- [x] Test untuk snapshot stale, jadwal kosong, rute tidak valid, dan waktu pencarian invalid tersedia.

Commit: `682a946 feat(stage1): harden schedule data contracts and request handling`

Follow-up optimization: `88007da perf(db): optimize destination schedule lookups`

Migration `00004_schedule_destination_lookup.sql` harus dijalankan ke Turso melalui `task migrate:turso` sebelum deployment memakai query baru.

Follow-up caching: daftar stasiun disimpan selama 5 menit dan metadata snapshot selama 30 detik per instance service, sehingga warm request tidak mengulang read yang sama ke Turso.

KIP pipeline: `cmd/refresh-kip` mengambil jadwal per stasiun dari `kip.kci.id`, mencatat progress persentase, menyimpan raw JSON untuk resume, memfilter layanan non-penumpang, dan melakukan replacement Turso secara atomik setelah validasi.

## Tahap 2 — UX dan aksesibilitas

Status: selesai

- [x] Label form terlihat dan terhubung secara eksplisit ke kontrol.
- [x] Status loading, offline, retry, dan error memakai live region yang sesuai.
- [x] Focus state tombol, link, dropdown, details, dan time picker diseragamkan.
- [x] Station picker mendukung Arrow Up, Arrow Down, Home, End, dan Escape.
- [x] Layout mobile kecil divalidasi melalui Playwright.

Commit: `512aa76 feat(stage2): strengthen accessibility and mobile interaction states`

## Tahap 3 — Validasi kualitas

Status: selesai

- [x] Unit test Go lulus.
- [x] Vitest frontend lulus.
- [x] Playwright mobile Chromium lulus.
- [x] Test overflow mobile dan kontras dark theme ditambahkan.
- [x] Test budget response endpoint dan render halaman ditambahkan.

Hasil pengukuran terakhir menunjukkan response search 39 ms dan render halaman 374 ms pada environment lokal.

Commit: `ae6f9c4 test(stage3): measure mobile quality and rendering budgets`

## Tahap 4 — Pisahkan domain dari tampilan

Status: selesai

- [x] Response model API dipisahkan ke package `internal/transport`.
- [x] Metadata snapshot jadwal memiliki kontrak transport tersendiri.
- [x] Data posisi kereta real-time memiliki model terpisah dari snapshot jadwal.
- [x] Endpoint `/api/v1/saved-routes/schedules` disediakan tanpa memutus endpoint lama.

Commit: `274ec5e feat(stage4): separate snapshot transport contracts from domain models`

## Tahap 5 — API interaktif bila dibutuhkan

Status: selesai

- [x] Endpoint JSON `/api/v1/search` ditambahkan.
- [x] Response memakai DTO versi `v1`.
- [x] ETag dan `304 Not Modified` mencegah pengiriman ulang response yang tidak berubah.
- [x] Cache pendek digunakan untuk snapshot jadwal.
- [ ] Polling belum ditambahkan karena jadwal snapshot tidak berubah setiap detik.
- [ ] SSE atau WebSocket belum ditambahkan karena sumber posisi real-time belum tersedia.

Commit: `b8751ae feat(stage5): add versioned interactive search API with etag caching`

## Tahap 6 — Evaluasi frontend framework

Status: evaluasi selesai

React, Vue, atau Svelte belum diperlukan. Templ, HTMX, dan JavaScript ringan masih mencukupi kebutuhan aplikasi saat ini. Evaluasi ulang dilakukan jika aplikasi membutuhkan peta posisi bergerak, dashboard interaktif kompleks, state personal lintas halaman, atau sinkronisasi real-time yang lebih berat.

## Validasi terakhir

- `go test ./...` lulus.
- `npm run test:frontend` lulus dengan 8 test.
- Playwright mobile Chromium lulus dengan 9 test.
- Working tree bersih.
- Semua commit dibuat lokal dan belum di-push.
