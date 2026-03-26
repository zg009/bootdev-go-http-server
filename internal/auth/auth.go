package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/alexedwards/argon2id"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func HashPassword(password string) (string, error) {
	params := &argon2id.Params{
		Memory:      64 * 1024, // 64 MB
		Iterations:  3,         // number of rounds
		Parallelism: 2,         // threads
		SaltLength:  16,        // salt size in bytes
		KeyLength:   32,        // hash size in bytes
	}
	return argon2id.CreateHash(password, params)
}

func CheckPasswordHash(password, hash string) (bool, error) {
	return argon2id.ComparePasswordAndHash(password, hash)
}

func MakeJWT(userID uuid.UUID, tokenSecret string, expiresIn time.Duration) (string, error) {
	method := jwt.SigningMethodHS256
	registeredClaims := jwt.RegisteredClaims{
		Issuer:    "chirpy-access",
		IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(expiresIn).UTC()),
		Subject:   userID.String(),
	}
	token := jwt.NewWithClaims(method, registeredClaims)
	return token.SignedString([]byte(tokenSecret))
}

func ValidateJWT(tokenString, tokenSecret string) (uuid.UUID, error) {
	claims := &jwt.RegisteredClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}

		return []byte(tokenSecret), nil
	})

	if err != nil {
		return uuid.Nil, err
	}

	// Verify token is valid and not expired
	if !token.Valid {
		return uuid.Nil, errors.New("invalid token")
	}

	// Optionally, check expiration manually
	if claims.ExpiresAt != nil && claims.ExpiresAt.Time.Before(time.Now()) {
		return uuid.Nil, errors.New("token expired")
	}

	// Parse the userID from the Subject claim
	userID, err := uuid.Parse(claims.Subject)

	if err != nil {
		return uuid.Nil, err
	}

	return userID, nil
}

func GetBearerToken(headers http.Header) (string, error) {
	authHeader := headers.Get("Authorization")
	if authHeader == "" {
		return "", errors.New("no authorization header found")
	}
	r, _ := regexp.Compile(`Bearer .*$`)
	appropriate := r.MatchString(authHeader)
	if !appropriate {
		return "", errors.New("auth header does not match 'Bearer TOKEN'")
	}
	res := strings.Split(authHeader, " ")
	token := res[1]
	return token, nil
}

func MakeRefreshToken() string {
	s := make([]byte, 32)
	rand.Read(s)
	// fmt.Printf("filled s with %d", n)
	return hex.EncodeToString(s)
}

func GetApiKey(headers http.Header) (string, error) {
	authHeader := headers.Get("Authorization")
	if authHeader == "" {
		return "", errors.New("no authorization header found")
	}
	r, _ := regexp.Compile(`ApiKey .*$`)
	appropriate := r.MatchString(authHeader)
	if !appropriate {
		return "", errors.New("auth header does not match 'ApiKey POLKA_KEY'")
	}
	res := strings.Split(authHeader, " ")
	polkaKey := strings.TrimSpace(res[1])
	return polkaKey, nil
}
