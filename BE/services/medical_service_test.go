package services

import (
	"sync"
	"testing"

	"be/models"
)

func seedRecordsForTest(records []models.MedicalRecord) {
	ResetMedicalStoreForTest()
	medicalStoreMu.Lock()
	inMemoryStore = append(inMemoryStore, records...)
	medicalStoreMu.Unlock()
}

func TestGetMedicalRecordsForWallet_PatientSeesOnlyOwn(t *testing.T) {
	patientA := "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	patientB := "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	doctor1 := "0x1111111111111111111111111111111111111111"

	seedRecordsForTest([]models.MedicalRecord{
		{PatientAddress: patientA, DoctorAddress: doctor1, Diagnosis: "Flu", Treatment: "Rest"},
		{PatientAddress: patientB, DoctorAddress: doctor1, Diagnosis: "Fracture", Treatment: "Cast"},
	})

	got := GetMedicalRecordsForWallet(patientA, "patient")
	if len(got) != 1 {
		t.Fatalf("expected 1 record for patientA, got %d", len(got))
	}
	if got[0].PatientAddress != patientA {
		t.Fatalf("expected patientA record, got %s", got[0].PatientAddress)
	}
}

func TestGetMedicalRecordsForWallet_DoctorSeesCreatedAndConsented(t *testing.T) {
	patientA := "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	patientB := "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	patientC := "0xcccccccccccccccccccccccccccccccccccccccc"
	doctor1 := "0x1111111111111111111111111111111111111111"
	doctor2 := "0x2222222222222222222222222222222222222222"

	seedRecordsForTest([]models.MedicalRecord{
		{PatientAddress: patientA, DoctorAddress: doctor1, Diagnosis: "Cold", Treatment: "Fluids"},
		{PatientAddress: patientB, DoctorAddress: doctor2, Diagnosis: "Asthma", Treatment: "Inhaler"},
		{PatientAddress: patientC, DoctorAddress: doctor2, Diagnosis: "Migraine", Treatment: "Analgesic"},
	})

	// Before consent: doctor1 only sees patientA (created by doctor1)
	gotBefore := GetMedicalRecordsForWallet(doctor1, "doctor")
	if len(gotBefore) != 1 || gotBefore[0].PatientAddress != patientA {
		t.Fatalf("expected only patientA before consent, got %+v", gotBefore)
	}

	// PatientB grants consent to doctor1
	GrantDoctorConsent(patientB, doctor1)
	gotAfter := GetMedicalRecordsForWallet(doctor1, "doctor")
	if len(gotAfter) != 2 {
		t.Fatalf("expected 2 records after patientB consent, got %d", len(gotAfter))
	}

	// Revoke consent
	RevokeDoctorConsent(patientB, doctor1)
	gotRevoked := GetMedicalRecordsForWallet(doctor1, "doctor")
	if len(gotRevoked) != 1 {
		t.Fatalf("expected 1 record after revoking consent, got %d", len(gotRevoked))
	}
}

func TestBuildFirestoreRecordDoc_OmitsPlaintextClinicalData(t *testing.T) {
	rec := models.MedicalRecord{
		PatientAddress: "0xPatient",
		DoctorAddress:  "0xDoctor",
		Diagnosis:      "Sensitive Diagnosis",
		Treatment:      "Sensitive Treatment",
		Timestamp:      1700000000,
		IpfsHash:       "QmYwAPJzv5CZsnAzt8auVZRn3A7f9m8G8z1j7x3Q1q2w3e",
	}

	doc := BuildFirestoreRecordDoc(rec, "abc123hash")
	if _, hasDiag := doc["diagnosis"]; hasDiag {
		t.Fatalf("Firestore doc must not contain plaintext diagnosis")
	}
	if _, hasTreat := doc["treatment"]; hasTreat {
		t.Fatalf("Firestore doc must not contain plaintext treatment")
	}
	if doc["hash"] != "abc123hash" || doc["ipfs_hash"] != rec.IpfsHash {
		t.Fatalf("expected hash and ipfs_hash metadata in Firestore doc, got %+v", doc)
	}
}

func TestConcurrentMedicalAndUserStoreAccess(t *testing.T) {
	ResetMedicalStoreForTest()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = RegisterUser(models.User{Wallet: "0x1111111111111111111111111111111111111111", Role: "patient"})
			_ = SetNonce("0x1111111111111111111111111111111111111111", "nonce-abc")
			GrantDoctorConsent("0x1111111111111111111111111111111111111111", "0x2222222222222222222222222222222222222222")
		}()
		go func() {
			defer wg.Done()
			_, _ = GetUserByWallet("0x1111111111111111111111111111111111111111")
			_, _ = GetNonce("0x1111111111111111111111111111111111111111")
			_ = GetMedicalRecordsForWallet("0x2222222222222222222222222222222222222222", "doctor")
		}()
	}
	wg.Wait()
}
