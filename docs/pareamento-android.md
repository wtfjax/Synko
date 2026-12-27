# Quando o código aparece só no computador

O **Synko Teste** traz uma correção para a confirmação da conexão no Android. A [prévia 0.7.0-rede.1](https://github.com/wtfjax/Synko/releases/tag/v0.7.0-rede.1) tem assinatura e identificador próprios. Você pode manter a versão estável instalada. Os dois aplicativos guardam conversas e vínculos separados.

## Como testar

1. No Android 10 ou posterior, encerre o Synko original e [instale o APK de teste](https://github.com/wtfjax/Synko/releases/download/v0.7.0-rede.1/Synko-Teste-Android.apk). Abra **Synko Teste**. Mantenha uma cópia em execução por aparelho.
2. Use o Synko 0.7.0 no PC. Se já houver uma conversa vinculada, selecione **Adicionar aparelho** para preservar o vínculo anterior.
3. Conecte os dois aparelhos à mesma rede local. No PC, selecione **Ver meu IP**. No celular, toque em **Conectar por IP** e digite o endereço do PC. Só um dos aparelhos precisa iniciar a conexão.
4. Compare os oito dígitos. Toque em **Código igual** nos dois aparelhos somente se reconhecer o outro dispositivo e os números coincidirem. Se forem diferentes, recuse. A opção **Ver código** recupera uma solicitação que ainda está no prazo.
5. Envie uma mensagem e um arquivo de teste. Os arquivos recebidos na prévia ficam em `Downloads/Synko Teste`. Para voltar à versão estável, encerre a prévia e abra o Synko original.

![Simulação com dados fictícios. Antes o erro de recepção escondia os oito dígitos. Depois a tela permite comparar e recusar ou confirmar.](pareamento-android.png)

Se não houver resposta, confira se o IP pertence à rede em uso e se o roteador permite comunicação entre os aparelhos. Redes para visitantes podem bloquear esse tráfego. Mantenha o firewall ativo. Ao relatar um problema, informe as versões dos aplicativos e do Android e a etapa em que a conexão parou. Omita códigos, senhas e conversas.

## O que mudou

- Uma falha ao receber novas conexões deixou de ocultar a confirmação de uma conexão iniciada pelo celular.
- Os detalhes do Wi-Fi Direct que chegam com atraso preservam a janela de confirmação.
- Ao voltar ao aplicativo, a tela recupera o pedido dentro do prazo original. A aprovação fica bloqueada em segundo plano.
- Se a tela do aplicativo não conseguir mostrar o código completo, o Android pode exibir uma janela própria de confirmação. A primeira conexão continua exigindo a escolha da pessoa nos dois aparelhos.

Os testes locais usaram Android 10 e 15 simulados e o motor do Windows. Incluíram recusa, confirmação, retorno ao aplicativo, troca de mensagens e reconexão. A rede Wi-Fi e o Wi-Fi Direct em aparelhos físicos ainda precisam de validação.

## Compilação da prévia e testes

Use o código desta tag em uma pasta limpa, com Python 3.11, Node.js, Go, JDK 17, Android SDK 35 e Build Tools 35.0.0. Configure `JAVA_HOME` e `ANDROID_HOME`. O gerador usa o [APK estável 0.7.0](https://github.com/wtfjax/Synko/releases/download/v0.7.0/Synko-0.7.0-Android.apk) apenas para recuperar o modelo de voz e as quatro bibliotecas de ditado. Ele confere o SHA-256 do pacote antes de ler os componentes. Guarde esse APK na pasta acima do projeto.

```powershell
$sdk = Join-Path $env:ANDROID_HOME 'platforms\android-35'
$tools = Join-Path $env:ANDROID_HOME 'build-tools\35.0.0'
python tools/previa-rede.py android --root . --out dist --tools $tools --platform $sdk --apk ..\Synko-0.7.0-Android.apk
node tools/build.mjs --iphone
node tests/pairing.mjs
$classes = 'build\previa-rede\android\classes'
python tests/android/run.py --platform $sdk --classes $classes --fetch
python tests/android/windows_interop.py --platform $sdk --classes $classes
```

A primeira execução de `--fetch` baixa e confere as dependências de teste. Nas próximas, use o cache e omita essa opção. Os testes integrados usam conexões internas ao computador e perfis temporários.

O gerador produz `build/previa-rede/android/aligned.apk` sem assinatura. Para instalar uma compilação própria, assine-a com o `apksigner` e uma chave de teste sua, guardada fora do projeto. Uma compilação com chave diferente não atualiza a prévia distribuída.

Para o Windows, prepare o motor, os executáveis de ditado e o modelo conforme o [guia de desenvolvimento](../README.md#desenvolvimento). A variável `WEBVIEW2_SDK` deve apontar para a pasta que contém `lib/net462` e `runtimes/win-x64/native`.

```powershell
python tools/previa-rede.py windows --root . --out dist --webview $env:WEBVIEW2_SDK
```

O portátil x64 é opcional, usa perfil separado e não tem assinatura de editor. Encerre o Synko atual pela opção **Sair do Synko** antes de abrir o portátil.
