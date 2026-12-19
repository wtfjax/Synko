<p align="center"><img src="installer/mark.png" width="78" alt=""></p>
<h1 align="center">Synko 0.5.0</h1>
<p align="center">Mensagens e arquivos entre dois aparelhos na mesma rede, sem internet.</p>
<p align="center">
  <a href="https://github.com/wtfjax/Synko/releases/latest"><strong>Baixar o Synko</strong></a> ·
  <a href="#primeira-conversa">Conectar aparelhos</a> ·
  <a href="#como-contribuir">Como contribuir</a> ·
  <a href="LICENSE">Licença MIT</a>
</p>

O Synko conecta **Android, iPhone, Windows, macOS e Linux**. Também dá para ligar dois aparelhos do mesmo sistema. Cada conversa guarda um vínculo próprio. Você pode começar no iPhone, enviar para o Android e receber uma resposta pela mesma conexão, sem passar pelo PC.

![Ilustração das janelas do Synko no Mac e no Linux, com dados de exemplo](docs/mac-linux.png)

[Guia rápido](docs/Guia-0.5.0.txt) · [Instalação nos computadores](desktop/USO.txt) · [Instalação no iPhone](ios/README.md) · [Código e testes](#desenvolvimento)

## Escolha o pacote

Na [página de downloads da versão 0.5.0](https://github.com/wtfjax/Synko/releases/tag/v0.5.0), escolha um aplicativo para cada aparelho. Use a **mesma versão nos dois**. Os nomes abaixo omitem o prefixo `Synko-0.5.0-`. O ZIP do projeto é para quem quer estudar ou modificar o código.

| Sistema | Arquivo | Como abrir |
| --- | --- | --- |
| Windows 10 ou 11 x64 | `Windows-x64-Setup.exe` ou `Windows-x64.exe` | Instale para o usuário atual ou abra a versão portátil. Requer [.NET Framework 4.8](https://dotnet.microsoft.com/download/dotnet-framework/net48) e [WebView2](https://developer.microsoft.com/microsoft-edge/webview2/#download-section). |
| macOS 13 ou superior | `macOS-Universal.zip` | Extraia e arraste o Synko para Aplicativos. O mesmo app inclui Intel e Apple Silicon. |
| Linux para Intel ou AMD de 64 bits | `Linux-amd64.deb` ou `Linux-amd64.tar.gz` | Abra o DEB no instalador da distribuição ou extraia o arquivo e execute `Synko/synko`. |
| Linux ARM de 64 bits | `Linux-arm64.deb` ou `Linux-arm64.tar.gz` | Use em Linux arm64, também chamado aarch64. |
| Android 10 ou superior | `Android.apk` | Instale o APK assinado como atualização do Synko desta distribuição. |
| iOS 17.4 ou superior | `iPhone-sem-assinatura.ipa` | [Assine e instale](ios/README.md) com um perfil válido ou execute o projeto no Xcode. |

O Linux precisa de sessão gráfica, glibc, GTK 3, WebKitGTK 4.1 e xdg-utils. Os DEBs são destinados a Debian 12+, Ubuntu 24.04+ e compatíveis. A versão portátil também precisa dessas bibliotecas. A instalação de componentes, a assinatura e a renovação no iPhone podem exigir internet.

Os EXEs do Windows não têm assinatura de editor. A assinatura local do Mac é ad hoc, sem certificado Developer ID e sem notarização. [O macOS pode impedir a abertura](https://support.apple.com/pt-br/102445). Mantenha as proteções do sistema. O projeto inclui o código para compilar localmente. Compare o SHA-256 de cada arquivo com `SHA256SUMS.txt` para detectar danos no download.

## Primeira conversa

1. Abra o Synko nos dois aparelhos, na mesma rede de confiança. O computador também pode estar ligado ao roteador por cabo. Se já houver uma conversa com outro aparelho, termine os envios e escolha **Adicionar aparelho** para guardar o vínculo anterior.
2. Peça o endereço do aparelho que vai receber a conexão em **Ver meu IP**. Só no outro, use **Conectar por IP** e digite o endereço. Se um deles for iPhone, prefira iniciar por ele e permita **Rede Local**. Em Android, Windows, Linux e Mac, **Buscar na rede** pode encontrar aparelhos disponíveis.
3. Verifique o nome do aparelho e os oito dígitos nas duas telas. Toque em **Código igual** em ambas somente se reconhecer o aparelho e os números coincidirem. Recuse se houver diferença.
4. Escreva uma mensagem ou use **+** para enviar arquivos. No teclado, Enter envia e Shift + Enter quebra a linha. Pelo nome do contato, escolha **Enviar arquivo de teste**. Confira **Detalhes do arquivo** e teste uma resposta do outro lado.
5. Para alternar entre aparelhos, selecione a conversa salva nos dois. O lado que iniciou o primeiro vínculo tenta reconectar. Se o endereço mudou, use **Conectar por IP** desse lado. Só uma conexão fica ativa por vez.

**Ao atualizar** feche as janelas antigas do Synko no Windows. Na primeira abertura, o Synko Universal tenta copiar os vínculos e históricos dos perfis Local e iPhone do usuário para `%LOCALAPPDATA%\Synko\Universal`. Os perfis originais permanecem separados e não recebem as novas mensagens. No Android, o APK desta entrega usa o mesmo identificador e certificado da 0.3.0. Preserve a instalação antiga até confirmar a atualização. No iPhone, conserve a equipe e o identificador usados para assinar.

## Rede local e Wi-Fi Direct

- A troca usa uma sessão TLS pelo TCP 47682. A busca opcional usa UDP 47683. O iPhone usa o IP diretamente. Os aparelhos precisam de IPv4 local e de permissão para se comunicar na mesma sub-rede. Uma rede de visitantes pode isolar os clientes. Não encaminhe portas no roteador.
- Sem roteador, use um ponto de acesso que permita comunicação entre os aparelhos. Em um Android compatível, entre em **Usar Wi-Fi Direct → Criar rede direta**. Pelo Wi-Fi do outro aparelho, entre na rede indicada se ela aceitar clientes comuns. Volte ao Synko para concluir a conexão. Somente o Android cria o grupo Wi-Fi Direct nesta versão.
- No Android, vá a **Ajustes → Wi-Fi Direct → Senha da rede**. Escolha de 8 a 63 caracteres ou **Usar senha automática** para gerar dez caracteres. A alteração vale para a próxima rede. A senha da rede é independente do código que confirma o par.

## Conversas, arquivos e privacidade

- **Transferências** permite pausar, retomar e cancelar durante a sessão. Se a conexão cair, selecione novamente os itens interrompidos. Mantenha o Synko em primeiro plano no iPhone. Prefira arquivos que já estejam no aparelho para usar sem internet.
- **Arquivos** reúne os itens concluídos. Os recebidos ficam em `Downloads/Synko` no computador e no Android. No iPhone, veja **Arquivos → Explorar → No Meu iPhone → Synko**. Os recebidos do antigo perfil iPhone do Windows permanecem em `Downloads/Synko-iPhone`.
- Os arquivos enviados pelo aparelho vinculado são salvos automaticamente. Confirme apenas aparelhos de confiança. Cada transferência concluída confere o conteúdo com SHA-256. Pastas viram ZIP e precisam de espaço para o preparo. O protocolo aceita até 32 GiB por arquivo, sujeito aos limites de cada aparelho e do armazenamento.
- Cada conversa mantém os 150 itens mais recentes. As cópias dos envios são temporárias. Preserve os originais. **Limpar conversa** mantém os recebidos. **Esquecer dispositivo** remove o vínculo e a conversa local daquele aparelho.
- Em **Ajustes → Aparência** há temas claro e preto e a opção de reduzir animações. A câmera, a galeria e a gravação de voz dependem da plataforma e das permissões. Se o formato não tiver prévia local, é possível transferi-lo como arquivo.

## O que foi verificado

A matriz de testes cobre 25 combinações ordenadas de origem e destino, inclusive os cinco pares do mesmo sistema. Ela usa o núcleo compartilhado com os perfis de Windows, macOS, Linux e iPhone e o código Java da sessão Android com serviços de teste. Os testes exercitam confirmação do par, texto e arquivos nas duas direções. Há testes adicionais de reconexão, vínculos separados, cancelamento, ZIP e integridade.

Também houve troca de dados do Windows com Linux virtual e entre dois Linux virtuais, execução dos pacotes Linux em amd64 e arm64 e teste da interface GTK/WebKit em ambiente gráfico virtual. No Windows, a integração com o núcleo e a importação dos perfis foram verificadas com dados de teste. O conteúdo do instalador foi comparado com o EXE portátil. O APK teve a assinatura conferida. No Mac e no iPhone foram inspecionados os executáveis e os pacotes.

**Pendente na 0.5.0** • Instalação e uso em Mac, iPhone e Android físicos, compilação com o Xcode, caixas de permissão, sensores e validação do Wi-Fi Direct nos aparelhos. A imagem de Mac e Linux ilustra a interface com dados de exemplo.

## Licença

O Synko é um projeto de código aberto sob a [licença MIT](LICENSE). Você pode instalar, estudar, modificar e redistribuir o aplicativo, inclusive comercialmente. Mantenha o aviso de autoria e o texto da licença nas cópias e nas partes substanciais do código que distribuir. Você pode usar suas modificações sem enviá-las de volta a este projeto.

A MIT se aplica ao trabalho original do Synko, inclusive nas versões [0.3.0](https://github.com/wtfjax/Synko/releases/tag/v0.3.0) e [0.5.0](https://github.com/wtfjax/Synko/releases/tag/v0.5.0). Os pacotes originais dessas versões foram gerados antes da inclusão do arquivo `LICENSE`. Ao redistribuí-los, inclua também [uma cópia da licença](LICENSE).

Os componentes de terceiros mantêm suas próprias licenças e avisos. Consulte [Lucide](assets/licenses/Lucide.txt), [Manrope](assets/licenses/Manrope.txt), [WebView2](assets/licenses/WebView2.txt) e [seus avisos](assets/licenses/WebView2-Notice.txt), [Go](ios/Go-LICENSE.txt) e [purego](desktop/purego-LICENSE.txt).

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
node ios/tests/interface.mjs
```

Para propor uma mudança, crie uma cópia do repositório no GitHub pelo botão **Fork**. Trabalhe em uma branch da sua cópia, rode os [testes relevantes](#testes) e abra um [pull request](https://github.com/wtfjax/Synko/compare) explicando a mudança e em quais sistemas você a testou.

Para [relatar um problema](https://github.com/wtfjax/Synko/issues/new), informe a versão, os sistemas dos dois aparelhos, os passos e o resultado esperado. Use arquivos de exemplo. Remova conversas, nomes de rede, endereços, códigos de pareamento, senhas e chaves de qualquer captura ou registro que compartilhar.

## Desenvolvimento

`src/` e `assets/` contêm a interface local. `android/` traz o app Java e o protocolo Android. `ios/Core/` contém o núcleo Go compartilhado com os computadores. `ios/App/` e `ios/Synko.xcodeproj` formam o aplicativo para iPhone. `desktop/` integra macOS, Linux e o processo de rede do Windows. `windows/` e `desktop/windows/` contêm a janela e a integração com WebView2. Os scripts de geração ficam em `tools/`, `desktop/` e `ios/`.

Use Node.js 18 ou posterior, Go 1.25 ou posterior, Python 3.10 ou posterior e Pillow recente. Para os computadores, o módulo `desktop/go.mod` fixa a versão de purego. A primeira compilação pode precisar baixar a dependência. A geração dos pacotes de Mac usa `rcodesign`, disponível no PATH ou na variável `RCODESIGN` do script Unix.

### Computadores pelo terminal Unix

Na raiz do projeto, execute o comando do pacote desejado. Cada destino gera as duas arquiteturas em `dist/universal/`.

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

Para a versão 0.5.0, use `tools/universal.ps1` e `installer/Synko-05.iss`. O fluxo `tools/release.ps1` é legado. Consulte o [guia do iPhone](ios/README.md) para o Xcode e a geração do IPA.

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
node ios/tests/interface.mjs
(cd ios/Core && go vet ./link && go test -count=1 ./link)
(cd desktop && go test -count=1 .)
```

Para incluir os testes de comunicação com a sessão Java e o cliente anterior do Windows, use a dependência `org.json:json:20250517` e o PowerShell.

```powershell
.\ios\tests\interop.ps1 -Jdk $env:JAVA_HOME -Platform "$env:ANDROID_HOME\platforms\android-35" -JsonJar 'C:\SDK\json-20250517.jar'
```

As provas de integração em Linux virtual ficam em `desktop/tests/guest/`. Elas exigem um ambiente de testes separado em `build/universal/qa/`, com QEMU, kernel, BusyBox e bibliotecas por arquitetura. Esses componentes ficam fora do ZIP do projeto. `packages.py` verifica os pacotes, `network.py` conecta duas máquinas virtuais e `network.py --windows` conecta o teste nativo do Windows ao Linux ARM64.

Para montar a distribuição a partir do checkout Git, reúna todos os aplicativos, o IPA e a cópia de `docs/mac-linux.png` chamada `Synko-0.5.0-Mac-Linux.png` em `dist/universal/`. Com os recursos de `ios/Generated/` presentes, rode `python tools/verify-universal.py --assemble`. O verificador cria o ZIP do projeto, o guia e os hashes. Use `python tools/verify-universal.py` para conferir o conjunto. A checagem do APK com `apksigner verify --verbose` é separada.
