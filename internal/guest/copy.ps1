# Only the first line contains the account. All lines are ASCII regardless of console encoding.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$request = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String([Console]::ReadLine())) | ConvertFrom-Json
$session = $null
$status = 'connect'
try {
    $secure = New-Object Security.SecureString
    foreach ($c in $request.password.ToCharArray()) { $secure.AppendChar($c) }
    $credential = New-Object Management.Automation.PSCredential $request.user, $secure
    $session = New-PSSession -VMId ([guid]$request.vm) -Credential $credential
    if (!$session) { throw 'no session' }
    if ($request.ready) {
        $status = 'ready'
    } else {
        # Keep the stream and hash in the same guest session across chunks.
        $status = 'lost'
        $start = Invoke-Command -Session $session -ArgumentList $request.path, $request.temp, $request.to, $request.overwrite, $request.chunk -ScriptBlock {
            param($path, $temp, $to, $overwrite, $chunk)
            $ErrorActionPreference = 'Stop'
            $global:digest = [Security.Cryptography.SHA256]::Create()
            if ($to) {
                if (!$overwrite -and [IO.File]::Exists($path)) { return 'exists' }
                $global:file = [IO.File]::Open($temp, 'CreateNew', 'Write', 'None')
                $global:pending = $temp
                return 'send'
            }
            # A log may be open in the program that writes it. What it adds after this point is not copied.
            $global:file = [IO.File]::Open($path, 'Open', 'Read', 'ReadWrite, Delete')
            $global:left = $global:file.Length
            $global:buffer = New-Object byte[] $chunk
            return "size $global:left"
        }
        if (!$start) { throw 'no reply' }
        [Console]::WriteLine($start)
        while ($null -ne ($line = [Console]::ReadLine())) {
            $reply = Invoke-Command -Session $session -ArgumentList $line, $request.to, $request.path, $request.overwrite -ScriptBlock {
                param($line, $to, $path, $overwrite)
                $ErrorActionPreference = 'Stop'
                if ($to) {
                    if ($line.StartsWith('end ')) {
                        $global:file.Close()
                        $null = $global:digest.TransformFinalBlock(@(), 0, 0)
                        $sum = [BitConverter]::ToString($global:digest.Hash).Replace('-', '')
                        if ($sum -ne $line.Substring(4)) { return 'mismatch' }
                        if ($overwrite -and [IO.File]::Exists($path)) {
                            [IO.File]::Replace($global:pending, $path, [NullString]::Value)
                        } else {
                            [IO.File]::Move($global:pending, $path)
                        }
                        $global:pending = $null
                        return 'done'
                    }
                    $data = [Convert]::FromBase64String($line)
                    $global:file.Write($data, 0, $data.Length)
                    $null = $global:digest.TransformBlock($data, 0, $data.Length, $null, 0)
                    return 'next'
                }
                $n = $global:file.Read($global:buffer, 0, [int][Math]::Min([long]$global:buffer.Length, $global:left))
                $global:left -= $n
                if (!$n) {
                    $null = $global:digest.TransformFinalBlock(@(), 0, 0)
                    return 'end ' + [BitConverter]::ToString($global:digest.Hash).Replace('-', '')
                }
                $null = $global:digest.TransformBlock($global:buffer, 0, $n, $null, 0)
                return [Convert]::ToBase64String($global:buffer, 0, $n)
            }
            if (!$reply) { throw 'no reply' }
            [Console]::WriteLine($reply)
        }
    }
} catch {
    # What PowerShell says about the call that failed is of no use here. The cause in the guest arrives serialized.
    $e = $_.Exception.GetBaseException()
    $message = $e.Message
    if ($e -is [Management.Automation.RemoteException] -and $e.SerializedRemoteException.InnerException.Message) { $message = $e.SerializedRemoteException.InnerException.Message }
    $reason = ' ' + [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($message))
    if ($session -and !$request.ready) { [Console]::WriteLine('failed' + $reason) }
    elseif (!$request.ready) { $status += $reason }
    # Retrying a refused sign-in (PSDirectException) can lock the account. Unknown failures are final too.
    # While the guest starts, the connection opens and then ends with a PSRemotingDataStructureException.
    $cause = $_.Exception.GetBaseException()
    if ($request.ready -and ($_.FullyQualifiedErrorId.Split(',')[0] -eq 'InvalidVMState' -or
        $_.Exception -is [Management.Automation.Remoting.PSRemotingDataStructureException] -or
        ($cause -is [Net.Sockets.SocketException] -and $cause.SocketErrorCode -in 'ConnectionRefused', 'TimedOut', 'HostUnreachable'))) {
        $status = 'retry'
    }
} finally {
    if ($session) {
        if (!$request.ready) {
            try {
                $status = Invoke-Command -Session $session -ScriptBlock {
                    $ErrorActionPreference = 'Stop'
                    if ($global:file) { $global:file.Dispose() }
                    if ($global:digest) { $global:digest.Dispose() }
                    if ($global:pending) { [IO.File]::Delete($global:pending) }
                    'closed'
                }
            } catch { $status = 'lost' }
        }
        Remove-PSSession -Session $session -ErrorAction SilentlyContinue
    }
    [Console]::WriteLine($status)
}
