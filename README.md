<p align="center"><img src="installer/mark.png" width="80" alt=""></p>
<h1 align="center">Synko</h1>
<p align="center">Mensagens e arquivos entre Android e Windows, sem cabo nem internet.</p>
<p align="center"><a href="https://github.com/wtfjax/Synko/releases/tag/v0.3.0">Versão 0.3.0</a> · <a href="#primeiros-passos">Primeiros passos</a> · <a href="#wi-fi-direct-e-senha">Wi-Fi Direct</a> · <a href="#projeto">Código</a></p>

![Synko no Android com a tela de conversas e os temas claro e preto](docs/android.png)

## Baixar o Synko

| Plataforma | Download da versão 0.3.0 | Requisitos |
| --- | --- | --- |
| Windows | [Instalador EXE](https://github.com/wtfjax/Synko/releases/download/v0.3.0/Synko-0.3.0-Windows-x64-Setup.exe) | Windows 10 ou 11 x64, .NET Framework 4.8 e WebView2 Runtime |
| Android | [Aplicativo APK](https://github.com/wtfjax/Synko/releases/download/v0.3.0/Synko-0.3.0-Android.apk) | Android 10 ou posterior |

Na página de [versões](https://github.com/wtfjax/Synko/releases), baixe os dois arquivos em **Assets**. Os arquivos “Source code” contêm o projeto para desenvolvimento. Para conferir os downloads, compare os valores de `Get-FileHash` no PowerShell com o [arquivo de verificação SHA-256](https://github.com/wtfjax/Synko/releases/download/v0.3.0/SHA256SUMS.txt).

O APK foi assinado com a mesma chave da versão anterior. O instalador do Windows não tem certificado de assinatura digital. Ele instala apenas para o usuário atual e adiciona um atalho no menu Iniciar. Se faltar alguma dependência, a Microsoft oferece o [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/#download-section) e o [.NET Framework 4.8](https://dotnet.microsoft.com/download/dotnet-framework/net48).

## Primeiros passos

1. Instale o APK no Android e execute o instalador no Windows. Se já usa o Synko, conclua os envios e feche o app no PC. No Android, instale por cima da versão anterior para manter a conversa.
2. Abra o Synko nos dois aparelhos na mesma rede Wi-Fi. Sem roteador, escolha **Usar Wi-Fi Direct** no Android, toque em **Criar rede direta** e conecte o Windows à rede indicada pelo celular.
3. Selecione o celular no PC. No primeiro acesso, confirme o pareamento apenas se o código coincidir nas duas telas. Se o celular não aparecer, use **Conectar por IP** e informe o endereço exibido pelo Synko no Android.
4. Na conversa, escreva e toque na seta ou use Enter. Shift + Enter quebra a linha no computador. O botão **+** abre os anexos. Ao confirmar uma seleção no gerenciador de arquivos, o envio começa.
5. Confira **Transferências** para pausar, retomar e cancelar. **Arquivos** reúne os envios e recebimentos concluídos. Os arquivos recebidos ficam na pasta `Downloads\Synko` de cada aparelho.

<details>
<summary>Ver o Synko no Windows nos temas claro e preto</summary>

![Conversa e transferência no Windows no tema claro](docs/windows.png)
![Lista de arquivos e áudio no Windows no tema preto](docs/windows-preto.png)

</details>

## Wi-Fi Direct e senha

- No celular, volte para **Conversas**, abra a engrenagem e vá a **Wi-Fi Direct → Senha da rede**. Também há um atalho no painel de criação da rede.
- Para definir uma senha, use entre 8 e 63 caracteres. Aceita letras sem acento, números, símbolos e espaços internos. A opção **Usar senha automática** volta a gerar 10 letras maiúsculas e números a cada nova rede.
- A alteração fica reservada para a próxima rede. Se a atual estiver em uso, termine as transferências antes de encerrar a rede. Crie uma nova rede no Android e selecione-a no Wi-Fi do Windows. Confira o nome e a senha na tela do celular.
- A senha personalizada é guardada pelo Android com uma chave do Android Keystore. O código mostrado no primeiro pareamento serve para confirmar o outro aparelho e é independente dessa senha.
- Durante uma conexão pelo Wi-Fi local, desconecte o PC no Synko antes de escolher **Usar Wi-Fi Direct** e criar um grupo. A troca de rede pode interromper o acesso à internet do computador.

## Aparência e mídia

- **Ajustes → Aparência** oferece os temas **Claro** e **Preto**, com destaque em prata, grafite ou pérola. A opção **Reduzir animações** também respeita a preferência do sistema.
- O traço acima do campo de mensagem recolhe ou mostra os atalhos. No celular, deslize os atalhos na horizontal para acessar os demais formatos.
- Toque no microfone para iniciar a gravação. Pare no quadrado, escute, descarte ou envie. O limite de cada gravação é de dois minutos. As mensagens de voz usam WebM com Opus e têm controle de reprodução na conversa.
- A câmera permite conferir a foto e refazer antes do envio. No Android é possível alternar a câmera. Para enviar o arquivo original, use a galeria. A captura pela câmera usa JPEG com lado maior de até 1.920 pixels.
- Permita câmera e microfone quando decidir usar esses recursos. Se não estiverem disponíveis, escolha um arquivo salvo. Fotos e áudios capturados e confirmados para envio também ficam em Downloads/Synko.

## Dados e limites

Um dispositivo vinculado por vez, até 150 itens recentes na conversa e até 40 arquivos por seleção. Cada arquivo pode ter até 32 GiB, respeitando o espaço livre e o sistema de arquivos. As pastas são preparadas em ZIP e precisam de espaço temporário. Capturas feitas dentro do app têm limite de 2 MiB. O envio normal aceita arquivos maiores.

Os dois aplicativos usam o protocolo local do Synko, com descoberta por UDP na porta 47683 e sessão TLS por TCP na porta 47682. **Detalhes do arquivo** exibe a verificação SHA-256 após a transferência. A pausa vale para a conexão atual. Se ela cair durante uma transferência, escolha novamente o arquivo interrompido.

O histórico e o vínculo ficam no armazenamento privado do aplicativo Android e em `%LOCALAPPDATA%\Synko\Local` no Windows. **Limpar conversa** mantém os arquivos recebidos. **Esquecer dispositivo** também remove o vínculo local.

## Projeto

| Pasta | Conteúdo |
| --- | --- |
| `src` | Interface compartilhada, estilos, navegação, composição e mídia |
| `assets` | Marca, ícones, fonte Manrope e licenças |
| `android` | Aplicativo Java, serviço de conexão, Wi-Fi Direct e arquivos |
| `windows` | Aplicativo C# com WebView2, conexão e arquivos |
| `installer` | Instalador para Windows x64 e recursos visuais |
| `tools` | Montagem da interface e compilação |
| `tests` | Verificações locais e dados de exemplo para a interface |
| `docs` | Capturas da interface com uma conversa fictícia |
| `dist` | Aplicativos gerados pela compilação local |

### Como compilar no Windows

Use PowerShell na pasta do projeto com Node.js, o compilador do .NET Framework 4.8, o pacote NuGet Microsoft.Web.WebView2 extraído, JDK 17 e Android SDK 35. O aplicativo Windows usa o WebView2 Runtime instalado. O APK requer Android 10 ou posterior. Os recursos visuais já estão no projeto. O exemplo abaixo usa caminhos de desenvolvimento que podem ser ajustados no seu computador.

```powershell
$wv = 'C:\SDK\Microsoft.Web.WebView2.1.0.4402.50'
$android = $env:ANDROID_HOME
$platform = Join-Path $android 'platforms\android-35'
$tools = Join-Path $android 'build-tools\35.0.0'

node.exe .\tools\build.mjs
.\tools\windows.ps1 -SDK $wv
.\tools\android.ps1 -Jdk $env:JAVA_HOME -Platform $platform -Tools $tools
```

Feche o executável antes de substituí-lo. Para gerar outra cópia sem fechar o app, passe `-OutputPath '.\dist\Synko-novo.exe'` ao script do Windows. A interface `dist\Synko.html` é incorporada nos dois aplicativos. O envio depende da integração nativa.

O script Android reutiliza a chave local de assinatura em `%LOCALAPPDATA%\Synko\PreviewBuild`. A senha da chave é protegida pela conta do Windows. Uma instalação nova do ambiente gera outra chave. Para atualizar uma instalação existente sem perder os dados é preciso usar a chave que assinou o APK anterior. A chave privada fica fora do pacote do projeto.

### Gerar os instaláveis de uma versão

Depois de compilar os dois aplicativos, indique o caminho do compilador do [Inno Setup 7](https://jrsoftware.org/inno-setup/downloads). O exemplo usa o diretório do pacote `Tools.InnoSetup` 7.1.1 extraído.

```powershell
$iscc = 'C:\SDK\InnoSetup-7.1.1\tools\ISCC.exe'
.\tools\release.ps1 -Compiler $iscc -Jdk $env:JAVA_HOME -Tools $tools
```

O script compara as versões, confere a interface incluída nos dois aplicativos, valida o APK e monta o instalador do Windows. Os três arquivos para publicar ficam em `dist\release`. Ao distribuir uma atualização, mantenha a chave Android original, aumente o `versionCode` e alinhe o `versionName` com a versão do executável do Windows.

### Testes

```powershell
.\tests\local.ps1
.\tests\password.ps1 -Jdk $env:JAVA_HOME -Platform $platform
node.exe .\tests\preview.mjs
```

O primeiro script cobre a interface, a manipulação de arquivos e uma sessão com um par de teste no próprio PC. O segundo verifica os limites de senha e a geração automática. O servidor opcional de prévia informa a porta no terminal. Abra `http://127.0.0.1:PORTA/galeria` para comparar os temas, `/?pc&active` para o Windows ou `/?black&voice` para o Android no tema preto. Digite `fim` no terminal para encerrar. A prévia bloqueia câmera e microfone físicos, usa dados de exemplo e fica fora dos aplicativos.

Os ícones e as imagens do instalador já estão incluídos. Para regenerá-los, `tools/icons.mjs` usa `@resvg/resvg-js` e `png-to-ico`. O script `installer/brand.mjs` usa apenas `@resvg/resvg-js`. As licenças de terceiros estão em `assets/licenses` e em **Sobre o Synko → Licenças**.
