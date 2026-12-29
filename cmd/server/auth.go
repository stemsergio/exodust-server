package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"exodust/server/protocol"
)

// loadSecret reads the key shared with exodustWeb (Base64 in GAME_TOKEN_SECRET).
func loadSecret() ([]byte, error) {
	b64 := os.Getenv("GAME_TOKEN_SECRET")
	if b64 == "" {
		return nil, errors.New("GAME_TOKEN_SECRET is not set")
	}
	return base64.StdEncoding.DecodeString(b64)
}

// tokenClaims is what a valid token says (exodustWeb's GameController.Token).
type tokenClaims struct {
	account string // "sub": the account (exodustWeb's user id)
	run     int64  // "run" (since 2026-12-28, plan step 22; plan step 21 named a "character"): the run it plays; 0: none (the load bot, an account with none)
	session string // "session" (since 2026-12-28): the play session the token opened for that run; "": none
}

// verifyToken returns what the token says, if it is valid.
func verifyToken(tokenString string, secret []byte) (tokenClaims, error) {
	token, err := jwt.Parse(tokenString,
		func(t *jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(protocol.TokenIssuer),
		jwt.WithAudience(protocol.TokenAudience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30*time.Second),
		jwt.WithJSONNumber(), // "run" is a whole number: read it exactly, never through a float
	)
	if err != nil {
		return tokenClaims{}, err
	}
	sub, err := token.Claims.GetSubject()
	if err != nil || sub == "" {
		return tokenClaims{}, errors.New("token has no subject")
	}
	claims := tokenClaims{account: sub}
	all, _ := token.Claims.(jwt.MapClaims)
	if v, ok := all["run"]; ok {
		n, isNumber := v.(json.Number)
		id, err := n.Int64()
		if !isNumber || err != nil || id <= 0 {
			return tokenClaims{}, fmt.Errorf("token names run %v, which is no run", v)
		}
		claims.run = id
	}
	if v, ok := all["session"]; ok {
		s, isText := v.(string)
		if !isText || s == "" || len(s) > 64 {
			return tokenClaims{}, errors.New("token has a broken session")
		}
		claims.session = s
	}
	return claims, nil
}
