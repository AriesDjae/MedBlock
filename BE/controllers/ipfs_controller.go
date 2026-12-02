package controllers

import (
	"io"
	"net/http"
	"regexp"

	"be/services"
	"be/utils"

	"github.com/gin-gonic/gin"
)

// MaxIPFSUploadSize caps uploaded files at 10 MB to prevent memory exhaustion.
const MaxIPFSUploadSize int64 = 10 << 20

// ipfsCIDPattern matches valid CIDv0 (Qm + 44 base58btc chars) or CIDv1 base32 (b + 50..128 base32 chars).
var ipfsCIDPattern = regexp.MustCompile(`^((Qm[1-9A-HJ-NP-Za-km-z]{44})|(b[a-z2-7]{50,128}))$`)

// IsValidIPFSCID validates an IPFS Content Identifier to prevent SSRF and path traversal.
func IsValidIPFSCID(cid string) bool {
	return ipfsCIDPattern.MatchString(cid)
}

func UploadToIPFS(c *gin.Context) {
	wallet := c.GetString("wallet_address")
	utils.Logger.WithField("wallet", wallet).Info("ipfs: upload request received")

	// Cap total request body (10 MB file + 1 MB multipart overhead)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxIPFSUploadSize+(1<<20))

	file, err := c.FormFile("file")
	if err != nil {
		utils.Logger.WithFields(map[string]interface{}{
			"error":  err.Error(),
			"wallet": wallet,
		}).Warn("ipfs: invalid or oversized upload request")
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "file required or request exceeds 10 MB limit",
		})
		return
	}

	if file.Size > MaxIPFSUploadSize {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{
			"error": "file exceeds maximum allowed size of 10 MB",
		})
		return
	}

	f, err := file.Open()
	if err != nil {
		utils.Logger.WithFields(map[string]interface{}{
			"error":    err.Error(),
			"filename": file.Filename,
		}).Error("ipfs: failed to open file")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to open file"})
		return
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, MaxIPFSUploadSize+1))
	if err != nil {
		utils.Logger.WithFields(map[string]interface{}{
			"error":    err.Error(),
			"filename": file.Filename,
		}).Error("ipfs: failed to read file")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read file"})
		return
	}
	if int64(len(data)) > MaxIPFSUploadSize {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{
			"error": "file exceeds maximum allowed size of 10 MB",
		})
		return
	}

	ipfsHash, err := services.EncryptAndUpload(data, file.Filename)
	if err != nil {
		utils.Logger.WithFields(map[string]interface{}{
			"error":    err.Error(),
			"wallet":   wallet,
			"filename": file.Filename,
			"size":     len(data),
		}).Error("ipfs: encrypt/upload failed")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed to upload to IPFS",
		})
		return
	}

	utils.Logger.WithFields(map[string]interface{}{
		"ipfsHash": ipfsHash,
		"wallet":   wallet,
		"filename": file.Filename,
	}).Info("ipfs: file uploaded successfully to Pinata")

	c.JSON(http.StatusOK, gin.H{
		"ipfsHash": ipfsHash,
		"message":  "File uploaded successfully to IPFS Pinata",
		"filename": file.Filename,
	})
}

func GetFromIPFS(c *gin.Context) {
	hash := c.Param("hash")
	if !IsValidIPFSCID(hash) {
		utils.Logger.WithField("hash", hash).Warn("ipfs: invalid CID rejected")
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid IPFS CID format"})
		return
	}

	utils.Logger.WithField("hash", hash).Info("ipfs: get request")

	data, err := services.FetchFromIPFS(hash)
	if err != nil {
		utils.Logger.WithField("error", err).Error("ipfs: fetch failed")
		c.JSON(http.StatusBadGateway, gin.H{"error": "failed to fetch from IPFS"})
		return
	}

	c.Data(http.StatusOK, "application/octet-stream", data)
}
