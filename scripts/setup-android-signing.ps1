#Requires -Version 5.1

$ErrorActionPreference = 'Stop'
$repo = 'github.com/samedozturk/BarbershopCustomerManagement'
$keyName = 'berber-test.p12'
$keyAlias = 'berber-test'
$fingerprintName = 'ANDROID_SIGNER_SHA256'
$requiredSecrets = @('ANDROID_KEYSTORE_BASE64', 'ANDROID_KEYSTORE_PASSWORD')

$gh = (Get-Command gh -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source
$keytool = (Get-Command keytool -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source
if (!$gh -or !$keytool) {
    throw 'GitHub CLI (gh) and Java (keytool) are required. See README.md.'
}

function Invoke-GitHub {
    $result = & $gh @args
    if ($LASTEXITCODE -ne 0) { throw 'GitHub command failed. Check your login and repository permissions.' }
    return $result
}

function Set-GitHubSecret([string] $Name, [string] $Value) {
    $config = New-Object System.Diagnostics.ProcessStartInfo
    $config.FileName = $gh
    $config.Arguments = "secret set $Name --repo $repo"
    $config.UseShellExecute = $false
    $config.RedirectStandardInput = $true
    $config.EnvironmentVariables.Remove('GH_DEBUG')
    $process = [System.Diagnostics.Process]::Start($config)
    try {
        $bytes = [System.Text.Encoding]::UTF8.GetBytes($Value)
        try {
            $process.StandardInput.BaseStream.Write($bytes, 0, $bytes.Length)
        } finally {
            [Array]::Clear($bytes, 0, $bytes.Length)
            $process.StandardInput.BaseStream.Close()
        }
        $process.WaitForExit()
        if ($process.ExitCode -ne 0) { throw "Could not save $Name in GitHub Actions." }
    } finally {
        $process.Dispose()
    }
}

function Get-SigningFingerprint([string] $Password) {
    $config = New-Object System.Diagnostics.ProcessStartInfo
    $config.FileName = $keytool
    $config.WorkingDirectory = $signingDir
    $config.Arguments = "-exportcert -keystore $keyName -storetype PKCS12 -alias $keyAlias -storepass:env BERBER_KEYTOOL_PASSWORD"
    $config.UseShellExecute = $false
    $config.RedirectStandardOutput = $true
    $config.EnvironmentVariables['BERBER_KEYTOOL_PASSWORD'] = $Password
    try {
        $process = [System.Diagnostics.Process]::Start($config)
    } finally {
        $config.EnvironmentVariables.Remove('BERBER_KEYTOOL_PASSWORD')
    }
    try {
        $sha256 = [System.Security.Cryptography.SHA256]::Create()
        try {
            $digest = $sha256.ComputeHash($process.StandardOutput.BaseStream)
        } finally {
            $sha256.Dispose()
        }
        $process.WaitForExit()
        if ($process.ExitCode -ne 0) { throw 'Could not read the certificate. Check the keystore password and alias.' }
        return [BitConverter]::ToString($digest).Replace('-', '').ToLowerInvariant()
    } finally {
        $process.Dispose()
    }
}

& $gh auth status --hostname github.com *> $null
if ($LASTEXITCODE -ne 0) {
    Invoke-GitHub auth login --hostname github.com --web
}

$repoInfo = Invoke-GitHub api repos/samedozturk/BarbershopCustomerManagement --hostname github.com | ConvertFrom-Json
if ($repoInfo.id -ne 1444274582 -or $repoInfo.permissions.admin -isnot [bool] -or !$repoInfo.permissions.admin) {
    throw 'Check the BarbershopCustomerManagement repository ID and your admin permissions.'
}

function Get-PublishedFingerprint {
    $variables = Invoke-GitHub variable list --repo $repo --json name,value | ConvertFrom-Json
    return ($variables | Where-Object { $_.name -eq $fingerprintName }).value
}

$existingFingerprint = Get-PublishedFingerprint
$existingSecrets = Invoke-GitHub secret list --repo $repo --app actions --json name --jq '.[].name'
if (!$existingFingerprint -and ($existingSecrets | Where-Object { $_ -in $requiredSecrets })) {
    throw 'Signing secrets already exist without a certificate fingerprint. Verify their original key before continuing.'
}

$signingDir = Join-Path ([Environment]::GetFolderPath('UserProfile')) '.berber-signing'
$repoRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..')).TrimEnd([IO.Path]::DirectorySeparatorChar)
if ($signingDir -eq $repoRoot -or $signingDir.StartsWith(
    $repoRoot + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'Move this repository outside the signing directory before creating the keystore.'
}
$keyPath = Join-Path $signingDir $keyName
if (!(Test-Path -LiteralPath $keyPath) -and $existingFingerprint) {
    throw "Restore the original encrypted keystore to $keyPath. Generating a new key would break Android updates."
}
if (!(Test-Path -LiteralPath $signingDir)) {
    New-Item -ItemType Directory -Path $signingDir | Out-Null
}
if (!(Test-Path -LiteralPath $signingDir -PathType Container) -or
    ((Get-Item -LiteralPath $signingDir -Force).Attributes -band [IO.FileAttributes]::ReparsePoint)) {
    throw 'The signing directory must be a local directory, without a symbolic link or junction.'
}

if (!(Test-Path -LiteralPath $keyPath)) {
    Write-Host 'Choose a strong unique password for your new Android signing key.'
    & $keytool -genkeypair -keystore $keyPath -storetype PKCS12 -alias $keyAlias `
        -keyalg RSA -keysize 3072 -validity 10000 -dname 'CN=Berber Yonetimi Android Test'
    if ($LASTEXITCODE -ne 0) { throw 'Keystore creation failed.' }
}
if (!(Test-Path -LiteralPath $keyPath -PathType Leaf) -or
    ((Get-Item -LiteralPath $keyPath -Force).Attributes -band [IO.FileAttributes]::ReparsePoint)) {
    throw 'The keystore must be a regular local file.'
}

$securePassword = Read-Host 'Enter the keystore password to verify it and save it to GitHub' -AsSecureString
try {
    if ($securePassword.Length -eq 0) { throw 'The keystore password is required.' }
    $pointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($securePassword)
    try {
        $password = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($pointer)
        $fingerprint = Get-SigningFingerprint $password
        $currentFingerprint = Get-PublishedFingerprint
        if ($currentFingerprint -and $currentFingerprint -ne $fingerprint) {
            throw 'GitHub is pinned to a different Android signing certificate. No signing settings were changed.'
        }
        if (!$currentFingerprint) {
            Invoke-GitHub variable set $fingerprintName --repo $repo --body $fingerprint
        }
        if ((Get-PublishedFingerprint) -ne $fingerprint) {
            throw 'Could not verify the GitHub signing certificate fingerprint.'
        }

        $keyBytes = [IO.File]::ReadAllBytes($keyPath)
        try {
            Set-GitHubSecret 'ANDROID_KEYSTORE_BASE64' ([Convert]::ToBase64String($keyBytes))
            Set-GitHubSecret 'ANDROID_KEYSTORE_PASSWORD' $password
        } finally {
            [Array]::Clear($keyBytes, 0, $keyBytes.Length)
        }
        $savedSecrets = Invoke-GitHub secret list --repo $repo --app actions --json name --jq '.[].name'
        if (@($requiredSecrets | Where-Object { $_ -notin $savedSecrets }).Count -ne 0) {
            throw 'GitHub did not list both signing secrets after upload.'
        }
    } finally {
        $password = $null
        [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($pointer)
    }
} finally {
    $securePassword.Dispose()
}

Write-Host 'Android signing is ready.'
Write-Host "Back up the encrypted keystore separately: $keyPath"
Write-Host "Certificate SHA-256: $fingerprint"
