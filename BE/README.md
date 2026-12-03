# Backend (BE)

Development backend for MedBlock.

## Run

1. Ensure `.env` contains `RPC_URL` and other env vars.
2. Place Firebase service account at `config/firebase.json`.

Run:

```bash
cd BE
go run ./cmd
```

Backend exposes API used by the frontend at `http://localhost:8080/api/medical-record`:

- POST `/api/medical-record/` - create medical record (requires `X-Message` and `X-Signature` headers)
- GET `/api/medical-record/` - list records

CORS origins come from `CORS_ALLOWED_ORIGINS` in `.env` (comma-separated, read in `routes/router.go`). When it is empty, only the local dev origins `http://localhost:5173` and `http://localhost:3000` are allowed; set your real frontend origin in production. See `.env.example`.
