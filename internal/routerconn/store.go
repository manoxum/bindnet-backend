package routerconn

import (
	"context"
	"database/sql"
	"errors"
)

// Credentials é o que é preciso para abrir uma sessão Telnet com o router.
// Password vem decifrada só em memória, nunca escrita de volta nem logada.
type Credentials struct {
	Host     string
	Port     int
	Username string
	Password string
}

// Store lê e grava router_credentials, cifrando/decifrando a senha com Key.
type Store struct {
	DB  *sql.DB
	Key Keyfile
}

// Get devolve as credenciais guardadas, ou ok=false se o router ainda não foi configurado.
func (s Store) Get(ctx context.Context) (creds Credentials, ok bool, err error) {
	var host, username, sealed string
	var port int
	row := s.DB.QueryRowContext(ctx,
		`SELECT host, port, username, password_sealed FROM router_credentials WHERE id = 'default'`)
	if err := row.Scan(&host, &port, &username, &sealed); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Credentials{}, false, nil
		}
		return Credentials{}, false, err
	}
	if host == "" || sealed == "" {
		return Credentials{}, false, nil
	}
	password, err := s.Key.Unseal(sealed)
	if err != nil {
		return Credentials{}, false, err
	}
	return Credentials{Host: host, Port: port, Username: username, Password: password}, true, nil
}

// Save grava o router: a senha é cifrada antes de ir para a base, nunca em claro.
func (s Store) Save(ctx context.Context, creds Credentials) error {
	if err := validateHost(creds.Host); err != nil {
		return err
	}
	if creds.Port <= 0 || creds.Port > 65535 {
		return errors.New("porta do router inválida")
	}
	sealed, err := s.Key.Seal(creds.Password)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO router_credentials (id, host, port, username, password_sealed, updated_at)
		VALUES ('default', $1, $2, $3, $4, CURRENT_TIMESTAMP)
		ON CONFLICT (id) DO UPDATE
		SET host = EXCLUDED.host, port = EXCLUDED.port, username = EXCLUDED.username,
		    password_sealed = EXCLUDED.password_sealed, updated_at = CURRENT_TIMESTAMP
	`, creds.Host, creds.Port, creds.Username, sealed)
	return err
}
