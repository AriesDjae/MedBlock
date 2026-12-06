# MedBlock

[![CI](https://github.com/AriesDjae/MedBlock/actions/workflows/ci.yml/badge.svg)](./.github/workflows/ci.yml)

Sistem pencatatan rekam medis berbasis persetujuan pasien (*patient consent*) yang memisahkan payload dokumen terenkripsi di IPFS (Pinata) dari hash integritas dan kontrol akses on-chain di Ethereum Sepolia.

> **Keamanan & status operasional:** Baca [SECURITY.md](./SECURITY.md) sebelum menjalankan atau men-deploy aplikasi ini. Dokumen tersebut memuat rincian hardening P1–P11, manajemen secret (`JWT_SECRET`, `ENCRYPTION_KEY`, Pinata), serta daftar keterbatasan desain.

## Arsitektur Sistem

```text
React + Vite + Ethers.js (FE/)
   |  1. Wallet connect & EIP-191 signature (nonce / register / login -> HS256 JWT)
   |  2. On-chain consent & record CID registry (MedBloc.sol on Ethereum Sepolia)
   v
Go 1.25 + Gin API (BE/)
   |-- Verifikasi HS256 JWT & RBAC (doctor / patient)
   |-- Cek izin pasien on-chain via go-ethereum (MedBloc.access) — fail-closed
   |-- Enkripsi AES-256-GCM (ENCRYPTION_KEY) -> Pinata IPFS (pinFileToIPFS)
   `-- Metadata & hash tersalt di Firebase/Firestore (tanpa diagnosis/treatment polos)
```

## Struktur Repository

```text
MedBlock/
├── BE/                         # Backend REST API (Go 1.25.5, Gin, go-ethereum, Firestore, Pinata)
│   ├── cmd/main.go             # Entrypoint HTTP server dengan timeout & konfigurasi env
│   ├── config/                 # Konfigurasi blockchain, Firebase/Firestore, firestore.rules
│   ├── controllers/            # Auth (register/nonce/login), medical records, IPFS, status
│   ├── middlewares/            # HS256 JWT, RBAC role, rate limiter per IP, body limit, security headers
│   ├── routes/                 # Router produksi & registrasi route (publik vs terlindungi JWT)
│   ├── services/               # Blockchain client, enkripsi AES-256-GCM, Pinata, user/nonce/record store
│   ├── scripts/mutation_test.py# Uji mutasi otomatis untuk verifikasi test keamanan P1–P11
│   ├── utils/                  # Crypto, verifikasi signature Ethereum, hash tersalt, JWT
│   └── .env.example            # Daftar lengkap variabel lingkungan yang dibaca backend
├── FE/                         # Frontend SPA (React 18, TypeScript, Vite, Tailwind CSS, Ethers.js v6)
│   └── src/
│       ├── contracts/          # MedBloc.sol, MedBlocMVP.json (ABI), & konfigurasi alamat Sepolia
│       ├── pages/              # Alur dokter (CreateRecord, RecordExplorer) & pasien (Dashboard, Consent, Explorer)
│       ├── services/           # Klien REST API, wrapper IPFS, Ethers.js contract & Web3 provider
│       └── context/            # State koneksi wallet & peran pengguna
├── .github/workflows/ci.yml    # CI otomatis: go vet, go test -race, mutation test, & FE typecheck/lint/build
└── SECURITY.md                 # Panduan rotasi secret, hardening P1–P11, dan keterbatasan saat ini
```

## Ringkasan API Backend (`BE/`)

| Endpoint | Akses | Fungsi |
|---|---|---|
| `GET /api/services` | Publik | Status koneksi Ethereum, keberadaan konfigurasi Firebase, dan jumlah record di memori |
| `POST /api/register` | Publik (rate-limited) | Registrasi akun wallet dengan pesan bertanda tangan terikat wallet + timestamp |
| `POST /api/nonce` | Publik (rate-limited) | Menerbitkan nonce login sekali pakai ber-TTL |
| `POST /api/login` | Publik (rate-limited) | Verifikasi signature nonce dan menerbitkan HS256 JWT (wajib `exp`) |
| `GET /api/medical-record` | JWT | Daftar rekam medis terfilter sesuai wallet dan role dari JWT |
| `POST /api/medical-record` | JWT + role `doctor` | Validasi izin on-chain pasien (`MedBloc.access`), enkripsi + pin ke IPFS, simpan metadata |
| `POST /api/ipfs/upload` | JWT + role `doctor` | Upload file terenkripsi AES-256-GCM ke Pinata (maks. 10 MB) |
| `GET /api/ipfs/:hash` | JWT | Mengambil payload terenkripsi berdasarkan IPFS CID tervalidasi |

## Menjalankan Lokal

### Prasyarat

- Go `1.25.5+`
- Node.js `20+` (disarankan `22 LTS`) dan `npm`
- Python `3.10+` (untuk menjalankan `BE/scripts/mutation_test.py`)
- Wallet browser (MetaMask) di jaringan **Ethereum Sepolia** (`chainId: 11155111`)

### 1. Backend (`BE/`)

Salin konfigurasi contoh lalu isi semua secret yang wajib (jangan pernah commit `BE/.env` atau `BE/config/firebase.json`):

```bash
cd BE
cp .env.example .env
```

Minimal variabel yang harus valid agar server mau start (detail di [BE/.env.example](./BE/.env.example) dan [SECURITY.md](./SECURITY.md)):
- `JWT_SECRET`: acak minimal 32 byte (`openssl rand -hex 64`)
- `ENCRYPTION_KEY`: base64 dari tepat 32 byte acak (`openssl rand -base64 32`)
- `RPC_URL` & `MEDBLOC_CONTRACT_ADDRESS`: untuk verifikasi izin on-chain Sepolia (tanpa keduanya, `POST /api/medical-record` menjawab `503` secara fail-closed)
- `PINATA_JWT` (atau `PINATA_API_KEY` + `PINATA_SECRET_API_KEY`): kredensial upload IPFS Pinata
- `BE/config/firebase.json`: service account Firebase Admin (di-gitignore)

Jalankan server:

```bash
go run ./cmd
```

### 2. Frontend (`FE/`)

```bash
cd FE
npm ci
npm run dev
```

Opsional di `FE/.env`:
- `VITE_API_URL`: URL base API backend (default `http://localhost:8080/api`)
- `VITE_SEPOLIA_RPC_URL`: URL RPC Sepolia saat MetaMask menambahkan jaringan (default `https://rpc.sepolia.org`)

## Pengujian & Verifikasi

### Backend (Go + Mutation Testing)

```bash
cd BE
go vet ./...
go test -race -count=1 ./...
python3 scripts/mutation_test.py .. HEAD "$(command -v go)"
```

### Frontend (TypeScript + ESLint + Production Build)

```bash
cd FE
npm run typecheck
npm run lint
npm run build
```

## Catatan & Keterbatasan Saat Ini

- **Prototipe riset / proyek akademik**, belum ditujukan untuk data pasien produksi.
- Backend memakai satu `ENCRYPTION_KEY` AES-256-GCM global (belum envelope encryption per pasien) dan `GET /api/medical-record` membaca in-memory store.
- Daftar lengkap batasan desain dan langkah rotasi kredensial terdokumentasi secara transparan di [SECURITY.md](./SECURITY.md).

## Tim

Proyek tim 4 orang:
- **AriesDjae** (Backend Go, integrasi Web3/IPFS, security hardening & testing)
- **Tyasprabas**
- **Andin**
- **Aqim**
