package secrets

import (
	"errors"

	"github.com/zalando/go-keyring"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

const serverService = "yap-server"

// ServerKeyring keeps the sync server's device token, keyed by the user id.
type ServerKeyring struct{}

func NewServerKeyring() *ServerKeyring {
	return &ServerKeyring{}
}

// Get returns model.ErrNoCredential when no token is stored.
func (*ServerKeyring) Get(userID string) (string, error) {
	token, err := keyring.Get(serverService, userID)
	if err != nil {
		return "", wrap(err)
	}
	if token == "" {
		return "", model.ErrNoCredential
	}
	return token, nil
}

func (*ServerKeyring) Set(userID, token string) error {
	if err := keyring.Set(serverService, userID, token); err != nil {
		return wrap(err)
	}
	return nil
}

func (*ServerKeyring) Delete(userID string) error {
	if err := keyring.Delete(serverService, userID); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return wrap(err)
	}
	return nil
}
