package controllers

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	jwt "github.com/golang-jwt/jwt/v5"

	"be/models"
	"be/services"
	"be/utils"
)

type AuthRequest struct {
    Name string `json:"name"`
}

type NonceRequest struct {
    Wallet string `json:"wallet"`
}

// RequestNonce returns a server-generated nonce for the given wallet. Client must sign this nonce and send it to /api/login
func RequestNonce(c *gin.Context) {
    var nr NonceRequest
    if err := c.ShouldBindJSON(&nr); err != nil || nr.Wallet == "" {
        c.JSON(http.StatusBadRequest, gin.H{"error": "wallet required"})
        return
    }
    if !utils.IsWalletAddress(nr.Wallet) {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid wallet address"})
        return
    }

    // generate random nonce
    b := make([]byte, 16)
    if _, err := rand.Read(b); err != nil {
        c.JSON(http.StatusInternalServerError, gin.H{"error": "failed generate nonce"})
        return
    }
    nonce := hex.EncodeToString(b)
    wallet := strings.ToLower(nr.Wallet)
    if err := services.SetNonce(wallet, nonce); err != nil {
        utils.Logger.WithField("wallet", wallet).WithField("error", err).Warn("failed to store nonce")
    }

    c.JSON(http.StatusOK, gin.H{"nonce": nonce})
}

// Register handles user registration via signed message. Expects X-Message and X-Signature headers.
func Register(c *gin.Context) {
    // verify signature
    message := c.GetHeader("X-Message")
    signature := c.GetHeader("X-Signature")
    if message == "" || signature == "" {
        c.JSON(http.StatusBadRequest, gin.H{"error": "message and signature required"})
        return
    }

    wallet, err := utils.VerifySignature(message, signature)
    if err != nil {
        utils.Logger.WithField("error", err).Warn("invalid signature on register")
        c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid signature"})
        return
    }

    // the signed message must name this wallet and be fresh, so old or foreign signatures cannot be replayed
    if err := utils.ValidateRegisterMessage(message, wallet, time.Now()); err != nil {
        utils.Logger.WithField("wallet", wallet).WithField("error", err).Warn("rejected register message")
        c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired registration message"})
        return
    }

    // never overwrite an existing account: re-registering would reset a doctor's role to patient
    if services.IsRegistered(wallet) {
        c.JSON(http.StatusConflict, gin.H{"error": "wallet already registered"})
        return
    }

    var body AuthRequest
    _ = c.ShouldBindJSON(&body)

    user := models.User{Wallet: wallet, Role: "patient", Name: body.Name}
    if err := services.RegisterUser(user); err != nil {
        utils.Logger.WithField("wallet", wallet).WithField("error", err).Error("failed register")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "registration failed"})
        return
    }

    utils.Logger.WithField("wallet", wallet).Info("user registered")
    c.JSON(http.StatusOK, gin.H{"message": "registered", "wallet": wallet})
}

// Login verifies signature and returns user info if exists.
func Login(c *gin.Context) {
    message := c.GetHeader("X-Message")
    signature := c.GetHeader("X-Signature")
    if message == "" || signature == "" {
        c.JSON(http.StatusBadRequest, gin.H{"error": "message and signature required"})
        return
    }

    wallet, err := utils.VerifySignature(message, signature)
    if err != nil {
        utils.Logger.WithField("error", err).Warn("invalid signature on login")
        c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid signature"})
        return
    }

    // check stored nonce (must match message, single use, expires after services.NonceTTL)
    // TakeNonce checks and deletes in one step, so the same signed nonce can never be used twice,
    // even by two concurrent requests
    if err := services.TakeNonce(wallet, message); err != nil {
        if errors.Is(err, services.ErrNonceMissing) {
            utils.Logger.WithField("wallet", wallet).Warn("no valid nonce found for wallet")
            c.JSON(http.StatusUnauthorized, gin.H{"error": "nonce missing or expired; request a new nonce"})
            return
        }
        utils.Logger.WithField("wallet", wallet).Warn("nonce mismatch")
        c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired nonce"})
        return
    }

    if u, ok := services.GetUserByWallet(wallet); ok && strings.TrimSpace(u.Role) != "" {
        utils.Logger.WithField("wallet", wallet).Info("user login successful")

        // update last_login in firestore if available
        _ = services.UpdateLastLogin(wallet)

        // create JWT (requires JWT_SECRET; no insecure fallback)
        secret, err := utils.GetJWTSecret()
        if err != nil {
            utils.Logger.WithField("error", err).Error("JWT_SECRET not configured")
            c.JSON(http.StatusInternalServerError, gin.H{"error": "server authentication not configured"})
            return
        }

        now := time.Now()
        claims := jwt.MapClaims{
            "wallet": strings.ToLower(wallet),
            "role":   strings.ToLower(u.Role),
            "iat":    now.Unix(),
            "exp":    now.Add(24 * time.Hour).Unix(),
        }

        token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
        signed, err := token.SignedString(secret)
        if err != nil {
            utils.Logger.WithField("error", err).Error("failed create jwt")
            c.JSON(http.StatusInternalServerError, gin.H{"error": "failed create token"})
            return
        }

        c.JSON(http.StatusOK, gin.H{"wallet": wallet, "user": u, "token": signed})
        return
    }

    utils.Logger.WithField("wallet", wallet).Info("user not found on login")
    c.JSON(http.StatusNotFound, gin.H{"error": "user not registered"})
}
