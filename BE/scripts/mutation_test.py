"""Mutation test for Medblock BE.

For each mutant: export BE from a git revision into a fresh temp dir, apply the edits
(each `old` must occur exactly once), build, then run `go test ./...`.
  CAUGHT   = build ok, tests fail
  SURVIVED = build ok, tests pass   (the regression goes unnoticed)
  INVALID  = mutant does not compile, or an edit did not match
Never touches the working tree. .env and credential files are excluded from the export.

usage: python BE/scripts/mutation_test.py <repo> <rev> <go.exe> [mutant-id ...]
"""
import io, os, shutil, subprocess, sys, tarfile, tempfile

MUTANTS = [
    # --- the 7 survivors from the Antigravity review ---
    ("P1-exp", "P1 token tanpa exp diterima", [
        ("utils/jwt.go", "\t\tjwt.WithExpirationRequired(),\n", ""),
        ("utils/jwt.go", "if err != nil || exp == nil || time.Now().After(exp.Time) {",
                         "if err != nil || (exp != nil && time.Now().After(exp.Time)) {"),
    ]),
    ("P2", "P2 GET mengembalikan semua rekam medis", [
        ("controllers/medical_controller.go",
         "records := services.GetMedicalRecordsForWallet(wallet, role)",
         "records := services.GetAllMedicalRecords()"),
    ]),
    ("P3", "P3 doctor_address diambil dari body", [
        ("controllers/medical_controller.go",
         "\trecord.DoctorAddress = wallet\n",
         "\tif record.DoctorAddress == \"\" {\n\t\trecord.DoctorAddress = wallet\n\t}\n"),
    ]),
    ("P4-record", "P4 RequireRole dihapus dari POST /medical-record", [
        ("routes/routes.go",
         'api.POST("/medical-record", middlewares.RequireRole("doctor"), controllers.CreateMedicalRecord)',
         'api.POST("/medical-record", controllers.CreateMedicalRecord)'),
    ]),
    ("P4-upload", "P4 RequireRole dihapus dari POST /ipfs/upload", [
        ("routes/ipfs_route.go",
         'ipfs.POST("/upload", middlewares.RequireRole("doctor"), controllers.UploadToIPFS)',
         'ipfs.POST("/upload", controllers.UploadToIPFS)'),
    ]),
    ("P10-size", "P10 batas ukuran upload dihapus (semua lapis)", [
        ("controllers/ipfs_controller.go",
         "\tc.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxIPFSUploadSize+(1<<20))\n", ""),
        ("controllers/ipfs_controller.go", "\tif file.Size > MaxIPFSUploadSize {", "\tif false {"),
        ("controllers/ipfs_controller.go", "\tif int64(len(data)) > MaxIPFSUploadSize {", "\tif false {"),
        ("controllers/ipfs_controller.go", "io.ReadAll(io.LimitReader(f, MaxIPFSUploadSize+1))", "io.ReadAll(f)"),
    ]),
    # --- the 5 the review says were already caught ---
    ("P1-alg", "P1 HMAC selain HS256 diterima", [
        ("utils/jwt.go", "\t\tjwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),\n", ""),
        ("utils/jwt.go", "!ok || t.Method.Alg() != jwt.SigningMethodHS256.Alg()", "!ok"),
    ]),
    ("P5", "P5 diagnosis kembali ditulis ke Firestore", [
        ("services/medical_service.go", '\t\t"hash":            hash,\n',
         '\t\t"hash":            hash,\n\t\t"diagnosis": record.Diagnosis,\n'),
    ]),
    ("P6", "P6 fallback kunci bawaan dikembalikan", [
        ("utils/crypto.go", 'return nil, errors.New("ENCRYPTION_KEY environment variable is required")',
         'raw = base64.StdEncoding.EncodeToString([]byte("medblock-default-encryption-key!"))'),
    ]),
    ("P8", "P8 cek panjang tanda tangan dihapus", [
        ("utils/eth.go", "if len(sigHex) != 130 {", "if false {"),
        ("utils/eth.go", "if len(sig) != 65 {", "if false {"),
    ]),
    ("P10-cid", "P10 validasi CID dihapus", [
        ("controllers/ipfs_controller.go", "if !IsValidIPFSCID(hash) {", "if false {"),
    ]),
    # --- extra: P10 partial, P11 and the patient-grant fix from this branch ---
    ("P10-body", "P10 hanya MaxBytesReader dihapus (body tak terbatas)", [
        ("controllers/ipfs_controller.go",
         "\tc.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxIPFSUploadSize+(1<<20))\n", ""),
    ]),
    ("P11-regmsg", "P11 pesan register tidak divalidasi", [
        ("controllers/auth_controller.go",
         "if err := utils.ValidateRegisterMessage(message, wallet, time.Now()); err != nil {",
         "if err := error(nil); err != nil {"),
    ]),
    ("P11-overwrite", "P11 register boleh menimpa akun", [
        ("controllers/auth_controller.go", "if services.IsRegistered(wallet) {", "if false {"),
    ]),
    ("P11-ttl", "P11 nonce login tanpa masa berlaku", [
        ("services/user_service.go",
         "\tif !ok || nowFunc().Sub(entry.issuedAt) > NonceTTL {\n\t\tdelete(userNonces, key)",
         "\tif !ok {\n\t\tdelete(userNonces, key)"),
    ]),
    ("P11-reuse", "P11 nonce login tidak dihapus setelah dipakai", [
        ("services/user_service.go",
         "\t\treturn ErrNonceMismatch\n\t}\n\tdelete(userNonces, key)\n",
         "\t\treturn ErrNonceMismatch\n\t}\n"),
    ]),
    ("P7", "P7 rute uji IPFS publik (tanpa JWT) dikembalikan", [
        ("routes/routes.go",
         '\tr.POST("/api/login", authLimit, jsonLimit, controllers.Login)\n',
         '\tr.POST("/api/login", authLimit, jsonLimit, controllers.Login)\n\tr.POST("/api/test/ipfs-upload", controllers.UploadToIPFS)\n'),
    ]),
    ("AUTH-ipfs", "JWTAuthMiddleware dicopot dari grup /api/ipfs", [
        ("routes/ipfs_route.go", "\tipfs.Use(middlewares.JWTAuthMiddleware())\n", ""),
    ]),
    ("P9-user", "P9 lock userStore dihapus di RegisterUser", [
        ("services/user_service.go",
         "\tuserStoreMu.Lock()\n\tuserStore[wallet] = u\n\tuserStoreMu.Unlock()\n",
         "\tuserStore[wallet] = u\n"),
    ]),
    ("P9-nonce", "P9 lock userNonces dihapus di SetNonce", [
        ("services/user_service.go",
         "\tuserNoncesMu.Lock()\n\tdefer userNoncesMu.Unlock()\n\t// prune",
         "\t// prune"),
    ]),
    ("P9-consent", "P9 lock doctorConsent dihapus di GrantDoctorConsent", [
        ("services/medical_service.go",
         "\tmedicalStoreMu.Lock()\n\tif doctorConsent[p] == nil {",
         "\tif doctorConsent[p] == nil {"),
        ("services/medical_service.go",
         "\tdoctorConsent[p][d] = true\n\tmedicalStoreMu.Unlock()\n",
         "\tdoctorConsent[p][d] = true\n"),
    ]),
    ("GRANT-skip", "Izin pasien tidak dicek (dokter tulis ke pasien mana pun)", [
        ("controllers/medical_controller.go", "\tif !allowed {", "\tif !allowed && false {"),
    ]),
    ("GRANT-failopen", "Izin pasien fail-open saat RPC tidak tersedia", [
        ("services/blockchain_service.go", "\tif c == nil {\n\t\treturn false, ErrAccessCheckUnavailable",
         "\tif c == nil {\n\t\treturn true, nil"),
    ]),
    ("GRANT-args", "Argumen access() tertukar (doctor, patient)", [
        ("services/blockchain_service.go", 'parsedAccessABI.Pack("access", patient, doctor)',
         'parsedAccessABI.Pack("access", doctor, patient)'),
    ]),
    ("GRANT-addr", "Format patient_address tidak divalidasi", [
        ("controllers/medical_controller.go", "\tif !utils.IsWalletAddress(record.PatientAddress) {", "\tif false {"),
    ]),
    # --- hardening added with SECURITY.md ---
    ("JWT-minlen", "JWT_SECRET pendek diterima", [
        ("utils/jwt.go", "\tif len(secret) < MinJWTSecretBytes {", "\tif false {"),
    ]),
    ("JWT-placeholder", "Placeholder .env.example diterima sebagai JWT_SECRET", [
        ("utils/jwt.go", '\tif strings.HasPrefix(secret, "<") && strings.HasSuffix(secret, ">") {', "\tif false {"),
    ]),
    ("HASH-nosalt", "Hash rekam medis tanpa salt", [
        ("utils/hash.go", "\th.Write(salt)\n", ""),
    ]),
    ("HASH-concat", "Field hash tanpa prefiks panjang (ambigu)", [
        ("utils/hash.go", "\t\th.Write(n[:])\n", ""),
    ]),
    ("RECORD-ipfs", "ipfs_hash dari body klien disimpan", [
        ("services/medical_service.go", '\trecord.IpfsHash = ""\n', ""),
    ]),
    ("NONCE-cap", "Batas jumlah nonce tertunda dihapus", [
        ("services/user_service.go", "!exists && len(userNonces) >= maxPendingNonces {", "!exists && false {"),
    ]),
    ("NONCE-503", "Nonce dikembalikan walau tidak tersimpan", [
        ("controllers/auth_controller.go",
         '        c.Header("Retry-After", "60")\n        c.JSON(http.StatusServiceUnavailable, gin.H{"error": "too many pending logins; try again shortly"})\n        return\n',
         ""),
    ]),
    ("REG-name", "Panjang nama register tidak dibatasi", [
        ("controllers/auth_controller.go", "if utf8.RuneCountInString(body.Name) > MaxUserNameLength {", "if utf8.RuneCountInString(body.Name) < 0 {"),
    ]),
    ("ERR-echo", "Error parser JSON dikembalikan ke klien", [
        ("controllers/medical_controller.go", '\t\t\t"error": "invalid request body",\n', '\t\t\t"error": err.Error(),\n'),
    ]),
    ("BODY-api", "Batas body JSON dicopot dari grup /api", [
        ("routes/routes.go", "\tapi.Use(jsonLimit)\n", ""),
    ]),
    ("BODY-public", "Batas body JSON dicopot dari /api/nonce", [
        ("routes/routes.go", 'r.POST("/api/nonce", authLimit, jsonLimit, controllers.RequestNonce)',
         'r.POST("/api/nonce", authLimit, controllers.RequestNonce)'),
    ]),
    ("RATE-nonce", "Rate limit dicopot dari /api/nonce", [
        ("routes/routes.go", 'r.POST("/api/nonce", authLimit, jsonLimit, controllers.RequestNonce)',
         'r.POST("/api/nonce", jsonLimit, controllers.RequestNonce)'),
    ]),
    ("RATE-login", "Rate limit dicopot dari /api/login", [
        ("routes/routes.go", 'r.POST("/api/login", authLimit, jsonLimit, controllers.Login)',
         'r.POST("/api/login", jsonLimit, controllers.Login)'),
    ]),
    ("RATE-maxips", "Jumlah IP yang dilacak rate limiter tak terbatas", [
        ("middlewares/rate_limit.go", "\t\tif len(l.visitors) >= l.maxIPs {\n\t\t\t// still full", "\t\tif false {\n\t\t\t// still full"),
    ]),
    ("PROXY-trustall", "Semua proxy dipercaya (X-Forwarded-For bisa dipalsukan)", [
        ("routes/router.go",
         '\tif err := r.SetTrustedProxies(splitList(utils.GetEnv("TRUSTED_PROXIES", ""))); err != nil {\n\t\treturn nil, err\n\t}\n',
         ""),
    ]),
    ("HEADERS", "Security headers dicopot dari router", [
        ("routes/router.go", "\tr.Use(middlewares.SecurityHeaders())\n", ""),
    ]),
    ("TIMEOUT", "Server tanpa ReadHeaderTimeout (slowloris)", [
        ("routes/router.go", "\t\tReadHeaderTimeout: 10 * time.Second,\n", ""),
    ]),
]

# Secrets never leave the repo: .env and .env.<anything> except the committed .env.example (the
# env tests read it), plus Firebase credentials. A substring match on ".env" would also drop
# .env.example, make those tests fail for every mutant and count every mutant as CAUGHT.
SKIP_CREDENTIALS = ("firebase.json", "serviceaccount")


def skip_export(name):
    base = os.path.basename(name).lower()
    if base == ".env" or (base.startswith(".env.") and base != ".env.example"):
        return True
    return any(s in base for s in SKIP_CREDENTIALS)


def export(repo, rev, dest):
    data = subprocess.run(["git", "-C", repo, "archive", "--format=tar", rev, "BE"],
                          check=True, capture_output=True).stdout
    with tarfile.open(fileobj=io.BytesIO(data)) as tf:
        members = [m for m in tf.getmembers()
                   if not skip_export(m.name)]
        tf.extractall(dest, members=members, filter="data")
    return os.path.join(dest, "BE")


def apply(be, edits):
    for rel, old, new in edits:
        p = os.path.join(be, rel)
        with open(p, encoding="utf-8", newline="") as f:
            src = f.read().replace("\r\n", "\n")
        n = src.count(old)
        if n != 1:
            return f"edit in {rel} matched {n} times"
        with open(p, "w", encoding="utf-8", newline="\n") as f:
            f.write(src.replace(old, new))
    return None


def run(go, be, *args):
    env = dict(os.environ, GOTOOLCHAIN="local", GOFLAGS="-count=1")
    return subprocess.run([go, *args], cwd=be, env=env, capture_output=True, text=True)


def main():
    repo, rev, go = sys.argv[1:4]
    only = set(sys.argv[4:])

    # Baseline: the unmutated export must build and pass. Otherwise a test that fails for an
    # unrelated reason (a missing file, a flaky test) would mark every mutant CAUGHT.
    tmp = tempfile.mkdtemp(prefix="mut-base-")
    try:
        base = run(go, export(repo, rev, tmp), "test", "./...")
    finally:
        shutil.rmtree(tmp, ignore_errors=True)
    if base.returncode != 0:
        print("BASELINE FAILED: unmutated tests do not pass, results would be meaningless")
        print((base.stdout + base.stderr)[-3000:])
        sys.exit(2)
    print("baseline ok (unmutated tests pass)", flush=True)

    results = []
    for mid, desc, edits in MUTANTS:
        if only and mid not in only:
            continue
        tmp = tempfile.mkdtemp(prefix="mut-")
        try:
            be = export(repo, rev, tmp)
            err = apply(be, edits)
            if err:
                status, detail = "INVALID", err
            elif (b := run(go, be, "build", "./...")).returncode != 0:
                status, detail = "INVALID", b.stderr.strip().splitlines()[-1:]
            else:
                t = run(go, be, "test", "./...")
                fails = [l for l in t.stdout.splitlines() if l.startswith("--- FAIL") or l.startswith("FAIL\t")]
                status = "CAUGHT" if t.returncode != 0 else "SURVIVED"
                detail = "; ".join(l.split("--- FAIL: ")[-1].split(" ")[0] for l in fails if l.startswith("--- FAIL"))[:160]
                if not detail and t.returncode != 0:
                    # a runtime crash (e.g. concurrent map writes) has no --- FAIL line
                    fatal = [l for l in (t.stdout + t.stderr).splitlines() if l.startswith("fatal error")]
                    detail = fatal[0] if fatal else ""
        finally:
            shutil.rmtree(tmp, ignore_errors=True)
        results.append((mid, desc, status, detail))
        print(f"{status:8} {mid:15} {desc}  {detail}", flush=True)
    caught = sum(r[2] == "CAUGHT" for r in results)
    print(f"\n{caught}/{len(results)} caught, "
          f"{sum(r[2] == 'SURVIVED' for r in results)} survived, "
          f"{sum(r[2] == 'INVALID' for r in results)} invalid  (rev {rev})")
    if caught != len(results):
        sys.exit(1)


if __name__ == "__main__":
    main()
