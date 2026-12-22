package jwtutil

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const secret = "test-secret"

func TestGenerateAndParse(t *testing.T) {
	tok, err := Generate(secret, 42, "alice", "teacher", 3, time.Hour)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	claims, err := Parse(secret, tok)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if claims.UserID != 42 || claims.Username != "alice" || claims.Role != "teacher" || claims.TokenVersion != 3 {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if claims.Issuer != issuer {
		t.Fatalf("issuer = %q, want %q", claims.Issuer, issuer)
	}
}

func TestParseErrors(t *testing.T) {
	valid, _ := Generate(secret, 1, "u", "student", 0, time.Hour)
	expired, _ := Generate(secret, 1, "u", "student", 0, -time.Minute)

	// 过期 token
	if _, err := Parse(secret, expired); err == nil {
		t.Error("expired token should be rejected")
	}
	// 错误密钥
	if _, err := Parse("other-secret", valid); err == nil {
		t.Error("token signed with another secret should be rejected")
	}
	// 篡改载荷后签名不匹配
	if _, err := Parse(secret, valid+"x"); err == nil {
		t.Error("tampered token should be rejected")
	}
	// 非 HS256 算法（none / RS256）必须拒绝
	for _, method := range []*jwt.SigningMethodHMAC{jwt.SigningMethodHS384, jwt.SigningMethodHS512} {
		c := Claims{UserID: 1, RegisteredClaims: jwt.RegisteredClaims{
			Issuer: issuer, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		}}
		bad, err := jwt.NewWithClaims(method, c).SignedString([]byte(secret))
		if err != nil {
			t.Fatalf("sign %s: %v", method.Alg(), err)
		}
		if _, err := Parse(secret, bad); err == nil {
			t.Errorf("%s token should be rejected (only HS256 allowed)", method.Alg())
		}
	}
	// 错误签发方
	otherIss, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UserID: 1, RegisteredClaims: jwt.RegisteredClaims{
			Issuer: "someone-else", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString([]byte(secret))
	if _, err := Parse(secret, otherIss); err == nil {
		t.Error("token with foreign issuer should be rejected")
	}
	// 空串
	if _, err := Parse(secret, ""); err == nil {
		t.Error("empty token should be rejected")
	}
}
