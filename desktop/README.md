# Bloodcat — Windows
Port nativo em Blood do Tailcat 0.8.0 (referência b9491c13c63925af4119aca70bd21b1691ff3d5b).

Abra Bloodcat-GUI.exe. Nenhuma conexão inicia automaticamente.
- Compartilhar: Receber arquivos, Compartilhar pasta ou Compartilhar porta; confira os argumentos, então Executar. Copie o endereço gerado apenas para o dispositivo autorizado.
- Conectar: cole o código recebido em Endereço remoto, escolha uma operação, preencha os argumentos e execute.
- Para arquivos use Copiar arquivos (CP) ou Listar arquivos (LS). O campo Arquivo de saída exige um arquivo novo e não sobrescreve.
- SSH, Forward, Browse, SOCKS, Desempenho e Web têm atalhos; Avançado aceita a CLI original, um argumento por linha. A opção SSH requer autenticação apropriada.
- Parar encerra a operação. Fechar envio sinaliza EOF. Fechar a janela encerra os processos filhos.
- CLI: bloodcat.exe --help. Bibliotecas DLL e web-dist devem ficar junto do executável.
- Não há instalação de VPN, serviço persistente, alteração de firewall nem inicialização automática feita pelo pacote.
- Preserve a privacidade dos endereços de pareamento e das chaves.

Validação de desenvolvimento: referência congelada, testes Blood, regressões diferenciais e interoperabilidade de rede local isolada. Apple: equivalências estruturais e API nativa; hardware/SDK macOS/iOS não disponível nesta estação. A conexão externa entre dois dispositivos reais precisa ser exercitada pelo usuário; os testes não a iniciaram.
## YOLO In (experimental)

- No computador anfitrião, selecione YOLO In - Gerar e autorize a sessão. Compartilhe o código somente com a pessoa autorizada.
- No segundo computador, cole o convite e selecione YOLO In - Entrar. O terminal remoto utiliza os privilégios atuais do anfitrião; não eleva automaticamente.
- O convite vale 15 minutos para novas conexões; a conexão já autenticada não tem prazo fixo. Parar ou fechar a janela encerra o acesso.
- Recursos originais continuam nos botões normais. Não há abertura automática de todas as portas, acesso silencioso ou seletor de agente. Na prévia 0.0.4, Gerar + Tela ativa opcionalmente a sessão visual BloodDesk com autorização explícita. A captura e o controle visual reais ainda precisam ser validados.
- A conexão entre dois computadores Windows reais ainda precisa ser testada.
