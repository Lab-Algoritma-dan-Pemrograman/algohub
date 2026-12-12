# Changelog

Semua perubahan penting dicatat di file ini. Format mengikuti [Keep a Changelog](https://keepachangelog.com/id-ID/1.1.0/), dan versi mengikuti [Semantic Versioning](https://semver.org/lang/id/).

## [Belum dirilis]

### Update 8: ujian karyawan satu sesi (2026-12-12)

#### Diubah
- `backend/internal/usecase/praktikum/praktikum_usecase.go`: `ListSesi` untuk ujian praktik sekarang jatuh ke aktivasi ujian bergelombang NULL bila tidak ada aktivasi yang cocok dengan gelombang mahasiswa. Mengaktifkan ujian karyawan (TE AD/TE AE) pola 1 kelas 1 sesi yang aktivasinya tanpa gelombang, tanpa mengubah pencocokan gelombang untuk kelas reguler.

### Update 7: guard kanal OTP Supabase nonaktif (2026-12-12)

#### Diubah
- `backend/internal/usecase/praktikum/auth_usecase.go`: `ResetPassword` sekarang menolak lebih awal bila `SUPABASE_URL`/`SUPABASE_SERVICE_KEY` kosong (ErrBadRequest), menyelaraskan dengan guard yang sudah ada di Register, ForgotPassword, dan sinkronisasi email profil. Setelah ini env storage/auth Supabase dapat dicabut tanpa mematahkan register, lupa password, maupun ganti email — login utama tetap hash lokal + JWT backend sendiri.

### Update 6: writer berkas ke Cloudflare R2 (2026-12-12)

#### Ditambahkan
- `backend/pkg/r2`: client R2/S3 dengan SigV4 manual (stdlib saja) mengikuti interface `objectstore.Client` — Upload, presigned upload/download URL, Delete. Bucket publik mengembalikan URL dari `R2_PUBLIC_BASE_URL`; bucket privat memakai presigned URL.
- Config env `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_PUBLIC_BASE_URL` (default `https://assets.algohub.web.id`), `R2_BUCKET_PUBLIC` (default `public-assets`), `R2_BUCKET_LAPORAN` (default `laporan-besar`) di `backend/internal/config` dan `.env.example`.

#### Diubah
- `backend/internal/app/praktikum.go` dan `elearning.go`: rantai failover penyimpanan menjadi R2 → Vercel Blob → Supabase Storage. Bila env R2 kosong, client R2 nonaktif dan perilaku lama persis dipertahankan, sehingga aman deploy sebelum kredensial R2 diisi.

### Update 5: hemat kuota Vercel Hobby — autosave & heartbeat (2026-12-12)

#### Latar belakang
- Usage 30 hari mendekati batas Hobby: CDN Requests 995K/1M (99,5%), Fluid Provisioned Memory 282,8/360 GB-Hrs, Fluid Active CPU 2j56m/4j. Sumber request terbanyak adalah pola polling frontend, bukan traffic halaman.

#### Diubah
- `apps/praktikum/src/lib/components/Ruang.svelte`: autosave berkala 15 detik → 60 detik, ditambah flush saat tab hidden bila ada draft dirty. Draft lokal tetap tersimpan tiap ketikan dan jalur submit/waktu-habis selalu flush penuh, jadi tidak ada risiko kehilangan jawaban.
- `apps/elearning/src/lib/activity.ts`: heartbeat 60 detik → 5 menit. Tick waktu belajar tetap lokal per detik; hanya frekuensi laporan ke server yang turun (±80%).
- `apps/elearning/src/lib/queries/monitoring.ts`: `STALE_SESSION_MINUTES` 2 → 7, selaras interval heartbeat baru agar sesi aktif tidak terbersihkan dini.

### Update 4: migrasi aset publik ke Cloudflare R2 + perbaikan data mahasiswa terhapus (2026-11-27)

#### Latar belakang
- Supabase Storage tetap membalas HTTP 402 (`exceed_cached_egress_quota`) untuk seluruh GET objek. Semua aset publik (gambar soal, PDF modul, pedoman `.docx`, foto asisten) jadi tidak bisa diambil.
- Mahasiswa melapor web terasa lambat saat membuka halaman, dan sebagian data (kelas, shift, gelombang, kelompok, asisten) tiba-tiba hilang setelah admin mengisinya.

#### Akar masalah data terhapus (3 jalur tulis destruktif)
- `backend/internal/usecase/elearning/profile_usecase.go`: `refresh()` mengirim `updates["kelas"] = ""` setiap login saat token tidak membawa kelas. Trigger DB `users_sync_kelas_jurusan` lalu men-NULL-kan `kelas_id` + `class_code`, dan trigger `users_sync_group_members` menghapus baris `group_members` (asisten ikut lepas). Bukti: 27 dari 28 baris kelas-kosong memiliki selisih `|updated_at - last_login_at| < 10 ms`.
- `backend/internal/usecase/praktikum/user_usecase.go` `UpdateMahasiswa`: PATCH diperlakukan PUT — `Save()` full-struct menimpa `KelasID/Shift/Gelombang/Kelompok` dengan zero-value ketika request parsial.
- `backend/internal/repository/praktikum/user_repository.go` `BulkUpsert`: impor CSV dengan kolom kosong menimpa nilai lama menjadi NULL.
- Kolom yang TIDAK terbukti korup: `kelompok` (398/399 NULL), `gelombang` (231 NULL), `nomor_hp` (240 NULL) — backup lama juga sudah NULL, jadi itu baseline yang memang tak pernah diisi, bukan data hilang.

#### Ditambahkan
- Bucket Cloudflare R2 `public-assets` (APAC) + domain publik `assets.algohub.web.id` (SSL aktif, DNS CNAME `public.r2.dev` otomatis). Bucket `laporan-besar` ikut dibuat.
- Aset dimigrasi: 45 gambar soal keterampilan + ujian (3.6 MB), 3 PDF modul (8.4 MB), 8 pedoman (0.7 MB), 5 foto asisten (7 MB). Semua diverifikasi MD5 lokal = ETag R2.
- `apps/praktikum/src/lib/queries/mahasiswa.ts`: `dashboard` dan `sesi` memakai `meta.persist` (IndexedDB). Skeleton full-page hilang, first paint instan dari cache kunjungan sebelumnya, revalidasi tetap jalan tiap mount.
- `apps/praktikum/src/lib/queries/info.ts`: `asisten` dan `kelasMahasiswa` kini ikut persist.
- `apps/praktikum/tests/vercel-config.test.ts`: assertion CSP `img-src` mencakup `assets.algohub.web.id`.
- Backup DB: `_bak_users_20261126_kelasfix`, `_bak_users_20261126_kelasfix2/3`, `_bak_users_20261127_kelasfix4`, `_bak_konfigurasi_20261127`, `_bak_pedoman_laporan_20261127`, `_bak_users_foto_20261127`, `soal_gambar_url_backup_20261127`.

#### Diubah
- `backend/internal/usecase/elearning/profile_usecase.go`: guard `strings.TrimSpace(p.Kelas) != ""` — kelas kosong tidak pernah dikirim ke DB (mengacu temuan T-30).
- `backend/internal/usecase/praktikum/user_usecase.go` `UpdateMahasiswa`: memakai `BulkUpdateAttrs` dengan map atribut; hanya kolom yang benar-benar dikirim yang ditimpa.
- `backend/internal/repository/praktikum/user_repository.go` `BulkUpsert`: `DoUpdates` memakai `COALESCE(EXCLUDED.kolom, users.kolom)` agar kolom opsional kosong di file impor tidak mengosongkan nilai lama.
- CSP `img-src` `apps/praktikum/vercel.json`: menambah `https://assets.algohub.web.id`.
- `public.konfigurasi.modul_file_url`, `public.pedoman_laporan.file_url`, `public.soal.gambar_url` (74/74), `public.users.foto_url` (5 baris): prefix Supabase Storage diganti `https://assets.algohub.web.id/`. Tabel `konfigurasi` disalin dulu ke `_bak_konfigurasi_20261127`.

#### Diperbaiki
- Download modul `/info/modul` kembali normal: endpoint membalas URL R2, PDF 1.79 MB terunduh 200 `application/pdf`.
- Pedoman laporan `.docx` dan foto asisten kembali bisa dimuat dari R2.
- Data kelas mahasiswa dire-backfill dari `Penilaian Praktikum (2).xlsx` (303 baris valid). Setelah backend fix live, sisa `kelas_id` NULL hanya 9 baris: 7 mahasiswa TE AD/AE (di luar cakupan Excel) + 2 akun uji (`202711001`, `202711003`). Nol mahasiswa Excel yang kosong.

#### Diverifikasi
- Backend: `gofmt` bersih, `go build ./...` exit 0, `go test ./internal/usecase/... ./internal/repository/praktikum/...` exit 0. Negative check: patch dibalik sementara → test baru `TestUpdateMahasiswa_PartialRequest_DoesNotClearOptionalFields` FAIL dengan `Update(*entity.User)` menerima `KelasID/Shift/Gelombang/Kelompok = nil` (membuktikan mekanisme).
- Frontend: `svelte-check` 0 error (36 warning a11y pre-existing); vitest praktikum 76/76.
- DB akhir: 377 mahasiswa; `display_mismatch` 0; `dangling kelas_id` 0; `soal.gambar_url` ke R2 74/74 dan Supabase tersisa 0; referensi `supabase.co` pada `konfigurasi`/`pedoman_laporan`/`soal`/`users.foto_url` = 0.
- R2: 45/45 gambar soal cocok ukuran; modul PDF 200 `application/pdf`; pedoman `.docx` 200 valid; foto asisten MD5 = ETag.
- Deploy: backend `algohub-api` → alias `api.algohub.web.id` (`/api/health` 200); frontend `algohub-praktikum` → alias `praktikum.algohub.web.id` (200, CSP header memuat domain R2).

#### Diketahui (belum dikerjakan)
- Backend masih menulis aset baru ke Supabase Storage (pkg/supabase + `konfigurasi_handler` upload). Upload admin berikutnya akan menyimpan URL Supabase lagi — cutover writer ke R2 belum dilakukan.
- Cold start backend 3.4s tetap ada (Vercel serverless). Ping keep-warm cron TIDAK diterapkan: pada plan Hobby ping tiap menit memakan ~720% kuota function invocations. Pertimbangan migrasi backend (Rust/CF Workers, Fly.io, Railway) tertunda.
- Kasus C: NIM `202515015` (Excel TE E vs DB TE A) sengaja tidak diubah, menunggu keputusan.
- `users.kelompok` praktis kosong (376/377 NULL) dan tidak ada sumbernya di production — perlu input manual.

### Update 3: failover storage & proteksi jawaban saat Supabase 402 (2026-11-24)

#### Latar belakang
- Supabase Auth, REST, dan Storage membalas HTTP 402 (kuota/billing habis). Ini bukan RLS dan bukan gangguan database.
- Data inti (jawaban, nilai, absensi, user) memakai koneksi PostgreSQL langsung (`DATABASE_URL_PRAKTIKUM`, `DATABASE_URL_SIAKAD`, `DATABASE_URL_ELEARNING`), sehingga baca/tulis tetap normal. Diuji dengan transaksi `BEGIN/UPDATE/ROLLBACK`.

#### Ditambahkan
- `backend/pkg/objectstore`: antarmuka `Client` + `Failover` (primary lalu fallback) untuk penyimpanan berkas.
- `backend/pkg/vercelblob`: klien HTTP Vercel Blob (upload, signed upload/download, delete, public/private).
- Store Vercel Blob: `algohub-public-assets` (publik, gambar/PDF) dan `algohub-private-reports` (privat, laporan besar). Env baru: `PUBLIC_BLOB_READ_WRITE_TOKEN`, `REPORT_BLOB_READ_WRITE_TOKEN`.
- Draft jawaban praktikum di `localStorage` per user+sesi+course (`apps/praktikum/src/lib/answer-drafts.ts`), TTL 7 hari.
- Fallback avatar `ui-avatars` saat foto Supabase gagal dimuat.

#### Diubah
- Upload praktikum, gambar materi E-Learning, dan laporan besar memakai objectstore failover: Vercel Blob didahulukan, Supabase Storage menjadi cadangan.
- CSP `apps/praktikum` dan `apps/siakad` mengizinkan host `*.public.blob.vercel-storage.com` dan API Blob.
- Register praktikum: bila Supabase Auth 402, akun tetap dibuat dengan bcrypt lokal dan roster diklaim; OTP disinkronkan setelah kuota pulih.

#### Diperbaiki
- Autosave jawaban: draft lokal disimpan setiap ketikan, dipulihkan saat halaman dibuka, dan submit diblokir bila masih ada jawaban yang belum sampai ke server.
- Timer habis tidak lagi menampilkan "otomatis ter-submit" bila penyimpanan terakhir gagal.
- 401 di tengah ujian tidak menghapus draft lokal; draft dipulihkan setelah login ulang.
- Race condition autosave vs ketikan baru diselesaikan dengan revision counter.

#### Verifikasi
- `go build ./...`, `go vet ./...`, `go test ./...` EXIT 0.
- Vitest praktikum 76/76; SIAKAD 69/69; E-Learning 243/243; `svelte-check` 0 error.
- Production: `/api/health` 200; upload 1x1 PNG via API 201 dan file terbaca 200 dari Blob publik; upload tanpa token 401; CSP praktikum/siakad memuat host Blob; halaman 4 app 200.
- DB: 4.792 baris `jawaban_mahasiswa`, 877 diperbarui dalam 7 hari, uji tulis `BEGIN/UPDATE/ROLLBACK` berhasil.
- Backup: `algohub-backup-2026-11-24T07-57-27-615Z` (dump lokal + private Blob `database-backups/...`).
- Catatan: foto/PDF lama di Supabase Storage dan OTP tetap tidak tersedia sampai kuota Supabase dipulihkan; berkas lama tidak dihapus.

### Update 2: struktur, auth, UI, dan hardening (2026-11-23)

#### Ditambahkan
- `apps/docs`: `algohub-docs` dipindah ke dalam monorepo sebagai workspace member (`@algohub/docs`). `.git` kosong dan `bun.lock` terpisah dibuang; lock kini satu di root. Git Vercel project `algohub-docs` terhubung ke repo ini dengan Root Directory `apps/docs` dan `sourceFilesOutsideRootDirectory=false` (sebelumnya hanya 148 file ter-upload sehingga build gagal "Root Directory apps/docs does not exist").
- `apps/praktikum/src/lib/sanitize.test.ts`: 12 test vitest untuk `sanitizeSoal` (script tag, onerror, javascript: URL, iframe/object/style, string aman, null) dan `firstName` (null, kosong, spasi berlebih, emoji).
- `apps/praktikum/src/lib/utils.ts`: `firstName()` (guard nama null/emoji) dan `fmtNilai()` (`Intl.NumberFormat('id-ID')`).
- Blok mobile baseline di `app.css` keempat app: input 16px pada `pointer: coarse` (anti iOS zoom), `-webkit-tap-highlight-color: transparent`, `overscroll-behavior: none`, `user-select: none` pada kontrol, plus `prefers-reduced-motion` untuk siakad & elearning.
- Meta `theme-color` light/dark + `color-scheme` dan viewport `viewport-fit=cover, interactive-widget=resizes-content` di keempat `app.html`.

#### Diperbaiki
- `apps/praktikum` laporan-besar: `{@html data.deskripsi}` kini disanitasi `sanitizeSoal` (DOMPurify, dependency existing) — menutup vektor XSS dari konten admin.
- `apps/praktikum` dashboard: `data.profil.nama.split(' ')` diganti `firstName(data.profil.nama)` — mencegah TypeError yang memblankakan seluruh dashboard saat `nama` null.
- `apps/praktikum` backend: `ClientIP` memakai trusted platform `X-Vercel-Forwarded-For` (XFF spoof client ditolak, fallback `RemoteIP` untuk dev lokal); cron secret dibandingkan `crypto/subtle.ConstantTimeCompare`; logout praktikum kini mencabut `jti` via tabel `revoked_tokens` (pola siakad), token legacy tanpa `jti` tetap diterima.
- `apps/praktikum` UI: skeleton loading dashboard/admin, kontras badge ≥ 12:1 via `statusBadgeClass`, label/aria pada filter riwayat, toast error saat cache basi + `Toaster` dipasang, AppShell memakai token warna (visual identik), animasi tunggal + `prefers-reduced-motion`, font Nunito mati dihapus, label role topbar, urutan nav mahasiswa.
- `apps/praktikum` UI lanjutan: riwayat nilai mobile menjadi card-stack (tak lagi scroll-samping), nav admin dikelompokkan 5 grup (15 link utuh), `.aurora` dead markup dihapus.
- `apps/praktikum` a11y: `:focus-visible` ring di `.input`, login, `.sidebar-link`, `.logout-btn`; error form pindah dekat field dengan `role="alert"`/`aria-describedby`; `:active` feedback filter sesi; `transition-all` → properti eksak 200ms.
- `apps/praktikum` stress-test: `break-words` pada teks panjang, `Intl.NumberFormat` untuk angka statistik & nilai, `.badge` `nowrap` + `shrink-0`, `labelShift` (shift 0 tampil "Arsip"), fallback label status/jenis, baris kosong tabel kelas admin.
- `100vh` → `100dvh`/`100svh` pada shell elearning/siakad, terminal-demo, playground, LessonView, Ruang, AppShell, dan hero portal.

#### Dihapus
- Folder `algohub-docs` lama (duplikat `apps/docs`, 37 file src identik).
- Schema arsip `legacy_preserve` (42 MB, 78.829 baris) dari database setelah dibackup penuh ke luar repo (16 JSONL + metadata, terverifikasi jumlah & hash).

#### Keamanan database
- RLS aktif di `revoked_tokens`; GRANT `anon`/`authenticated` dicabut dari `revoked_tokens` dan `schema_migrations` (sebelumnya anon dapat `TRUNCATE`).

#### Verifikasi
- `go build ./...` EXIT 0, `go test ./...` EXIT 0.
- Build 4 app (portal/praktikum/siakad/elearning) sukses; svelte-check praktikum 0 error; vitest sanitize 12/12 lulus.
- Deploy Vercel READY untuk praktikum & docs; `docs.algohub.web.id` HTTP 200.
- Catatan: test `fetch-compiler` portal gagal 2 = pre-existing (fixture `git clone`), bukan dari update ini.

### Perbaikan progress E-Learning nol (2026-11-21)

#### Diperbaiki
- `apps/elearning`: `completedLessonsQuery` masih memfilter `row.completed` ala respons Supabase lama, padahal `GET /progress/me/lessons` backend Go mengembalikan `Page<string>` berisi `lesson_id` yang sudah difilter `completed = true`. Akibatnya semua ID terbuang dan progress praktikan selalu tampil 0 meski data di tabel `student_progress` aman.
- `packages/api-client`: tipe `progress.myLessons` dikoreksi dari `Page<StudentProgress>` menjadi `Page<string>` sesuai kontrak backend.
- Mock `myLessons` di `tests/persist.test.ts` dan `tests/gamification-pages.test.ts` disesuaikan ke bentuk baru (array string).

### Redesign landing portal (2026-11-20)

#### Diubah
- `apps/portal`: landing `algohub.web.id` dibangun ulang mengikuti export situs Framer (`_docs.old/frmer/site-export-1795127296700`), memakai spesifikasi visual asli dari HTML/CSS export: Ground/Page `#f4f4f4`, Ink/Primary `#0a0a0a`, Ink/Muted `#605f5f`, Ink/Faint `#8a8a8a`.
- Hero kini dua kolom (teks kiri + panel gambar kanan, aspect-ratio 0.8, max-width 460px, bg `#ececec`), menggantikan layout satu kolom terpusat.
- Tipografi disamakan dengan preset Framer: welcome/nama/role 90→36px w600 ls-0.045em lh1.08em; intro 16px lh1.55em; judul section 56px; judul kartu 18px w500.
- Tombol menjadi pill (radius 999px, padding 14×26, Fill `#0a0a0a`/teks `#f4f4f4`; Line border `rgba(10,10,10,0.1)`).
- Kartu platform kini memakai cover gambar (aspect-ratio 1.333, radius 20px) + meta (judul 18px + type·year 12px) + summary 14px, menggantikan kartu ikon.
- Footer menjadi panel gelap (`#0a0a0a`, radius 32px) dengan lead 56px, bar copyright + 3 link layanan (hover `#8a1538`), dan wordmark "AlgoHub" raksasa 174px beranimasi wave (weight 200→900).

#### Ditambahkan
- `apps/portal/static/framer/`: gambar cover kartu & panel portrait hasil ekspor Framer.

#### Ditambahkan
- `apps/portal/src/lib/components/TypeRotator.svelte`: komponen ketik-berputar (Svelte 5 runes) untuk rotator kata hero.

### Cutover (2026-11-19)

#### Diubah
- Semua domain produksi dipindahkan dari proyek Vercel lama ke proyek baru. `api.algohub.web.id` → `algohub-api`, `praktikum.algohub.web.id` → `algohub-praktikum`, `algohub.web.id` + `www` → `algohub-portal`, `siakad.algohub.web.id` → `algohub-siakad`, `elearning.algohub.web.id` → `algohub-elearning`. DNS Cloudflare tidak diubah (semua tetap `CNAME cname.vercel-dns.com`).
- `PUBLIC_COMPILER_BASE_URL` praktikum dan elearning diganti dari alias preview ke `https://algohub.web.id/compiler/v1/`, lalu keduanya di-redeploy.

#### Verifikasi
- Kelima domain 200. Login praktikum, siakad, dan elearning lewat domain produksi 200. SSO siakad → elearning 302. Compiler C 200 immutable. Redirect lama portal `/info/*` → `praktikum.algohub.web.id` 301.
- Proyek Vercel lama (`labap-*`) dorman tapi tidak dihapus, sebagai jalur mundur sampai 7 hari (08-deploy.md).
- Pemindahan domain antar proyek memicu verifikasi TXT baru setiap kali. Ditangani lewat MCP Cloudflare, jadi tidak perlu input manual per langkah.

### Persiapan cutover (2026-11-18)

#### Ditambahkan
- `.vercelignore` di root: `node_modules`, hasil build, worktree, artefak agent, file `.env*`, dan file compiler portal tidak ikut diunggah saat `vercel deploy`.
- Project Vercel `algohub-portal`, `algohub-praktikum`, `algohub-siakad`, `algohub-elearning` dengan Root Directory `apps/*`, framework kosong, dan "Include source files outside Root Directory" aktif. Alias production: `algohub-portal-gamma.vercel.app`, `algohub-praktikum.vercel.app`, `algohub-siakad-snowy.vercel.app`, `algohub-elearning-kappa.vercel.app`.
- Env production `algohub-api`: `CRON_SECRET`, `SUPABASE_*`, `FB_SCRYPT_*`, `GLOT_*`, `OLLAMA_*`, `DATABASE_URL_ELEARNING`, `SIAKAD_JWT_SECRET`, `GEMINI_API_KEY`, `VAPID_PRIVATE_KEY`, `ELEARNING_SUPABASE_*`, `ELEARNING_APP_URL`. Sembilan env yang sebelumnya hanya target preview ikut dipasang di production, ditambah `AUTH_MODE=dual`.

#### Diubah
- `PUBLIC_API_BASE_URL` praktikum, siakad, dan elearning diarahkan ke `https://algohub-api.vercel.app` (backend baru). Sebelumnya menunjuk `api.algohub.web.id`, backend lama, yang menolak origin preview Vercel dengan 403 sehingga login dari frontend baru gagal "failed to fetch".
- CSP `connect-src` praktikum, siakad, dan elearning mengizinkan `https://algohub-api.vercel.app` dan `https://api.algohub.web.id` sekaligus. Yang pertama dipakai frontend preview saat ini, yang kedua tetap berlaku setelah domain dipindahkan ke backend baru di cutover C1.
- `DATABASE_URL_SIAKAD` dan `DATABASE_URL_ELEARNING` di `algohub-api` production diisi DSN yang sama dengan `DATABASE_URL_PRAKTIKUM` (project `oidwvfcxlxfyojkyurmm`). Ketiga app memakai satu DB, tidak ada project Supabase siakad terpisah.
- `backend/vercel.json`: jadwal cron `/api/cron/siakad/check-shifts` dicabut sampai cutover C4, karena `labap-siakad` masih menjalankan `cron-check-shifts` pada DB yang sama sehingga push shift bisa terkirim ganda. Route-nya tetap terpasang dan bisa dipicu manual.
- `repository/siakad/notify`: nomor HP dibaca dari `coalesce(nullif(trim(nomor_hp), ''), nullif(trim(phone_number), ''))`. Kolom `phone` tidak ada di DB inti, sehingga kirim WA/push lewat `targetUserId` selalu gagal "Nomor WhatsApp tujuan tidak ditemukan" (T-74).
- `usecase/siakad`: RPC `check_already_absent_secure` dan `save_elearning_progress_secure` dihapus dari whitelist izin (praktikan, asisten, `staffSelfRPCs`). Keduanya tidak ada di DB inti dan tidak dipanggil frontend siakad baru (T-75).
- CSP `connect-src` praktikum dan elearning mengizinkan `https://algohub-portal-gamma.vercel.app`, sumber file compiler selama transisi. Nama `algohub-portal.vercel.app` sudah dipakai akun Vercel lain, jadi alias production project portal memakai akhiran `-gamma`.
- Domain siakad di backend menjadi opsional. Kalau `DATABASE_URL_SIAKAD` kosong, route siakad dan cron siakad tidak dipasang, sementara praktikum dan elearning tetap jalan. Kalau DSN siakad diisi tanpa `DATABASE_URL_ELEARNING` atau `SIAKAD_JWT_SECRET`, server tetap gagal start. Sebelumnya env siakad yang belum lengkap ikut mematikan praktikum.

#### Diketahui
- `/compiler/v1/SHA256SUMS` tidak disajikan portal (404). `scripts/fetch-compiler.ts` hanya membaca checksum itu untuk memverifikasi unduhan; integritas `clang` sudah dicocokkan dengan GitHub Release `compiler-v1`.
- `WA_GATEWAY_TOKEN` dan `BYNARA_API_KEY` tidak ada di folder `_secrets` (hanya VAPID private key). Keduanya belum dipasang di `algohub-api` production.
- Selama `DATABASE_URL_SIAKAD` kosong, route `/api/cron/keep-alive` tidak terpasang karena ikut blok siakad. Sejak DSN siakad diisi, `keep-alive` mem-ping kedua project Supabase, dan `check-shifts` tetap dicabut dari `vercel.json` sampai cutover C4.
- RPC `check_already_absent_secure` dan `save_elearning_progress_secure` tidak ada di DB inti walaupun masih ada di whitelist izin (T-75). Tidak dipanggil frontend siakad baru.
- 10 baris data siakad (`financial_records` 3, `inventory_items` 3, `equipment` 1, `inventory_rentals` 3) hanya ada di `huddecanbapwjairmaef`, belum dimigrasi ke DB inti (T-76).
- Cron `check-shifts` (07.00) di `labap-siakad` lama masih aktif bersama `algohub-api` pada DB yang sama, jadi push shift bisa terkirim ganda sampai proyek lama dimatikan di cutover C4 (T-77).
### Fase 9 — apps/portal (2026-11-18)

#### Ditambahkan
- `apps/portal`: landing `algohub.web.id` yang di-prerender penuh (tanpa function), dengan link ke siakad, elearning, dan praktikum, plus halaman `/404`. Aksesibilitas Lighthouse 100.
- `/compiler/v1/{clang,lld,memfs,sysroot.tar}` diunduh saat build oleh `fetch-compiler` dari GitHub Release `compiler-v1` dan dicek SHA-256. Build gagal kalau ada file yang tidak cocok. File compiler tidak disimpan di git.
- `apps/portal/vercel.json`: redirect 301 semua URL lama praktikum (`/info`, `/praktikum`, `/playground`, `/playground-c`, `/layanan`) ke `praktikum.algohub.web.id` dengan path dan query yang sama, header compiler (`immutable`, CORS `*`, CORP `cross-origin`), header keamanan, dan cache aset.
- Test Vitest untuk setiap redirect dan header, test `fetch-compiler` dengan release palsu (cocok dan tidak cocok), dan 4 e2e Playwright terhadap hasil build.

#### Diubah
- `scripts/fetch-compiler.ts` tidak lagi memakai streaming Bun, yang kadang macet di Windows.
- Test yang menjalankan proses bun diberi batas waktu 60 detik.

#### Diketahui
- Header HSTS `includeSubDomains; preload` memaksa HTTPS di semua `*.algohub.web.id`. Sebelum cutover langkah 3, pastikan tidak ada subdomain yang hanya melayani HTTP.
- Font KaTeX ±1,2 MB ikut masuk build portal lewat CSS `@algohub/ui` (T-73).

### Fase 8 — apps/elearning (2026-11-18)

#### Ditambahkan
- `apps/elearning`: SvelteKit 3 SPA statis dengan 13 route. Navigasi berbasis store lama diganti URL: `/`, `/login`, `/sso`, `/dashboard`, `/courses`, `/lesson/[id]`, `/playground`, `/leaderboard`, `/profile`, `/admin`, `/monitoring`, `/auditlog`, dan `/terminal-demo`. Guard role sama dengan `App.tsx` lama.
- Login lewat SSO (`/sso?code=`, kode ditukar ke `receive-token`) atau login langsung. Token Realtime diambil dari `auth/supabase-token` dan diperbarui sebelum kedaluwarsa. `supabase-js` hanya dipakai untuk `.channel()`.
- Compiler C dan Python lewat `@algohub/runner`. Grafik matplotlib dari `images[]`.
- PWA lewat `@vite-pwa/sveltekit`: manifest dan service worker. Service worker tidak meng-cache respons API (NetworkOnly).
- `@algohub/api-client/elearning` (client untuk 64 route + `elearningKeys`) dan `@algohub/ui` MarkdownRenderer serta RichTextRenderer.
- 243 unit test dan 30 e2e Playwright (mock API + mock Realtime, compiler asli). Script root `dev:elearning`.

#### Diubah
- Yang dipersist ke IndexedDB hanya levels, modules, dan leaderboard. Query lesson **tidak** dipersist, karena staf menerima kunci jawaban (`correctAnswer`, `solution`). Akibatnya daftar lesson juga tidak tersedia offline untuk mahasiswa.

#### Diperbaiki
- E2E lesson Python kadang gagal karena menunggu teks "Menyiapkan" hilang, padahal cek itu bisa lolos sebelum teks dirender. Sekarang e2e menunggu tombol Jalankan aktif. Diverifikasi 30/30 tiga kali berturut-turut.

#### Diketahui
- Belum diuji dengan backend nyata: SSO dari siakad, Realtime, instal PWA offline, upload gambar lesson, dan AI grading.
- Pola tunggu yang sama masih ada di `playground.spec.ts` elearning dan `compiler.spec.ts` praktikum. Keduanya stabil di semua run (T-72).
### Fase 6 — apps/siakad (2026-11-18)

#### Ditambahkan
- `apps/siakad`: SvelteKit 3 SPA statis dengan 21 halaman. Role dan menu key sama dengan `App.tsx` lama, dan menu key dicek lewat `get_division_access_secure` seperti `lib/auth.tsx` lama.
- Data lewat backend Go (`/api/siakad/*`) dengan TanStack Query, `credentials: 'include'`, dan Bearer. Yang dipersist ke IndexedDB hanya pengaturan publik, jadwal, tautan, dan katalog barang.
- Realtime Supabase hanya untuk `.channel()` (mati kalau `PUBLIC_SUPABASE_URL` kosong). Service worker `/service-worker.js` menangani push dan klik notifikasi.
- `@algohub/api-client/siakad`: `createSiakadApi` (`rpc` dengan `{ data, error }`, `.single()`, `.maybeSingle()`, endpoint auth/notify/AI/SSO) dan `siakadKeys`.
- `@algohub/ui`: input, label, select, tabs, badge, switch, checkbox, textarea, separator, sheet, tooltip, skeleton, sidebar, dan hook `is-mobile`.
- E2E Playwright `apps/siakad/e2e` (mock API + mock Realtime): login per role, guard role dan menu key, aksi tulis halaman inti, Realtime, dan logout. Hasilnya 21 lulus. Script root `dev:siakad`.

#### Diubah
- Sesi memakai `token`/`user` dari `@algohub/auth`, bukan `lab_jwt_token`. User perlu login ulang setelah cutover.
- `/service-worker.js` menggantikan `/sw.js`, jadi subscription push lama perlu subscribe ulang.
- Logout berurutan: unsubscribe push → revoke token → bersihkan cache Query, IndexedDB, dan token.

#### Diketahui
- Belum diuji dengan backend nyata, dan SQL siakad masih diuji dengan mock (lihat Fase 5).
- Aksi tulis kritik-saran, buat-qr, manajemen-jadwal, manajemen-kelas, ketersediaan, laporan-keuangan, manajemen-sewa, dan pengaturan belum punya e2e.
### Fase 4 — apps/praktikum (2026-11-18)

#### Ditambahkan
- `apps/praktikum`: SvelteKit 3 SPA (`adapter-static`, fallback `index.html`, `ssr = false`) dengan 39 route lama. Isinya: info, layanan, playground, auth, mahasiswa, ruang pengerjaan pretest/posttest/keterampilan/ujian, 15 halaman admin, dan superadmin/pengaturan. Guard token dan role ada di `+layout.ts`.
- Semua data lewat TanStack Query. Persist IndexedDB per user (`algohub-praktikum-<id>`) hanya untuk whitelist (`info.*`, `admin.kelas`, `profile`). Logout mengosongkan cache memori dan IndexedDB.
- Package `@algohub/api-client` (modul praktikum + query key factory), `@algohub/query` (QueryClient + persister IndexedDB), dan `@algohub/auth` (sesi, `requireRole`, logout). `@algohub/ui` mendapat DataTable, VirtualList, dan RichTextEditor. `@algohub/runner` mendapat `compilerDir()` dan `formatResult()`.
- `apps/praktikum/vercel.json`: header keamanan, CSP, COOP/COEP di semua path, cache `/runner` dan `/_app/immutable`, dan rewrite SPA.
- `scripts/fetch-compiler.ts`: unduh Release `compiler-v1` dan cocokkan dengan `SHA256SUMS`. Script root `dev:praktikum`, `fetch-compiler`, dan `test:e2e`.
- E2E Playwright `tests/e2e/praktikum` (mock API same-origin, compiler asli): auth per role, compiler C/Python interaktif, sesi sampai submit dan timer habis, rekap nilai 1.200 baris dengan Virtual, admin, dan persist. Hasilnya 30 lulus.

#### Diubah
- Halaman memanggil API di `/api/praktikum/*`. Token disimpan di origin baru, jadi pengguna perlu login ulang saat cutover.
- Worker compiler hanya dibuat di halaman yang punya editor, dan dashboard mem-prefetch file compiler.
- Cache Query: `staleTime` default 30 detik. `/info` dan `/info/jadwal` 5 menit (pengganti `setHeaders` 300 detik). Dashboard, sesi, dan ruang `0`.
- Root `tsconfig.json` memakai `types: ['bun']`. Root `package.json` mendapat `@types/bun` dan `@playwright/test`.
- ESLint dan Prettier mengabaikan `.worktrees/` dan `.agents/` supaya lint lokal tidak ikut memeriksa worktree fase lain.

#### Diketahui
- E2E belum masuk CI.
- Galeri `/info` (`src/lib/galeri`, 39 file, ±17,9 MB) dibawa apa adanya, dan berpengaruh pada Fast Data Transfer. Kandidat kompresi di update berikutnya.
- Belum diuji dengan backend nyata: login hash Firebase, upload/download laporan besar (Storage), AI grading, cron auto-submit, dan rate limit `/run`.
- Temuan T-43..T-71.
### Fase 7 — Backend elearning (2026-11-18)

#### Ditambahkan
- Domain elearning di backend Go: 64 route di `/api/elearning/*`, menggantikan 10 Vercel Function `elearning/api/*.ts` dan 59 query Supabase yang dulu dijalankan langsung dari browser (53 menjadi endpoint, 5 kode mati tidak dibawa, 1 keep-alive milik Fase 5). Peta lengkapnya ada di `docs/updates/elearning-rls.md` § Peta query, dan tabel endpoint di `docs/api.md` § E-Learning.
- Auth: `verify` menerima 3 format token (siakad, elearning, Go praktikum). Juga `receive-token`, `login` (lewat usecase praktikum dengan audit dan rate limit 10/menit per IP), `auth/supabase-token` (re-sign JWT Supabase, deteksi encoding secret dari `auth.ts`), dan `POST /sso` (form dari siakad → 303 ke `/sso?code=…`, code AES-256-GCM sekali pakai dengan umur ≤ 60 detik).
- `ai` (rotasi key Gemini), `grade` (konkurensi 3, Gemini atau Ollama), `report`, dan `validate-quiz`.
- Kurikulum, progres, streak, profil, pencapaian, admin users, game Bug Hunt, leaderboard (termasuk mingguan), prestige (RPC `do_prestige_reset`), playground, sesi, monitoring, activity log, dan upload `lesson-images`.
- RLS ditiru di `usecase/elearning`: 137 `CREATE POLICY` dipetakan (56 aktif). Aturannya beserta column grant `users` dan trigger `auth_role()` didokumentasikan di `docs/updates/elearning-rls.md`, dengan 124 test diizinkan/ditolak untuk 62 aturan.
- `pkg/gemini.GenerateParts` (API key lewat header `x-goog-api-key`, bukan URL) dan `pkg/ollama/native.go` (API native Ollama untuk elearning).

#### Diubah
- Respons memakai envelope `pkg/response`. Pesan dan status code lama tetap sama.
- Error baca DB yang dulu ditelan menjadi `[]`/`0`/`null` sekarang 500 (game, leaderboard, playground, sebagian progres). Error non-Postgres dibalas `Internal server error`.
- Daftar dipaginasi maksimal 100 (`/monitoring/*`, `/activity-logs`, `/admin/users`). `PUT /curriculum` dan `PUT /game/questions` berjalan dalam satu transaksi.
- `golang.org/x/text` menjadi dependency langsung (`collate` untuk urutan leaderboard mingguan).

#### Diketahui
- SQL repository hanya diuji dengan mock. Sebelum cutover, wajib diuji di salinan non-prod DB elearning, lalu `select * from pg_policies where schemaname='public'` dicocokkan dengan `docs/updates/elearning-rls.md`.
- Perilaku lama yang salah tetap ditiru dan dicatat sebagai T-23..T-40 (misalnya koordinator ditolak di `ai`/`grade`, dan `xp_earned` game tanpa batas).
### Fase 5 — Backend siakad (2026-11-18)

#### Ditambahkan
- Domain siakad di backend Go (`internal/*/siakad/`, `handler/siakad/`, `handler/cron/`, `router_siakad.go`, `config/siakad.go`, `app/siakad.go`), port dari 11 file `siakad/api/*.ts`. Pemetaan endpoint lama → baru ada di `docs/api.md` § Siakad.
- Gateway `POST /api/siakad/rpc?fn=<nama>`: alias role, `PUBLIC_RPCS`, `ROLE_PERMISSIONS`, injeksi `p_*_id` dari JWT, dan `stripCredentials`, sama dengan `rpc.ts`. Nama fungsi hanya diambil dari whitelist. Nama dan tipe argumen dibaca dari `pg_proc`, dan seluruh body dikirim sebagai satu parameter `?::json` (`json_to_record`).
- Auth siakad: login (rate limit, bcrypt lewat `login_user`, `system_settings`), logout (`revoke_token`), dan verify (cookie `siakad_token` `Domain=.algohub.web.id; SameSite=Lax` atau header `Authorization`).
- `generate-jwt` (SSO ke elearning), `analyze-schedule` (Gemini atau Bynara, Stepfun hanya menerima gambar), `send-push` (VAPID), `send-wa`, dan `sync-elearning` (membaca `DBs.Elearning`, menulis `elearning_progress` di `DBs.Siakad`, sesuai lokasi tabel di prod).
- Cron `GET /api/cron/siakad/check-shifts` (07.00) dan `GET /api/cron/keep-alive` (00.00, ping kedua project Supabase) dengan `CRON_SECRET` Bearer yang dibandingkan secara constant-time. Keduanya terdaftar di `backend/vercel.json`.
- Package `pkg/jwt/roles.go` (satu `NormalizeRole`), `pkg/gemini`, `pkg/bynara`, `pkg/webpush` (`SherClockHolmes/webpush-go`), dan `pkg/whatsapp`.
- Test matriks role × RPC, injeksi identitas, cookie, cron, push, WA, AI (httptest), sync, dan seam route praktikum + siakad pada satu engine.

#### Diubah
- `config.Load()` mewajibkan `DATABASE_URL_SIAKAD`, `DATABASE_URL_ELEARNING`, dan `SIAKAD_JWT_SECRET`. Tanpa ketiganya, server gagal start.
- Cron siakad sekarang wajib `CRON_SECRET`. Sebelumnya `check-shifts` terbuka dan `keep-alive` hanya mengecek header `x-vercel-cron`, yang bisa dipalsukan.
- Error 500 yang bukan dari Postgres (misalnya gagal konek pgx) dibalas `Internal server error`, tidak lagi memuat user, host, atau nama database.

#### Diketahui
- SQL baru hanya diuji dengan sqlmock. Beberapa kolom belum dicocokkan dengan skema prod (`schedule_assignments.*`, `users.phone`, `users.nama/class_code/major`, `sso_handshakes.user_id`, `group_assistants.schedule_id`). Wajib diuji di preview sebelum cutover.
- Satu `CRON_SECRET` dipakai bersama oleh cron praktikum (cron-job.org), cron siakad, dan bypass `send-push`/`send-wa` (`T-41`).
### Fase 2 — Backend praktikum (2026-11-17)

#### Dipindahkan
- Backend praktikum dari repo `praktikum/backend` ke `backend/` (modul `github.com/Lab-Algoritma-dan-Pemrograman/algohub/backend`), dengan `dto`, `entity`, `repository`, `usecase`, dan `handler` di subfolder `praktikum/`. `pkg/ollama` tidak lagi meng-import config.

#### Ditambahkan
- 140 route praktikum di `/api/praktikum/*`, serta cron di `/api/cron/praktikum/auto-submit` dan `/api/cron/praktikum/rumpang`. 129 path lama tetap dilayani sebagai alias (`ALIAS-LAMA`) dengan handler, middleware, dan limiter yang sama sampai cutover. 11 route mahasiswa sudah di `/api/praktikum/*` sejak awal.
- Env `DATABASE_URL_PRAKTIKUM` (wajib, server gagal start dengan pesan jelas kalau kosong), `DATABASE_URL_SIAKAD`, dan `DATABASE_URL_ELEARNING` (dibaca, tapi pool baru dibuka di Fase 5/7).
- Test route (140 baru, 129 alias, `compile-c` 404, tanpa prefix ganda, swagger hanya di luar production, rantai auth 401, limiter login dipakai bersama path baru dan alias), test `ClientIP`, rate limit per IP dan per user, serta test config dan pool DB.
- Tabel pemetaan 140 route lama → baru di `docs/api.md`.

#### Diubah
- Koneksi DB: satu pool per DSN unik (5 open, 2 idle, idle 1 menit, lifetime 5 menit) dengan `PreferSimpleProtocol` untuk pooler transaction mode. `AutoMigrate`, seed, dan goroutine sweeper tidak dijalankan.
- Rate limit memakai IP klien dari `X-Forwarded-For`/`X-Real-IP` (diisi Vercel dan tidak bisa dipalsukan dari luar), bukan IP proxy. Di prod lama semua user berbagi satu kuota.
- `JWT_SECRET` default di production ditolak saat start lewat error (dulu `panic`), dengan pesan yang sama.
- `/swagger/*any` hanya dipasang di luar production. Docs swag di-generate ulang ke `backend/internal/delivery/http/docs`.
- Kode dirapikan sampai `golangci-lint` 0 issue (dari 73) tanpa perubahan perilaku endpoint: helper generik untuk handler dan repository jadwal/kelas/pedoman, dan request besar dioper lewat pointer. Komentar non-swag dikurangi dari ±1060 ke 647 baris, dan 14 kode audit lama tetap ada.

#### Dihapus
- `POST /compile-c` (`compile_handler.go`), `pkg/cwasm`, `pkg/serverless`, `api/index.go`, `Dockerfile`, `.dockerignore`, `database/migration`, `database/seed`, goroutine sweeper.
- Env `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_PARAMS` (digabung ke `DATABASE_URL_PRAKTIKUM`), `CWASM_CLANG`, `WASI_SYSROOT`, `CWASM_MAX_CONCURRENT`, `CWASM_QUEUE_TIMEOUT_SECONDS`, `SWEEPER_INTERVAL_SECONDS`, `APP_PORT`.

#### Keamanan
- `github.com/golang-jwt/jwt/v5` v5.2.2 (GO-2025-3553), `github.com/jackc/pgx/v5` v5.9.2 (GO-2026-5004), `filippo.io/edwards25519` v1.1.1 (GO-2026-4503). `govulncheck`: tidak ada kerentanan.

#### Diketahui
- Belum diuji terhadap DB nyata, termasuk kenaikan pgx. Smoke test preview (health, login, verify token) menunggu izin pemilik untuk memakai DB.
- Temuan bug lama yang tidak diperbaiki dicatat di `docs/updates/temuan.md`.
### Fase 3 — Runner dan UI dasar (2026-11-17)

#### Ditambahkan
- `@algohub/runner`: C (clang WASM) dan Python (Pyodide v0.27.0, tiga mirror jsDelivr, retry init 2×) di Web Worker. Input interaktif lewat SharedArrayBuffer untuk kedua bahasa, dan baris yang diketik sebelum diminta masuk antrean. Mode batch `run(code, { stdin })` juga tersedia.
- Timeout C 40 detik dimulai setelah compile, dijeda saat menunggu input, dan dimulai ulang setelah input. Saat habis, worker di-terminate lalu dibuat ulang.
- File compiler (`clang`, `lld`, `memfs`, `sysroot.tar`) diunduh sekali per halaman. Base URL diatur lewat `PUBLIC_COMPILER_BASE_URL`. Biner tidak disimpan di repo.
- Plugin Vite `@algohub/runner/vite` (`runnerWorkers()`) yang melayani dan meng-emit worker same-origin di `/runner/`.
- `@algohub/ui`: Button, Card, Dialog, Toaster/toast (shadcn-svelte + bits-ui 2), AppLayout, CodeEditor (Monaco dari CDN lewat `@monaco-editor/loader`), Terminal (xterm 6 dengan penyunting baris).
- `@algohub/config`: dukungan Svelte (eslint-plugin-svelte, prettier-plugin-svelte) dan `tailwind.css` (Tailwind 4) dengan tema warna praktikum.
- Harness dev `packages/runner/harness` (tidak dideploy) dan 10 uji Playwright Chromium: crossOriginIsolated, C dua `scanf`, error compile, Python `input()` di dalam `def`, reset setelah timeout, batch C/Python, Stop C/Python, dan Monaco dari CDN. Ditambah 92 test Vitest runner dan 4 test UI.
- `prettier-plugin-svelte` sebagai devDependency root.

#### Diubah
- Perilaku runner disatukan dari praktikum dan elearning: COEP `credentialless`, injeksi `setbuf` versi praktikum (tambah `#include <stdio.h>`), dan Stop C memakai terminate + re-init. Python `input()` memakai SAB + `pyodide.setStdin`, menggantikan regex lama yang rusak untuk `input()` di dalam `def`. Grafik matplotlib dikirim sebagai `images[]`.
- `.prettierignore`: `packages/runner/static/vendor/` (wasm-clang `shared.js`, Apache-2.0).

#### Diketahui
- Stop Python pada program CPU-bound (`while True: pass`) tidak menghentikan program, sama dengan kedua app lama.
- `Runner.stop()` dan `Runner.sendInput()` belum dibedakan per bahasa.
### Fase 1 — Kerangka monorepo (2026-11-17)

#### Ditambahkan
- Monorepo Bun workspaces (`apps/*`, `packages/*`) dengan `packageManager: bun@1.3.14`. Script root: `lint`, `format`, `check`, `test`, `build`, `dev:api`.
- `packages/config` (`@algohub/config`): `tsconfig.json` dasar, ESLint flat config (`no-console` kecuali `console.error`, `eqeqeq`, `no-debugger`), dan konfigurasi Prettier.
- Folder kosong (`.gitkeep`) untuk `apps/`, `packages/{ui,api-client,auth,query,runner}`, `scripts/`, `tests/e2e/`, `backend/migrations/`, `backend/pkg/`, `docs/updates/`.
- `backend/` modul `github.com/Lab-Algoritma-dan-Pemrograman/algohub/backend` dengan entrypoint tunggal `cmd/server/main.go`: listen `:$PORT` di Vercel, `127.0.0.1:8080` di laptop.
- `GET /api/health` → `{"service":"algohub-api","status":"ok"}`.
- Middleware CORS (`internal/middleware/cors.go`) dipasang paling luar: allowlist eksak `CORS_ORIGINS` + regex `CORS_ORIGIN_PATTERNS` (otomatis di-anchor), kredensial, `Vary: Origin`, preflight `204` dengan `Access-Control-Max-Age: 86400`, dan header CORS ikut di response 401/404/500.
- `internal/config`: `APP_ENV`, `CORS_ORIGINS`, `CORS_ORIGIN_PATTERNS`. Tanpa `CORS_ORIGINS`, production gagal start dan non-production memakai `http://localhost:5173`–`5176`.
- Test config dan CORS (`internal/config/config_test.go`, `internal/delivery/http/cors_test.go`).
- `backend/vercel.json`: `framework: go`, region `sin1`.
- `.golangci.yml` (golangci-lint v2: standard + `dupl`, `gocritic`, `misspell`, `unconvert`, `unparam`; formatter `gofmt`, `goimports`).
- CI `.github/workflows/ci.yml`: job `web` (lint, check, test, build), job `go` (vet, golangci-lint, `go test -race`), dan job `changelog` yang gagal kalau `apps/`, `backend/`, atau `packages/` berubah tanpa `CHANGELOG.md` (kecuali label `no-changelog`).
- `.gitattributes` (semua file teks LF, supaya gofmt dan Prettier konsisten di Windows).
- `.env.example` (bagian `algohub-api`), `.gitignore`, `.prettierignore`, `README.md`, `docs/README.md`, `docs/api.md`, `docs/deploy.md`.
- Project Vercel baru `algohub-api` (Root Directory `backend`, preset Go, tanpa Git integration dan tanpa domain) dengan env preview `APP_ENV`, `CORS_ORIGINS`, `CORS_ORIGIN_PATTERNS`. Deployment preview lulus uji health dan CORS (`docs/deploy.md`).

#### Diubah
- Versi Go: `go 1.26.0` + `toolchain go1.26.11`, bukan Go 1.24 seperti di rencana dan praktikum lama. Alasannya: Go 1.24 sudah tidak mendapat patch keamanan (Go 1.27 sudah rilis, dan Go hanya mendukung dua versi mayor terakhir). Vercel memakai versi dari `go`/`toolchain` di `go.mod`, jadi versinya dipin. `govulncheck` dengan go1.26.2 + `golang.org/x/net` v0.50.0 menemukan 17 kerentanan yang terjangkau. Dengan go1.26.11 + `golang.org/x/net` v0.62.0, hasilnya "No vulnerabilities found".

#### Keamanan
- `golang.org/x/net` v0.62.0 dan `golang.org/x/crypto` v0.59.0 (indirect lewat Gin v1.10.0).

### Fase 0 — Verifikasi (2026-11-17)

#### Ditambahkan
- `docs/deploy.md`: pemetaan domain → project Vercel, project Supabase per app, scheduler eksternal, dan daftar pemakaian Vercel yang masih harus diisi pemilik.

#### Temuan
- Prod memakai **2 project Supabase**: siakad `huddecanbapwjairmaef`, sedangkan elearning dan praktikum `oidwvfcxlxfyojkyurmm`. Backend memakai `DATABASE_URL_SIAKAD` terpisah dari `DATABASE_URL_PRAKTIKUM`/`DATABASE_URL_ELEARNING`.
- Semua domain prod ada di team `lab-algoritma-pemrograman`: `algohub.web.id`/`www` → `labap-frontend`, `api` → `labap-backend`, `siakad` → `labap-siakad`, `elearning` → `labap-elearning`.
- Auto-submit praktikum dipicu cron-job.org setiap 1 menit (menurut dokumentasi lama, belum diverifikasi).
