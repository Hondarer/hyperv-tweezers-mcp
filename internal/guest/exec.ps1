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
        $global:tweezersExit = $null
        # "exit" ends this whole command. Its value is kept in a variable first, and "finally" still returns the
        # result. The value is kept as an array, which tells an "exit" without a value from none at all.
        $given = $script
        $inserts = @()
        $tokens = $problems = $null
        $ast = [Management.Automation.Language.Parser]::ParseInput($script, [ref]$tokens, [ref]$problems)
        if (-not $problems) {
            $inserts = @(foreach ($e in $ast.FindAll({ $args[0] -is [Management.Automation.Language.ExitStatementAst] }, $true)) {
                if ($e.Pipeline) {
                    @{ at = $e.Pipeline.Extent.StartOffset; text = '($global:tweezersExit = @(' }
                    @{ at = $e.Pipeline.Extent.EndOffset; text = '))' }
                } else { @{ at = $e.Extent.EndOffset; text = ' ($global:tweezersExit = @(0))' } }
            }) | Sort-Object { $_.at }
            foreach ($i in $inserts | Sort-Object { $_.at } -Descending) { $script = $script.Insert($i.at, $i.text) }
        }
        # Errors quote the script and tell a position in it. They get those of the script that the caller gave. Only a
        # property that is not public tells the position in a form that can be converted. An error for which this does
        # not work stays as it is.
        $position = [Management.Automation.InvocationInfo].GetProperty('ScriptPosition', [Reflection.BindingFlags]'NonPublic, Public, Instance')
        $own = { }.Ast.Extent.StartScriptPosition.GetFullScript()
        $format = {
            param($e)
            try {
                $extent = $position.GetValue($e.InvocationInfo)
                if ($extent.Text -and $extent.StartScriptPosition.GetFullScript() -ceq $own) {
                    # Outside of functions, Write-Error tells the position of the caller of the script, which is here.
                    $none = New-Object Management.Automation.Language.ScriptPosition '', 0, 0, '', ''
                    $e.InvocationInfo.DisplayScriptPosition = New-Object Management.Automation.Language.ScriptExtent $none, $none
                } elseif ($inserts -and $extent.Text -and $extent.StartScriptPosition.GetFullScript() -ceq $script) {
                    $ends = foreach ($o in $extent.StartOffset, $extent.EndOffset) {
                        foreach ($i in $inserts) {
                            if ($i.at + $i.text.Length -le $o) { $o -= $i.text.Length } elseif ($i.at -lt $o) { $o = $i.at }
                        }
                        $before = $given.Substring(0, $o) -split "`n"
                        $line = ($given -split "`n")[$before.Count - 1].TrimEnd("`r")
                        New-Object Management.Automation.Language.ScriptPosition '', $before.Count, ($before[-1].Length + 1), $line, $given
                    }
                    $e.InvocationInfo.DisplayScriptPosition = New-Object Management.Automation.Language.ScriptExtent $ends[0], $ends[1]
                }
            } catch { }
            # Write-Error outside of functions quotes the whole script. The width keeps its lines in one piece.
            ($e | Out-String -Width 4096).Trim().Replace($script, $given)
        }
        $out = New-Object Text.StringBuilder
        $errors = New-Object Text.StringBuilder
        $addError = { param($s) if ($errors.Length) { $null = $errors.Append("`n") }; $null = $errors.Append($s) }
        $failed = $true
        $ended = $false
        # The script runs to its end, but what is over the limit is not kept: it could fill the memory of the
        # guest, and formatting an error takes several milliseconds.
        try {
            & ([scriptblock]::Create($script)) 2>&1 | ForEach-Object {
                if ($_ -isnot [Management.Automation.ErrorRecord]) { $_ }
                elseif ($errors.Length -gt $limit) { }
                # Lines that a program wrote to standard error arrive as error records too.
                elseif ($_.FullyQualifiedErrorId -like 'NativeCommandError*') { & $addError $_.Exception.Message }
                else { & $addError (& $format $_) }
            } | Out-String -Stream -Width 500 | ForEach-Object { if ($out.Length -le $limit) { $null = $out.AppendLine($_) } }
            $failed = $false
            $ended = $true
        } catch {
            $ended = $true
            & $addError (& $format $_)
        } finally {
            $code = $global:LASTEXITCODE
            if (-not $ended) {
                if ($null -ne $global:tweezersExit) {
                    $failed = $false
                    $code = if ($global:tweezersExit.Count -eq 1) { [int]($global:tweezersExit[0] -as [int]) } else { 0 }
                } else { $code = $null; & $addError 'The script ended early, for example with exit in Invoke-Expression. Its exit code is not known.' }
            }
            $cut = { param($s) if ($s.Length -gt $limit) { $s.Substring(0, $limit) } else { $s } }
            $out = "$out"; $err = "$errors"
            @{ stdout = (& $cut $out); stderr = (& $cut $err); failed = $failed; exitCode = $code
               truncated = ($out.Length -gt $limit -or $err.Length -gt $limit) }
        }
    }
    if ($null -eq $r) { throw 'the guest returned no result; the script may have ended its PowerShell process' }
    $result = @{ stdout = [string]$r.stdout; stderr = [string]$r.stderr; failed = [bool]$r.failed; exitCode = $r.exitCode; truncated = [bool]$r.truncated }
} catch {
    $result = @{ error = $_.Exception.Message }
}
[Console]::Out.WriteLine([Convert]::ToBase64String($utf8.GetBytes((ConvertTo-Json $result -Compress))))
