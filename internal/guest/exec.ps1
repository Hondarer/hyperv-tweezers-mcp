# Runs on the host in Windows PowerShell 5.1. Reads one line from standard input and writes one line to
# standard output, both Base64 of UTF-8 JSON: they stay intact whatever the console encoding is, and the
# password never appears on a command line.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$utf8 = New-Object Text.UTF8Encoding $false
$in = $utf8.GetString([Convert]::FromBase64String([Console]::In.ReadLine())) | ConvertFrom-Json
try {
    $secure = New-Object Security.SecureString
    foreach ($c in $in.password.ToCharArray()) { $secure.AppendChar($c) }
    $credential = New-Object Management.Automation.PSCredential $in.user, $secure
    $r = Invoke-Command -VMId ([guid]$in.vm) -Credential $credential -ArgumentList $in.script, $in.limit -ScriptBlock {
        param($script, $limit)
        $ProgressPreference = 'SilentlyContinue'
        $global:LASTEXITCODE = $null
        $errors = New-Object Collections.ArrayList
        $failed = $false
        $out = try {
            & ([scriptblock]::Create($script)) 2>&1 | ForEach-Object {
                if ($_ -isnot [Management.Automation.ErrorRecord]) { $_ }
                # Lines that a program wrote to standard error arrive as error records too.
                elseif ($_.FullyQualifiedErrorId -like 'NativeCommandError*') { $null = $errors.Add($_.Exception.Message) }
                else { $null = $errors.Add(($_ | Out-String).Trim()) }
            } | Out-String -Width 500
        } catch { $failed = $true; $null = $errors.Add(($_ | Out-String).Trim()) }
        $cut = { param($s) if ($s.Length -gt $limit) { $s.Substring(0, $limit) } else { $s } }
        $out = "$out"; $err = $errors -join "`n"
        @{ stdout = (& $cut $out); stderr = (& $cut $err); failed = $failed; exitCode = $global:LASTEXITCODE
           truncated = ($out.Length -gt $limit -or $err.Length -gt $limit) }
    }
    $result = @{ stdout = [string]$r.stdout; stderr = [string]$r.stderr; failed = [bool]$r.failed; exitCode = $r.exitCode; truncated = [bool]$r.truncated }
} catch {
    $result = @{ error = $_.Exception.Message }
}
[Console]::Out.WriteLine([Convert]::ToBase64String($utf8.GetBytes((ConvertTo-Json $result -Compress))))
