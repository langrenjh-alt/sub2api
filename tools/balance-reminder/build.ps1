param([string]$OutputFile=(Join-Path $PSScriptRoot 'bin\BalanceReminder.exe'))
$ErrorActionPreference='Stop'
$OutputFile=[IO.Path]::GetFullPath($OutputFile)
New-Item -ItemType Directory -Path ([IO.Path]::GetDirectoryName($OutputFile)) -Force | Out-Null
Push-Location $PSScriptRoot
try {
  $csc="$env:WINDIR\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
  & $csc /nologo /target:winexe /optimize+ /codepage:65001 "/out:$OutputFile" /win32icon:Harbor.ico /win32manifest:client.manifest /resource:FogSignal.mid,Z30.FogSignal.mid /resource:FogSignal.wav,Z30.FogSignal.wav /r:System.Drawing.dll /r:System.Windows.Forms.dll /r:System.Security.dll /r:System.Web.Extensions.dll .\BalanceReminder.cs .\ReminderView.cs .\TideDesign.cs .\Soundtrack.cs
  if($LASTEXITCODE){throw "Compile failed: $LASTEXITCODE"}
} finally {Pop-Location}
