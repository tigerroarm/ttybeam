package protocol

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

const (
	Version           = 1
	RoomIDBytes       = 12
	SecretBytes       = 32
	DefaultTTLSeconds = 30 * 60
	MaxTTLSeconds     = 2 * 60 * 60
)

// Material contains the bearer tokens for one TTYBeam session. The encoded
// tokens, rather than their decoded bytes, are the exact inputs to Auth and the
// HKDF key schedule.
type Material struct {
	RoomID    string
	OutSecret string
	InSecret  string
}

// GenerateMaterial creates a room and an output secret. A writable session also
// receives an independent input secret.
func GenerateMaterial(writable bool) (Material, error) {
	room, err := randomToken(RoomIDBytes)
	if err != nil {
		return Material{}, fmt.Errorf("generate room id: %w", err)
	}
	out, err := randomToken(SecretBytes)
	if err != nil {
		return Material{}, fmt.Errorf("generate output secret: %w", err)
	}
	material := Material{RoomID: room, OutSecret: out}
	if writable {
		in, err := randomToken(SecretBytes)
		if err != nil {
			return Material{}, fmt.Errorf("generate input secret: %w", err)
		}
		material.InSecret = in
	}
	return material, nil
}

// Auth returns the lowercase hex SHA-256 of the UTF-8 out_secret token.
func Auth(outSecret string) string {
	sum := sha256.Sum256([]byte(outSecret))
	return hex.EncodeToString(sum[:])
}

// GenerateResumeSecret creates the host-only secret used to resume a room.
// Viewers never receive this value, so a share link cannot take over the host.
func GenerateResumeSecret() (string, error) {
	secret, err := randomToken(SecretBytes)
	if err != nil {
		return "", fmt.Errorf("generate resume secret: %w", err)
	}
	return secret, nil
}

func randomToken(size int) (string, error) {
	raw := make([]byte, size)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}
