$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'NCM-Common.ps1')
try {
    Assert-NcmNotRunning
    $exe = Join-Path $PSScriptRoot 'ncm.exe'
    Initialize-Ncm $exe $PSScriptRoot (Join-Path $PSScriptRoot 'config.example.json')
    Write-Host 'Portable NCM setup complete. Configuration and data remain in this folder.' -ForegroundColor Green
    if (Ask-YesNo 'Start NCM now in this console?') {
        Set-Location -LiteralPath $PSScriptRoot
        Invoke-Ncm $exe @('-config',(Join-Path $PSScriptRoot 'config.json'))
    } else {
        Write-Host 'Run Start-NCM.cmd when ready.'
    }
} catch {
    Write-Host $_.Exception.Message -ForegroundColor Red
    exit 1
}
