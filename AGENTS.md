# Instruções para agentes — bindnet-backend

API do painel do Bindnet, em Go. Guarda a CA local e os segredos do painel, e as suas rotas
podem tirar uma máquina real da rede.

Este ficheiro chega para trabalhar aqui sem mais nada aberto. Leia também o
[README.md](README.md) (o que é, estrutura e comandos). O comportamento do produto está
nos documentos SoT do [repositório principal](https://github.com/manoxum/bindnet); se mudar comportamento, o
documento correspondente tem de mudar também.

## Os dois maiores desafios

Vêm antes de qualquer função nova e nunca se dão por concluídos
([regra completa](https://github.com/manoxum/bindnet/blob/main/AGENTS.md)):

1. **Latência e qualidade**: não leva imagem nem som, mas decide quando um canal abre e por onde: um acordo lento ou uma sondagem a mais atrasa o início de tudo.
2. **Segurança**: é ele que decide quem entra, em que sessão e por que meio. Autorize cada rota no servidor, nunca só no painel.

Quem mexer no caminho da imagem, do som ou do controle mede **antes e depois**; se piorar, não se entrega.

## Nunca sem confirmação do utilizador

- **Chamar rotas que mexem na rede**: `POST /api/hotspot/start` e `/stop`, aplicar DNS,
  VPN ou firewall, ou as equivalentes do `worker`. Desligam e religam a placa Wi-Fi.
- **Correr o backend ligado a um `worker` ou a uma base reais**: o arranque lança ciclos de
  fundo e pode iniciar o hotspot.
- **Apagar ou recriar dados**: o PostgreSQL guarda a chave privada da CA (tabela `ca`). Sem
  ela, todos os certificados já confiados nos dispositivos deixam de valer. Os volumes
  `admin_data`, `clover_data`, `blob_data`, `nginx_config` e `cert_proxy_data` também não se
  apagam, mesmo os que parecem antigos.
- **Correr testes de base de dados** fora de bases descartáveis (ver README).

## Fronteiras que não se atravessam

- O backend **nunca** monta `docker.sock`, usa `network_mode: host` nem executa comandos do
  sistema para mexer no host. O que é privilegiado pede-se ao `worker`, por uma rota
  específica e validada; nunca proponha uma rota de execução arbitrária.
- Só o serviço `migration` cria ou altera tabelas do PostgreSQL. Uma coluna nova é uma
  migração em `bindnet-migration`, enviada antes ou junto. As da base embutida (áreas de
  `internal/platform/embedded`) são ficheiros novos em `store/schema/`, nunca alterados
  depois de instalados; enquanto houver volta atrás, a coluna existe nos dois lados.
- Rotas do painel passam por `auth.RequireSession`. Uma rota pública é exceção: tem de ter
  outra proteção (assinatura do emparelhamento, token aleatório) e um comentário a dizer qual.
- Segredos guardados (tokens, senhas, frases-passe, chaves) **nunca** voltam pela API nem
  aparecem em logs ou erros. A API diz só que existem; um campo vazio mantém o valor.
- Nomes de ficheiros, domínios, IPs e caminhos vindos de fora validam-se antes de tocar no
  disco, na base ou no nginx. Nunca aceite configuração nginx crua numa API de integração.
- Escrever no nginx implica validar pelo `worker` antes de ativar: um site partido não pode
  derrubar os outros.
- O dispositivo do portal é o do IP de origem do pedido, nunca um MAC ou IP enviado por ele.

## Dados e configuração

- O que o operador ajusta é uma chave em `hotspot_config`, `dns_config` ou `panel_config`,
  não uma variável de ambiente. Uma variável só se justifica para infraestrutura: valor
  padrão por `config.Getenv`, README atualizado e
  `.env.example` no repositório principal.
- «Guardar» e «aplicar» são ações separadas: guardar nunca reinicia nada sozinho.
- Uma tabela nova de configuração entra na lista das cópias de segurança
  (`internal/backup`); telemetria e histórico ficam de fora.
- Falhar a gravar auditoria ou a enviar um aviso nunca impede a ação principal.
- Acesso ao PostgreSQL por `database/sql` com `pgx`, com parâmetros; nunca SQL montado com
  texto recebido.

## Convenções

- **Identificadores em inglês** (ficheiros, funções, variáveis, campos JSON, colunas SQL);
  **texto para pessoas em português** (comentários, logs, erros, interface, documentação).
- Logs no padrão `[backend] mensagem`.
- **Em Go uma pasta é um pacote.** As dependências entre pacotes vão num só sentido, sem
  ciclos; o pacote de cima pode ser a fachada. `cmd/backend` só liga as partes.
- **Dependências externas são exceção.** As que existem servem protocolos sem alternativa
  razoável na biblioteca padrão; não são precedente. A sessão usa HMAC-SHA256 da biblioteca
  padrão: não introduza bcrypt nem JWT de terceiros.
- **Máximo de 150 linhas por ficheiro de implementação**, testes incluídos. Se passar, divida
  por responsabilidade; não comprima linhas nem corte comentários úteis.
- **Código por domínios, máximo de 10 ficheiros por pasta** (subpastas não contam). Ao
  chegar a 10, crie subdomínios com nome de negócio, em quantos níveis forem precisos;
  nada de `utils`, `misc` ou `part2`. Ficheiros que a ferramenta obriga a ter na raiz,
  código gerado e de terceiros ficam de fora.
- **Uma responsabilidade por ficheiro e função.** Antes de escrever algo novo, procure o
  que já existe e reutilize-o.
- Sem abstrações, opções ou configuração especulativas: isto é uma instalação única, não
  um produto multi-inquilino.
- Documentação: `README.md`, `AGENTS.md` e `CLAUDE.md` na raiz; o resto em `docs/`.

Para ver o que passa dos limites (nenhuma alteração pode acrescentar itens à lista):

```sh
S='\.(go|sh)$'
git ls-files -co --exclude-standard | grep -E "$S" | xargs wc -l | awk '$1 > 150 && $2 != "total"'
git ls-files -co --exclude-standard | grep -E "$S" | sed 's|/[^/]*$||' | sort | uniq -c | awk '$1 > 10'
```

## Compatibilidade entre Bindnets — obrigatório em toda alteração

Dois Bindnets de versões diferentes têm de continuar a trabalhar juntos. `MIN_COMPATIBLE` é
a versão mais antiga com que este código ainda interopera; é manual e só quem altera o
código o mantém certo. Vive no repositório principal (`x-bindnet-compat`, em
`docker-compose.services.yml`). Antes de dar **qualquer** tarefa por concluída:

1. **Veja o que muda entre dois nós.** Conta aqui: `/api/mesh/pairing/*` (corpos, campos,
   assinatura, estados), `/discover/*`, ficheiros entre pares, CA remota, controle remoto e
   ecrã externo, os sites do nginx que servem `/_bindnet/*` e o canal direto, as rotas usadas
   pelo app Android e o sentido de `version`/`minCompatible`.
2. **Decida até onde recua**, nos dois sentidos (novo com antigo e antigo com novo). Campo
   opcional novo ou rota antiga mantida não quebram; campo obrigatório novo, rota retirada
   ou significado diferente quebram. Prefira mudanças aditivas. O que se
   assina só pode ganhar um campo se, sem ele, a assinatura continuar igual.
3. **Com quebra**, suba `MIN_COMPATIBLE` para a primeira versão que já tem a mudança; sem
   quebra, deixe-o. Nunca acima da versão em uso. Versões têm 4 segmentos (`v1.0.1.0`).
4. **Registe sempre**, mesmo «sem impacto no protocolo entre nós»: no Histórico de
   `docs/SoT/compatibility.md` e numa linha `Compatibilidade:` do `CHANGELOG.md`, ambos no
   repositório principal. Se só tiver este repositório aberto, entregue o texto pronto na
   resposta e diga que falta registá-lo lá.
5. **Diga o resultado na resposta final**: `MIN_COMPATIBLE` mantido em `vX`, ou alterado de
   `vX` para `vY`, e porquê.

Regra completa: [compatibility.md](https://github.com/manoxum/bindnet/blob/main/docs/SoT/compatibility.md).

## Validar

```sh
go build ./... && go vet ./... && go test ./...
```

Depois de mexer em dependências, `go mod tidy`. Se mudou uma rota usada pelo painel, pelo
programa de computador ou pelo app, confirme também quem a chama. `mobileapp/` é gerado pelo
`release.sh` do repositório `bindnet-android`: não o edite à mão.

## Commits

- Só quando o utilizador pedir. Autor e committer são **exclusivamente** os do git já
  configurado: não mude `user.name`/`user.email` nem use `--author`.
- Sem `Co-Authored-By`, «Generated with» nem qualquer menção a ferramentas de IA em
  commits, pull requests, código ou documentação, mesmo que a ferramenta o sugira.
- Título curto e corpo explicativo. Se for preciso reescrever o que já foi enviado, peça
  confirmação e use `--force-with-lease`, nunca `--force`.
- **Este repositório é público.** Nunca commite `.env*`, senhas, tokens, chaves, dados
  pessoais, nomes de máquina, caminhos pessoais nem IPs de uma rede real, incluindo em
  testes e exemplos.

## Dentro do repositório principal

Este repositório é o submódulo `services/bindnet-backend` de [bindnet](https://github.com/manoxum/bindnet). Quando se trabalha lá:

- o `AGENTS.md` da raiz também se aplica, e em caso de dúvida vale a regra mais cautelosa;
- uma alteração aqui pede **dois commits**: primeiro neste submódulo (num ramo, não em
  `HEAD` solto) e depois, no principal, o do novo ponteiro. Envie o submódulo antes do
  principal, para o ponteiro nunca indicar um commit que ninguém consegue obter;
- mudanças que tocam em vários serviços são um commit em cada submódulo e um só no principal;
- `docker compose up`, `down` e `restart` mexem na rede de uma máquina real, com pessoas
  ligadas: **nunca sem confirmação do utilizador**.
