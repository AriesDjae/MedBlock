# Keamanan MedBlock

Status per 25 Desember 2026. Perbaikan dari branch `fix/security-hardening` sudah di-merge ke `main` lewat PR #2
(`8342e96`, 6 Desember 2026). Dokumen ini mencakup backend (`BE/`).
Smart contract dan frontend tidak ditinjau di sini.

**Perbaikan di dokumen ini sudah ada di `main` sejak 6 Desember 2026, tetapi belum ada di `dev-version`.**
Deployment yang dibangun dari `main` sebelum tanggal itu, atau dari `dev-version`, masih memakai kunci enkripsi
bawaan (§3.1) dan masih memiliki celah P1 sampai P11 (§4), jadi harus dianggap belum diperbaiki.

Merge kode tidak menggantikan tindakan pemilik. Yang masih harus dilakukan pemilik repo: **mencabut kunci Pinata
lama** di dashboard Pinata (§1.3), **mengisi `ENCRYPTION_KEY` baru** lalu deploy ulang dari `main` (§1.5), dan
menangani file lama di IPFS (§3.1).

Repo GitHub ini **publik**. Semua yang pernah di-commit, termasuk file yang sudah dihapus, tetap bisa dibaca
siapa pun dari riwayat git. Riwayat sengaja tidak ditulis ulang, jadi satu-satunya obat untuk kunci yang pernah
ter-commit adalah **mencabut dan menggantinya**.

Dokumen ini tidak memuat nilai secret apa pun, baik yang lama maupun yang baru.

---

## 1. Kunci yang perlu dirotasi

| Kunci | Status | Tindakan |
|---|---|---|
| **Pinata** (`PINATA_JWT`, `PINATA_API_KEY`, `PINATA_SECRET_API_KEY`) | Pernah ter-commit di `BE/.env` dengan nama huruf kecil: `pinata_api_key`, `pinata_api_secret`, dan `pinata_JWT` di `617c08a`, lalu `pinata_api_key` dan `pinata_api_secret` di `51abf47`. Kedua commit itu ada di riwayat `main`, `dev-version`, dan `fix/security-hardening`, semuanya di GitHub. Nilai di `.env` lokal saat ini **berbeda** dari yang bocor, tapi itu tidak membuktikan kunci lama sudah dicabut. | Pastikan kunci lama sudah **dicabut** di dashboard Pinata, bukan hanya diganti di `.env`. Langkahnya di §1.3. Cek juga daftar pin untuk file yang tidak dikenal (§3.3). |
| **`JWT_SECRET`** | Tidak pernah ter-commit. Dibuat baru secara lokal pada 2 Desember 2026. | Rotasi bila bocor atau secara berkala. Langkahnya di §1.2. |
| **`ENCRYPTION_KEY`** | Tidak pernah ada di `.env` yang ter-commit. Yang bocor adalah **kunci bawaan di kode lama** (§3.1). Saat ini belum diisi di `.env` lokal, sehingga server tidak mau start. | Isi dengan kunci baru (§1.5). **Baca §2 dulu** sebelum mengganti kunci yang sudah dipakai. |
| **Service account Firebase** (`BE/config/firebase.json`) | Tidak pernah ter-commit (sudah dicek di seluruh riwayat). File ini ada di disk lokal dan di-gitignore. | Rotasi bila file pernah dibagikan lewat chat, zip, drive, atau email. Langkahnya di §1.4. |
| **`RPC_URL`** | Yang pernah ter-commit (`436e373`) hanya alamat node lokal, bukan secret. | Kalau memakai Infura atau Alchemy, URL-nya berisi API key. Perlakukan sebagai secret dan rotasi bila bocor (§1.6). |

### 1.1 Prinsip umum

1. Buat nilai baru di mesin sendiri. Jangan menempelkannya ke chat, issue, atau commit.
2. Simpan di `BE/.env` (lokal) atau di secret manager atau env hosting (produksi).
3. Restart backend dan pastikan berjalan normal.
4. **Cabut nilai lama** di layanan asalnya. Mengganti `.env` saja tidak cukup.

### 1.2 `JWT_SECRET`

```bash
openssl rand -hex 64        # atau: python -c "import secrets; print(secrets.token_hex(64))"
```

- Minimal 32 byte. Server menolak start kalau lebih pendek atau masih berisi placeholder `<...>` dari `.env.example`.
- **Dampak rotasi:** semua token yang sudah diterbitkan langsung tidak berlaku, sehingga semua pengguna harus login ulang. Tidak ada data yang hilang.
- Kalau ada beberapa instance backend, semuanya harus memakai nilai yang sama dan di-restart bersamaan.

### 1.3 Pinata

Backend hanya memanggil `pinFileToIPFS`. `GET /api/ipfs/:hash` membaca lewat gateway publik dan tidak memakai kunci.

1. Di dashboard Pinata, buka *API Keys* dan buat key baru dengan izin sesempit mungkin (cukup `pinFileToIPFS`).
   Satu key Pinata menghasilkan tiga nilai sekaligus: API key, API secret, dan JWT.
2. Di `BE/.env`, isi `PINATA_JWT` (atau pasangan `PINATA_API_KEY` dan `PINATA_SECRET_API_KEY`) dengan nama
   **huruf besar** seperti di `.env.example`. Hapus baris lama yang berawalan `pinata_` huruf kecil, supaya
   tidak ada nilai lama yang terbaca sebagai fallback.
3. Restart backend dan coba satu upload lewat `POST /api/ipfs/upload` sebagai dokter.
4. **Revoke** semua key lama di halaman *API Keys*, termasuk key yang pernah ter-commit. Mencabut key mencabut
   ketiga nilainya sekaligus.
5. Pastikan key lama benar-benar mati: permintaan apa pun ke API Pinata dengan kredensial lama harus ditolak (401).
   Jalankan pengecekan ini dari mesin sendiri, dan jangan menempelkan kredensial lama ke chat atau issue.
6. Periksa daftar pin untuk file yang tidak dikenal (§3.3).

### 1.4 Firebase service account

1. Google Cloud Console, *IAM & Admin*, *Service Accounts*, pilih akun Firebase Admin, buka *Keys*, *Add key*, JSON.
2. Simpan file baru sebagai `BE/config/firebase.json` (sudah di-gitignore). Restart dan pastikan baca atau tulis
   Firestore berhasil.
3. **Hapus** key lama di halaman *Keys* yang sama, lalu hapus salinan file lama dari folder unduhan, zip, atau drive.

### 1.5 `ENCRYPTION_KEY`

Baca §2 dulu. Rotasi kunci ini tidak mengenkripsi ulang data lama.

1. Kalau sudah ada kunci yang terpakai, simpan nilai lamanya di password manager atau secret manager dengan label
   rentang tanggal pemakaiannya. Tanpa itu, data lama tidak bisa dibuka lagi.
2. Buat kunci baru dengan `openssl rand -base64 32` dan isi `ENCRYPTION_KEY` di `BE/.env` atau di env hosting.
   Server menolak start kalau nilainya bukan base64 dari tepat 32 byte, atau masih berupa placeholder.
3. Restart semua instance bersamaan, lalu coba satu upload.
4. Catat tanggal rotasi, supaya jelas CID mana yang memakai kunci mana. Ciphertext tidak menyimpan ID kunci (§2).
5. Kalau kunci lama bocor, rotasi saja tidak cukup. Ikuti juga langkah di §3.1.

### 1.6 `RPC_URL`

Kalau URL berasal dari provider seperti Infura atau Alchemy, buat API key atau project baru di dashboard provider,
ganti `RPC_URL`, restart, pastikan `POST /api/medical-record` tidak lagi menjawab 503, lalu hapus key lama di
dashboard provider. URL node lokal tidak perlu dirotasi.

### 1.7 Urutan yang disarankan

1. Rotasi dan cabut kunci Pinata lama (§1.3). Ini yang paling mendesak: kunci lama sudah ada di riwayat publik,
   jadi menunda push tidak mengurangi risikonya. Yang menghentikannya hanya pencabutan.
2. Isi `ENCRYPTION_KEY` (§1.5), karena server tidak mau start tanpanya.
3. Sebelum setiap commit atau push, jalankan `git status` dan pastikan `BE/.env` serta `BE/config/firebase.json`
   tidak ikut ter-stage.
4. Jalankan test (§4).

---

## 2. Dampak mengganti `ENCRYPTION_KEY`

Backend memakai **satu kunci AES-256-GCM** untuk semua file dan rekam medis yang di-pin ke IPFS:

- Tidak ada ID kunci di dalam ciphertext. Dari datanya saja tidak bisa diketahui kunci mana yang dipakai.
- Backend tidak pernah mendekripsi. `utils.DecryptAES` hanya dipakai test dan tidak ada endpoint dekripsi, jadi siapa pun yang memegang kunci bisa membaca semua data dari IPFS.
- Data di IPFS bersifat permanen, dan CID-nya tercatat on-chain lewat `addRecord`, di Firestore (`rekam_medis.ipfs_hash`), dan di log.

Akibatnya, mengganti `ENCRYPTION_KEY` berarti:

1. **Upload baru** dienkripsi dengan kunci baru.
2. **Semua data lama** hanya bisa dibuka dengan kunci lama. **Simpan kunci lama** di tempat aman, seperti password manager atau secret manager, dengan label rentang tanggal pemakaiannya. Kalau kunci lama hilang, data lama hilang permanen.
3. **Tidak ada alur re-enkripsi.** Untuk benar-benar pindah kunci, setiap CID harus diunduh, didekripsi dengan kunci lama, dienkripsi ulang dengan kunci baru, lalu di-pin sebagai CID baru. Setelah itu referensinya diperbarui. Referensi on-chain tidak bisa diubah, jadi perlu `addRecord` baru dan CID lama tetap tercatat.
4. **Rotasi tidak melindungi data yang sudah bocor.** Kalau kunci lama bocor, semua ciphertext lama tetap bisa dibuka siapa pun yang punya kunci itu. Unpin di Pinata mengurangi ketersediaan, tapi node atau gateway IPFS lain mungkin masih menyimpan salinan.
5. **Format kunci berubah di `f9ec4cb`.** Kode lama (sebelum `f9ec4cb`, termasuk `main` sebelum PR #2 dan `dev-version`) memakai `SHA-256(string ENCRYPTION_KEY)` sebagai kunci, sedangkan kode baru memakai `base64-decode` 32 byte. String yang sama menghasilkan kunci yang **berbeda**. Mendekripsi data lama memerlukan cara turunan kunci yang lama.

Hash rekam medis tidak terpengaruh oleh `ENCRYPTION_KEY`. Hash itu memakai salt acak per rekam (§4).

Membuat kunci:

```bash
openssl rand -base64 32
```

---

## 3. Celah yang masih terbuka

### 3.1 KRITIS: file lama di IPFS dienkripsi dengan kunci yang publik

Sejak `51abf47` (6 Januari 2026), `BE/services/encryption_service.go` memakai **string bawaan yang tertulis di kode** sebagai kunci enkripsi kalau `ENCRYPTION_KEY` kosong. Fallback ini baru dihapus di `f9ec4cb` (2 Desember 2026), yang masuk ke `main` lewat PR #2 (6 Desember 2026). `dev-version` masih memakainya, jadi setiap upload dari deployment berbasis `dev-version`, atau dari `main` sebelum PR #2, tanpa `ENCRYPTION_KEY` memakai kunci bawaan. String itu ada di riwayat git repo publik ini. `.env` yang pernah ter-commit tidak pernah berisi `ENCRYPTION_KEY`, jadi kemungkinan besar **semua upload pada periode itu memakai kunci bawaan**. Siapa pun yang tahu CID-nya bisa mendekripsi. CID-nya sendiri bisa dibaca dari event kontrak on-chain. Semua jalur upload memakai fungsi yang sama: `POST /api/ipfs/upload`, penyimpanan rekam medis, dan rute uji IPFS yang dulu publik (P7). Sebelum `51abf47` backend belum meng-upload ke IPFS sama sekali.

Yang perlu dilakukan:

1. Hentikan sumber masalahnya: merge ke `main` sudah dilakukan (PR #2); **pemilik masih harus** deploy ulang dari `main` dengan `ENCRYPTION_KEY` baru (§1.5). Kode baru menolak start tanpa `ENCRYPTION_KEY`, tetapi deployment lama yang belum diganti tetap memakai kunci bawaan.
2. Inventarisasi CID dari daftar pin Pinata, field `rekam_medis.ipfs_hash` di Firestore, dan event `addRecord` di kontrak.
3. Unpin CID-CID itu di Pinata.
4. Tentukan apakah ada data pasien asli. Kalau semuanya data uji, dampaknya kecil. Kalau ada data asli, perlakukan sebagai insiden kebocoran data pribadi dan periksa kewajiban notifikasi menurut UU No. 27/2022 tentang Pelindungan Data Pribadi.
5. Jangan memakai ulang CID lama untuk data baru.

### 3.2 Data lama di Firestore

- **Diagnosis dan pengobatan dalam teks biasa.** Sebelum `4689567` (2 Desember 2026), dokumen `rekam_medis` menyimpan field `diagnosis` dan `treatment` tanpa enkripsi. Kode baru tidak menulisnya lagi, tapi **dokumen lama belum dibersihkan**.
- **Hash tanpa salt.** Field `hash` di dokumen lama adalah `SHA-256(patient + doctor + diagnosis + treatment)` tanpa salt. Alamat pasien dan dokter ada di dokumen yang sama, sedangkan kosakata diagnosis kecil. Siapa pun yang bisa membaca Firestore dapat menebak diagnosis dari hash ini, **meskipun field diagnosis sudah dihapus**.
- **Dokumen `users` sisa.** Versi lama `/api/nonce` menulis dokumen untuk alamat wallet sembarang, sehingga ada dokumen tanpa `role` yang tersisa.

Yang perlu dilakukan: backup dulu, lalu hapus field `diagnosis`, `treatment`, dan `hash` dari dokumen `rekam_medis` lama. Hapus juga dokumen `users` yang tidak punya `role`. Ingat bahwa backup atau point-in-time recovery Firestore masih menyimpan salinan sampai masa retensinya habis.

Faktor yang mengurangi risiko: `BE/config/firestore.rules` menolak semua akses klien (`allow read, write: if false`). Jadi yang bisa membaca hanya pemegang service account dan anggota project GCP. Pastikan rules itu memang yang ter-deploy.

### 3.3 Riwayat Pinata

Kunci Pinata yang bocor (§1) dan rute uji IPFS publik yang dulu ada (P7, sudah dihapus) memungkinkan orang lain mem-pin file ke akun ini. Periksa daftar pin di Pinata untuk file yang tidak dikenal.

### 3.4 Belum ditangani di kode (keputusan desain)

- **Role disimpan di JWT selama 24 jam.** Dokter yang diturunkan perannya tetap punya akses dokter sampai tokennya kedaluwarsa. Tidak ada logout di sisi server dan tidak ada pencabutan token. Pilihannya: masa berlaku token lebih pendek, cek role ke store di rute dokter, atau versi token per user.
- **`GET /api/ipfs/:hash`.** Setiap user yang sudah login bisa mengambil CID apa pun. Yang dikembalikan memang hanya ciphertext, yang toh sudah publik di IPFS, tapi endpoint ini berfungsi sebagai proxy gateway.
- **Satu kunci untuk semua pasien** (§2). Kalau backend dibobol, semua data terbuka. Enkripsi per pasien memerlukan desain ulang.
- **Store di memori.** `GET /api/medical-record` hanya membaca memori, sehingga data hilang saat restart. Izin baca dokter tidak tersinkron dengan pencabutan izin on-chain: dokter tetap melihat rekam yang dia buat sendiri.
- **Rate limit per instance.** Kalau backend dijalankan di beberapa instance, limitnya berlaku per instance dan perlu limiter bersama, misalnya Redis.
- **`GET /api/services` publik.** Endpoint ini menampilkan jumlah rekam medis di memori dan status koneksi. FE memakainya.
- **Nama variabel Pinata huruf kecil di `.env` lokal** (`pinata_JWT`). Nama ini hanya terbaca di Windows, karena variabel lingkungan di Windows tidak peka huruf besar-kecil. Di Linux, pakai nama huruf besar seperti di `.env.example`.

---

## 4. Yang sudah diperbaiki (di `main` sejak PR #2)

Setiap poin punya test. `BE/scripts/mutation_test.py` memastikan test benar-benar gagal kalau perbaikannya dibuang.
Skrip itu menjalankan baseline tanpa mutasi lebih dulu dan berhenti kalau baseline gagal, supaya mutant tidak
terhitung CAUGHT karena test yang gagal oleh sebab lain. Uji mutasi menguji revisi yang di-commit (argumen `HEAD`),
bukan perubahan yang belum di-commit.

| # | Perbaikan |
|---|---|
| P1 | Autentikasi dengan pesan bertanda tangan yang bisa di-replay diganti JWT HS256 yang wajib punya `exp` dan hanya menerima HS256. |
| P2 | `GET /api/medical-record` difilter menurut wallet dan role dari JWT. |
| P3 | `doctor_address` diambil dari JWT, bukan dari header atau body. |
| P4 | RBAC: hanya dokter yang boleh membuat rekam medis dan upload ke IPFS. |
| P5 | Diagnosis dan pengobatan tidak lagi ditulis ke Firestore. |
| P6 | Tidak ada lagi kunci enkripsi bawaan. `ENCRYPTION_KEY` wajib diisi, berupa base64 32 byte. |
| P7 | Rute uji IPFS tanpa autentikasi dihapus. Test memastikan hanya rute di allowlist yang publik. |
| P8 | Panjang tanda tangan dicek sebelum diindeks, sehingga tidak bisa memicu panic. |
| P9 | Store di memori dilindungi mutex. |
| P10 | Upload dibatasi 10 MB dan format CID divalidasi, untuk mencegah SSRF dan path traversal. |
| P11 | Pesan register terikat ke wallet dan waktu. Nonce login sekali pakai dengan TTL. Register tidak bisa menimpa akun yang sudah ada. |
| Izin | Dokter hanya bisa menulis rekam untuk pasien yang memberi izin on-chain (`MedBloc.access`). Kalau RPC gagal, permintaan ditolak (fail closed). |
| Hardening | `JWT_SECRET` minimal 32 byte, dan placeholder ditolak. |
| Hardening | Hash rekam memakai **salt acak per rekam** dan field berprefiks panjang. Salt hanya disimpan di salinan IPFS terenkripsi dan di memori, tidak di Firestore. |
| Hardening | `ipfs_hash`, `timestamp`, dan salt selalu diisi server dan tidak bisa diisi dari body klien. |
| Hardening | Body JSON dibatasi 64 KB (413). Rate limit per IP di `/api/nonce`, `/api/register`, dan `/api/login` (429). |
| Hardening | Jumlah nonce tertunda dibatasi. Kalau penuh, `/api/nonce` menjawab 503 dan tidak memberi nonce yang tidak tersimpan. |
| Hardening | `X-Forwarded-For` hanya dipercaya dari proxy di `TRUSTED_PROXIES`, sehingga rate limit tidak bisa diakali dengan header palsu. |
| Hardening | Security headers (`no-store`, `nosniff`, CSP deny-all, `X-Frame-Options`). Origin CORS diatur lewat `CORS_ALLOWED_ORIGINS`. |
| Hardening | HTTP server memakai timeout (`ReadHeaderTimeout` dan lain-lain) untuk mencegah slowloris. |
| Hardening | Error parser JSON tidak dikembalikan ke klien. Panjang nama saat register dibatasi 100 karakter. |
| Hardening | Test memastikan setiap variabel env yang dibaca kode ada di `BE/.env.example`, dan placeholdernya ditolak. |

Menjalankan test:

```bash
cd BE
go vet ./...
go test -count=1 ./...
python scripts/mutation_test.py .. HEAD "$(command -v go)"   # semua mutant harus CAUGHT, exit code 0
```

---

## 5. Melaporkan celah

Jangan membuka issue publik untuk celah keamanan. Laporkan secara privat ke pemelihara repo lewat fitur
*Report a vulnerability* di tab **Security** GitHub, atau hubungi mereka langsung.
