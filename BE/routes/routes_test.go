package routes

// Route-level tests: they build the real router (RegisterRoutes + RegisterIPFSRoutes), so they
// catch regressions in route wiring and controllers, not only in isolated middleware/services.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/gin-gonic/gin"
	jwt "github.com/golang-jwt/jwt/v5"

	"be/controllers"
	"be/models"
	"be/services"
)

const testJWTSecret = "routes-test-secret-at-least-32-bytes!!"

func init() {
	gin.SetMode(gin.TestMode)
}

// fakeCID is what the fake record pinner returns instead of pinning to Pinata.
const fakeCID = "QmFakeFakeFakeFakeFakeFakeFakeFakeFakeFakeFake1"

// usePinner replaces record pinning for the test, so no request ever reaches Pinata.
func usePinner(t *testing.T, fn func(data []byte, filename string) (string, error)) {
	t.Helper()
	t.Cleanup(services.SetRecordPinnerForTest(fn))
}

// newRouter returns the production route table. Records are "pinned" by a fake that returns
// fakeCID, and ENCRYPTION_KEY is cleared so the file upload path fails before contacting Pinata.
func newRouter(t *testing.T) *gin.Engine {
	t.Helper()
	t.Setenv("JWT_SECRET", testJWTSecret)
	t.Setenv("ENCRYPTION_KEY", "")
	usePinner(t, func([]byte, string) (string, error) { return fakeCID, nil })
	r := gin.New()
	RegisterRoutes(r)
	RegisterIPFSRoutes(r)
	return r
}

func newWallet(t *testing.T) string {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return strings.ToLower(crypto.PubkeyToAddress(key.PublicKey).Hex())
}

func tokenFor(t *testing.T, wallet, role string) string {
	t.Helper()
	claims := jwt.MapClaims{"wallet": wallet, "role": role, "exp": time.Now().Add(time.Hour).Unix()}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func doJSON(r *gin.Engine, method, path, token string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// grants is a fake on-chain access table: grants[patient][doctor].
type grants map[string]map[string]bool

func (g grants) HasAccess(_ context.Context, patient, doctor common.Address) (bool, error) {
	return g[strings.ToLower(patient.Hex())][strings.ToLower(doctor.Hex())], nil
}

type failingChecker struct{}

func (failingChecker) HasAccess(context.Context, common.Address, common.Address) (bool, error) {
	return false, context.DeadlineExceeded
}

func recordsFor(wallet, role string) []models.MedicalRecord {
	return services.GetMedicalRecordsForWallet(wallet, role)
}

func TestCreateMedicalRecord_RequiresPatientGrant(t *testing.T) {
	r := newRouter(t)
	doctor, patient, other := newWallet(t), newWallet(t), newWallet(t)
	restore := services.SetPatientAccessChecker(grants{patient: {doctor: true}})
	defer restore()
	tok := tokenFor(t, doctor, "doctor")

	w := doJSON(r, http.MethodPost, "/api/medical-record", tok,
		map[string]string{"patient_address": other, "diagnosis": "forged", "treatment": "x"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("patient without grant: want 403, got %d %s", w.Code, w.Body.String())
	}
	if n := len(recordsFor(other, "patient")); n != 0 {
		t.Fatalf("record without grant must not be stored, patient sees %d", n)
	}

	w = doJSON(r, http.MethodPost, "/api/medical-record", tok,
		map[string]string{"patient_address": patient, "diagnosis": "flu", "treatment": "rest"})
	if w.Code != http.StatusOK {
		t.Fatalf("patient with grant: want 200, got %d %s", w.Code, w.Body.String())
	}
	if n := len(recordsFor(patient, "patient")); n != 1 {
		t.Fatalf("granted record should be stored once, patient sees %d", n)
	}
}

func TestCreateMedicalRecord_FailsClosedWhenAccessUnknown(t *testing.T) {
	r := newRouter(t)
	doctor, patient := newWallet(t), newWallet(t)
	tok := tokenFor(t, doctor, "doctor")
	body := map[string]string{"patient_address": patient, "diagnosis": "d", "treatment": "t"}

	restore := services.SetPatientAccessChecker(nil)
	defer restore()
	if w := doJSON(r, http.MethodPost, "/api/medical-record", tok, body); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("no checker configured: want 503, got %d", w.Code)
	}

	services.SetPatientAccessChecker(failingChecker{})
	if w := doJSON(r, http.MethodPost, "/api/medical-record", tok, body); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("RPC failure: want 503, got %d", w.Code)
	}
	if n := len(recordsFor(patient, "patient")); n != 0 {
		t.Fatalf("nothing may be stored when access is unknown, got %d", n)
	}
}

func TestCreateMedicalRecord_RejectsMalformedPatientAddress(t *testing.T) {
	r := newRouter(t)
	doctor := newWallet(t)
	restore := services.SetPatientAccessChecker(grants{})
	defer restore()
	w := doJSON(r, http.MethodPost, "/api/medical-record", tokenFor(t, doctor, "doctor"),
		map[string]string{"patient_address": "0x123", "diagnosis": "d"})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("malformed patient_address: want 400, got %d", w.Code)
	}
}

// createRecord posts a record as doctor for patient through the real router.
func createRecord(t *testing.T, r *gin.Engine, doctor, patient string, extra map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	body := map[string]string{"patient_address": patient, "diagnosis": "d", "treatment": "t"}
	for k, v := range extra {
		body[k] = v
	}
	return doJSON(r, http.MethodPost, "/api/medical-record", tokenFor(t, doctor, "doctor"), body)
}

func getRecords(t *testing.T, r *gin.Engine, wallet, role string) []models.MedicalRecord {
	t.Helper()
	w := doJSON(r, http.MethodGet, "/api/medical-record", tokenFor(t, wallet, role), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/medical-record as %s: want 200, got %d %s", role, w.Code, w.Body.String())
	}
	var resp struct {
		Data []models.MedicalRecord `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp.Data
}

// P2: GET /api/medical-record returns only what the caller may see.
func TestGetMedicalRecords_FilteredByCaller(t *testing.T) {
	r := newRouter(t)
	docA, docB, patA, patB := newWallet(t), newWallet(t), newWallet(t), newWallet(t)
	restore := services.SetPatientAccessChecker(grants{patA: {docA: true}, patB: {docB: true}})
	defer restore()
	for _, c := range []struct{ doc, pat string }{{docA, patA}, {docB, patB}} {
		if w := createRecord(t, r, c.doc, c.pat, nil); w.Code != http.StatusOK {
			t.Fatalf("seed record: %d %s", w.Code, w.Body.String())
		}
	}

	got := getRecords(t, r, patA, "patient")
	if len(got) != 1 || got[0].PatientAddress != patA {
		t.Fatalf("patient A must see exactly its own record, got %+v", got)
	}
	got = getRecords(t, r, docA, "doctor")
	if len(got) != 1 || got[0].DoctorAddress != docA || got[0].PatientAddress != patA {
		t.Fatalf("doctor A must see only the record it created, got %+v", got)
	}
	if got = getRecords(t, r, newWallet(t), "patient"); len(got) != 0 {
		t.Fatalf("a patient with no records must see none, got %d", len(got))
	}
}

// P3: the stored doctor is the JWT wallet, never a doctor_address sent by the client.
func TestCreateMedicalRecord_DoctorFromTokenNotBody(t *testing.T) {
	r := newRouter(t)
	doctor, impersonated, patient := newWallet(t), newWallet(t), newWallet(t)
	restore := services.SetPatientAccessChecker(grants{patient: {doctor: true, impersonated: true}})
	defer restore()

	w := createRecord(t, r, doctor, patient, map[string]string{"doctor_address": impersonated})
	if w.Code != http.StatusOK {
		t.Fatalf("create: want 200, got %d %s", w.Code, w.Body.String())
	}
	got := recordsFor(patient, "patient")
	if len(got) != 1 || got[0].DoctorAddress != doctor {
		t.Fatalf("stored doctor must be the token wallet %s, got %+v", doctor, got)
	}
	if n := len(recordsFor(impersonated, "doctor")); n != 0 {
		t.Fatalf("impersonated doctor must not own the record, owns %d", n)
	}
}

// The encrypted IPFS copy is the only durable copy of diagnosis and treatment (Firestore keeps
// metadata only). If pinning fails the request must fail and nothing may be stored; reporting
// 200 with an empty ipfsHash told the doctor the record was saved when it lived only in memory.
func TestCreateMedicalRecord_PinFailureIsAnErrorAndStoresNothing(t *testing.T) {
	r := newRouter(t)
	usePinner(t, func([]byte, string) (string, error) { return "", errors.New("pinata down") })
	doctor, patient := newWallet(t), newWallet(t)
	restore := services.SetPatientAccessChecker(grants{patient: {doctor: true}})
	defer restore()

	w := createRecord(t, r, doctor, patient, nil)
	if w.Code != http.StatusBadGateway {
		t.Fatalf("pin failure: want 502, got %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "pinata down") {
		t.Fatalf("upstream error must not be echoed to the client: %s", w.Body.String())
	}
	if n := len(recordsFor(patient, "patient")); n != 0 {
		t.Fatalf("a record that was not pinned must not be stored, found %d", n)
	}
}

// P4: only the doctor role may create records, through the real route table. The patient
// below even has an on-chain grant (anyone can call registerDoctor on the contract), so only
// RequireRole stands between it and writing records.
func TestCreateMedicalRecord_PatientRoleForbidden(t *testing.T) {
	r := newRouter(t)
	caller, patient := newWallet(t), newWallet(t)
	restore := services.SetPatientAccessChecker(grants{patient: {caller: true}})
	defer restore()

	w := doJSON(r, http.MethodPost, "/api/medical-record", tokenFor(t, caller, "patient"),
		map[string]string{"patient_address": patient, "diagnosis": "d", "treatment": "t"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("patient role: want 403, got %d %s", w.Code, w.Body.String())
	}
	if n := len(recordsFor(patient, "patient")); n != 0 {
		t.Fatalf("patient role must not store a record, stored %d", n)
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// upload streams a multipart body with a file of size bytes to POST /api/ipfs/upload and
// reports how many body bytes the server read.
func upload(t *testing.T, r *gin.Engine, token string, size int64) (*httptest.ResponseRecorder, int64) {
	t.Helper()
	const boundary = "medblock-test-boundary"
	head := "--" + boundary + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\"f.bin\"\r\n" +
		"Content-Type: application/octet-stream\r\n\r\n"
	tail := "\r\n--" + boundary + "--\r\n"
	body := &countingReader{r: io.MultiReader(strings.NewReader(head), io.LimitReader(zeroReader{}, size), strings.NewReader(tail))}
	req := httptest.NewRequest(http.MethodPost, "/api/ipfs/upload", body)
	req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w, body.n
}

// P4: only the doctor role may upload to IPFS.
func TestIPFSUpload_PatientRoleForbidden(t *testing.T) {
	r := newRouter(t)
	if w, _ := upload(t, r, tokenFor(t, newWallet(t), "patient"), 16); w.Code != http.StatusForbidden {
		t.Fatalf("patient role upload: want 403, got %d %s", w.Code, w.Body.String())
	}
	// control: a doctor passes RBAC (it then fails at encryption, since ENCRYPTION_KEY is unset)
	if w, _ := upload(t, r, tokenFor(t, newWallet(t), "doctor"), 16); w.Code == http.StatusForbidden || w.Code == http.StatusUnauthorized {
		t.Fatalf("doctor upload must pass auth and RBAC, got %d", w.Code)
	}
}

// P10: a file one byte over 10 MB is rejected with 413 before encryption/upload.
func TestIPFSUpload_FileOverLimitRejected(t *testing.T) {
	r := newRouter(t)
	w, _ := upload(t, r, tokenFor(t, newWallet(t), "doctor"), controllers.MaxIPFSUploadSize+1)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("10 MB + 1 byte: want 413, got %d %s", w.Code, w.Body.String())
	}
}

// P10: a huge body is cut off at the limit instead of being read (and buffered) in full.
func TestIPFSUpload_HugeBodyNotReadPastLimit(t *testing.T) {
	r := newRouter(t)
	const sent = 30 << 20
	w, read := upload(t, r, tokenFor(t, newWallet(t), "doctor"), sent)
	if w.Code != http.StatusBadRequest && w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("30 MB body: want 400 or 413, got %d %s", w.Code, w.Body.String())
	}
	if maxRead := controllers.MaxIPFSUploadSize + (1 << 20) + 1; read > maxRead {
		t.Fatalf("server read %d bytes of a %d-byte body; must stop at %d", read, sent, maxRead)
	}
}

// publicRoutes is every route that may be called without a JWT. Add to it only on purpose.
var publicRoutes = map[string]bool{
	"GET /api/services":  true,
	"POST /api/register": true,
	"POST /api/nonce":    true,
	"POST /api/login":    true,
}

// P7: debug routes (/api/test/pinata, /api/test/ipfs-upload) were once registered without auth.
// Every route outside publicRoutes must answer 401 to a request without a token, so a re-added
// unauthenticated route fails here whatever its handler does.
func TestOnlyAllowlistedRoutesArePublic(t *testing.T) {
	r := newRouter(t)
	routes := r.Routes()
	if len(routes) == 0 {
		t.Fatal("no routes registered")
	}
	for _, rt := range routes {
		key := rt.Method + " " + rt.Path
		if publicRoutes[key] {
			continue
		}
		segs := strings.Split(rt.Path, "/")
		for i, s := range segs {
			if strings.HasPrefix(s, ":") || strings.HasPrefix(s, "*") {
				segs[i] = "QmYwAPJzv5CZsnA625s3Xf2nemtYgPpHdWEz79ojWnPbdG"
			}
		}
		w := doJSON(r, rt.Method, strings.Join(segs, "/"), "", nil)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s answered %d without a token, want 401", key, w.Code)
		}
	}
}
