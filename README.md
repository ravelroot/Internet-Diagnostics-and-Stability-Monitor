<p align="center">
  <img src="docs/images/logo.png" width="200" alt="Sismo">
</p>

<h1 align="center">Sismo<br><sub><sup><sup><sub>Copyright (©) 2026 ravelroot</sub></sup></sup></sub></h1>

<p align="center">
  Diagnóstico de internet para Windows que funciona como um sismógrafo: fica ligado, registra cada tremor da conexão e mostra de onde veio.<br>
  Mede velocidade, ping, oscilação e perda de pacotes, vê quanto cada programa usa e corrige o que dá para corrigir com um clique, sem terminal.
</p>

<p align="center">
  Go · WebView2 · SQLite · Event Tracing for Windows · ICMP · PowerShell · HTML · CSS · JavaScript · GitHub Actions
</p>

---

> **Baixar e usar:** pegue o [Sismo-1.0.0.exe](https://github.com/ravelroot/Internet-Diagnostics-and-Stability-Monitor/raw/main/Sismo-1.0.0.exe) (Windows 10 e 11 de 64 bits), abra e aceite o pedido de permissão. Não há instalador. Se o Windows mostrar "O Windows protegeu o computador", clique em **Mais informações** e em **Executar assim mesmo**: o executável não tem assinatura digital paga.

> **Manual completo:** [`Manual-Sismo.pdf`](Manual-Sismo.pdf) explica a instalação, cada tela, como o diagnóstico encontra as causas, o que cada correção muda no Windows, relatórios, arquitetura, segurança e solução de problemas (cópia em [`docs/`](docs/Manual-Sismo.pdf)).

> **Banco de dados:** [`Banco-de-Dados-Sismo.pdf`](Banco-de-Dados-Sismo.pdf) traz o diagrama de relacionamentos, todas as tabelas com campos, tipos e chaves, as regras de cada uma e como evoluir o banco.

<p align="center">
  <img src="docs/images/inicio.png" alt="Tela inicial: o traço do último diagnóstico na tampa escura e as duas medições ao lado">
</p>

<p align="center"><sub>As telas deste README usam dados de demonstração.</sub></p>

## O que o Sismo faz

- **Teste rápido:** download, upload, ping, jitter e perda de pacotes em meio minuto, com o servidor mais próximo, a operadora e o ping com a conexão em uso (bufferbloat). Várias conexões ou uma só.
- **Diagnóstico completo:** uma hora por padrão, ou de 15 minutos a 3 horas. A cada segundo testa o roteador, a operadora e a internet, e registra cada instabilidade com horário, duração e intensidade.
- **Origem da falha:** diz se o problema está dentro de casa, na operadora, depois dela, no DNS ou numa conexão cheia.
- **Consumo por programa:** todos os programas e serviços do Windows que usam a rede, quanto cada um baixou e enviou e se causou, pode ter causado ou não teve relação com as instabilidades.
- **Resultado simples:** o que aconteceu, para que a internet serve hoje (navegação, 4K, chamadas, jogos e envios) e o que fazer, em português claro.
- **Resultado técnico:** gráficos de latência, uso e perda, percentis por destino, MOS, DNS, retransmissões TCP e RTT com cada programa ativo e ocioso.
- **Correções com um clique:** nove correções que rodam em segundo plano, sem janela de terminal. O Sismo mede antes e depois para mostrar se adiantou, e três delas podem ser desfeitas.
- **Relatórios:** PDF, página HTML e planilha CSV, com o nome do Wi-Fi e os endereços da rede ocultos por padrão, e um texto pronto para enviar à operadora.
- **Histórico:** tudo fica guardado só no computador, em SQLite. Se o computador desligar no meio, a medição é recuperada.

## Interface

Padrão visual "caixa única", o mesmo do [Bento](https://github.com/ravelroot/Data-Driven-Admin-Panel) e do [Turno](https://github.com/ravelroot/Distributed-Task-Processing-Engine), com um elemento próprio:

- **O traço:** a tampa preta mostra a conexão como o papel de um sismógrafo. Cada linha é um trecho de tempo. Linha reta é conexão estável, tremor é instabilidade e bloco cheio é queda.
- **A mesa e a caixa:** fundo claro sem bordas e blocos que dividem paredes finas dentro de uma única caixa.
- **Cor só onde informa:** verde, âmbar e vermelho aparecem apenas nos estados. O resto é preto, branco e cinza.
- **Tipografia:** [Bricolage Grotesque](https://fonts.google.com/specimen/Bricolage+Grotesque) nos títulos e números e [Instrument Sans](https://fonts.google.com/specimen/Instrument+Sans) nos textos, embutidas no executável.
- Tema claro, escuro ou igual ao do Windows.

| Cor | Uso |
|---|---|
| `#F5F4F4` | Mesa: fundo, menu e cabeçalho |
| `#FFFFFF` | Caixa: blocos, tabelas e formulários |
| `#E8E7E6` | Paredes e divisórias |
| `#4D4B4B` | Textos de apoio |
| `#000000` | Texto, tampa, marca e botões principais |
| `#F0A08E` | Tremores e quedas na tampa |

| Estado | Cor |
|---|---|
| Bom | `#3E6B2A` |
| Atenção | `#7A5A12` |
| Ruim | `#9B2F1E` |

| Tela | |
|---|---|
| <img src="docs/images/diagnostico-ao-vivo.png" alt="Diagnóstico em andamento, com o traço sendo desenhado"> | <img src="docs/images/teste-rapido.png" alt="Resultado do teste rápido"> |
| <img src="docs/images/resultado-simples.png" alt="Resultado no modo simples"> | <img src="docs/images/resultado-tecnico.png" alt="Resultado no modo técnico, com gráficos"> |
| <img src="docs/images/programas.png" alt="Programas usando a internet agora"> | <img src="docs/images/solucoes.png" alt="Correções disponíveis"> |
| <img src="docs/images/historico.png" alt="Histórico de diagnósticos e testes"> | <img src="docs/images/inicio-escuro.png" alt="Tela inicial no tema escuro"> |

## Como o Sismo encontra a causa

```mermaid
flowchart LR
    F[Instabilidade<br/>detectada] --> R{O roteador<br/>também falhou?}
    R -- sim --> C[Dentro da<br/>sua casa]
    R -- não --> U{Conexão 65%<br/>cheia ou mais?}
    U -- sim --> P[Conexão cheia<br/>+ programa que mais usava]
    U -- não --> O{A operadora<br/>também falhou?}
    O -- sim --> I[Operadora]
    O -- não --> D[Depois da<br/>operadora]
```

| Instabilidade | Regra |
|---|---|
| Internet caiu | Nenhum destino responde por 3 s ou mais |
| Resposta lenta | Mediana de 5 s acima de 1,8 vez o normal e do normal + 35 ms |
| Perda de pacotes | 4% ou mais numa janela de 30 s |
| Oscilação | Variação média acima de 15 ms e de 4 vezes o normal por 10 s |
| Rede de casa instável | Roteador acima de 25 ms e de 5 vezes o normal por 5 s |
| Falha ao encontrar sites | Duas consultas DNS seguidas sem resposta, com a internet funcionando |

O "normal" é a mediana do próprio diagnóstico, então a régua se ajusta a fibra, rádio ou satélite. Os segundos em que o Sismo testa a velocidade ficam fora da conta. A relação com os programas indica coincidência forte no tempo, não prova de causa: outros aparelhos da casa também enchem a conexão, e o computador não consegue vê-los.

## Correções

| Correção | Efeito na hora | Desfaz |
|---|---|---|
| Limpar endereços guardados | nenhum | não precisa |
| Usar um DNS mais confiável | nenhum | sim |
| Pedir um novo endereço ao roteador | cai por segundos | não precisa |
| Reiniciar a placa de rede | cai por segundos | não precisa |
| Manter o Wi-Fi em potência máxima | mais consumo de bateria | sim |
| Limitar atualizações em segundo plano | atualizações mais lentas | sim |
| Restaurar o ajuste automático de velocidade | nenhum | não |
| Redefinir a rede do Windows | exige reiniciar | não |
| Fechar um programa | fecha a janela, como o X | não precisa |

O manual mostra o comando exato que cada uma executa.

## Como compilar

Pré-requisito: **[Go](https://go.dev/dl/) 1.26** ou mais recente. No Windows, na raiz do projeto:

```powershell
.\scripts\compilar.ps1
```

O script roda os testes e gera `dist\Sismo-1.0.0.exe` com o código SHA-256.

Para ver a interface no navegador com uma rede simulada, em qualquer sistema:

```bash
go run ./cmd/preview
```

## Banco de dados

SQLite num arquivo local (`%LOCALAPPDATA%\Sismo\sismo.db`), com migrações versionadas, tabelas `STRICT` e gravação em lotes de 5 segundos. Uma hora de diagnóstico ocupa cerca de 530 KB.

```mermaid
erDiagram
    SESSIONS ||--o{ TARGETS : mede
    TARGETS ||--o{ PING_SAMPLES : registra
    SESSIONS ||--o{ LINK_SAMPLES : registra
    SESSIONS ||--o{ DNS_SAMPLES : registra
    SESSIONS ||--o{ TRAFFIC_SAMPLES : registra
    APPS ||--o{ TRAFFIC_SAMPLES : usa
    SESSIONS ||--o{ INCIDENTS : encontra
    APPS |o--o{ INCIDENTS : causa
    SESSIONS |o--o{ SPEED_TESTS : inclui
    SESSIONS |o--o{ REMEDY_RUNS : sugere
```

| Tabela | O que guarda |
|---|---|
| `sessions` | Cada diagnóstico, com situação, placa de rede e nota |
| `targets` · `ping_samples` | Destinos e o tempo de resposta a cada segundo |
| `link_samples` · `dns_samples` | Uso da conexão, sinal do Wi-Fi e consultas DNS |
| `apps` · `traffic_samples` | Programas e o tráfego de cada um a cada 5 segundos |
| `incidents` | Instabilidades com tipo, origem, intensidade e programa |
| `speed_tests` | Testes de velocidade |
| `remedy_runs` | Correções aplicadas, com o antes, o depois e o estado para desfazer |
| `settings` | Ajustes |

O diagrama completo está em [`Banco-de-Dados-Sismo.pdf`](Banco-de-Dados-Sismo.pdf).

## Estrutura

```
cmd/
  sismo/                 ponto de entrada do aplicativo, ícone e manifesto
  preview/               interface no navegador com rede simulada
internal/
  analysis/              detecção, origem, programas, nota e recomendações
  app/                   casos de uso e mensagens da interface
  monitor/               medição contínua e gravação em lotes
  probe/                 ICMP, rota e DNS
  traffic/               consumo por programa (ETW)
  netinfo/               placa de rede e Wi-Fi
  speedtest/             provedores e cálculo da velocidade
  remedy/                catálogo de correções
  report/                PDF, HTML e CSV
  store/                 SQLite e migrações
  shell/ · platform/     janela e recursos do Windows
  simulate/              rede simulada para testes e prévia
  model/                 tipos compartilhados
ui/                      HTML, CSS, JavaScript e fontes embutidos
packaging/               ícone, manifesto e dados de versão
scripts/                 compilação e geração dos PDFs
docs/                    imagens, PDFs e a fonte deles
```

## Testes

```bash
go test ./...
```

A suíte simula uma hora de conexão com seis falhas e exige que cada uma seja encontrada com o tipo, a origem e o programa certos, e que uma hora calma não acuse nada. Também roda um diagnóstico acelerado de ponta a ponta, compara o banco com a memória, testa a velocidade contra um servidor local e tenta injetar comandos nas correções e código nos relatórios.

Os testes que precisam de um Windows de verdade (ping, leitura por programa, PowerShell e abertura da janela) rodam num terminal de administrador:

```powershell
$env:SISMO_TESTE_REAL = "1"; go test ./...
```

A integração contínua ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)) roda tudo no Linux com detector de corrida, repete no Windows com os testes reais e procura vulnerabilidades conhecidas com o `govulncheck`.

## Segurança e privacidade

- **Sem comando livre:** as correções são roteiros fixos. Os parâmetros são números ou nomes conferidos caractere a caractere.
- **Sem porta aberta:** a interface é entregue da memória direto ao WebView2. A janela só aceita a origem interna, com política de conteúdo que bloqueia qualquer recurso externo e todas as permissões negadas.
- **Texto é texto:** nomes de programas, redes e operadoras nunca viram HTML nem fórmula de planilha.
- **Fica no computador:** sem conta, telemetria ou envio de relatórios. O endereço público não é gravado, e o caminho dos programas não mostra o nome da sua conta.
- **O que sai:** pings para `1.1.1.1` e `8.8.8.8`, consultas DNS e o teste de velocidade na Cloudflare ou na LibreSpeed. O nome da operadora vem de uma consulta DNS ao serviço da Team Cymru com o seu endereço público.
- **Permissão de administrador:** o Windows a exige para informar o consumo por programa. Sem ela, o Sismo abre em modo limitado.
- Encontrou uma vulnerabilidade? Veja o [SECURITY.md](SECURITY.md).

### Componentes de terceiros

| Componente | Uso no projeto | Licença |
|---|---|---|
| [go-webview2](https://github.com/wailsapp/go-webview2) | Janela com WebView2 | MIT |
| [go-sqlite3](https://github.com/ncruces/go-sqlite3) | SQLite sem CGO | MIT |
| [fpdf](https://github.com/go-pdf/fpdf) | Relatório em PDF | MIT |
| [x/sys](https://pkg.go.dev/golang.org/x/sys) | API do Windows | BSD-3-Clause |
| [Bricolage Grotesque](ui/fonts/OFL-BricolageGrotesque.txt), [Instrument Sans](ui/fonts/OFL-InstrumentSans.txt) e [IBM Plex Mono](docs/fonte/OFL-IBMPlexMono.txt) | Fontes | SIL Open Font License 1.1 |
| [Cloudflare](https://speed.cloudflare.com) e [LibreSpeed](https://librespeed.org) | Servidores do teste de velocidade | serviços externos, sem vínculo com o projeto |

## Licença

[MIT](LICENSE). Use, copie, altere e distribua à vontade, mantendo o aviso de copyright e o texto da licença.
