package models

type MedicalRecord struct {
	PatientAddress string `json:"patient_address"`
	DoctorAddress  string `json:"doctor_address"`
	Diagnosis      string `json:"diagnosis"`
	Treatment      string `json:"treatment"`
	Timestamp      int64  `json:"timestamp"`
	IpfsHash       string `json:"ipfs_hash,omitempty"`
	// HashSalt is the random salt behind the record hash. It is set by the server, kept in the
	// encrypted IPFS copy and the in-memory record, and never written to Firestore.
	HashSalt string `json:"hash_salt,omitempty"`
}
