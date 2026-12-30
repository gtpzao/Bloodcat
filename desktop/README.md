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