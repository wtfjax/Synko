# Synko 0.7.0 para iPhone

**Versão experimental para iOS 17.4 ou posterior.** O iPhone pode conversar diretamente com Android, Windows, Linux, Mac e outro iPhone pela rede local. Depois de assinado e instalado, o Synko troca dados sem internet. A instalação e a renovação da assinatura podem exigir internet.

O arquivo `Synko-0.7.0-iPhone-sem-assinatura.ipa` contém o aplicativo arm64 compilado no Windows. **O app precisa de perfil válido e assinatura, inclusive do framework de ditado incluído.** O aplicativo e a compilação pelo Xcode ainda precisam de teste em equipamento Apple.

## Avisos no iPhone

Permita **Rede Local** e **Notificações** ao abrir o Synko. Em **Ajustes → Notificações → Testar notificação**, confira se o iPhone exibe um aviso local. Se você negou a permissão, use **Abrir ajustes do iPhone** nessa tela. O teste funciona mesmo sem outro aparelho.

O iPhone mostra o nome do aparelho que enviou o item, com **Nova mensagem** ou **Arquivo recebido**. Ative **Mostrar prévias** para incluir o texto ou o nome do arquivo. A notificação é local e não usa servidor de push. A conexão é pausada quando o Synko sai do primeiro plano. Mantenha o app visível e o iPhone desbloqueado para receber. O aviso não mantém o aplicativo ativo em segundo plano.

## Instalar pelo Windows

1. Use o IPA **0.7.0** desta entrega. Uma opção de terceiros é o [Sideloadly](https://sideloadly.io/). Confira os requisitos para Windows no site e avalie se confia no programa antes de inserir sua Conta Apple. Para usar as ferramentas da Apple, veja a alternativa no Mac.
2. Conecte o iPhone desbloqueado por USB e confirme a confiança apenas se reconhecer o PC. No programa, selecione o iPhone, escolha o IPA e siga a assinatura e a instalação. Digite credenciais apenas na ferramenta escolhida, nunca em uma conversa.
3. Siga as confirmações exibidas pelo iOS. Se ele pedir o [Modo de Desenvolvedor](https://developer.apple.com/documentation/xcode/enabling-developer-mode-on-a-device), a opção fica em **Ajustes → Privacidade e Segurança** e pode exigir uma reinicialização.
4. Se já estiver usando uma versão anterior, mantenha a mesma conta, equipe e identificador do app. Guarde uma cópia externa dos documentos importantes. A [equipe pessoal gratuita](https://developer.apple.com/help/account/basics/about-your-developer-account/) usa perfis de curta duração que exigem renovação. Após a instalação, retire o cabo.

## Instalar pelo Mac com Xcode

1. Extraia o projeto inteiro. Na raiz do código, com Python 3.10 ou posterior, execute `python3 tools/speech.py ios` para baixar o modelo de ditado e o framework do Whisper, com conferência dos arquivos. Abra `Synko/ios/Synko.xcodeproj` com o SDK do iOS instalado. Mantenha as pastas vizinhas, pois o aplicativo usa a interface e os ícones compartilhados.
2. Selecione o projeto e o alvo **Synko**. Em **Signing & Capabilities**, selecione sua equipe em **Team** e mantenha a assinatura automática. Caso `br.com.synko.iphone` já esteja reservado, defina um identificador único. Preserve esse identificador e a equipe nas atualizações.
3. Selecione o iPhone e pressione **⌘R**. Consulte as [orientações da Apple sobre execução no dispositivo](https://developer.apple.com/documentation/xcode/running-your-app-on-simulated-or-physical-devices). Um simulador também permite conferir a interface. Valide a câmera, o ditado, os documentos e a rede em um iPhone físico.

## Testar com um Android, computador ou outro iPhone

1. Coloque os aparelhos na mesma rede. Abra o Synko 0.7.0 nos dois. Se um deles já tiver uma conversa com outro aparelho, termine as transferências e escolha **Adicionar aparelho**. O vínculo anterior fica salvo.
2. No aparelho que vai esperar a conexão, toque em **Ver meu IP**. No iPhone que inicia, escolha **Conectar por IP** e digite o IPv4 exibido pelo outro. Apenas um aparelho precisa iniciar. O iPhone também pode receber a conexão se você inverter os papéis.
3. Se o iOS pedir acesso à [Rede Local](https://developer.apple.com/documentation/technotes/tn3179-understanding-local-network-privacy), permita e tente novamente caso a primeira tentativa seja interrompida. Compare o nome e os oito dígitos nas duas telas. Toque em **Código igual** em ambas somente se os números coincidirem e você reconhecer o aparelho.
4. Envie uma mensagem nos dois sentidos. Toque no nome do aparelho na conversa e escolha **Enviar arquivo de teste**. No outro aparelho, confira o conteúdo e responda com um anexo pelo **+**. A confirmação do conteúdo aparece nos detalhes do arquivo.
5. Para voltar a um contato conhecido, abra a conversa salva nas duas telas. O lado que iniciou o vínculo tenta reconectar. Se o IP mudou, informe o novo endereço nesse mesmo lado. O app mantém um par ativo por vez.

**Com Windows** • Use o Synko Universal 0.7.0. Feche as versões antigas antes de abrir. Ele tenta importar os vínculos e históricos anteriores no primeiro uso. Os novos recebidos ficam em `Downloads/Synko`. Os do antigo perfil separado permanecem em `Downloads/Synko-iPhone`.

**Sem roteador** • Um Android compatível pode criar a rede em **Usar Wi-Fi Direct → Criar rede direta**. No iPhone, abra **Ajustes → Wi-Fi** e conecte à rede indicada pelo Android. Isso depende de o [grupo permitir clientes Wi-Fi comuns](https://developer.android.com/reference/kotlin/android/net/wifi/p2p/WifiP2pGroup). Volte ao Synko e informe o IP do Android. O iPhone não cria o grupo Wi-Fi Direct. Um ponto de acesso que permita comunicação entre os aparelhos também serve.

## Mensagens, mídia e arquivos

- O **+** abre os anexos. Para operar sem internet, escolha fotos, vídeos ou arquivos já baixados. As pastas são preparadas em ZIP. Itens ocultos com nome iniciado por ponto e links simbólicos ficam de fora.
- A câmera permite conferir a foto JPEG. Use o menu de anexos para enviar um áudio já salvo. Se o destino não reproduzir um formato dentro da conversa, abra o arquivo em um aplicativo compatível.
- Toque no microfone, fale em português e toque no quadrado. Você pode ditar por até um minuto de cada vez. A transcrição é local e entra como texto editável. O Synko descarta a fala sem salvar um arquivo. Só envie depois de revisar. O X cancela a captura e o círculo em movimento cancela a transcrição. O iOS controla a permissão e o indicador do microfone.
- Toque nas duas folhas abaixo de cada mensagem para copiar o texto ou o nome do anexo. Os endereços sublinhados são abertos pelo sistema ao tocar.
- No iPhone, veja **Arquivos → Explorar → No Meu iPhone → Synko**. As capturas feitas no app também ficam ali após o envio confirmado. Documentos de mesmo nome recebem nomes distintos.
- Mantenha o Synko aberto e o iPhone desbloqueado. Em **Transferências**, pause, retome ou cancele. Se o aparelho bloquear, o app for para segundo plano ou a rede cair, a conexão pode ser encerrada. Reconecte e reenvie os itens interrompidos.
- Cada conversa retém 150 itens recentes. A seleção admite até 40 arquivos. O protocolo aceita até 32 GiB por arquivo e até 2 MiB para capturas feitas no app. Deixe espaço para o preparo. Cópias temporárias de envios podem expirar. Preserve os originais.
- O histórico e os vínculos usam uma chave protegida pelo iOS. Os recebidos ficam disponíveis no app Arquivos. Os documentos do Synko ficam fora do backup automático. Copie arquivos importantes para fora da pasta do aplicativo antes de remover o Synko. **Limpar conversa** mantém os recebidos.

## Diagnóstico

Se faltar um endereço, verifique a conexão Wi-Fi, volte ao Synko e confira **Ajustes → Permissões do Synko**. Verifique se a rede é privada, se o endereço IPv4 pertence à mesma sub-rede e se o roteador permite comunicação entre clientes. O Synko usa TCP 47682. A busca por UDP não está disponível no iPhone. Não encaminhe portas para a internet.

## O que foi verificado

Os testes de software cobriram a comunicação do núcleo iPhone nos dois papéis com os outros quatro sistemas e com outra instância do mesmo núcleo. Usam o protocolo real, sem iPhone físico. Foram conferidos códigos, mensagens, bytes recebidos, históricos, ZIP, reconexão e os controles da interface com dados de teste. A inspeção do IPA incluiu as referências a bibliotecas, a estrutura do executável, os ícones, a interface e as declarações de privacidade.

**Ainda falta validar no aparelho** a assinatura, a instalação, a abertura, as caixas de permissão, a retomada, o teclado, a câmera, o ditado, os seletores e as transferências pelo Wi-Fi. A entrega é local, fora da App Store e do TestFlight.

## Desenvolvimento

O alvo em `App/` usa UIKit, WebKit, Fotos, Quick Look, áudio, as Chaves e o monitor de rede. O núcleo em `Core/` implementa o protocolo Synko 1, TLS, confirmação por código, histórico e transferência. A interface de `../src` é carregada do próprio pacote.

O ZIP inclui a página e as bibliotecas arm64 para iPhone e simulador em `Generated/`. No Xcode, `build-core.sh` usa Node.js 18+ e Go 1.25+ quando disponíveis. Para componentes sem essas ferramentas, verifica a integridade dos arquivos pré-compilados e os reutiliza se o código corresponder. O simulador Intel ou uma compilação para várias arquiteturas exige Go. Um checkout sem `Generated/` precisa de Node.js e Go. O núcleo do iOS não baixa módulos.

No Mac com Xcode, execute na raiz para gerar um IPA local sem assinatura em `ios/DerivedData/`.

```bash
python3 tools/speech.py ios
bash ios/package.sh
```

Para validar a interface e o núcleo, use a raiz da pasta extraída.

```bash
node tools/build.mjs --universal
node tools/build.mjs --iphone
node ios/tests/interface.mjs
(cd ios/Core && go vet ./link && go test -count=1 ./link)
```

Para conferir o IPA desta entrega e as bibliotecas, use Python 3.10 ou posterior. Ajuste o caminho de acordo com a localização do arquivo.

```bash
python3 ios/tests/verify.py ../Synko-0.7.0-iPhone-sem-assinatura.ipa --project
```

O [guia do projeto](../README.md#testes) inclui os testes de comunicação com Android e Windows.
