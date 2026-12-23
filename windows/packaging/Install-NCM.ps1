$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'NCM-Common.ps1')

function Invoke-Icacls([string[]]$Arguments) {
    & "$env:SystemRoot\System32\icacls.exe" @Arguments
    if ($LASTEXITCODE -ne 0) { throw "Unable to set permissions (icacls $LASTEXITCODE)." }
}

try {
    $principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
    if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
        throw 'Please right-click Install-NCM.cmd and select Run as administrator.'
    }
    $app = Join-Path $env:ProgramFiles 'NCM'
    $root = Join-Path $env:ProgramData 'NCM'
    $exe = Join-Path $app 'ncm.exe'
    $cfg = Join-Path $root 'config.json'
    $binaryPath = '"' + $exe + '" -config "' + $cfg + '" -service'
    $svc = Get-Service -Name NCM -ErrorAction SilentlyContinue
    if ($svc) {
        $existing = Get-CimInstance Win32_Service -Filter "Name='NCM'"
        if ($existing.PathName -ne $binaryPath) { throw 'A service named NCM exists with a different command line. Resolve that conflict manually; no service was changed.' }
        if ($svc.Status -ne 'Stopped') { throw 'NCM service is running. Stop it explicitly before updating; installation did not stop it.' }
        if (-not (Ask-YesNo 'Existing NCM installation found. Update while preserving config, database and TLS files?')) { exit 0 }
    }
    Assert-NcmNotRunning
    foreach ($dir in @($app,$root,(Join-Path $root 'data'),(Join-Path $root 'tls'),(Join-Path $root 'logs'))) {
        New-Item -ItemType Directory -Path $dir -Force | Out-Null
    }
    # LocalService can read configuration/TLS, and modify only DB and logs.
    # Use well-known SIDs, independent of Windows display language.
    Invoke-Icacls @($root,'/inheritance:r','/grant:r','*S-1-5-18:(OI)(CI)F','*S-1-5-32-544:(OI)(CI)F','*S-1-5-19:(OI)(CI)RX')
    foreach ($dir in @((Join-Path $root 'data'),(Join-Path $root 'logs'))) {
        Invoke-Icacls @($dir,'/grant:r','*S-1-5-19:(OI)(CI)M')
    }
    if (Test-Path -LiteralPath $exe) {
        Copy-Item -LiteralPath $exe -Destination ($exe + '.previous') -Force
    }
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'ncm.exe') -Destination $exe -Force
    Initialize-Ncm $exe $root (Join-Path $PSScriptRoot 'config.example.json')
    if (-not $svc) {
        if (Ask-YesNo 'Register NCM as a Windows Service?' $true) {
            New-Service -Name NCM -BinaryPathName $binaryPath -DisplayName 'NOC Connectivity Monitor' -Description 'Agentless network connectivity monitoring' -StartupType Manual | Out-Null
            & "$env:SystemRoot\System32\sc.exe" config NCM 'obj=' 'NT AUTHORITY\LocalService'
            if ($LASTEXITCODE -ne 0) {
                & "$env:SystemRoot\System32\sc.exe" delete NCM | Out-Null
                throw 'Could not configure the LocalService account. Service registration was rolled back.'
            }
            $svc = Get-Service -Name NCM
        }
    }
    if ($svc) {
        $existing = Get-CimInstance Win32_Service -Filter "Name='NCM'"
        if ($existing.StartName -notin @('NT AUTHORITY\LocalService','LocalService')) { throw 'Unexpected service account. NCM was not started.' }
        if (Ask-YesNo 'Start NCM automatically when Windows boots?') {
            Set-Service -Name NCM -StartupType Automatic
        } else {
            Set-Service -Name NCM -StartupType Manual
        }
        if (Ask-YesNo 'Start NCM service now?') {
            Start-Service -Name NCM
            (Get-Service NCM).WaitForStatus('Running',[TimeSpan]::FromSeconds(60))
            Write-Host 'NCM Windows Service is running.' -ForegroundColor Green
        } else {
            Write-Host 'NCM service is installed but stopped. Start with: Start-Service NCM'
        }
    } else {
        Write-Host ('Run manually from an elevated PowerShell: & "{0}" -config "{1}"' -f $exe,$cfg)
    }
    Write-Host "Application: $app"
    Write-Host "Configuration/data/TLS/logs: $root"
    Write-Host 'Installation complete.' -ForegroundColor Green
} catch {
    Write-Host $_.Exception.Message -ForegroundColor Red
    Write-Host 'NCM was not intentionally started after a setup failure. Check service status and logs before retrying.'
    exit 1
}
