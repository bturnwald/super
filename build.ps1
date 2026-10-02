# build.ps1 - Build, run, or package the BAS Supervisor
#
# The cloud API URL and version are injected at compile time via Go ldflags so
# they never appear as literals in source. Update $CloudURL below when the
# API Gateway URL changes.
#
# USAGE:
#   .\build.ps1                          # dev build — API only, NO embedded dashboard
#   .\build.ps1 -Run                     # go run with the same ldflags (dev)
#   .\build.ps1 -Run -Data .\data        # go run, local data dir
#   .\build.ps1 -Release                 # build the frontend and embed it (distributable)
#   .\build.ps1 -Release -Package        # ...and zip it with the installer
#   .\build.ps1 -Release -Version 0.2.0
#
#   # publish that zip to S3 for later download (implies -Package)
#   .\build.ps1 -Release -Publish -Version 0.2.0
#   .\build.ps1 -Release -Publish -Version 0.2.0 -Channel stable
#   .\build.ps1 -Release -Publish -Version 0.2.0 -Force    # re-publish an existing version
#
# Dev vs release is a build tag, not a flag on the binary:
#   - a dev build has no dashboard embedded at all (Vite serves it at :5174)
#   - a release build embeds web/dist and will not compile without it
# There is deliberately no third state where a binary claims to have a UI and
# does not.
#
# Injected at compile time:
#   bas-supervisor/internal/api.cloudAuthBaseURL          (runtime dashboard login)
#   bas-supervisor/internal/api/activate.cloudBaseURL     (activation wizard)
#   bas-supervisor/internal/license.heartbeatCloudURL     (cloud heartbeat)
#   bas-supervisor/internal/license.platformVersion       (reported to cloud + /health)

param(
    [string]$Output   = "supervisor.exe",
    [string]$CloudURL = "https://lnu35ie6sb.execute-api.us-east-2.amazonaws.com",
    [string]$Version  = "alpha-0.1",
    [string]$Data     = "",
    [switch]$Run,
    [switch]$Release,
    [switch]$Package,
    [switch]$Publish,
    [string]$Channel = "beta",
    [string]$AwsProfile = "ecologik",
    [string]$Bucket  = "",
    [switch]$Force
)

$ErrorActionPreference = "Stop"
$repo    = $PSScriptRoot
$webDist = Join-Path $repo "web\dist"
$embedDir = Join-Path $repo "cmd\supervisor\dist"

$ldflags = (
    "-X bas-supervisor/internal/api.cloudAuthBaseURL=$CloudURL",
    "-X bas-supervisor/internal/api/activate.cloudBaseURL=$CloudURL",
    "-X bas-supervisor/internal/license.heartbeatCloudURL=$CloudURL",
    "-X bas-supervisor/internal/license.platformVersion=$Version"
) -join " "

# Invoke-Native runs an external program and decides success from its exit code
# alone.
#
# Windows PowerShell 5.1 turns anything a native command writes to stderr into
# an ErrorRecord, and with $ErrorActionPreference = "Stop" that aborts the
# script even when the program exited 0. vite prints its chunk-size warning to
# stderr on every build, so without this a perfectly good frontend build kills
# the release. Exit codes are the only signal worth trusting here.
function Invoke-Native {
    param(
        [Parameter(Mandatory)][string]$Exe,
        [string[]]$Arguments = @(),
        [Parameter(Mandatory)][string]$What
    )
    $previous = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    try {
        & $Exe @Arguments
    } finally {
        $ErrorActionPreference = $previous
    }
    if ($LASTEXITCODE -ne 0) { throw "$What failed with exit code $LASTEXITCODE" }
}

# Set-Utf8NoBom writes text without a byte-order mark.
#
# PowerShell 5.1's `Set-Content -Encoding utf8` emits a BOM, and a BOM in front
# of a JSON document breaks strict parsers — Go's encoding/json and Python's
# json both refuse it. These manifests are written to be read by exactly those,
# so the BOM has to go.
function Set-Utf8NoBom([string]$Path, [string]$Text) {
    [System.IO.File]::WriteAllText($Path, $Text, (New-Object System.Text.UTF8Encoding($false)))
}

# Invoke-NativeCapture is Invoke-Native for commands whose stdout we need to
# parse rather than show. Same reasoning about stderr; returns the captured
# output and leaves the exit code in $LASTEXITCODE for the caller to judge.
function Invoke-NativeCapture {
    param(
        [Parameter(Mandatory)][string]$Exe,
        [string[]]$Arguments = @()
    )
    $previous = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    try {
        $out = & $Exe @Arguments 2>$null
    } finally {
        $ErrorActionPreference = $previous
    }
    if ($null -eq $out) { return "" }
    return ($out -join "`n")
}

# Get-BuildInfo asks the binary what it is, rather than repeating the build
# parameters here. The published manifest and the shipped exe then cannot
# disagree about version, schema version, or which cloud it points at — which
# they would the moment someone edited one of the two by hand.
function Get-BuildInfo([string]$Exe) {
    $json = Invoke-NativeCapture -Exe $Exe -Arguments @("-version")
    if ($LASTEXITCODE -ne 0 -or -not $json) {
        throw "could not read build info from $Exe (does this build support -version?)"
    }
    return $json | ConvertFrom-Json
}

function Resolve-ReleasesBucket {
    if ($Bucket) { return $Bucket }

    $json = Invoke-NativeCapture -Exe "aws" -Arguments @(
        "cloudformation", "describe-stacks",
        "--stack-name", "StratumReleases",
        "--profile", $AwsProfile,
        "--output", "json"
    )
    if ($LASTEXITCODE -ne 0 -or -not $json) {
        throw ("Could not resolve the releases bucket from the StratumReleases stack " +
               "(profile '$AwsProfile'). Deploy it with 'cdk deploy StratumReleases' from " +
               "cloud/backend, or pass -Bucket <name> to publish somewhere else.")
    }
    $outputs = ($json | ConvertFrom-Json).Stacks[0].Outputs
    $match = $outputs | Where-Object { $_.OutputKey -eq "ReleasesBucketName" }
    if (-not $match) { throw "StratumReleases stack has no ReleasesBucketName output." }
    return $match.OutputValue
}

function Test-S3Object([string]$BucketName, [string]$Key) {
    $null = Invoke-NativeCapture -Exe "aws" -Arguments @(
        "s3api", "head-object",
        "--bucket", $BucketName, "--key", $Key,
        "--profile", $AwsProfile
    )
    return ($LASTEXITCODE -eq 0)
}

function Send-S3Object([string]$Path, [string]$BucketName, [string]$Key, [string]$ContentType, [string]$CacheControl) {
    $args = @(
        "s3", "cp", $Path, "s3://$BucketName/$Key",
        "--profile", $AwsProfile,
        "--content-type", $ContentType,
        "--only-show-errors"
    )
    if ($CacheControl) { $args += @("--cache-control", $CacheControl) }
    Invoke-Native -Exe "aws" -Arguments $args -What "aws s3 cp $Key"
}

function Build-Frontend {
    Write-Host "Building dashboard (npm run build)..."
    # npm.cmd rather than npm: the latter resolves to npm.ps1, which adds its
    # own layer of the stderr problem above.
    $npm = "npm.cmd"
    if (-not (Get-Command $npm -ErrorAction SilentlyContinue)) { $npm = "npm" }

    Push-Location (Join-Path $repo "web")
    try {
        Invoke-Native -Exe $npm -Arguments @("run", "build") -What "npm run build"
    } finally {
        Pop-Location
    }
}

function Sync-EmbeddedDist {
    # Rebuild the staging dir from scratch. Vite emits content-hashed asset
    # names, so copying over the top would accumulate every asset from every
    # previous build inside the binary.
    if (Test-Path $embedDir) { Remove-Item -Recurse -Force $embedDir }
    New-Item -ItemType Directory -Force -Path $embedDir | Out-Null

    if (-not (Test-Path $webDist)) { throw "web\dist not found - the frontend build produced no output" }
    Copy-Item -Recurse -Force (Join-Path $webDist "*") $embedDir

    # Guard against embedding an empty or half-built dashboard. This is the
    # check that would have caught the placeholder shipping as a release.
    $index = Join-Path $embedDir "index.html"
    if (-not (Test-Path $index)) { throw "no index.html staged in cmd\supervisor\dist" }

    $indexText = Get-Content $index -Raw
    if ($indexText -match "placeholder") {
        throw "staged index.html looks like a placeholder, not a real build"
    }
    if ($indexText.Length -lt 200) {
        throw "staged index.html is only $($indexText.Length) bytes - that is not a Vite build"
    }

    $assetCount = (Get-ChildItem -Recurse -File $embedDir | Measure-Object).Count
    if ($assetCount -lt 2) {
        throw "only $assetCount file(s) staged - expected index.html plus hashed assets"
    }
    Write-Host "  Staged $assetCount file(s) for embedding"
}

function Build-Binary([bool]$IsRelease) {
    $buildArgs = @("build", "-ldflags", $ldflags, "-o", $Output)
    if ($IsRelease) { $buildArgs += @("-tags", "release") }
    $buildArgs += "./cmd/supervisor"

    Invoke-Native -Exe "go" -Arguments $buildArgs -What "go build"
}

# ---- Publish ------------------------------------------------------------------

# Publish-Release uploads one build to S3 under an immutable, version-addressed
# key, then moves a per-channel pointer at it.
#
# Two properties matter more than anything else here:
#
#   Versions are immutable. Republishing over a version some tester already
#   downloaded turns every bug report about it into a guess — you no longer know
#   what bytes they are running. The overwrite check is the whole point of this
#   function; -Force exists for the case where you published a build nobody has
#   fetched yet and want the version string back.
#
#   The manifest is a pointer, not a copy. Promoting a build to a channel is a
#   tiny JSON write, and rolling back is writing the previous version into it —
#   no re-upload, and the old build is still exactly where it was.
function Publish-Release {
    param(
        [Parameter(Mandatory)][string]$Zip,
        [Parameter(Mandatory)]$Info,
        [Parameter(Mandatory)][string]$BuiltAt
    )

    if (-not (Get-Command "aws" -ErrorAction SilentlyContinue)) {
        throw "the AWS CLI is not on PATH - install it to publish"
    }

    $bucketName = Resolve-ReleasesBucket
    $zipName    = Split-Path $Zip -Leaf
    $prefix     = "releases/$Version"
    $zipKey     = "$prefix/$zipName"

    Write-Host ""
    Write-Host "Publishing to s3://$bucketName/$prefix/"
    Write-Host "  Channel : $Channel"
    Write-Host "  Profile : $AwsProfile"

    if (Test-S3Object $bucketName $zipKey) {
        if (-not $Force) {
            throw ("$zipKey already exists. Published versions are immutable - bump " +
                   "-Version, or pass -Force if you are certain nobody has downloaded this one.")
        }
        Write-Host "  Overwriting existing $Version (-Force)" -ForegroundColor Yellow
    }

    $sha = (Get-FileHash $Zip -Algorithm SHA256).Hash.ToLower()
    $size = (Get-Item $Zip).Length

    # Checksum as a sibling object so a download can be verified with nothing
    # but the two files, and so the future auto-updater has something to check
    # before it swaps a binary.
    $shaFile = "$Zip.sha256"
    "$sha  $zipName" | Set-Content $shaFile -Encoding ascii

    $manifest = [ordered]@{
        channel        = $Channel
        version        = $Info.version
        key            = $zipKey
        filename       = $zipName
        sha256         = $sha
        size_bytes     = $size
        schema_version = $Info.schema_version
        cloud_url      = $Info.cloud_url
        platform       = $Info.platform
        released_at    = $BuiltAt
    }
    $manifestFile = Join-Path $repo "release\$Channel.json"
    Set-Utf8NoBom $manifestFile ($manifest | ConvertTo-Json)

    Send-S3Object $Zip         $bucketName $zipKey                    "application/zip" ""
    Send-S3Object $shaFile     $bucketName "$zipKey.sha256"           "text/plain"      ""
    Send-S3Object $manifestFile $bucketName "$prefix/manifest.json"   "application/json" ""
    # The channel pointer is the only mutable object here, so it must not be
    # cached - a stale pointer means a tester downloads a build you have already
    # replaced.
    Send-S3Object $manifestFile $bucketName "manifests/$Channel.json" "application/json" "no-cache"

    Write-Host ""
    Write-Host "Published $($Info.version) to channel '$Channel'" -ForegroundColor Green
    Write-Host "  Object   : s3://$bucketName/$zipKey"
    Write-Host "  SHA-256  : $sha"
    Write-Host "  Size     : $([math]::Round($size / 1MB, 1)) MB"
    Write-Host "  Schema   : $($Info.schema_version)"
    Write-Host ""
    Write-Host "The bucket is private. To hand this to a tester today:"
    Write-Host "  aws s3 presign s3://$bucketName/$zipKey --expires-in 604800 --profile $AwsProfile"
}

# ---- Run (dev) ----------------------------------------------------------------

if ($Run) {
    $runArgs = @("run", "-ldflags", $ldflags, "./cmd/supervisor")
    if ($Data) { $runArgs += @("-data", $Data) }
    Write-Host "Running supervisor (dev)"
    Write-Host "  Cloud URL : $CloudURL"
    Write-Host "  Version   : $Version"
    Write-Host "  Dashboard : served by Vite - run 'npm run dev' in web\ and use http://localhost:5174"
    # Not Invoke-Native: this is the foreground process for the session and its
    # log goes to stderr, so it must not be treated as failure output.
    $ErrorActionPreference = "Continue"
    & go @runArgs
    exit $LASTEXITCODE
}

# ---- Release ------------------------------------------------------------------

if ($Publish) {
    if (-not $Release) {
        throw "-Publish requires -Release. There is no point publishing a build with no dashboard in it."
    }
    # You cannot publish what was not packaged.
    $Package = $true
}

if ($Release) {
    Write-Host "Building RELEASE $Output"
    Write-Host "  Cloud URL : $CloudURL"
    Write-Host "  Version   : $Version"

    Build-Frontend
    Sync-EmbeddedDist
    Build-Binary $true

    $size = [math]::Round((Get-Item $Output).Length / 1MB, 1)
    Write-Host "Done - $Output ($size MB, dashboard embedded)"

    if ($Package) {
        $stage = Join-Path $repo "release\stratum-$Version"
        if (Test-Path $stage) { Remove-Item -Recurse -Force $stage }
        New-Item -ItemType Directory -Force -Path $stage | Out-Null

        Copy-Item $Output (Join-Path $stage "supervisor.exe")
        Copy-Item (Join-Path $repo "scripts\install.ps1")   $stage
        Copy-Item (Join-Path $repo "scripts\uninstall.ps1") $stage
        Copy-Item (Join-Path $repo "docs\install.md")       (Join-Path $stage "INSTALL.md")

        # Ask the binary what it is rather than restating the build parameters.
        $info = Get-BuildInfo (Join-Path $stage "supervisor.exe")
        $builtAt = (Get-Date).ToUniversalTime().ToString("o")

        $versionDoc = [ordered]@{
            version        = $info.version
            schema_version = $info.schema_version
            cloud_url      = $info.cloud_url
            go             = $info.go
            platform       = $info.platform
            built_at       = $builtAt
        }
        Set-Utf8NoBom (Join-Path $stage "version.json") ($versionDoc | ConvertTo-Json)

        if ($info.version -ne $Version) {
            throw "binary reports version '$($info.version)' but -Version was '$Version' - ldflags did not take"
        }

        $zip = Join-Path $repo "release\stratum-$Version.zip"
        if (Test-Path $zip) { Remove-Item -Force $zip }
        Compress-Archive -Path (Join-Path $stage "*") -DestinationPath $zip
        Write-Host "Packaged - $zip"

        if ($Publish) {
            Publish-Release -Zip $zip -Info $info -BuiltAt $builtAt
        }
    }
    exit 0
}

# ---- Dev build ----------------------------------------------------------------

Write-Host "Building $Output (development)"
Write-Host "  Cloud URL : $CloudURL"
Write-Host "  Version   : $Version"
Build-Binary $false
Write-Host "Done - $Output"
Write-Host ""
Write-Host "WARNING: this is a development build with NO dashboard embedded." -ForegroundColor Yellow
Write-Host "         It serves the API only. Use 'npm run dev' in web\ alongside it," -ForegroundColor Yellow
Write-Host "         or run '.\build.ps1 -Release' to produce a distributable binary." -ForegroundColor Yellow
