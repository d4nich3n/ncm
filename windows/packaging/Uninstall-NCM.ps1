$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'NCM-Common.ps1')
try {
    $p = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
    if (-not $p.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { throw 'Run Uninstall-NCM.cmd as administrator.' }
    $exe = Join-Path $env:ProgramFiles 'NCM\ncm.exe'
    $cfg = Join-Path $env:ProgramData 'NCM\config.json'
    $expected = '"' + $exe + '" -config "' + $cfg + '" -service'
    $svc = Get-Service NCM -ErrorAction SilentlyContinue
    if ($svc) {
        $existing = Get-CimInstance Win32_Service -Filter "Name='NCM'"
        if ($existing.PathName -ne $expected) { throw 'NCM service has a different path. No changes made.' }
        if (-not (Ask-YesNo 'Remove the NCM service? Configuration and database will be retained.')) { exit 0 }
        if ($svc.Status -ne 'Stopped') { Stop-Service NCM; (Get-Service NCM).WaitForStatus('Stopped',[TimeSpan]::FromSeconds(60)) }
        & "$env:SystemRoot\System32\sc.exe" delete NCM
        if ($LASTEXITCODE -ne 0) { throw 'Service deletion failed.' }
    }
    Assert-NcmNotRunning
    if ((Test-Path -LiteralPath $exe) -and (Ask-YesNo 'Remove installed NCM executable?')) {
        Remove-Item -LiteralPath $exe
        if (Test-Path -LiteralPath ($exe+'.previous')) { Remove-Item -LiteralPath ($exe+'.previous') }
    }
    Write-Host "Database, config, TLS and audit history preserved: $(Join-Path $env:ProgramData 'NCM')"
} catch { Write-Host $_.Exception.Message -ForegroundColor Red; exit 1 }
