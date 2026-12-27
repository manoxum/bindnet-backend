// Package hostkeys confere a chave de anfitriao em cada salto do SSH da malha:
// a do gateway do outro no e a do sshd deste computador. A primeira fica
// guardada; uma diferente e recusada ate o dono a esquecer de proposito.
package hostkeys

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"

	"golang.org/x/crypto/ssh"
)

// Lados de uma chave guardada.
const (
	SidePeer = "peer" // o gateway SSH do outro no
	SideHost = "host" // o sshd deste computador, por destino
)

// Place diz de que anfitriao e a chave.
type Place struct {
	PairingID string
	Side      string
	Target    string
}

// Load devolve a chave guardada, ou nil se ainda nao ha nenhuma.
func Load(ctx context.Context, db *sql.DB, at Place) (ssh.PublicKey, error) {
	var stored string
	err := db.QueryRowContext(ctx, `SELECT host_key FROM mesh_ssh_host_keys WHERE pairing_id = $1::uuid AND side = $2 AND target = $3`, at.PairingID, at.Side, at.Target).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decode(stored)
}

// pin guarda a primeira chave e devolve a que ficou: com duas ligacoes ao mesmo
// tempo, vale a que chegou primeiro.
func pin(ctx context.Context, db *sql.DB, at Place, key ssh.PublicKey) (ssh.PublicKey, error) {
	if _, err := db.ExecContext(ctx, `INSERT INTO mesh_ssh_host_keys (pairing_id, side, target, host_key) VALUES ($1::uuid, $2, $3, $4)
		ON CONFLICT (pairing_id, side, target) DO NOTHING`, at.PairingID, at.Side, at.Target, encode(key)); err != nil {
		return nil, err
	}
	kept, err := Load(ctx, db, at)
	if err == nil && kept == nil {
		err = errors.New("a chave do anfitrião não ficou guardada")
	}
	return kept, err
}

// Forget esquece a chave guardada: a proxima ligacao volta a ser a primeira.
func Forget(ctx context.Context, db *sql.DB, at Place) error {
	_, err := db.ExecContext(ctx, `DELETE FROM mesh_ssh_host_keys WHERE pairing_id = $1::uuid AND side = $2 AND target = $3`, at.PairingID, at.Side, at.Target)
	return err
}

func encode(key ssh.PublicKey) string { return base64.StdEncoding.EncodeToString(key.Marshal()) }

func decode(value string) (ssh.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, errors.New("chave de anfitrião ilegível")
	}
	key, err := ssh.ParsePublicKey(raw)
	if err != nil {
		return nil, errors.New("chave de anfitrião ilegível")
	}
	return key, nil
}
