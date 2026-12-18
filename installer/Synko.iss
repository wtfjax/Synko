#define AppBin AddBackslash(SourcePath) + "..\dist\Synko.exe"
#define FileVer GetVersionNumbersString(AppBin)
#define SynkoVer RemoveFileExt(FileVer)
#define Repo "https://github.com/wtfjax/Synko"

[Setup]
AppId={{D12F87A3-D50C-42AB-9EB0-B234C54D5C19}
AppName=Synko
AppVersion={#SynkoVer}
AppVerName=Synko {#SynkoVer}
AppPublisher=Synko
AppPublisherURL={#Repo}
AppUpdatesURL={#Repo}/releases/latest
VersionInfoVersion={#FileVer}
VersionInfoDescription=Instalador do Synko para Windows
VersionInfoProductName=Synko
VersionInfoCompany=Synko
VersionInfoProductVersion={#FileVer}
UninstallDisplayName=Synko
UninstallDisplayIcon={app}\Synko.exe
SetupIconFile=..\windows\Synko.ico
PrivilegesRequired=lowest
MinVersion=10.0
SetupArchitecture=x64
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
DefaultDirName={localappdata}\Programs\Synko
DefaultGroupName=Synko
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
OutputDir=..\dist\release
OutputBaseFilename=Synko-{#SynkoVer}-Windows-x64-Setup
Compression=lzma2/max
SolidCompression=yes

[Languages]
Name: "ptbr"; MessagesFile: "compiler:Languages\BrazilianPortuguese.isl"

[Messages]
WelcomeLabel1=Instalar o Synko
WelcomeLabel2=Envie mensagens, fotos e arquivos entre o celular e o computador pela rede local, mesmo sem internet.%n%nEsta instalação é só para a sua conta do Windows. Se já estiver usando o Synko, termine os envios e feche o aplicativo antes de continuar.%n%nVersão {#SynkoVer}  ·  Windows x64
FinishedHeadingLabel=O Synko está pronto
FinishedLabel=Abra o Synko no computador e no Android. Conecte os dois à mesma rede Wi-Fi ou crie uma rede Wi-Fi Direct pelo celular.%n%nNo primeiro acesso, confira se o código é igual nas duas telas.
FinishedLabelNoIcons=Abra o Synko no computador e no Android. Conecte os dois à mesma rede Wi-Fi ou crie uma rede Wi-Fi Direct pelo celular.%n%nNo primeiro acesso, confira se o código é igual nas duas telas.

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; Flags: unchecked

[Files]
Source: "{#AppBin}"; DestDir: "{app}"
Source: "..\assets\licenses\Lucide.txt"; DestDir: "{app}\Licencas"; Flags: ignoreversion
Source: "..\assets\licenses\Manrope.txt"; DestDir: "{app}\Licencas"; Flags: ignoreversion
Source: "..\assets\licenses\WebView2*.txt"; DestDir: "{app}\Licencas"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\Synko"; Filename: "{app}\Synko.exe"; WorkingDir: "{app}"; Comment: "Mensagens e arquivos em rede local"
Name: "{userdesktop}\Synko"; Filename: "{app}\Synko.exe"; WorkingDir: "{app}"; Tasks: desktopicon

[Run]
Filename: "{app}\Synko.exe"; WorkingDir: "{app}"; Description: "Abrir o Synko"; Flags: nowait postinstall skipifsilent; Check: HaveWebView

[Code]
const
  EdgeClient = 'Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  RuntimeHint = 'Instale o Microsoft Edge WebView2 Runtime para abrir o Synko. O link oficial fica na página da versão no GitHub.';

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
