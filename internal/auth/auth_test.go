package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestValidateJWT(t *testing.T) {
	tokenString := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJpc3MiOiJjaGlycHktYWNjZXNzIiwic3ViIjoiZGRlZDg0MDAtMGVlNS00MTQzLTlhZDQtZWRkMTVkM2NjZDBiIiwiZXhwIjoxNzc0NTUzOTg0LCJpYXQiOjE3NzQ1MzU5ODR9.02UU9WpXXEjyDSG_p51MaIqJqTu8QU9w1VuCAyNZLCw"
	tokenSecret := "123"
	actual, err := ValidateJWT(tokenString, tokenSecret)

	if err != nil {
		t.Errorf("TestValidateJWT wanted success, got %q", err)
	}

	expected := uuid.MustParse("dded8400-0ee5-4143-9ad4-edd15d3ccd0b")
	if actual != expected {
		t.Errorf("expected %q, got %q", expected, actual)
	}
}

func TestMakeJWT(t *testing.T) {
	tokenSecret := "123"
	userID := uuid.New()
	expiresIn := time.Hour * 5
	jwt, err := MakeJWT(userID, tokenSecret, expiresIn)

	if err != nil {
		t.Errorf("TestMakeJWT wanted success, got %q", err)
	} else {
		t.Logf("got jwt %q", jwt)
	}
}

func TestGetBearerToken(t *testing.T) {
	header := make(map[string][]string, 0)
	bearer := make([]string, 0)
	bearer = append(bearer, "Bearer 123")
	header["Authorization"] = bearer
	actual, err := GetBearerToken(header)
	if err != nil {
		t.Logf("TestGetBearer token wanted success, got %q", err)
	}

	expected := "123"
	if expected != actual {
		t.Logf("expected %q, got %q", expected, actual)
	}
}
