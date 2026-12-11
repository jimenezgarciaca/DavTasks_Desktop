// Package config guarda la dirección del servidor y el usuario en un fichero
// del usuario, y la contraseña en el llavero del sistema.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"
)

const (
	appDir         = "davtasks-desktop"
	fileName       = "config.json"
	keyringService = "io.github.jimenezgarciaca.davtasks-desktop"
)

// Config son los datos de conexión que se guardan en disco. Nunca la contraseña.
type Config struct {
	ServerURL string `json:"serverURL"`
	Username  string `json:"username"`
}

// Store lee y escribe la configuración en un directorio.
type Store struct {
	Dir string
}

// DefaultStore usa el directorio de configuración del usuario del sistema.
func DefaultStore() (*Store, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return &Store{Dir: filepath.Join(base, appDir)}, nil
}

func (s *Store) path() string { return filepath.Join(s.Dir, fileName) }

// Load devuelve la configuración guardada, o una vacía si no hay.
func (s *Store) Load() (Config, error) {
	var c Config
	data, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(data, &c)
	return c, err
}

// Save escribe la configuración con permisos solo para el usuario.
func (s *Store) Save(c Config) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path())
}

// Delete borra el fichero de configuración.
func (s *Store) Delete() error {
	err := os.Remove(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func account(c Config) string { return c.Username + " " + c.ServerURL }

// SavePassword guarda la contraseña en el llavero del sistema.
func SavePassword(c Config, password string) error {
	return keyring.Set(keyringService, account(c), password)
}

// LoadPassword lee la contraseña del llavero. Devuelve "" si no hay.
func LoadPassword(c Config) (string, error) {
	p, err := keyring.Get(keyringService, account(c))
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return p, err
}

// DeletePassword borra la contraseña del llavero.
func DeletePassword(c Config) error {
	err := keyring.Delete(keyringService, account(c))
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// KeyringSecrets guarda en el llavero las direcciones de las suscripciones.
type KeyringSecrets struct{}

func subAccount(id string) string { return "suscripcion " + id }

// Set guarda la dirección de una suscripción.
func (KeyringSecrets) Set(id, url string) error {
	return keyring.Set(keyringService, subAccount(id), url)
}

// Get lee la dirección de una suscripción.
func (KeyringSecrets) Get(id string) (string, error) {
	return keyring.Get(keyringService, subAccount(id))
}

// Delete borra la dirección de una suscripción; no es error si no estaba.
func (KeyringSecrets) Delete(id string) error {
	err := keyring.Delete(keyringService, subAccount(id))
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
