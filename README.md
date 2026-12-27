<p align="center"><img src="installer/mark.png" width="78" alt=""></p>
<h1 align="center">Synko 0.7.0</h1>
<p align="center">Mensagens e arquivos entre dois aparelhos na mesma rede, sem internet.</p>
<p align="center">
  <a href="#escolha-o-pacote"><strong>Baixar o Synko</strong></a> ·
  <a href="#primeira-conversa">Conectar aparelhos</a> ·
  <a href="#avisos-sem-internet">Notificações</a> ·
  <a href="#como-contribuir">Como contribuir</a> ·
  <a href="LICENSE">Licença MIT</a>
</p>

O Synko conecta **Android, iPhone, Windows, macOS e Linux**. Também dá para ligar dois aparelhos do mesmo sistema. Cada conversa guarda um vínculo próprio. Você pode começar no iPhone, enviar para o Android e receber uma resposta pela mesma conexão, sem passar pelo PC.

> **O código aparece só no PC?** [Baixe o Synko Teste para Android](https://github.com/wtfjax/Synko/releases/download/v0.7.0-rede.1/Synko-Teste-Android.apk) e use o Synko que já está no Windows. A prévia abre como outro aplicativo, com histórico separado. Feche o Synko original do celular antes de conectar. [Veja o passo a passo](docs/pareamento-android.md) ou [acesse os downloads](https://synko-app.vercel.app/#downloads).

![Synko 0.7.0 com uma conversa de exemplo no Windows e os ajustes de notificações no Android.](docs/conversa-0.7.0.png)

[Guia rápido](docs/Guia-0.7.0.txt) · [Instalação nos computadores](desktop/USO.txt) · [Instalação no iPhone](ios/README.md) · [Código e testes](#desenvolvimento)

## O que mudou na 0.7.0

O aparelho que recebe uma mensagem ou um arquivo agora exibe uma **notificação local**. Isso funciona sem internet, inclusive entre sistemas diferentes. Veja [como testar os avisos](#avisos-sem-internet).

Esta versão também inclui as [novidades da 0.6.0](docs/conversa-0.6.0.png), distribuída em testes.

- **Copiar** • Toque nas duas folhas abaixo de qualquer mensagem para copiar o texto completo ou o nome do anexo. Uma marca de confirmação aparece ali mesmo.
- **Links** • Toque em um endereço sublinhado para abri-lo com o sistema. O Synko reconhece links HTTP e HTTPS, endereços com www e domínios comuns. O aplicativo não consulta o destino quando recebe a mensagem.
- **Ditado em português** • Toque no microfone, fale e toque no quadrado. Revise o texto no campo de mensagem e envie quando quiser. O X ao lado do microfone cancela o ditado. Enquanto o círculo gira, toque nele para cancelar. O limite é de um minuto por vez. Use o menu de anexos para compartilhar um áudio já salvo.
- **Segundo plano no Windows** • Ative **Ajustes → Windows → Manter em segundo plano**. Ao fechar a janela, a conversa continua conectada. O ícone fica junto ao relógio ou na seta de ícones ocultos. Clique para voltar ou use o botão direito para abrir o menu e sair. A preferência começa desligada e fica salva. O Synko só inicia quando você o abre.

O ditado usa o Whisper localmente. Os pacotes já contêm o modelo de cerca de 60 MB. A fala é processada na memória do aparelho e descartada. A permissão e o indicador de microfone são controlados pelo sistema. O Synko cancela o ditado se você sair da conversa ou perder a conexão. Confira nomes, números e pontuação antes de enviar.

## Escolha o pacote

Baixe o **Synko 0.7.0** nos dois aparelhos. Os links da tabela abrem os downloads da [versão 0.7.0](https://github.com/wtfjax/Synko/releases/tag/v0.7.0). Consulte também a [lista de versões](https://github.com/wtfjax/Synko/releases).

| Sistema | Download | Como abrir |
| --- | --- | --- |
| Windows 10 ou 11 x64 | [Instalador](https://github.com/wtfjax/Synko/releases/download/v0.7.0/Synko-0.7.0-Windows-x64-Setup.exe) · [Portátil](https://github.com/wtfjax/Synko/releases/download/v0.7.0/Synko-0.7.0-Windows-x64.exe) | Instale para o usuário atual ou abra a versão portátil. Requer [.NET Framework 4.8](https://dotnet.microsoft.com/download/dotnet-framework/net48) e [WebView2](https://developer.microsoft.com/microsoft-edge/webview2/#download-section). |
| Android 10 ou superior | [APK assinado](https://github.com/wtfjax/Synko/releases/download/v0.7.0/Synko-0.7.0-Android.apk) | Instale sobre a versão anterior desta distribuição para preservar os dados. |
| iPhone com iOS 17.4 ou superior | [IPA sem assinatura](https://github.com/wtfjax/Synko/releases/download/v0.7.0/Synko-0.7.0-iPhone-sem-assinatura.ipa) | [Assine e instale](ios/README.md) com um perfil válido ou execute o projeto no Xcode. |
| macOS 13 ou superior | [ZIP universal](https://github.com/wtfjax/Synko/releases/download/v0.7.0/Synko-0.7.0-macOS-Universal.zip) | Extraia e arraste o Synko para Aplicativos. O mesmo app inclui Intel e Apple Silicon. |
| Linux para Intel ou AMD de 64 bits | [DEB](https://github.com/wtfjax/Synko/releases/download/v0.7.0/Synko-0.7.0-Linux-amd64.deb) · [Portátil](https://github.com/wtfjax/Synko/releases/download/v0.7.0/Synko-0.7.0-Linux-amd64.tar.gz) | Abra o DEB no instalador da distribuição ou extraia o arquivo e execute `Synko/synko`. |
| Linux ARM de 64 bits | [DEB](https://github.com/wtfjax/Synko/releases/download/v0.7.0/Synko-0.7.0-Linux-arm64.deb) · [Portátil](https://github.com/wtfjax/Synko/releases/download/v0.7.0/Synko-0.7.0-Linux-arm64.tar.gz) | Use em Linux arm64, também chamado aarch64. |

Se preferir baixar o instalador junto com o guia e a prévia, extraia o ZIP de [Windows](https://github.com/wtfjax/Synko/releases/download/v0.7.0/Synko-0.7.0-Windows.zip) ou [Android](https://github.com/wtfjax/Synko/releases/download/v0.7.0/Synko-0.7.0-Android.zip). Para estudar ou modificar o código, baixe o [projeto com as bibliotecas do núcleo para iPhone](https://github.com/wtfjax/Synko/releases/download/v0.7.0/Synko-0.7.0-Projeto.zip).

O Linux precisa de sessão gráfica, glibc, GTK 3, WebKitGTK 4.1 e xdg-utils. Os DEBs são destinados a Debian 12+, Ubuntu 24.04+ e compatíveis. A versão portátil também precisa dessas bibliotecas. A instalação de componentes, a assinatura e a renovação no iPhone podem exigir internet.

Os EXEs do Windows não têm assinatura de editor. A assinatura local do Mac é ad hoc, sem certificado Developer ID e sem notarização. [O macOS pode impedir a abertura](https://support.apple.com/pt-br/102445). Mantenha as proteções do sistema. O projeto inclui o código para compilar localmente. Compare o SHA-256 de cada arquivo com a [lista de verificação](https://github.com/wtfjax/Synko/releases/download/v0.7.0/SHA256SUMS.txt) para detectar danos no download.

## Primeira conversa

1. Abra o Synko nos dois aparelhos, na mesma rede de confiança. O computador também pode estar ligado ao roteador por cabo. Se já houver uma conversa com outro aparelho, termine os envios e escolha **Adicionar aparelho** para guardar o vínculo anterior.
2. Peça o endereço do aparelho que vai receber a conexão em **Ver meu IP**. Só no outro, use **Conectar por IP** e digite o endereço. Se um deles for iPhone, prefira iniciar por ele e permita **Rede Local**. Em Android, Windows, Linux e Mac, **Buscar na rede** pode encontrar aparelhos disponíveis.
3. Verifique o nome do aparelho e os oito dígitos nas duas telas. Toque em **Código igual** em ambas somente se reconhecer o aparelho e os números coincidirem. Recuse se houver diferença.
4. Escreva uma mensagem ou use **+** para enviar arquivos. No teclado, Enter envia e Shift + Enter quebra a linha. Pelo nome do contato, escolha **Enviar arquivo de teste**. Confira **Detalhes do arquivo** e teste uma resposta do outro lado.
5. Para alternar entre aparelhos, selecione a conversa salva nos dois. O lado que iniciou o primeiro vínculo tenta reconectar. Se o endereço mudou, use **Conectar por IP** desse lado. Só uma conexão fica ativa por vez.

**Ao atualizar** feche as janelas antigas do Synko no Windows. Na primeira abertura, o Synko Universal tenta copiar os vínculos e históricos dos perfis Local e iPhone do usuário para `%LOCALAPPDATA%\Synko\Universal`. Os perfis originais permanecem separados e não recebem as novas mensagens. No Android, o APK desta entrega usa o mesmo identificador e certificado da 0.3.0. Preserve a instalação antiga até confirmar a atualização. No iPhone, conserve a equipe e o identificador usados para assinar.

## Avisos sem internet

1. Abra **Ajustes → Notificações** no Synko. Permita as notificações no sistema. Toque em **Testar notificação** para conferir o aviso neste aparelho, mesmo sem um par conectado.
2. Conecte os aparelhos. Envie um texto pelo celular e um arquivo pelo PC. O PC avisa quando o texto chega. O celular avisa depois de verificar e salvar o arquivo. O histórico, os envios próprios e as transferências incompletas não geram esses avisos.
3. **Avisar ao receber** começa ligado. O aviso identifica o aparelho de origem e diz **Nova mensagem** ou **Arquivo recebido**. Para incluir o texto ou o nome do arquivo, ative **Mostrar prévias**. Cada aparelho guarda sua escolha. Silenciar os avisos mantém a transferência ativa.

Para receber algo novo, mantenha o Synko conectado. As notificações são geradas no próprio aparelho, sem um serviço externo para acordar o app. O sistema pode agrupar ou silenciar os avisos. Confira também as permissões, os banners, o modo Foco ou Não Perturbe e o volume do aparelho.

Ao tocar no aviso, o Synko tenta abrir a conversa se ela ainda estiver ativa. Se você já mudou de aparelho, o toque mantém a conexão atual. No Linux, a ação do clique também depende da configuração do serviço de notificações.

| Aparelho | Como continuar recebendo |
| --- | --- |
| Android | Pode sair da tela do Synko. Mantenha a conexão ativa e o app nos recentes. O canal **Mensagens e arquivos** é separado do indicador de conexão local. |
| Windows | Minimize ou ative **Manter em segundo plano** antes de fechar pelo X. **Sair do Synko** encerra a conexão. |
| iPhone | Mantenha o app em primeiro plano e a tela desbloqueada. A conexão pausa quando o app entra em segundo plano. |
| macOS e Linux | Deixe o app aberto ou minimizado. O Linux usa o serviço de notificações da sessão gráfica via D-Bus. |

## Rede local e Wi-Fi Direct

- A troca usa uma sessão TLS pelo TCP 47682. A busca opcional usa UDP 47683. O iPhone usa o IP diretamente. Os aparelhos precisam de IPv4 local e de permissão para se comunicar na mesma sub-rede. Uma rede de visitantes pode isolar os clientes. Não encaminhe portas no roteador.
- Sem roteador, use um ponto de acesso que permita comunicação entre os aparelhos. Em um Android compatível, entre em **Usar Wi-Fi Direct → Criar rede direta**. Pelo Wi-Fi do outro aparelho, entre na rede indicada se ela aceitar clientes comuns. Volte ao Synko para concluir a conexão. Somente o Android cria o grupo Wi-Fi Direct nesta versão.
- No Android, vá a **Ajustes → Wi-Fi Direct → Senha da rede**. Escolha de 8 a 63 caracteres ou **Usar senha automática** para gerar dez caracteres. A alteração vale para a próxima rede. A senha da rede é independente do código que confirma o par.

## Conversas, arquivos e privacidade

- **Transferências** permite pausar, retomar e cancelar durante a sessão. Se a conexão cair, selecione novamente os itens interrompidos. Mantenha o Synko em primeiro plano no iPhone. Prefira arquivos que já estejam no aparelho para usar sem internet.
- **Arquivos** reúne os itens concluídos. Os recebidos ficam em `Downloads/Synko` no computador e no Android. No iPhone, veja **Arquivos → Explorar → No Meu iPhone → Synko**. Os recebidos do antigo perfil iPhone do Windows permanecem em `Downloads/Synko-iPhone`.
- Os arquivos enviados pelo aparelho vinculado são salvos automaticamente. Confirme apenas aparelhos de confiança. Cada transferência concluída confere o conteúdo com SHA-256. Pastas viram ZIP e precisam de espaço para o preparo. O protocolo aceita até 32 GiB por arquivo, sujeito aos limites de cada aparelho e do armazenamento.
- Cada conversa mantém os 150 itens mais recentes. As cópias dos envios são temporárias. Preserve os originais. **Limpar conversa** mantém os recebidos. **Esquecer dispositivo** remove o vínculo e a conversa local daquele aparelho.
- Em **Ajustes → Aparência** há temas claro e preto e a opção de reduzir animações. A câmera, a galeria e o ditado dependem da plataforma e das permissões. Se o formato não tiver prévia local, é possível transferi-lo como arquivo.

## O que foi verificado

A matriz de testes do protocolo cobre 25 combinações ordenadas de origem e destino, inclusive os cinco pares do mesmo sistema. Ela usa o núcleo compartilhado com os perfis de Windows, macOS, Linux e iPhone e o código Java da sessão Android com serviços de teste. Os testes exercitam confirmação do par, texto e arquivos nas duas direções. Há testes adicionais de reconexão, vínculos separados, cancelamento, ZIP e integridade.

Na 0.7.0, os testes conferem se o aviso pertence ao aparelho que recebeu o item, se o arquivo já está salvo e se as prévias respeitam a escolha do usuário. Também verificam que abrir o histórico, enviar um item e interromper uma transferência não geram avisos de chegada.

Os 14 cenários da interface usam conversas de exemplo e simulam as respostas do sistema. Cobrem permissões, prévias, silenciamento, abertura da conversa pelo aviso, cópia, links, envio manual, cancelamento do ditado e opção de bandeja.

Em simulações do Android 10 e do Android 15, o serviço do APK passou nos cinco testes de cada versão. Eles conferem a entrega sem a tela do app, o destino do toque, a privacidade, a conclusão do arquivo e a separação entre o aviso de chegada e o indicador da conexão.

Neste PC, o Windows confirmou a exibição de um aviso de teste. Com perfis temporários, o próprio EXE passou nos testes de migração, links, recebimento de eventos, silenciamento e reinício. Os dois mecanismos de ditado do Windows foram testados com voz artificial em português e silêncio. O texto pode conter erros. Também conferimos a assinatura do APK e a correspondência do instalador com o executável portátil.

Nas máquinas virtuais Linux x64 e ARM64, os pacotes passaram no autoteste de conexão, mensagens, arquivos e reconexão. Na x64, a interface GTK/WebKit também exibiu um link com parâmetros, inseriu o ditado simulado em um rascunho e copiou a mensagem de exemplo. A leitura da área de transferência confirmou os acentos, o emoji, a quebra de linha e o endereço completo.

O Windows e um Linux virtual trocaram mensagens e arquivos, assim como dois Linux virtuais. As duas conexões geraram os eventos de chegada previstos, inclusive depois de reconectar. Em uma máquina virtual Linux com o serviço Dunst, o aviso de mensagem apareceu e a ação de abrir a conversa o fechou. O aviso de arquivo apareceu em seguida e foi removido ao silenciar o Synko.

**Ainda falta testar** a exibição em aparelhos físicos com Android, iOS e macOS e em outros ambientes gráficos do Linux. Microfone físico, permissões, área de transferência e abertura de endereços também precisam de testes nos aparelhos. Os pacotes de Mac e iPhone foram inspecionados sem instalar, executar o Xcode ou validar a assinatura com a Apple.

## Licença

O Synko é um projeto de código aberto sob a [licença MIT](LICENSE). Você pode instalar, estudar, modificar e redistribuir o aplicativo, inclusive comercialmente. Mantenha o aviso de autoria e o texto da licença nas cópias e nas partes substanciais do código que distribuir. Você pode usar suas modificações sem enviá-las de volta a este projeto.

A MIT se aplica ao trabalho original do Synko, inclusive nas versões [0.3.0](https://github.com/wtfjax/Synko/releases/tag/v0.3.0) e [0.5.0](https://github.com/wtfjax/Synko/releases/tag/v0.5.0). Os pacotes originais dessas versões foram gerados antes da inclusão do arquivo `LICENSE`. Ao redistribuí-los, inclua também [uma cópia da licença](LICENSE).

Os componentes de terceiros mantêm suas próprias licenças e avisos. Consulte [Whisper, whisper.cpp e miniaudio](assets/licenses/Ditado.txt), [Lucide](assets/licenses/Lucide.txt), [Manrope](assets/licenses/Manrope.txt), [WebView2](assets/licenses/WebView2.txt) e [seus avisos](assets/licenses/WebView2-Notice.txt), [Go](ios/Go-LICENSE.txt), [purego](desktop/purego-LICENSE.txt) e [godbus](desktop/godbus-LICENSE.txt).

## Como contribuir

Para modificar o Synko no seu computador, [baixe o código da branch principal](https://github.com/wtfjax/Synko/archive/refs/heads/main.zip) ou use o Git.

```sh
git clone https://github.com/wtfjax/Synko.git
cd Synko
```

Com Node.js 18 ou posterior, você já pode gerar e testar a interface compartilhada sem conectar nenhum aparelho.

```sh
node tools/build.mjs --universal
node tools/build.mjs --iphone
node desktop/tests/messages.mjs
node ios/tests/interface.mjs
```

Para propor uma mudança, crie uma cópia do repositório no GitHub pelo botão **Fork**. Trabalhe em uma branch da sua cópia, rode os [testes relevantes](#testes) e abra um [pull request](https://github.com/wtfjax/Synko/compare) explicando a mudança e em quais sistemas você a testou.

Para [relatar um problema](https://github.com/wtfjax/Synko/issues/new), informe a versão, os sistemas dos dois aparelhos, os passos e o resultado esperado. Use arquivos de exemplo. Remova conversas, nomes de rede, endereços, códigos de pareamento, senhas e chaves de qualquer captura ou registro que compartilhar.

## Desenvolvimento

`src/` e `assets/` contêm a interface local. `android/` traz o app Java e o protocolo Android. `ios/Core/` contém o núcleo Go compartilhado com os computadores. `ios/App/` e `ios/Synko.xcodeproj` formam o aplicativo para iPhone. `desktop/` integra macOS, Linux e o processo de rede do Windows. `windows/` e `desktop/windows/` contêm a janela e a integração com WebView2. Os scripts de geração ficam em `tools/`, `desktop/` e `ios/`.

Use Node.js 18 ou posterior, Go 1.25 ou posterior, Python 3.10 ou posterior e Pillow recente. Para os computadores, o módulo `desktop/go.mod` fixa as versões de purego e godbus. A primeira compilação pode precisar baixar as dependências. A geração dos pacotes de Mac usa `rcodesign`, disponível no PATH ou na variável `RCODESIGN` do script Unix.

Para o ditado nos computadores, use Zig 0.14.1 no PATH ou indique a pasta do compilador em `ZIG_HOME`. Para o Android, defina `ANDROID_NDK_HOME` com o caminho do Android NDK r29. O script [tools/speech.py](tools/speech.py) confere os hashes dos componentes externos e os armazena em `build/speech/`. Essa pasta fica fora do código-fonte. As rotinas de compilação para computador e Android chamam esse script. Antes de abrir o Xcode para o iPhone, rode `python3 tools/speech.py ios`. A primeira preparação precisa de internet.

### Computadores pelo terminal Unix

Na raiz do projeto, execute o comando do pacote desejado. Cada destino gera as duas arquiteturas em `dist/universal/0.7.0/`.

```sh
sh desktop/build.sh linux
sh desktop/build.sh mac
```

### Windows e Android pelo PowerShell

Use o SDK WebView2 extraído do pacote NuGet, Inno Setup 7 para o instalador, JDK 17 e Android SDK 35 com Build Tools. Os caminhos abaixo são exemplos. Para o portátil, omita `-Inno`. O script do Android usa uma chave local de desenvolvimento. Uma nova chave não atualiza uma instalação assinada com a chave original. O ZIP não contém chaves privadas.

```powershell
.\tools\universal.ps1 -Targets Windows,Android -WebView 'C:\SDK\Microsoft.Web.WebView2' -Inno 'C:\SDK\InnoSetup-7.1.1\tools\ISCC.exe' -Jdk $env:JAVA_HOME -Tools "$env:ANDROID_HOME\build-tools\35.0.0" -Platform "$env:ANDROID_HOME\platforms\android-35"
.\tools\universal.ps1 -Targets Mac,Linux -Signer 'C:\SDK\rcodesign.exe'
```

Para a versão 0.7.0, use `tools/universal.ps1` e `installer/Synko-05.iss`. O fluxo `tools/release.ps1` é legado. Consulte o [guia do iPhone](ios/README.md) para o Xcode e a geração do IPA.

### Testes

Os pacotes para Linux e Mac têm um autoteste opcional. Ele cria dois perfis temporários, compara os códigos, troca mensagens, transfere arquivo e ZIP, reconecta e confere os bytes. Funciona sem rede e sem abrir a conversa do usuário. Ele verifica o núcleo, sem acionar a janela ou os seletores do sistema.

No Linux, dentro da pasta do pacote extraído, execute o comando abaixo. Se instalou o DEB, use `synko --autoteste`.

```sh
./synko --autoteste
```

No Mac, com o aplicativo instalado e autorizado pelo sistema, execute no Terminal.

```sh
/Applications/Synko.app/Contents/MacOS/Synko --autoteste
```

Os comandos a seguir partem da raiz, após gerar o pacote desktop ou copiar a página para `desktop/Synko.html`. No Windows é possível usar `Copy-Item build/universal/Synko.html desktop/Synko.html`.

```sh
node tools/build.mjs --universal
node tools/build.mjs --iphone
node desktop/tests/messages.mjs
node ios/tests/interface.mjs
(cd ios/Core && go vet ./link && go test -count=1 ./link)
(cd desktop && go test -count=1 .)
```

O primeiro teste abaixo cria uma sessão D-Bus separada para testar notificações no Linux. O segundo precisa de GTK 3, WebKitGTK 4.1, Xvfb e uma sessão D-Bus. Rode em uma máquina virtual descartável, com a área de transferência isolada. O teste gráfico insere dados de exemplo, simula o microfone e confere o texto copiado pelo próprio GTK.

```sh
(cd desktop && SYNKO_TEST_NOTICE_BUS=1 dbus-run-session -- go test -count=1 -run '^TestLinuxNotifications$' -v .)
(cd desktop && SYNKO_HEADLESS_TEST=1 SYNKO_GUEST_CHAT_TEST=1 xvfb-run -a dbus-run-session -- go test -count=1 -run '^TestLinuxWebKit$' -timeout 8m -v .)
```

O teste opcional `TestDunstIsolated` verifica um serviço real de notificações no Linux. Use uma máquina virtual chamada `synkovm`, com tela virtual, sessão D-Bus exclusiva e Dunst em execução. A sessão deve começar sem avisos, pois o teste aciona a primeira notificação visível. Nessa sessão, execute o comando a seguir.

```sh
(cd desktop && SYNKO_DUNST_QA=1 go test -count=1 -run '^TestDunstIsolated$' -v .)
```

No Windows, o primeiro teste verifica links, preferências, avisos e a migração de perfis de exemplo no EXE. O segundo testa a bandeja com avisos simulados. Para pedir a exibição de um aviso local ao Windows, passe `--banner` ao TrayTest. Execute na raiz do projeto. Os testes não abrem o navegador nem acessam as conversas do usuário.

```powershell
$compiler = Join-Path $env:SystemRoot 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
New-Item -Type Directory -Path build -Force | Out-Null
& $compiler /nologo /target:exe /platform:x64 /codepage:65001 /r:System.Web.Extensions.dll /r:System.Security.dll /r:System.Windows.Forms.dll /r:System.Drawing.dll /out:build\WindowsBridge.exe desktop\tests\WindowsBridge.cs
if ($LASTEXITCODE -ne 0) { throw 'Falha ao compilar o teste' }
& .\build\WindowsBridge.exe .\dist\universal\0.7.0\Synko-0.7.0-Windows-x64.exe
if ($LASTEXITCODE -ne 0) { throw 'Falha no teste do EXE' }
& $compiler /nologo /target:exe /platform:x64 /codepage:65001 /define:SYNKO_UNIVERSAL /r:System.Web.Extensions.dll /r:System.Security.dll /r:System.Windows.Forms.dll /r:System.Drawing.dll /r:System.IO.Compression.dll /r:System.IO.Compression.FileSystem.dll /out:build\TrayTest.exe windows\Wire.cs windows\LinkClient.cs windows\Tray.cs desktop\tests\Tray.cs
if ($LASTEXITCODE -ne 0) { throw 'Falha ao compilar o teste da bandeja' }
& .\build\TrayTest.exe
```

Para incluir os testes de comunicação com a sessão Java e o cliente anterior do Windows, use a dependência `org.json:json:20250517` e o PowerShell.

```powershell
.\ios\tests\interop.ps1 -Jdk $env:JAVA_HOME -Platform "$env:ANDROID_HOME\platforms\android-35" -JsonJar 'C:\SDK\json-20250517.jar'
```

Para testar o serviço de notificações do Android com Robolectric, use o JDK 17 em `JAVA_HOME` e as classes geradas ao compilar o APK. Na primeira execução, `--fetch` baixa as dependências de teste do Maven Central e do Google e confere o SHA-256 de cada arquivo. Depois, omita essa opção para rodar sem internet. Os testes não instalam o app nem iniciam a conexão de rede.

```powershell
python tests/android/run.py --platform "$env:ANDROID_HOME\platforms\android-35" --fetch
```

As provas de integração em Linux virtual ficam em `desktop/tests/guest/`. Elas exigem um ambiente de testes separado em `build/universal/qa/`, com QEMU, kernel, BusyBox e bibliotecas por arquitetura. Esses componentes ficam fora do ZIP do projeto. `packages.py` verifica os pacotes, `network.py` conecta duas máquinas virtuais e `network.py --windows` conecta o teste nativo do Windows ao Linux ARM64.

Para montar a distribuição a partir do checkout Git, reúna os aplicativos dos cinco sistemas em `dist/universal/0.7.0/`. Com os recursos de `ios/Generated/` presentes, rode `python tools/verify-universal.py --assemble`. O verificador cria o ZIP do projeto, o guia e os hashes. Se a prévia e os ZIPs opcionais do Windows e Android estiverem na pasta, ele também confere os conteúdos e inclui esses arquivos na lista de hashes. Use `python tools/verify-universal.py` para conferir o conjunto. A checagem do APK com `apksigner verify --verbose` é separada.
