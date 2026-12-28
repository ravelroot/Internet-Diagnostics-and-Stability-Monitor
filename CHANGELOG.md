# Changelog

Todas as mudanças relevantes deste projeto são registradas aqui. O formato segue o [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/) e o projeto usa [versionamento semântico](https://semver.org/lang/pt-BR/).

## [1.0.1] - 2026-12-27

### Corrigido
- A janela abria toda preta em alguns computadores: a interface carregava, mas o WebView2 era criado com a janela ainda oculta e não voltava a desenhar. Agora a janela aparece antes de o componente ser criado, e a exibição é confirmada quando a página termina de carregar.
- Se o WebView2 não iniciar, o Sismo avisa e fecha em vez de continuar aberto sem interface.
- Fechar a janela durante a abertura espera o componente terminar de iniciar, sem erro.
- O teste da interface aceita o namespace XML do metadado de proveniência do logo, que não gera acesso à internet.

## [1.0.0] - 2026-12-27

### Adicionado
- **Teste rápido** de download, upload, ping, jitter, perda de pacotes e ping com a conexão em uso, com várias conexões ou uma só, pela Cloudflare e, se ela falhar, pela LibreSpeed.
- **Diagnóstico completo** de 15 minutos a 3 horas, com 1 hora por padrão, medindo a cada segundo o roteador, a operadora e a internet.
- Detecção de quedas, perda de pacotes, resposta lenta, oscilação, falha de DNS e instabilidade na rede de casa, com a **origem** de cada uma.
- **Consumo por programa** e por serviço do Windows, com a avaliação de quem causou instabilidade.
- Resultado em modo **simples** e **técnico**, com o traço de sismógrafo.
- **Nove correções** aplicadas sem abrir terminal, com medição antes e depois. Três podem ser desfeitas.
- Relatórios em **PDF, HTML e CSV**, com dados pessoais ocultos por padrão, e texto pronto para a operadora.
- Histórico local em SQLite, com retenção configurável e recuperação de medições interrompidas.
- Temas claro e escuro e modo limitado para contas sem permissão de administrador.
- Manual técnico e documento do banco de dados em PDF.
