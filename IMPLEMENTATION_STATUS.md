# Estado de implementação

Pacote: Runner Fleet 0.1.0. Código implementado e binários Linux x64/ARM64 gerados.

## Evidência local

- Testes Go cobrem autenticação/setup/CSRF/recuperação; TOTP e criptografia; CA/CSR; mTLS em servidor TLS de teste; revogação e enrollment single-use; webhooks; scheduler/reservas concorrentes; agente idempotente e recuperação; backups; SSH com root, `sudo -n` ou `su -`; validação Spot, adapter EC2 fake, bootstrap IMDSv2 e vínculo do enrollment ao instance ID; falha de Docker sem liberar capacidade; pool de serviço sem imagem e sem Docker; agente que pede o helper, não chama Docker e não grava o token de registro; redução de runners ociosos até o alvo do pool.
- `go test ./...`, `go test -race ./...`, `go vet ./...`: executados; resultado final registrado em `docs/VALIDATION.txt`.
- A ordem de destino na hora do job tem teste de máquina online, máquina drenando, sinal velho, interrupção, plano hospedado, várias labels na ordem, máquina pausada, label desligada, token ausente da auditoria e preview do job `fleet` sem chamada ao GitHub. Pausa e drenagem da máquina não criam comando de drain. A remoção confirmada de um runner ocioso cria. O manifesto da GitHub App foi exercitado contra um servidor falso e o JSON de configurações não devolve a chave. A inscrição Gitea cifra o token e não o devolve na resposta, no estado nem na auditoria. Isso não é canário em GitHub ou Gitea reais.
- `npm run check`: zero erros/avisos; build SvelteKit estático concluído.
- Cross-compile de servidor e agente Linux amd64/arm64; manifestos SHA256 assinados Ed25519 e verificados.
- Smoke HTTP com o binário real passou: assets da SPA/CSP, setup, login, CSRF, reautenticação, cadastro, exportação e logout.
- Teste de ciclo de vida do agente usa fake Docker controlado para verificar idempotência/segredos/quotas. Isso não é execução Docker real.

O [plano de desenvolvimento](docs/PLANO-DESENVOLVIMENTO.md) descreve a direção para máquinas próprias, roteamento e isolamento doméstico; os critérios ali continuam pendentes.

## Fases

| Fase | Código entregue | Validação externa necessária |
|---|---|---|
| 0 — riscos | Fixtures, testes e ADRs de integração, capacidade, canal e lifecycle | Job GitHub real x64/ARM64, Docker/cgroups na distro, comparação prática com Scale Sets |
| 1 — descoberta | App, paginação, análise YAML, reutilizáveis, tentativas, histórico/runners/grupos, painel | Contas reais e permissões/plano GitHub |
| 2 — máquinas | Enrollment/SSH, CA/mTLS, doctor, systemd, rotação, revogação, release assinada, pacotes apt/rpm/zypper e `su -` sem gravar senha | SSH privado real, rootless Docker, helper de serviço e proxy/certificados públicos |
| 3 — execução | Pools/reservas/horários, runner efêmero, runner persistente no host, sidecar Docker opt-in, reconciliação, drain e redução ao alvo | Workloads/canários e falhas reais na infraestrutura, inclusive registro GitHub do serviço |
| 4 — migração | Patch validado/preview/SHA/PR, métricas e estimativa | PR e canário em repo autorizado |
| 5 — operação | Backups/retention/restore, alertas, auditoria/export, updates e deploy | S3/R2/Discord real, update de máquina e restore do recovery kit |
| 6 — AWS Spot | Configuração Spot por pool; adapter EC2; launches persistidos/idempotentes; enrollment vinculado; scale-out/idle scale-in; fallback On-Demand explícito; detecção IMDSv2 e drain | IAM/AMI/subnets reais, Spot capacity/fallback, canário de interrupção e comportamento de cobrança |

## Limitações explícitas

1. Ambiente de desenvolvimento não tem daemon Docker, máquinas ARM64 ou credenciais GitHub/S3/SSH/Discord. Não registramos runners, enviamos PRs ou conectamos serviços de produção. Guia `docs/CANARY.md` cobre a homologação.
2. Teste E2E de navegador foi escrito, mas Chromium não pôde iniciar aqui: criação do socket Unix de ProcessSingleton é bloqueada pelo ambiente. Não declarar revisão visual/E2E de navegador aprovada. Build e checagem estática passaram; CSP tem teste HTTP específico.
3. Disk budget é reserva e monitoramento de espaço, não quota rígida por job. No serviço persistente, CPU e memória são limites de systemd, não fronteira de VM. Cache local compartilhado não é implementado; actions/cache pode continuar no workflow.
4. Docker sidecar foi implementado com volumes exclusivos e rede compartilhada, mas sua compatibilidade real não foi exercitada. Exige máquina dedicada e código confiável; VM/microVM para código hostil fica no roadmap.
5. Indisponibilidade total do control plane impede retirada imediata de runners registrados. Eles podem aceitar jobs existentes enquanto o GitHub ainda os considera elegíveis. Reservas permanecem e provisionamento novo é suspenso.
6. Retry de scan é idempotente, com checkpoint por página de repositórios. Mudanças na ordem/lista de repos durante interrupção podem exigir um novo scan completo; snapshots antigos preservam data/ref de observação. Expressões complexas/matrizes include/exclude ficam explícitas como não resolvidas ou exigem revisão manual.
7. Estimativa de custo usa tarifa Linux informada pelo admin e duração/arredondamento observado. Não é fatura; não soma storage, artifacts, cache, hardware, energia ou tarifa de outros sistemas. Concorrência é a observada na janela coberta.
8. Segurança de logs é best-effort; logs de Actions podem conter dados colocados pelo próprio workflow. Repositórios públicos/forks não são ativados automaticamente.
9. Single-admin e SQLite single-server na V1. Multiusuário/RBAC, HA, API/MCP, novos sistemas operacionais e isolamento por VM ficam no roadmap aprovado.
10. A ordem do painel escolhe as labels na hora do job por `GET /api/route/{token}` e um job `fleet` no workflow. O GitHub ainda atribui o job entre os runners que batem com essas labels; a ordem não fixa uma máquina quando várias compartilham as mesmas labels. Sem a alteração revisada do workflow, `ubuntu-latest` não é interceptado. As máquinas vêm primeiro e uma ou mais labels hospedadas vêm depois. A primeira label ligada entra quando nenhuma máquina da ordem está online. Desligar uma label não pede outro pull request e não consulta crédito ou API do plano. Isso não substitui o canário.
11. Spot foi testado localmente apenas contra EC2 fake. Não foi feita chamada AWS; credenciais/permissões, custo, disponibilidade, scripts de bootstrap e interrupção real ainda exigem o canário autorizado em `docs/CANARY.md`.
12. O preparo apt/rpm/zypper e o runner de serviço foram cobertos por teste de script e de unidade. Não houve instalação numa VPS real nem registro de runner no GitHub ou no Gitea. O registro no GitHub continua o caminho principal. O mesmo painel pede a inscrição de um `gitea-runner` oficial, com URL construída em `dl.gitea.com` e token cifrado; um agente antigo responde que o comando não é suportado até ser atualizado. Pausar e drenar a máquina não apagam o registro; remover registro, sem job em andamento, reutiliza o drain que apaga. A conexão inicial da GitHub App é o manifesto, e colar uma App existente permanece sem devolver o PEM. AC-11 a AC-14 seguem sem canário. Não houve canário de navegador.

A implementação entregue não deve ser descrita como homologada em produção. Complete o canário na infraestrutura alvo antes de usar para builds sensíveis.
