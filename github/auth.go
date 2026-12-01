package github

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/99designs/keyring"
)

const (
	serviceName = "tgr"
	userKey     = "github_username" // legacy, no longer written
	tokenKey    = "github_token"
)

// AuthService handles credential storage
type AuthService struct {
	ring keyring.Keyring
}

// NewAuthService creates a new authentication service
func NewAuthService() (*AuthService, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		configDir = filepath.Join(home, ".config")
	}

	keyringDir := filepath.Join(configDir, "tgr", "keyring")
	if err := os.MkdirAll(keyringDir, 0700); err != nil {
		return nil, err
	}

	ring, err := keyring.Open(keyring.Config{
		ServiceName: serviceName,
		FileDir:     keyringDir,
		FilePasswordFunc: func(_ string) (string, error) {
			return "", nil
		},
	})
	if err != nil {
		return nil, err
	}
	return &AuthService{ring: ring}, nil
}

// GetToken retrieves the token saved by tgr's login screen, or "" if none.
func (s *AuthService) GetToken() (string, error) {
	item, err := s.ring.Get(tokenKey)
	if err == keyring.ErrKeyNotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return string(item.Data), nil
}

// SaveToken stores the token. Any username stored by older versions is
// removed, since tgr now gets the login from the API.
func (s *AuthService) SaveToken(token string) error {
	if err := s.ring.Remove(userKey); err != nil && err != keyring.ErrKeyNotFound {
		slog.Debug("Could not remove legacy username entry", "error", err)
	}
	return s.ring.Set(keyring.Item{
		Key:  tokenKey,
		Data: []byte(token),
	})
}
