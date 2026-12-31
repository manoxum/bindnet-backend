# bindnet-backend

API do painel do [Bindnet](https://github.com/manoxum/bindnet): autenticação, regras de negócio e dados. É um
programa Go com um único binário. Nunca toca no host nem no Docker: tudo o que é
privilegiado é pedido ao `worker` por um socket Unix.

## Os dois maiores desafios

Vêm antes de qualquer função nova e nunca se dão por concluídos
([regra completa](https://github.com/manoxum/bindnet/blob/main/AGENTS.md)):

1. **Latência e qualidade**: não leva imagem nem som, mas decide quando um canal abre e por onde: um acordo lento ou uma sondagem a mais atrasa o início de tudo.
2. **Segurança**: é ele que decide quem entra, em que sessão e por que meio. Autorize cada rota no servidor, nunca só no painel.

## O que faz

- **Painel**: login de um administrador, configuração, trilha de auditoria, avisos.
- **Hotspot**: dispositivos, perfis, créditos, vouchers, cotas, filtros, isolamento e portal cativo.
- **DNS**: configuração, registos locais, vizinhos, filtro global e registo de consultas.
- **Certificados**: CA local, emissão e revogação, e a API de integração para outras aplicações.
- **Borda**: sites do nginx, aplicações integradas, inspetor de pedidos.
- **Malha**: emparelhamento entre Bindnets e com celulares, túneis, exposição de serviços,
  ficheiros, SSH, controle remoto e ecrã externo (só os acordos; quem captura é o agente).
- **Outros**: VPN, túneis Pangolin, monitor, cópias de segurança e entrega do app Android.

## Estrutura

```
cmd/backend/      arranque e ligação das partes; sem regras de negócio
internal/         um pacote por domínio, com subdomínios
  platform/       configuração do ambiente, ligação ao PostgreSQL, IP do pedido
  workerapi/      cliente do socket do worker
  auth/ audit/    sessão do administrador, segundo passo e trilha de auditoria
  hotspot/ dns/ dnsfilter/ dnslog/ cert/ nginxsites/ httplog/ ...
  pairing/ meshtunnel/ meshmode/ exposure/ remotecontrol/ files/ ...
  agentlink/      conversa com o agente do computador
  meshdirect/     serviços de outro computador pela internet direta
  vpn/ snx/ pangolin/ apps/ integrationsites/ monitor/ notify/ backup/ ...
mobileapp/        APK do app Android e a sua versão, incluídos na imagem
```

Muitos domínios têm uma fachada na pasta de cima (rotas e ligação) e a implementação nos
subpacotes. A descrição de cada um está no comentário `// Package ...`.

## Painel de testes

Ferramenta interna, desligada por omissão (`BINDNET_TESTBOARD=on` liga-a). O catálogo do que há
para experimentar está em `internal/testboard/catalog/`, um ficheiro JSON por área (o nome
ordena-as), e segue dentro do binário. Os resultados registados no painel e os anexos ficam em
`DATA_DIR/testboard/`, fora do catálogo e das cópias de segurança.

**Ao implementar, corrigir ou pedir alguma coisa, atualize o catálogo no mesmo commit:**

- um ponto é `{"id", "title", "status", "howTo"}`, um por linha; `id` nunca muda nem se repete
  (os resultados registados apontam para ele), mesmo que o título mude;
- `status`: `todo` (por fazer), `doing` (em curso), `done` (implementado) ou `installed` (instalado);
- `howTo`: uma frase a dizer como experimentar;
- `seed` (opcional): o que o utilizador disse fora do painel, como
  `[{"result": "works|partial|broken", "at": "2026-01-31T12:00:00Z", "description": "…"}]`;
- o repositório é público: sem nomes de máquinas, endereços, dados pessoais nem pontos fracos por corrigir.

`go test ./internal/testboard` recusa um catálogo com identificadores repetidos ou estados errados.

## Compilar e validar

Go 1.25 ou posterior.

```sh
go mod download
go build ./... && go vet ./...
go test ./...
docker build -t bindnet-backend .     # imagem; descarrega a lista OUI do IEEE
```

Os testes que precisam de PostgreSQL são saltados sem estas variáveis, que têm de apontar
para **bases descartáveis** com as migrações aplicadas: `BINDNET_TEST_DATABASE_URL`,
`BINDNET_TEST_DATABASE_URL_A` e `_B`, `BINDNET_SITES_TEST_DATABASE_URL` e
`BINDNET_BACKUP_TEST_DATABASE_URL`. Esta última faz `TRUNCATE` de dezenas de tabelas:
nunca a aponte para uma base com dados.

`backend second-step status|reset` mostra ou desliga o segundo passo da entrada no painel, para
quem perdeu todos os meios. Só precisa das variáveis `POSTGRES_*`.

Não corra o binário só para experimentar: com um `worker` ao alcance, ele arranca os
ciclos de fundo e pode ligar o hotspot de uma máquina real.

## Configuração

O que o operador ajusta vive no PostgreSQL e edita-se no painel. O ambiente leva só
infraestrutura e segredos de arranque:

| Variáveis | Para quê |
| --- | --- |
| `BACKEND_PORT` | porta da API (8090) |
| `BINDNET_TESTBOARD` | `on` liga o painel de testes (`off` por omissão) |
| `ADMIN_USERNAME`, `ADMIN_PASSWORD` | opcionais: administrador sem o assistente do primeiro arranque (`internal/firstrun`) |
| `BASE_DOMAIN` | domínio base quando o administrador vem do ambiente (`local.com`) |
| `SETUP_PORT`, `SETUP_LISTEN` | porta (`8532`) e endereço do assistente; a porta só se publica em `127.0.0.1` |
| `POSTGRES_HOST`, `_PORT`, `_USER`, `_PASSWORD`, `_DB` | base de dados |
| `WORKER_SOCKET` | socket do `worker` |
| `NGINX_CONFIG_PATH`, `BLOB_DIR`, `CLOVER_DIR`, `HOST_FILES_DIR` | pastas montadas |
| `BINDNET_EMBEDDED_STORE` | base embutida (`DATA_DIR/bindnet.db`): `off` (padrão), `on` ou `return` (devolve os dados ao PostgreSQL) |
| `BINDNET_BLOCKLIST_DIR` | pasta das listas de bloqueio em ficheiro partilhada com o `dns-provider`, para a base embutida ligada; sem ela as listas ficam na base |
| `BINDNET_HOST_FILES_DIR` | nome dessa pasta no host, só para mostrar |
| `BINDNET_VERSION`, `BINDNET_MIN_COMPATIBLE`, `DISCOVER_PORT` | identidade na malha |
| `VPN_EGRESS_IP`, `_ORIGIN`, `_TOKEN`, `VPN_SNX_IP`, `_ORIGIN` | serviços de VPN |
| `PORTAL_HOST_REDIRECT_ENABLED`, `HOTSPOT_CREDIT_TRACE_RETENTION_DAYS`, `BINDNET_OUI_DB_PATH`, `JANTIT_ACCOUNT_DAYS` | opções |

## Relação com os outros serviços

- **[frontend](https://github.com/manoxum/bindnet-frontend)** e o programa **[desktop](https://github.com/manoxum/bindnet-desktop)** usam esta API.
- **[android](https://github.com/manoxum/bindnet-android)** fala com as rotas assinadas do emparelhamento.
- **[migration](https://github.com/manoxum/bindnet-migration)** cria e altera as tabelas; o backend só arranca depois dela.
- **worker** faz o que exige privilégios; **dns-provider** lê a mesma base de dados.
- **nginx** serve os sites que o backend escreve no volume de configuração.
- **vpn-egress** e **vpn-snx** são chamados por HTTP com um token.

A CloverDB (auditoria e detalhe do consumo) é embutida: não há outro servidor.

## Documentação

[Painel](https://github.com/manoxum/bindnet/blob/main/docs/SoT/admin-panel.md) · [Dados](https://github.com/manoxum/bindnet/blob/main/docs/SoT/data.md) · [Segurança](https://github.com/manoxum/bindnet/blob/main/docs/SoT/security.md) ·
[Certificados](https://github.com/manoxum/bindnet/blob/main/docs/SoT/certificates.md) · [Emparelhamento](https://github.com/manoxum/bindnet/blob/main/docs/SoT/pairing.md) ·
[Compatibilidade](https://github.com/manoxum/bindnet/blob/main/docs/SoT/compatibility.md) · [índice completo](https://github.com/manoxum/bindnet/blob/main/docs/SoT/README.md)

Para contribuir, leia [AGENTS.md](AGENTS.md).
