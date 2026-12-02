package controllers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"be/models"
	"be/services"
	"be/utils"
)

func CreateMedicalRecord(c *gin.Context) {
	wallet := strings.ToLower(strings.TrimSpace(c.GetString("wallet_address")))
	if wallet == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "authenticated wallet required",
		})
		return
	}

	utils.Logger.WithField("wallet", wallet).Info("CreateMedicalRecord called")
	var record models.MedicalRecord

	if err := c.ShouldBindJSON(&record); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	record.PatientAddress = strings.ToLower(strings.TrimSpace(record.PatientAddress))
	if record.PatientAddress == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "patient_address is required",
		})
		return
	}

	// Enforce doctor identity from verified JWT claim, ignoring any client-supplied doctor_address
	record.DoctorAddress = wallet

	// store record and return hash and ipfs hash
	hash, ipfsHash, err := services.SaveAndReturnHash(record)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to store medical record",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":  "Medical record created",
		"hash":     hash,
		"ipfsHash": ipfsHash,
	})
}

func GetMedicalRecords(c *gin.Context) {
	wallet := strings.ToLower(strings.TrimSpace(c.GetString("wallet_address")))
	role := strings.ToLower(strings.TrimSpace(c.GetString("user_role")))
	if wallet == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authenticated wallet required"})
		return
	}
	utils.Logger.WithFields(map[string]interface{}{
		"wallet": wallet,
		"role":   role,
	}).Info("GetMedicalRecords called")
	records := services.GetMedicalRecordsForWallet(wallet, role)
	c.JSON(http.StatusOK, gin.H{"data": records})
}
