package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"be/config"
	"be/models"
	"be/utils"
)

// ErrRecordNotPinned means the encrypted record could not be pinned to IPFS, so it was not stored.
var ErrRecordNotPinned = errors.New("medical record could not be pinned to IPFS")

// pinRecord encrypts and pins a record; replaced in tests via SetRecordPinnerForTest.
var pinRecord = EncryptAndUpload

// SetRecordPinnerForTest replaces the function that encrypts and pins records and returns a
// function restoring the previous one.
func SetRecordPinnerForTest(fn func(data []byte, filename string) (string, error)) (restore func()) {
	prev := pinRecord
	pinRecord = fn
	return func() { pinRecord = prev }
}

var (
	medicalStoreMu sync.RWMutex
	// Simple in-memory store for development (fallback)
	inMemoryStore []models.MedicalRecord
	// doctorConsent maps patient_address (lowercase) -> set of authorized doctor_address (lowercase).
	doctorConsent map[string]map[string]bool
)

func init() {
	inMemoryStore = make([]models.MedicalRecord, 0)
	doctorConsent = make(map[string]map[string]bool)
}

func CreateMedicalRecord(record models.MedicalRecord) (string, string, error) {
	// Deprecated: use SaveAndReturnHash which persists when possible
	return SaveAndReturnHash(record)
}

// BuildFirestoreRecordDoc constructs the Firestore payload without plaintext clinical fields
// (diagnosis and treatment remain encrypted off-chain on IPFS only).
func BuildFirestoreRecordDoc(record models.MedicalRecord, hash string) map[string]interface{} {
	return map[string]interface{}{
		"patient_address": strings.ToLower(strings.TrimSpace(record.PatientAddress)),
		"doctor_address":  strings.ToLower(strings.TrimSpace(record.DoctorAddress)),
		"timestamp":       record.Timestamp,
		"hash":            hash,
		"ipfs_hash":       record.IpfsHash,
	}
}

// SaveAndReturnHash stores the record in Firestore (metadata only, no plaintext clinical data) and in-memory fallback.
func SaveAndReturnHash(record models.MedicalRecord) (string, string, error) {
	record.PatientAddress = strings.ToLower(strings.TrimSpace(record.PatientAddress))
	record.DoctorAddress = strings.ToLower(strings.TrimSpace(record.DoctorAddress))
	record.Timestamp = time.Now().Unix()
	// ipfs_hash is set only from what Pinata returns, never from the client's request body
	record.IpfsHash = ""

	salt, err := utils.NewMedicalHashSalt()
	if err != nil {
		return "", "", err
	}
	record.HashSalt = salt
	hash, err := utils.HashMedicalRecord(salt, record.PatientAddress, record.DoctorAddress, record.Diagnosis, record.Treatment)
	if err != nil {
		return "", "", err
	}

	// Pin the record to IPFS (encrypt then upload). The encrypted IPFS copy is the only durable
	// copy of diagnosis and treatment (Firestore stores metadata only), so a failed pin must fail
	// the request instead of reporting success with an empty ipfs_hash.
	ipfsData, err := json.Marshal(record)
	if err != nil {
		return "", "", fmt.Errorf("marshal record for IPFS: %w", err)
	}
	utils.Logger.WithField("hash", hash).Info("medical: pinning record to IPFS")
	ipfsHash, err := pinRecord(ipfsData, "medical_record.json")
	if err != nil {
		utils.Logger.WithField("error", err).Error("medical: failed to pin record to IPFS; record not stored")
		return "", "", fmt.Errorf("%w: %v", ErrRecordNotPinned, err)
	}
	if ipfsHash == "" {
		return "", "", ErrRecordNotPinned
	}
	record.IpfsHash = ipfsHash
	utils.Logger.WithField("ipfs", ipfsHash).Info("medical: record pinned")

	// append to in-memory store after ipfsHash is populated
	medicalStoreMu.Lock()
	inMemoryStore = append(inMemoryStore, record)
	medicalStoreMu.Unlock()

	// persist non-sensitive metadata only to Firestore when available
	if config.FirestoreClient != nil {
		ctx := context.Background()
		_, _, err := config.FirestoreClient.Collection("rekam_medis").Add(ctx, BuildFirestoreRecordDoc(record, hash))
		if err != nil {
			utils.Logger.WithField("error", err).Warn("failed to persist record to firestore; continuing with in-memory store")
		} else {
			utils.Logger.WithField("hash", hash).Info("persisted record metadata to firestore")
		}
	} else {
		utils.Logger.WithField("hash", hash).Info("stored record in-memory (firestore not configured)")
	}

	return hash, ipfsHash, nil
}

func GetAllMedicalRecords() []models.MedicalRecord {
	medicalStoreMu.RLock()
	out := make([]models.MedicalRecord, len(inMemoryStore))
	copy(out, inMemoryStore)
	medicalStoreMu.RUnlock()

	utils.Logger.WithField("count", len(out)).Info("GetAllMedicalRecords")
	return out
}

// GrantDoctorConsent records off-chain consent allowing a doctor to view a patient's records.
func GrantDoctorConsent(patient, doctor string) {
	p := strings.ToLower(strings.TrimSpace(patient))
	d := strings.ToLower(strings.TrimSpace(doctor))
	if p == "" || d == "" {
		return
	}
	medicalStoreMu.Lock()
	if doctorConsent[p] == nil {
		doctorConsent[p] = make(map[string]bool)
	}
	doctorConsent[p][d] = true
	medicalStoreMu.Unlock()
}

// RevokeDoctorConsent revokes off-chain consent for a doctor.
func RevokeDoctorConsent(patient, doctor string) {
	p := strings.ToLower(strings.TrimSpace(patient))
	d := strings.ToLower(strings.TrimSpace(doctor))
	medicalStoreMu.Lock()
	if doctors, ok := doctorConsent[p]; ok {
		delete(doctors, d)
	}
	medicalStoreMu.Unlock()
}

func hasDoctorConsentLocked(patient, doctor string) bool {
	p := strings.ToLower(strings.TrimSpace(patient))
	d := strings.ToLower(strings.TrimSpace(doctor))
	if doctors, ok := doctorConsent[p]; ok {
		return doctors[d]
	}
	return false
}

// HasDoctorConsent checks whether a patient has granted consent to a doctor.
func HasDoctorConsent(patient, doctor string) bool {
	medicalStoreMu.RLock()
	allowed := hasDoctorConsentLocked(patient, doctor)
	medicalStoreMu.RUnlock()
	return allowed
}

// GetMedicalRecordsForWallet returns only records authorized for the authenticated wallet & role:
// - patient: only records where patient_address matches wallet
// - doctor: records created by this doctor OR belonging to patients who granted consent
func GetMedicalRecordsForWallet(wallet, role string) []models.MedicalRecord {
	w := strings.ToLower(strings.TrimSpace(wallet))
	r := strings.ToLower(strings.TrimSpace(role))
	filtered := make([]models.MedicalRecord, 0)
	if w == "" {
		return filtered
	}

	medicalStoreMu.RLock()
	defer medicalStoreMu.RUnlock()

	for _, rec := range inMemoryStore {
		switch r {
		case "doctor":
			if strings.EqualFold(rec.DoctorAddress, w) || hasDoctorConsentLocked(rec.PatientAddress, w) {
				filtered = append(filtered, rec)
			}
		default:
			if strings.EqualFold(rec.PatientAddress, w) {
				filtered = append(filtered, rec)
			}
		}
	}

	return filtered
}

// ResetMedicalStoreForTest clears in-memory records and consent maps for isolated unit tests.
func ResetMedicalStoreForTest() {
	medicalStoreMu.Lock()
	inMemoryStore = make([]models.MedicalRecord, 0)
	doctorConsent = make(map[string]map[string]bool)
	medicalStoreMu.Unlock()
}
