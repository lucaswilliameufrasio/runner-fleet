# Runner Fleet design system

Status: em uso desde 2026-11-23 · Decision: [ADR 15](ADR.md)

## 1. Purpose and audience

O Runner Fleet é o painel de um operador que instala runners Linux e escolhe, na hora do job, se ele roda na máquina cadastrada ou numa label hospedada. Quem usa está numa mesa, com frequência, no navegador, em português. O primeiro trabalho da tela é deixar claro o próximo passo: instalar o runner, conectar o GitHub ou rever a ordem. Não é um site de marketing e não mostra dados que o servidor não devolveu.

## 2. Audit summary

O que fica: um administrador, as mesmas seções, os mesmos formulários e os mesmos contratos de API. O cadastro é um comando baixado do painel. O instalador pede o código no terminal; o código não entra na linha de comando. A senha só aparece quando a ação exige. Verde, âmbar e vermelho continuam significando no ar, atenção e falha, sempre com texto.

O que sai: azul genérico `#2963ed` como cor de ação, cartões brancos iguais, raios grandes, números de 32 px e ícones unicode na navegação. Essa direção falhou porque parecia um painel administrativo qualquer e não dizia o que o produto faz. A passagem anterior de texto corrigiu o fluxo e deixou o visual intacto.

## 3. Concept and principles

Conceito: mesa de operação. Superfície de pedra clara, tinta escura para texto e ação, e a lateral da mesma tinta. O verde só entra quando algo está no ar ou deu certo.

1. A ação principal é tinta, então nunca usamos um azul de produto genérico para botão ou foco.
2. Cor de status acompanha a palavra, então nunca um ponto ou um badge é o único sinal.
3. O próximo passo aparece uma vez, então nunca repetimos o mesmo convite em cartões equivalentes.
4. O formulário mostra o que a ação precisa, então nunca deixamos JSON cru, segredo ou token de rota à vista.
5. A tela usa o que o servidor tem, então nunca inventamos máquina, job, preço ou depoimento.

## 4. Tokens

Os valores abaixo estão em `:root` de `web/src/routes/+layout.svelte`. O primeiro paint usa os mesmos fundos em `web/src/app.html`, porque o painel não renderiza no servidor.

### Color

Contraste calculado em 2026-11-23. Texto de corpo precisa de pelo menos 4.5:1. O ponto de estado é componente, não texto, e fica acima de 3:1.

| Token | Value | Role | Contrast |
| --- | --- | --- | --- |
| `--bg` | `#f3f0e8` | Fundo da página | Tinta 15.38:1 |
| `--surface` | `#fffdf8` | Cartão, campo, diálogo | Tinta 17.23:1 |
| `--surface-hover` | `#f6f1e8` | Hover de botão e fundo de código | Tinta 15.56:1 |
| `--ink` | `#1c1915` | Texto e ação primária | Sobre superfície 17.23:1; texto claro sobre tinta 17.23:1 |
| `--muted` | `#5e584e` | Texto secundário | 6.93:1 sobre superfície; 6.18:1 sobre fundo |
| `--line` | `#e4ddd0` | Borda | — |
| `--on-accent` | `#fffdf8` | Texto do botão primário | 17.23:1 sobre `--accent` |
| `--accent-hover` | `#2c2824` | Hover do botão primário | — |
| `--good` / `--good-bg` / `--good-line` | `#145c3a` / `#e7f5ee` / `#cfe6da` | No ar, sucesso | 7.88:1 sobre superfície; 7.13:1 sobre o fundo verde |
| `--bad` / `--bad-bg` / `--bad-line` | `#8f2d2d` / `#f8e8e4` / `#e7c8c4` | Sem contato, revogada, erro | 8.00:1 sobre superfície; 6.84:1 sobre o fundo vermelho |
| `--warn` / `--warn-bg` | `#7a4e12` / `#f8efd8` | Drenando, pausado, aviso | 7.06:1 sobre superfície; 6.26:1 sobre o fundo âmbar |
| `--sidebar` | `#1c1915` | Lateral e faixa de entrada | — |
| `--sidebar-ink` | `#f6f1e8` | Texto da lateral | 15.56:1 |
| `--sidebar-muted` | `#d4cdc2` | Texto secundário da lateral | 11.10:1 |
| `--sidebar-hover` | `#2a2622` | Item atual e hover | Texto claro continua sobre tinta |
| `--badge-bg` | `#f0ebe3` | Badge neutro | Tinta 14.76:1 |
| `--offline` | `#a15c32` | Ponto sem conexão | 3.41:1 sobre a lateral |
| `--live` | `#8fceb0` | Ponto ao vivo | 9.69:1 sobre a lateral |
| `--overlay` | `#1c1915b8` | Véu do diálogo | O texto fica no cartão, não no véu |

### Typography

Uma família de sistema, sem webfont. Números de medidor usam tabular-nums.

| Style | Size / line height | Weight | Use |
| --- | --- | --- | --- |
| Título da seção | 28px / 1.2, 24px abaixo de 760px | 650 | `h1` |
| Título de cartão | 18px / 1.3 | 650 | `h2` |
| Corpo | 15px / 1.5 | 400 | Texto |
| Rótulo e badge | 12–13px | 600 | Campo, coluna, estado |
| Código | 12.5px, `ui-monospace` | 400 | Comando, YAML, log |
| Medidor | 26px, compacto 18px | 650 | Contagens reais |

Linha de leitura do convite fica em cerca de 62 caracteres. Texto longo quebra; comando e log usam `overflow-wrap: anywhere`.

### Space, layout, shape, depth

Escala usada no stylesheet: 2, 6, 8, 10, 12, 14, 16, 18, 22, 24, 28, 32, 48, 64. Largura máxima do miolo: 1120px, centrado na área ao lado da lateral. Em 21:9 o miolo não estica nem fica colado na lateral; o espaço que sobra divide-se dos dois lados. Lateral: 232px. A entrada inteira tem no máximo 1280px e também fica centrada.

| Largura | Comportamento |
| --- | --- |
| > 1100px | Lateral fixa. O miolo de 1120px fica centrado. Na entrada, faixa e formulário formam um bloco de até 1280px, centrado |
| 761–1100px | Grades em duas colunas, miolo com 22px |
| ≤ 760px | Lateral vira faixa com navegação em linha; grades em uma coluna |
| Entrada ≤ 760px | Faixa escura em cima, formulário abaixo |

Raio único `--radius: 8px`. Alvo mínimo `--control: 40px`. Sombra só no diálogo (`--shadow`). Sem vidro sobre conteúdo.

### Motion

| Type | Duration | Easing | Reduced-motion behavior |
| --- | --- | --- | --- |
| Progresso de ação | `--motion: 1s` | ease-in-out | A barra fica cheia e parada |

Não há outra animação.

## 5. Iconography, imagery, and content honesty

Não há conjunto de ícones. A navegação é texto. O ponto de conexão tem a palavra ao lado. O favicon é um retângulo da tinta, sem marca de terceiro. Não há foto, ilustração ou avatar. Lista vazia diz o que falta e qual é o próximo passo. Medidor sem dado mostra zero vindo da API, não um exemplo.

## 6. Voice and microcopy

Português, direto, uma palavra para cada coisa.

| Conceito | Palavra |
| --- | --- |
| Máquina que responde | No ar |
| Máquina sem sinal | Sem contato |
| Trabalho do GitHub Actions | trabalho |
| Conjunto de máquinas | conjunto |
| Etiqueta de `runs-on` | etiqueta |
| Parar de receber trabalho | Drenar |
| Conjunto desligado | Pausado |
| Destino do trabalho | Ordem |
| Plano de fora | Plano hospedado |
| Instalação | Instalar runner |

Vazio: o que não existe e o que fazer. Erro: a frase de `explain()`, específica. Sucesso: o que foi salvo. Carregando: a barra de 2px e o botão "Aguarde…". Proibido: urgência falsa, culpa, slogan e "reautenticar" permanente no cabeçalho.

## 7. Components

Botão: altura 40px, raio 8px. Primário é tinta com texto claro. Secundário é superfície com borda. Perigo é texto vermelho e borda vermelha, nunca só cor. Texto sublinhado é ação terciária. Hover clareia a superfície ou escurece a tinta. Foco visível é contorno de 2px da tinta. Desabilitado fica com opacidade 0.45. O estado pressionado não tem animação própria.

Campo: rótulo acima, altura 40px, borda `--line`. Checkbox de lista fica dentro de `fieldset` com `legend`.

Badge: texto do estado mais fundo verde, âmbar, vermelho ou neutro.

Cartão: superfície, borda, raio 8px. O convite da visão geral usa borda de tinta para ser o único bloco de próximo passo.

Diálogo: `role="dialog"`, `aria-modal`, título, foco no container, Fechar e Escape. Confirmação e senha ficam por cima. Não há trava de foco cíclica além do foco inicial.

Navegação: um link por página, `aria-current="page"` na atual. Os endereços são `/`, `/repositorios`, `/migracao`, `/maquinas`, `/conjuntos`, `/execucoes`, `/alertas`, `/auditoria` e `/configuracoes`. Alertas abertos mostram a contagem. O ponto ao vivo repete "Atualização ao vivo" ou "Reconectando".

Tabela: cabeçalho em texto secundário, rolagem horizontal no container quando a tela é estreita.

Vazio e erro: parágrafo ou faixa, com `role="alert"` no erro e `role="status"` no sucesso.

## 8. Screen patterns

Entrada: faixa escura com o que o produto faz e cartão com criar administrador, entrar ou recuperar. O código de uso único só aparece no setup e na recuperação. O autenticador fica atrás de "Tenho autenticador".

App: lateral, título, uma frase da seção, ação primária só onde ela é o trabalho da tela (instalar na visão geral e em máquinas, criar conjunto em conjuntos).

Visão geral: um convite, quatro contagens, saúde da frota e consumo. Consumo em moeda só aparece quando há minutos.

Repositórios: instalações, inventário, grupo, runners e tabela.

Migração: ordem editável, linha `runs-on`, cola do YAML, troca permanente fechada em `details`, revisão por trabalho.

Máquinas: explicação do instalador, SSH como ação terciária, cartão por máquina com verificar, drenar, atualizar e revogar.

Conjuntos: cartão com etiquetas, vagas e execução; limites e Spot dentro de `details`; instâncias abaixo.

Execuções e alertas: tabela ou cartão com o estado em palavra. Auditoria: um cartão por evento, com quem fez, de onde e como, em português. A cor da faixa e do badge é o resultado (concluído, atenção ou falha). Evento antigo sem origem diz "Origem não registrada"; nada é inventado. Nomes de produto e de campo ficam como estão: runner, GitHub, Gitea, Docker, SSH, YAML, PEM, SHA256, `runs-on`, Spot, AMI, IAM, EC2.

Configurações: App, conta e exportação visíveis. Retenção e cópia de segurança ficam fechadas até serem o assunto.

## 9. Engagement patterns and ethics

Não há loop de retenção. O painel abre, mostra o estado real e espera uma ação. Alertas existem para falha operacional e só disparam se o operador configurou o webhook. Proibido: feed infinito, escassez, contagem regressiva de marketing, confirmshaming, opt-out escondido e notificação que a pessoa não pediu.

## 10. Platform adaptations

Web desktop e navegador estreito (320–390 e 760). Não há app nativo, tema escuro separado nem terminal. A lateral vira faixa horizontal. Alvos continuam em 40px. `color-scheme: light`. O `theme-color` é `#1c1915`. O corpo já nasce com o fundo e a tinta, para o JS do SvelteKit não abrir uma tela branca.

## 11. Directives

D1. MUST usar os tokens de `:root` para cor, raio, altura de controle e duração.
D2. MUST NOT introduzir azul de ação, webfont, ícone unicode de navegação ou raio diferente.
D3. MUST manter texto junto de qualquer cor de estado.
D4. MUST NOT inventar linha de dado para preencher uma tela vazia.
D5. MUST mostrar um único próximo passo na visão geral.
D6. MUST NOT colocar o código de cadastro dentro do comando, nem o token da ordem na interface.
D7. MUST pedir senha só na ação que o servidor marca como elevada.
D8. MUST NOT recolocar "Reautenticar" no cabeçalho.
D9. MUST ter foco visível, nome acessível e alvo de pelo menos 40px.
D10. MUST parar a animação quando o sistema pede menos movimento.
D11. MUST NOT exigir o repositório na máquina para instalar o runner.
D12. MUST manter serviço persistente como padrão de pool novo e o reconhecimento de workload confiável.

## 12. Anti-patterns

| Observado | Por que fica de fora | No lugar |
| --- | --- | --- |
| Azul `#2963ed` em botão, foco e cartão | Identidade genérica, sem relação com o trabalho | Tinta `--ink` |
| Ícones unicode na lateral | Decoração que não diz a seção | Nome da seção |
| Cartões brancos com o mesmo peso | Nada indica o próximo passo | Um convite com borda de tinta |
| Número de 32px em tudo | Parece métrica de marketing | 26px só no medidor real |
| Botão permanente de reautenticar | Nenhum painel operacional faz isso | Diálogo de senha na ação |
| Comando que assume o checkout | A máquina de job não é a máquina de desenvolvimento | Instalador baixado do painel |
| JSON cru do pool | Obriga a pessoa a saber o contrato | Campos nomeados; extras em `details` |

## 13. Pre-delivery checklist

- [x] Cores, raio, altura e duração vêm de tokens
- [x] Contraste medido para os pares de texto
- [x] Vazio, erro, confirmação, senha e diálogo desenhados
- [x] Foco visível, `aria-current`, rótulos e diálogos com título
- [x] `prefers-reduced-motion` cobre a única animação
- [x] Sem dado inventado
- [x] Visto em 1440, 390 e 320 no Chromium, com o roteiro `tests/ui.mjs`. A entrada foi revista de novo depois que o botão Entrar encostava em "Tenho autenticador".

## 14. Research sources

| Source | What it informed | Consulted on |
| --- | --- | --- |
| WCAG 2.2, critérios 1.4.3, 1.4.11, 2.5.8 e 2.3.3 | Contraste, componente não textual, alvo e movimento | 2026-11-23 |
| Heurísticas de Nielsen (visibilidade de estado, consistência, prevenção de erro, estética) | Convite único, confirmação, senha na ação | 2026-11-23 |
| O próprio painel antes desta troca, em `web/src/routes/+page.svelte` | Auditoria do azul, dos ícones e dos cartões iguais | 2026-11-23 |
| `docs/ADR.md` itens 9, 13 e 14 | O que a interface não pode mudar no roteamento, no runner e na migração | 2026-11-23 |

Não foi consultada a interface ao vivo de outro produto. O pedido anterior foi não recomendar concorrente, e copiar a identidade de outro painel é exatamente o que esta definição evita. Não houve entrevista com outros operadores nem ferramenta paga de paleta.

## 15. Change log

| Date | Change | Decision |
| --- | --- | --- |
| 2026-11-23 | Primeira definição e aplicação em todas as telas do painel | ADR 15 |
| 2026-11-23 | Auditoria passa a nomear quem, onde e como, com a cor do resultado | ADR 15 |
| 2026-11-23 | Miolo de 1120px e entrada de 1280px ficam centrados em telas largas, inclusive 21:9 | ADR 15 |
