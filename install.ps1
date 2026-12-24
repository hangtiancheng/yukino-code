#Requires -Version 5.1

[CmdletBinding(PositionalBinding = $false)]
param(
	[ValidateNotNullOrEmpty()][string]$Version = "",
	[ValidateNotNullOrEmpty()][string]$Tag = "",
	[switch]$Uninstall,
	[switch]$Alpha,
	[switch]$Beta,
	[switch]$Rc,
	[switch]$Canary,
	[switch]$Nightly,
	[switch]$Dev,
	[switch]$Help
)

$ErrorActionPreference = "Stop"

$Package = "@yukino.js/yukino"
$NodeRequirement = "22.19+ on the 22.x line or 24+"

function Write-Info([string]$Message) { Write-Host "[info]  $Message" -ForegroundColor Cyan }
function Write-WarnMsg([string]$Message) { Write-Host "[warn]  $Message" -ForegroundColor Yellow }
function Write-Err([string]$Message) { Write-Host "[err]  $Message" -ForegroundColor Red }
function Write-Ok([string]$Message) { Write-Host "[ok]  $Message" -ForegroundColor Green }

function Stop-Installer([string]$Message) {
	Write-Err $Message
	throw $Message
}

$Options = @("Version", "Tag", "Uninstall", "Alpha", "Beta", "Rc", "Canary", "Nightly", "Dev", "Help")
$Selected = @(foreach ($Option in $Options) {
	if ($PSBoundParameters[$Option]) { $Option }
})
if ($Selected.Count -gt 1) { Stop-Installer "Choose only one option. See -Help." }

if ($Help) {
	Write-Host @"
Usage: .\install.ps1 [-Version X.Y.Z | -Tag NAME | -Uninstall]

  No options    Install $Package@latest globally with npm
  -Version      Pin a release, optionally prefixed with v
  -Tag          Select a published npm dist-tag
  -Alpha, -Beta, -Rc, -Canary, -Nightly, -Dev
                Shortcuts for the corresponding dist-tags
  -Uninstall    Remove the npm package and keep user data
  -Help         Show this help

Requires Node.js $NodeRequirement and npm.
"@
	return
}

$Target = "latest"
if ($Version) {
	$Target = $Version -creplace '^v', ''
	if ($Target -cnotmatch '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?\z') {
		Stop-Installer "Expected -Version X.Y.Z with optional prerelease and build metadata."
	}
}
elseif ($Tag) {
	if ($Tag -cnotmatch '^[a-zA-Z_][a-zA-Z0-9._-]*\z') { Stop-Installer "Invalid npm dist-tag. See -Help." }
	$Target = $Tag
}
elseif ($Selected.Count -eq 1 -and !$Uninstall) {
	$Target = $Selected[0].ToLowerInvariant()
}

$Npm = if ($env:OS -eq "Windows_NT") { "npm.cmd" } else { "npm" }
if (!(Get-Command $Npm -ErrorAction SilentlyContinue)) {
	Stop-Installer "npm not found. Install Node.js with npm from https://nodejs.org/"
}

if ($Uninstall) {
	& $Npm uninstall -g $Package
	if ($LASTEXITCODE -ne 0) { Stop-Installer "npm uninstall failed with exit code $LASTEXITCODE" }
	Write-Ok "Yukino uninstalled. User data retained."
	return
}

if (!(Get-Command node -ErrorAction SilentlyContinue)) {
	Stop-Installer "Node.js not found. Install Node.js $NodeRequirement from https://nodejs.org/"
}
& node -e "const [major,minor]=process.versions.node.split('.').map(Number); if (!(major >= 24 || (major === 22 && minor >= 19)) || typeof require('node:module').registerHooks !== 'function') process.exit(1)"
if ($LASTEXITCODE -ne 0) { Stop-Installer "Yukino requires Node.js $NodeRequirement." }

Write-Info "Installing $Package@$Target globally..."
& $Npm install -g "$Package@$Target" --registry=https://registry.npmjs.org/
if ($LASTEXITCODE -ne 0) { Stop-Installer "npm install failed with exit code $LASTEXITCODE" }

$ConfigDir = Join-Path $HOME ".yukino"
$ConfigFile = Join-Path $ConfigDir "config.yaml"
$DefaultConfig = @'
permission_mode: default
providers: []
default_provider: 0
enable_memory: false
enable_coordinator_mode: false
code_mode:
  mode: off
  inline_budget: 12000
mcp_servers: []
hooks: []
sandbox:
  enabled: false
  auto_allow: false
  network_enabled: true
'@
$DefaultConfig | & node -e "
const fs = require('node:fs');
const [dir, file] = process.argv.slice(1);
fs.mkdirSync(dir, {recursive: true, mode: 0o700});
if (!fs.lstatSync(dir).isDirectory()) throw Error('Expected a real directory: ' + dir);
const existing = fs.lstatSync(file, {throwIfNoEntry: false});
if (existing) {
  if (!existing.isFile()) throw Error('Expected a regular file: ' + file);
  console.log('Keeping existing config at ' + file);
} else {
  fs.writeFileSync(file, fs.readFileSync(0), {flag: 'wx', mode: 0o600});
  console.log('Wrote default config to ' + file);
}
" $ConfigDir $ConfigFile
if ($LASTEXITCODE -ne 0) { Stop-Installer "Installed Yukino but could not initialize $ConfigFile." }

if (Get-Command yukino -ErrorAction SilentlyContinue) {
	Write-Ok "Run 'yukino' to start. Use /login to configure a provider."
}
else {
	Write-WarnMsg "Installed Yukino. Check 'npm prefix -g' and add the global executable directory to PATH."
}
