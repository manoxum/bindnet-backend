// Package copies le as copias de seguranca deste Bindnet guardadas na aplicacao
// integrada (KaxaFirme), pelo dominio local dela e com a chave que ela entregou
// no emparelhamento. So le: nao apaga nem altera nada na aplicacao.
package copies

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"

	"bindnet/backend/internal/backup"
	"bindnet/backend/internal/backup/targets"
)

// path e a parte fixa do contrato com a aplicacao.
const path = "/api/integrations/bindnet/backups"

var (
	// KeyFormat e o formato da chave entregue pela aplicacao.
	KeyFormat = regexp.MustCompile(`^kxfb_[A-Za-z0-9_-]{43}$`)
	copyID    = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

	errUnavailable = errors.New("Não foi possível falar com o KaxaFirme. Confirme que está a correr.")
	errKey         = errors.New("O KaxaFirme não aceitou a chave deste Bindnet. Volte a integrá-lo em Integrações.")
)

// Client fala com a aplicacao. Source devolve o dominio e a chave guardados
// (vazios = nao ha nenhuma aplicacao a guardar copias).
type Client struct {
	HTTP   *http.Client
	Source func(ctx context.Context) (domain, key string, err error)
}

func (c *Client) get(ctx context.Context, suffix string) (*http.Response, error) {
	domain, key, err := c.Source(ctx)
	if err != nil {
		return nil, err
	}
	if domain == "" || key == "" {
		return nil, nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+domain+path+suffix, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+key)
	response, err := c.HTTP.Do(request)
	if err != nil {
		return nil, errUnavailable
	}
	if response.StatusCode == http.StatusOK {
		return response, nil
	}
	response.Body.Close()
	switch response.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errKey
	case http.StatusNotFound:
		return nil, errors.New("O KaxaFirme já não tem esta cópia.")
	}
	return nil, fmt.Errorf("O KaxaFirme respondeu %d.", response.StatusCode)
}

// List devolve as copias guardadas, da mais recente para a mais antiga.
func (c *Client) List(ctx context.Context) ([]backup.RemoteCopy, error) {
	list := []backup.RemoteCopy{}
	response, err := c.get(ctx, "")
	if err != nil || response == nil {
		return list, err
	}
	defer response.Body.Close()
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&list); err != nil {
		return nil, errors.New("O KaxaFirme devolveu uma lista de cópias inválida.")
	}
	return list, nil
}

// Read descarrega uma copia e confere a soma anunciada. A cifra autenticada do
// ficheiro volta a ser verificada ao abrir com a frase-passe.
func (c *Client) Read(ctx context.Context, id string) ([]byte, error) {
	if !copyID.MatchString(id) {
		return nil, errors.New("Cópia inválida.")
	}
	response, err := c.get(ctx, "/"+id+"/download")
	if err != nil {
		return nil, err
	}
	if response == nil {
		return nil, errors.New("Nenhuma aplicação guarda as cópias deste Bindnet.")
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, targets.MaxBytes+1))
	if err != nil {
		return nil, errUnavailable
	}
	if len(data) > targets.MaxBytes {
		return nil, errors.New("A cópia é maior do que o limite de restauro.")
	}
	sum := sha256.Sum256(data)
	if response.Header.Get("X-Backup-Sha256") != hex.EncodeToString(sum[:]) {
		return nil, errors.New("A cópia chegou alterada ou incompleta. Nada foi restaurado.")
	}
	return data, nil
}
