package channel

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"bindnet/backend/internal/pairing"
)

// Canonical e o que a assinatura cobre de um envio: o corpo e um fluxo, por
// isso assina-se o nome, o tamanho e o SHA-256 do conteudo. O destino (to) so
// entra quando existe, para continuar igual ao que as versoes antigas assinam.
func Canonical(name string, size int64, digest, to string) []byte {
	text := name + "\n" + strconv.FormatInt(size, 10) + "\n" + digest
	if to != "" {
		text += "\n" + to
	}
	return []byte(text)
}

// DigestParam e onde quem envia diz o SHA-256 do conteudo. Com ele a assinatura
// confere-se antes de ler o corpo; sem ele (versoes antigas) so no fim.
const DigestParam = "sha256"

var announcedDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Announced confere a assinatura de um envio antes de o guardar. digest vem
// vazio quando quem envia nao o disse: ai so se pode conferir no fim.
func Announced(pr pairing.Pairing, r *http.Request, name string, size int64, to string, started time.Time) (digest string, err error) {
	digest = r.URL.Query().Get(DigestParam)
	if digest == "" {
		return "", nil
	}
	if !announcedDigest.MatchString(digest) {
		return "", errors.New("SHA-256 do conteúdo inválido")
	}
	return digest, pairing.SignedAt(pr, r.Method, r.URL.Path, r.Header.Get(pairing.HeaderTimestamp), r.Header.Get(pairing.HeaderSignature), Canonical(name, size, digest, to), started)
}

// PeerAuth devolve o emparelhamento ativo a que o pedido diz pertencer, ou
// responde 404/401. A assinatura confere-se depois: em Announced, antes de
// guardar o envio, ou no fim para quem nao diz o SHA-256.
func (p *Channel) PeerAuth(w http.ResponseWriter, r *http.Request) (pairing.Pairing, bool) {
	id := r.PathValue("id")
	pr, err := p.Pairing.LiveByID(r.Context(), id)
	if err != nil {
		http.Error(w, "emparelhamento desconhecido", http.StatusNotFound)
		return pr, false
	}
	if r.Header.Get(pairing.HeaderPairingID) != id {
		http.Error(w, "emparelhamento inválido", http.StatusUnauthorized)
		return pr, false
	}
	if _, live := p.Pairing.MobileLive(r.Context(), id); pr.Mobile && !live {
		http.Error(w, pairing.ErrMeshOff.Error(), http.StatusForbidden)
		return pr, false
	}
	return pr, true
}

func (p *Channel) VerifyEmpty(w http.ResponseWriter, r *http.Request, pr pairing.Pairing) bool {
	err := pairing.SignedAt(pr, r.Method, r.URL.Path, r.Header.Get(pairing.HeaderTimestamp), r.Header.Get(pairing.HeaderSignature), nil, time.Now())
	if err != nil {
		http.Error(w, "assinatura inválida", http.StatusUnauthorized)
	}
	return err == nil
}
