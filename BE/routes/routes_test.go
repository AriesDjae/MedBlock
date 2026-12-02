package routes

// Route-level tests: they build the real router (RegisterRoutes + RegisterIPFSRoutes), so they
// catch regressions in route wiring and controllers, not only in isolated middleware/services.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/gin-gonic/gin"
	jwt "github.com/golang-jwt/jwt/v5"

	"be/models"
	"be/services"
)

const testJWTSecret = "routes-test-secret-at-least-32-bytes!!"

func init() {
	gin.SetMode(gin.TestMode)
}

// newRouter returns the production route table. ENCRYPTION_KEY is cleared so any path that
// reaches EncryptAndUpload fails before contacting Pinata.
func newRouter(t *testing.T) *gin.Engine {
	t.Helper()
	t.Setenv("JWT_SECRET", testJWTSecret)
	t.Setenv("ENCRYPTION_KEY", "")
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
