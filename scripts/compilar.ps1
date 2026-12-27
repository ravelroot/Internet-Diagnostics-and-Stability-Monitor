param([switch]$SemTestes)

$ErrorActionPreference = 'Stop'
$raiz = Split-Path $PSScriptRoot -Parent
Push-Location $raiz
try {
    $versao = (Get-Content VERSION -Raw).Trim()
    $saida = "dist/Sismo-$versao.exe"

    if (-not $SemTestes) {
        go vet ./...
        if ($LASTEXITCODE -ne 0) { throw 'go vet encontrou problemas.' }
        go test ./...
        if ($LASTEXITCODE -ne 0) { throw 'Os testes falharam.' }
    }

    New-Item dist -ItemType Directory -Force | Out-Null
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=$versao" -o $saida ./cmd/sismo
    if ($LASTEXITCODE -ne 0) { throw 'A compilacao falhou.' }

    $codigo = (Get-FileHash $saida -Algorithm SHA256).Hash.ToLower()
    "$codigo  Sismo-$versao.exe" | Set-Content "$saida.sha256" -Encoding ascii
    Write-Host "$saida"
    Write-Host "SHA-256 $codigo"
}
finally {
    Remove-Item Env:CGO_ENABLED, Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue
    Pop-Location
}
