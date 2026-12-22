# Packs the executables in dist/ into dist/release/hyperv-tweezers-mcp-VERSION-windows-amd64.zip with the
# documents and the licenses of what they contain, and writes SHA256SUMS. "make release" builds first and then runs this.
param([Parameter(Mandatory)][ValidatePattern('^[0-9A-Za-z._-]+$')][string]$Version)
Set-StrictMode -Version 3
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true

$root = Split-Path $PSScriptRoot
$name = "hyperv-tweezers-mcp-$Version-windows-amd64"
$release = Join-Path $root 'dist/release'
$stage = Join-Path $release $name
if (Test-Path $release) { Remove-Item $release -Recurse -Force }
$licenses = New-Item -ItemType Directory (Join-Path $stage 'licenses')

foreach ($file in 'dist/tweezers.exe', 'dist/tweezers-worker.exe', 'README.md', 'LICENSE', 'SECURITY.md') {
    Copy-Item (Join-Path $root $file) $stage
}
# The documents keep their paths, so that their relative links work. docs/prompts is left out.
$docs = New-Item -ItemType Directory (Join-Path $stage 'docs')
foreach ($item in 'docs/README.md', 'docs/ja', 'docs/en') {
    Copy-Item (Join-Path $root $item) $docs -Recurse
}

function Copy-License([string]$Directory, [string]$Name) {
    $files = @(Get-ChildItem $Directory -File | Where-Object Name -Match '^(LICENSE|COPYING|NOTICE|THIRD-?PARTY-?NOTICES)')
    if (-not $files) { throw "no license in $Directory" }
    $target = New-Item -ItemType Directory (Join-Path $licenses ($Name -replace '[^0-9A-Za-z._-]', '_'))
    $files | Copy-Item -Destination $target
}

Push-Location $root
try {
    Copy-License (go env GOROOT) 'go'
    go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Dir}}{{end}}{{end}}' ./cmd/tweezers |
        Where-Object { $_ } | Sort-Object -Unique | ForEach-Object {
            $module, $dir = $_ -split '\|', 2
            Copy-License $dir $module
        }
    # The worker contains the .NET runtime and these packages; the assets file tells which versions.
    $assets = Get-Content worker/obj/project.assets.json -Raw | ConvertFrom-Json -AsHashtable
    $packages = @($assets.packageFolders.Keys)[0]
    $used = @($assets.libraries.Keys | Where-Object { $_ -match '^System\.(Management|CodeDom)/' })
    $runtime = $assets.project.frameworks.Values.downloadDependencies | Where-Object name -EQ 'Microsoft.NETCore.App.Runtime.win-x64'
    $used += "$($runtime.name)/$(($runtime.version -split '[\[\], ]+' | Where-Object { $_ })[0])"
    foreach ($package in $used) { Copy-License (Join-Path $packages $package.ToLowerInvariant()) ($package -replace '/', '-') }
} finally {
    Pop-Location
}

$zip = "$stage.zip"
Compress-Archive -Path $stage -DestinationPath $zip
Remove-Item $stage -Recurse -Force
$hash = (Get-FileHash $zip -Algorithm SHA256).Hash.ToLowerInvariant()
[IO.File]::WriteAllText((Join-Path $release 'SHA256SUMS'), "$hash  $name.zip`n")
Write-Output "$hash  $name.zip"

