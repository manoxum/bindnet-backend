package hostkeys

import (
	"bytes"
	"context"
	"database/sql"
	"net"

	"golang.org/x/crypto/ssh"
)

// Changed: o anfitriao apresentou uma chave diferente da guardada.
type Changed struct{ Known, Seen string }

func (e *Changed) Error() string {
	return "a chave do anfitrião mudou (era " + e.Known + ", agora é " + e.Seen + ")"
}

// Unknown: primeira ligacao a um no antigo, que nao assina a chave dele. So a
// pessoa pode dizer se a impressao digital e a certa.
type Unknown struct{ Seen string }

func (e *Unknown) Error() string { return "chave do anfitrião por confirmar: " + e.Seen }

// Peer confere o gateway do outro no. announced e a chave que ele assinou com a
// chave do emparelhamento (nil num no antigo); trusted e a impressao digital que
// a pessoa confirmou. A biblioteca chama isto antes de enviar a senha.
func Peer(ctx context.Context, db *sql.DB, pairingID string, announced ssh.PublicKey, trusted string) ssh.HostKeyCallback {
	at := Place{PairingID: pairingID, Side: SidePeer}
	return func(_ string, _ net.Addr, seen ssh.PublicKey) error {
		known, err := Load(ctx, db, at)
		if err != nil {
			return err
		}
		if known == nil {
			if announced == nil && trusted != ssh.FingerprintSHA256(seen) {
				return &Unknown{Seen: ssh.FingerprintSHA256(seen)}
			}
			if announced != nil && !same(announced, seen) {
				return &Changed{Known: ssh.FingerprintSHA256(announced), Seen: ssh.FingerprintSHA256(seen)}
			}
			if known, err = pin(ctx, db, at, seen); err != nil {
				return err
			}
		}
		return match(known, seen)
	}
}

// Host confere o sshd deste computador: a primeira chave de cada destino fica.
func Host(ctx context.Context, db *sql.DB, pairingID, target string) ssh.HostKeyCallback {
	at := Place{PairingID: pairingID, Side: SideHost, Target: target}
	return func(_ string, _ net.Addr, seen ssh.PublicKey) error {
		known, err := pin(ctx, db, at, seen)
		if err != nil {
			return err
		}
		return match(known, seen)
	}
}

// Algorithms pede ao anfitriao a chave do tipo ja guardado: um sshd tem varias,
// e a negociacao podia escolher outra e parecer uma mudanca.
func Algorithms(ctx context.Context, db *sql.DB, at Place) []string {
	known, err := Load(ctx, db, at)
	if err != nil || known == nil {
		return nil
	}
	if known.Type() == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	}
	return []string{known.Type()}
}

func match(known, seen ssh.PublicKey) error {
	if same(known, seen) {
		return nil
	}
	return &Changed{Known: ssh.FingerprintSHA256(known), Seen: ssh.FingerprintSHA256(seen)}
}

func same(a, b ssh.PublicKey) bool { return bytes.Equal(a.Marshal(), b.Marshal()) }
