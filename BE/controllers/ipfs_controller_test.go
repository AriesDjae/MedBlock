package controllers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestIsValidIPFSCID(t *testing.T) {
	valid := []string{
		"QmYwAPJzv5CZsnAzt8auVZRn3A7f9m8G8z1j7x3Q1q2w3e",
		"bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi",
	}
	for _, cid := range valid {
		if !IsValidIPFSCID(cid) {
			t.Errorf("expected valid CID %q to pass", cid)
		}
	}

	invalid := []string{
		"",
		"../etc/passwd",
		"QmShort",
		"QmYwAPJzv5CZsnAzt8auVZRn3A7f9m8G8z1j7x3Q1q2w3e?foo=bar",
		"http://evil.com/ipfs/QmYwAPJzv5CZsnAzt8auVZRn3A7f9m8G8z1j7x3Q1q2w3e",
		"bafyUPPERCASEINVALIDCHARS00000000000000000000000000000000000",
	}
	for _, cid := range invalid {
		if IsValidIPFSCID(cid) {
			t.Errorf("expected invalid CID %q to be rejected", cid)
		}
	}
}

func TestGetFromIPFS_RejectsInvalidCID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/ipfs/:hash", GetFromIPFS)

	req := httptest.NewRequest(http.MethodGet, "/api/ipfs/not-a-valid-cid", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid CID, got %d", w.Code)
	}
}
