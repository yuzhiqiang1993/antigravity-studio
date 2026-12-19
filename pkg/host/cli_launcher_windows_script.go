package host

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// The CMD entry is ASCII. Paths live in a UTF-8 BOM PowerShell companion so the
// user's active console code page is neither relied on nor changed.
func buildWindowsCliLauncherEntry() string {
	return "@echo off\r\nrem " + cliLauncherMarker + "\r\nsetlocal DisableDelayedExpansion\r\npowershell.exe -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File \"%~f0.ps1\" %*\r\nexit /b %errorlevel%\r\n"
}

func buildWindowsCliLauncherHelper(executable, receipt string, port int) string {
	literal := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }
	endpoint := model.LoopbackHTTPURL(port)
	return "\ufeff# " + cliLauncherMarker + "\n" + fmt.Sprintf(`$ErrorActionPreference = 'Stop'
try {
 $receipt = Get-Content -Raw -LiteralPath %s -ErrorAction Stop | ConvertFrom-Json -ErrorAction Stop
 if ($receipt.schema_version -ne 1 -or $receipt.cliEndpoint -cne %s) { throw 'CLI integration disabled' }
 $realAgy = %s
 if (-not (Test-Path -LiteralPath $realAgy -PathType Leaf)) { throw 'CLI executable missing' }
 $psi = New-Object System.Diagnostics.ProcessStartInfo
 $psi.UseShellExecute = $false
 $psi.WorkingDirectory = (Get-Location).ProviderPath
 foreach ($key in @('ANTIGRAVITY_LS_ADDRESS','ANTIGRAVITY_CSRF_TOKEN','ANTIGRAVITY_AGENT','ANTIGRAVITY_AGENTAPI_EXE')) { $psi.EnvironmentVariables.Remove($key) }
 $psi.EnvironmentVariables['CLOUD_CODE_URL'] = %s
 if ([System.IO.Path]::GetExtension($realAgy) -ieq '.cmd') {
  $psi.FileName = [System.IO.Path]::Combine($env:SystemRoot, 'System32\cmd.exe')
  $psi.EnvironmentVariables['STUDIO_REAL_AGY'] = $realAgy
  $command = '"%%STUDIO_REAL_AGY%%"'
  for ($i = 0; $i -lt $args.Count; $i++) {
   $arg = [string]$args[$i]
   if ($arg.Contains('"') -or $arg.Contains([char]13) -or $arg.Contains([char]10)) { throw 'CMD CLI entry cannot safely forward quotes or newlines; configure agy.exe instead' }
   if ($arg.Length -eq 0) { $command += ' ""'; continue }
   $key = 'STUDIO_CLI_ARG_' + $i
   $psi.EnvironmentVariables[$key] = $arg
   $command += ' "%%' + $key + '%%"'
  }
  # Values are expanded once by the child CMD, with delayed expansion disabled.
  # Percent signs, exclamation marks and metacharacters in their values stay data.
  $psi.Arguments = '/d /v:off /s /c "' + $command + '"'
 } else {
  $psi.FileName = $realAgy
  $quoted = foreach ($arg in $args) {
   $value = [string]$arg
   $value = [regex]::Replace($value, '(\\*)"', '$1$1\"')
   $value = [regex]::Replace($value, '(\\+)$', '$1$1')
   '"' + $value + '"'
  }
  $psi.Arguments = $quoted -join ' '
 }
 $process = [System.Diagnostics.Process]::Start($psi)
 try { $process.WaitForExit(); $code = $process.ExitCode } finally { $process.Dispose() }
 exit $code
} catch {
 [Console]::Error.WriteLine('[Studio] ' + $_.Exception.Message)
 exit 1
}
`, literal(receipt), literal(endpoint), literal(executable), literal(endpoint))
}
