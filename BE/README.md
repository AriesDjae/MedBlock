# Backend (BE)

Go 1.25 + Gin REST API untuk MedBlock.

## Konfigurasi

1. Salin `.env.example` ke `.env` lalu ganti seluruh placeholder `<...>`. Server menolak start bila `JWT_SECRET` atau `ENCRYPTION_KEY` kosong atau masih berupa placeholder.
2. Letakkan service account Firebase di `config/firebase.json` (file ini di-gitignore).
3. Baca [../SECURITY.md](../SECURITY.md) untuk cara membuat dan merotasi secret.

## Menjalankan

```bash
cd BE
go run ./cmd
```

Server berjalan di `http://localhost:8080` (atau port di `PORT`).

### Autentikasi & Endpoint Utama

- `GET /api/services` — status koneksi Ethereum, konfigurasi Firebase, dan record in-memory.
- `POST /api/register` — registrasi wallet dengan signature terikat wallet + timestamp.
- `POST /api/nonce` & `POST /api/login` — login dengan nonce sekali pakai (ber-TTL) untuk mendapatkan HS256 JWT.
- `GET /api/medical-record` — membutuhkan `Authorization: Bearer <JWT>`, difilter berdasarkan wallet & role dari JWT.
- `POST /api/medical-record` — membutuhkan `Authorization: Bearer <JWT>` dengan role `doctor` dan izin on-chain pasien (`MedBloc.access`).
- `POST /api/ipfs/upload` — membutuhkan `Authorization: Bearer <JWT>` dengan role `doctor` (maks. 10 MB, terenkripsi AES-256-GCM).
- `GET /api/ipfs/:hash` — membutuhkan `Authorization: Bearer <JWT>` dengan validasi format CID.

`CORS_ALLOWED_ORIGINS` membaca daftar origin dipisahkan koma (di `routes/router.go`). Bila kosong, hanya `http://localhost:5173` dan `http://localhost:3000` yang diizinkan.

## Pengujian

```bash
cd BE
go vet ./...
go test -race -count=1 ./...
python3 scripts/mutation_test.py .. HEAD "$(command -v go)"
```
