package auth

import (
	"bindnet/backend/internal/platform/config"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"bindnet/backend/internal/auth/device"
	"bindnet/backend/internal/auth/limits"
	"bindnet/backend/internal/auth/secondstep"
)

var adminPath = config.DataDir() + "/admin.json"

type Administrator struct {
	Username  string `json:"username"`
	SaltHex   string `json:"saltHex"`
	HashHex   string `json:"hashHex"`
	SecretHex string `json:"secretHex"`
	// Ended: sessoes de que a pessoa saiu e ate quando o token valeria.
	Ended map[string]int64 `json:"ended,omitempty"`

	mu    sync.Mutex
	path  string
	onEnd []func(ref string)
	step  *secondstep.Service
	known *device.Known
	// confirms trava a senha errada em Confirm quando nao ha segundo passo.
	confirms limits.Window
}

func LoadOrCreate() (*Administrator, error) {
	return loadOrCreateAdminAt(adminPath)
}

func loadOrCreateAdminAt(path string) (*Administrator, error) {
	admin, err := loadOrCreate(path)
	if admin != nil {
		admin.path = path
	}
	return admin, err
}

// loadOrCreate cria o administrador inicial ou atualiza o hash
// persistido quando ADMIN_USERNAME/ADMIN_PASSWORD mudam no .env.
func loadOrCreate(path string) (*Administrator, error) {
	admin, exists, err := loadAdmin(path)
	if err != nil {
		return nil, err
	}

	username, password, configured, err := readAdminCredentials()
	if err != nil {
		return nil, err
	}
	if !configured {
		if exists {
			return admin, nil
		}
		return nil, errors.New("ADMIN_USERNAME e ADMIN_PASSWORD sao obrigatorios no primeiro boot do backend")
	}
	if exists && admin.Username == username && admin.validPassword(password) {
		return admin, nil
	}

	admin, err = newAdministrator(username, password)
	if err != nil {
		return nil, err
	}
	if err := saveAdmin(path, admin); err != nil {
		return nil, err
	}
	if exists {
		log.Println("[backend] credenciais de administrador atualizadas a partir do .env")
	} else {
		log.Println("[backend] credenciais de administrador criadas a partir do .env")
	}
	return admin, nil
}

func loadAdmin(path string) (*Administrator, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var admin Administrator
	if err := json.Unmarshal(data, &admin); err != nil {
		return nil, false, err
	}
	return &admin, true, nil
}

func readAdminCredentials() (string, string, bool, error) {
	username := strings.TrimSpace(os.Getenv("ADMIN_USERNAME"))
	password := os.Getenv("ADMIN_PASSWORD")
	if username == "" && password == "" {
		return "", "", false, nil
	}
	if username == "" || password == "" {
		return "", "", false, errors.New("ADMIN_USERNAME e ADMIN_PASSWORD devem ser definidos juntos")
	}
	return username, password, true, nil
}

func newAdministrator(username, password string) (*Administrator, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	return &Administrator{
		Username:  username,
		SaltHex:   hex.EncodeToString(salt),
		HashHex:   hex.EncodeToString(derivePassword(password, salt)),
		SecretHex: hex.EncodeToString(secret),
	}, nil
}

func saveAdmin(path string, admin *Administrator) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(admin, "", "  ")
	if err != nil {
		return err
	}
	// Troca de uma vez: um corte a meio nao pode deixar o painel sem dono.
	if err := os.WriteFile(path+".new", data, 0600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}
