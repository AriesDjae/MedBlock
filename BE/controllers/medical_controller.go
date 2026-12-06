package controllers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"be/models"
	"be/services"
	"be/utils"
)

// accessCheckTimeout bounds the on-chain access() call so a slow RPC cannot hang requests.
const accessCheckTimeout = 5 * time.Second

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
		// do not echo parser errors: they reflect request content and internal type names
		utils.Logger.WithField("error", err.Error()).Warn("CreateMedicalRecord: invalid request body")
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "invalid request body",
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
	if !utils.IsWalletAddress(record.PatientAddress) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "patient_address must be a 0x-prefixed 20-byte hex address",
		})
		return
	}

	// Enforce doctor identity from verified JWT claim, ignoring any client-supplied doctor_address
	record.DoctorAddress = wallet

	// The patient must have granted this doctor access on-chain (MedBloc.access), the same rule
	// the contract's addRecord enforces. Fail closed if that cannot be checked.
	ctx, cancel := context.WithTimeout(c.Request.Context(), accessCheckTimeout)
	defer cancel()
	allowed, err := services.DoctorHasPatientAccess(ctx, record.PatientAddress, wallet)
	if err != nil {
		utils.Logger.WithFields(map[string]interface{}{
			"doctor":  wallet,
			"patient": record.PatientAddress,
			"error":   err.Error(),
		}).Error("CreateMedicalRecord: patient access check failed")
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "patient access could not be verified; try again later",
		})
		return
	}
	if !allowed {
		utils.Logger.WithFields(map[string]interface{}{
			"doctor":  wallet,
			"patient": record.PatientAddress,
		}).Warn("CreateMedicalRecord: doctor has no access from patient")
		c.JSON(http.StatusForbidden, gin.H{
			"error": "patient has not granted this doctor access",
		})
		return
	}

	// store record and return hash and ipfs hash
	hash, ipfsHash, err := services.SaveAndReturnHash(record)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, services.ErrRecordNotPinned) {
			status = http.StatusBadGateway // IPFS pinning failed; nothing was stored, safe to retry
		}
		c.JSON(status, gin.H{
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
