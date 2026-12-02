package utils

import (
	"errors"
	"os"
	"strings"
	"time"

	jwt "github.com/golang-jwt/jwt/v5"
)

// GetJWTSecret returns the signing secret from JWT_SECRET without insecure fallbacks.
func GetJWTSecret() ([]byte, error) {
	secret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if secret == "" {
		return nil, errors.New("JWT_SECRET environment variable is required")
	}
	return []byte(secret), nil
}

// MustValidateJWTSecret verifies that JWT_SECRET is configured before starting the server.
func MustValidateJWTSecret() error {
	_, err := GetJWTSecret()
	return err
}

// ParseJWT validates an HS256 JWT token, enforces exp, and extracts wallet and role claims.
func ParseJWT(tokenString string) (string, string, error) {
	secret, err := GetJWTSecret()
	if err != nil {
		return "", "", err
	}

	token, err := jwt.Parse(
		tokenString,
		func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok || t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, errors.New("unexpected signing method")
			}
			return secret, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !token.Valid {
		return "", "", errors.New("invalid or expired token")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return "", "", errors.New("invalid token claims")
	}

	exp, err := claims.GetExpirationTime()
	if err != nil || exp == nil || time.Now().After(exp.Time) {
		return "", "", errors.New("token expired")
	}

	walletVal, _ := claims["wallet"].(string)
	wallet := strings.ToLower(strings.TrimSpace(walletVal))
	if wallet == "" {
		return "", "", errors.New("missing wallet claim")
	}

	roleVal, _ := claims["role"].(string)
	role := strings.ToLower(strings.TrimSpace(roleVal))
	if role == "" {
		return "", "", errors.New("missing role claim")
	}

	return wallet, role, nil
}
