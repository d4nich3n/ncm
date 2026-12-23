$ErrorActionPreference = 'Stop'

function Ask-YesNo([string]$Prompt, [bool]$Default = $false) {
    $suffix = if ($Default) { ' [Y/n]' } else { ' [y/N]' }
    while ($true) {
        $answer = (Read-Host ($Prompt + $suffix)).Trim().ToLowerInvariant()
        if ($answer -eq '') { return $Default }
        if ($answer -in @('y','yes')) { return $true }
        if ($answer -in @('n','no')) { return $false }
    }
}

function Invoke-Ncm([string]$Exe, [string[]]$Arguments) {
    & $Exe @Arguments
    if ($LASTEXITCODE -ne 0) { throw "NCM command failed (exit $LASTEXITCODE)." }
}
function Resolve-NcmPath([string]$Root, [string]$Path) {
    if ([IO.Path]::IsPathRooted($Path)) { return [IO.Path]::GetFullPath($Path) }
    return [IO.Path]::GetFullPath((Join-Path $Root $Path))
}

function Initialize-Ncm([string]$Exe, [string]$Root, [string]$Template) {
    $config = Join-Path $Root 'config.json'
    if (-not (Test-Path -LiteralPath $config)) {
        Copy-Item -LiteralPath $Template -Destination $config -ErrorAction Stop
    }
    $cfg = Get-Content -LiteralPath $config -Raw | ConvertFrom-Json
    if (-not $cfg.database_path) { $cfg | Add-Member -NotePropertyName database_path -NotePropertyValue 'data/ncm.db' -Force }
    $db = Resolve-NcmPath $Root $cfg.database_path
    if ($cfg.tls_cert_file -and $cfg.tls_key_file) {
        $cert = Resolve-NcmPath $Root $cfg.tls_cert_file
        $key = Resolve-NcmPath $Root $cfg.tls_key_file
        if ((-not (Test-Path -LiteralPath $cert)) -and (-not (Test-Path -LiteralPath $key))) {
            if (-not (Ask-YesNo 'Generate a unique self-signed HTTPS certificate for this computer?' $true)) {
                throw 'Certificate and key must be supplied before setup can finish.'
            }
            Invoke-Ncm $Exe @('-config',$config,'-generate-tls')
        } elseif ((-not (Test-Path -LiteralPath $cert)) -or (-not (Test-Path -LiteralPath $key))) {
            throw 'Only one TLS file exists. Restore the missing file or configure a new certificate/key pair; existing TLS files will not be overwritten.'
        }
    }
    # Database migration is explicit and does not start the engine or purge history.
    Invoke-Ncm $Exe @('-config',$config,'-init-db')
    & $Exe -config $config -check-ready
    if ($LASTEXITCODE -ne 0) {
        if (-not (Ask-YesNo 'Create the initial administrator (only allowed if the users table is empty)?' $true)) {
            throw 'Setup not ready. Correct config/TLS or create/reset the administrator, then run setup again.'
        }
        $username = Read-Host 'Administrator username [admin]'
        if ([string]::IsNullOrWhiteSpace($username)) { $username = 'admin' }
        Invoke-Ncm $Exe @('-config',$config,'-create-admin',$username)
        Invoke-Ncm $Exe @('-config',$config,'-check-ready')
    }
    $scheme = if ($cfg.tls_cert_file -and $cfg.tls_key_file) { 'https' } else { 'http' }
    $address = $cfg.listen_address
    if ($address -eq '0.0.0.0' -or $address -eq '::') { $address = 'localhost' }
    elseif ($address.Contains(':')) { $address = '[' + $address + ']' }
    Write-Host ("NCM URL: {0}://{1}:{2}" -f $scheme,$address,$cfg.port) -ForegroundColor Cyan
}

function Assert-NcmNotRunning {
    # Avoid migration or simultaneous instance on this computer.
    if (Get-Process -Name 'ncm' -ErrorAction SilentlyContinue) {
        throw 'NCM is running. Stop the Windows Service or close the foreground NCM process, then run setup again.'
    }
}
