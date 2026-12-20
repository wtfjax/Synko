#define AppBin AddBackslash(SourcePath) + "..\build\universal\Synko.exe"
#define FileVer GetVersionNumbersString(AppBin)
#define SynkoVer RemoveFileExt(FileVer)
#define Repo "https://github.com/wtfjax/Synko"

[Setup]
AppId={{9CB15048-0DFB-4636-9C22-608574B79D5F}
AppName=Synko Universal
AppVersion={#SynkoVer}
AppVerName=Synko Universal {#SynkoVer}
AppPublisher=Synko
AppPublisherURL={#Repo}
VersionInfoVersion={#FileVer}
VersionInfoDescription=Instalador do Synko para Windows
VersionInfoProductName=Synko
VersionInfoCompany=Synko
VersionInfoProductVersion={#FileVer}
UninstallDisplayName=Synko Universal
UninstallDisplayIcon={app}\Synko.exe
SetupIconFile=..\windows\Synko.ico
PrivilegesRequired=lowest
MinVersion=10.0
SetupArchitecture=x64
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
DefaultDirName={localappdata}\Programs\Synko Universal
DefaultGroupName=Synko Universal
DisableProgramGroupPage=yes
DisableDirPage=auto
DisableWelcomePage=no
DisableReadyPage=no
AllowNoIcons=yes
CloseApplications=no
RestartApplications=no
WizardStyle=modern dynamic windows11
WizardImageFile=silver.png
WizardImageFileDynamicDark=night.png
WizardSmallImageFile=mark.png
WizardSmallImageFileDynamicDark=mark.png
OutputDir=..\dist\universal\{#SynkoVer}
OutputBaseFilename=Synko-{#SynkoVer}-Windows-x64-Setup
Compression=lzma2/max
SolidCompression=yes

[Languages]
Name: "ptbr"; MessagesFile: "compiler:Languages\BrazilianPortuguese.isl"

[Messages]
WelcomeLabel1=Instalar o Synko
WelcomeLabel2=Envie mensagens, fotos e arquivos pela rede local, mesmo sem internet.%n%nAntes de atualizar, termine as transferências e feche o aplicativo. Se o Synko estiver na bandeja, clique com o botão direito no ícone e escolha “Sair do Synko”.%n%nVersão {#SynkoVer}  ·  Windows x64
FinishedHeadingLabel=O Synko está pronto
FinishedLabel=Abra o Synko nos dois aparelhos, na mesma rede. Em um deles, escolha “Conectar por IP” e digite o endereço que aparece no outro.%n%nPara vincular, confira se o código é igual nas duas telas.
FinishedLabelNoIcons=Abra o Synko nos dois aparelhos, na mesma rede. Em um deles, escolha “Conectar por IP” e digite o endereço que aparece no outro.%n%nPara vincular, confira se o código é igual nas duas telas.

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; Flags: unchecked

[Files]
Source: "{#AppBin}"; DestDir: "{app}"
Source: "..\LICENSE"; DestDir: "{app}\Licencas"; DestName: "Synko.txt"; Flags: ignoreversion
Source: "..\assets\licenses\Lucide.txt"; DestDir: "{app}\Licencas"; Flags: ignoreversion
Source: "..\assets\licenses\Manrope.txt"; DestDir: "{app}\Licencas"; Flags: ignoreversion
Source: "..\assets\licenses\Ditado.txt"; DestDir: "{app}\Licencas"; Flags: ignoreversion
Source: "..\assets\licenses\WebView2*.txt"; DestDir: "{app}\Licencas"; Flags: ignoreversion

Source: "..\ios\Go-LICENSE.txt"; DestDir: "{app}\Licencas"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\Synko Universal"; Filename: "{app}\Synko.exe"; WorkingDir: "{app}"; Comment: "Mensagens e arquivos em rede local"
Name: "{userdesktop}\Synko Universal"; Filename: "{app}\Synko.exe"; WorkingDir: "{app}"; Tasks: desktopicon

[Run]
Filename: "{app}\Synko.exe"; WorkingDir: "{app}"; Description: "Abrir o Synko"; Flags: nowait postinstall skipifsilent; Check: HaveWebView

[Code]
const
  EdgeClient = 'Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  RuntimeHint = 'Instale o Microsoft Edge WebView2 Runtime para abrir o Synko. Use o site da Microsoft para baixar o componente.';

function HasRuntime(Root: HKEY): Boolean;
var
  PV: String;
begin
  Result := RegQueryStringValue(Root, EdgeClient, 'pv', PV)
            and (Trim(PV) <> '') and (Trim(PV) <> '0.0.0.0');
end;

function HaveWebView: Boolean;
begin
  Result := HasRuntime(HKLM32) or HasRuntime(HKCU);
end;

function InitializeSetup: Boolean;
begin
  Result := IsDotNetInstalled(net48, 0);
  if not Result then
    SuppressibleMsgBox('O Synko requer o .NET Framework 4.8. Instale esse componente da Microsoft e abra o instalador novamente.', mbError, MB_OK, IDOK);
  if not HaveWebView then
    Log(RuntimeHint);
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  if (CurPageID = wpFinished) and (not HaveWebView) then begin
    WizardForm.FinishedHeadingLabel.Caption := 'O Synko foi instalado';
    WizardForm.FinishedLabel.Caption := RuntimeHint;
  end;
end;
