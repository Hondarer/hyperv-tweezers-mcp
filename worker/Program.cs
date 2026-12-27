// tweezers-worker runs Hyper-V operations for tweezers. It reads one JSON request per line from standard
// input and writes one JSON response per line to standard output, in order, until standard input ends. Lines with only
// the progress of a request can come before its response.
// It does not decide what is allowed: the front end checks the allowlist before it sends a request.
using System.Management;
using System.Runtime.InteropServices;
using System.Text;
using System.Text.Json;
using Tweezers.Worker;

const int ProtocolVersion = 8;

if (args is ["--self-test"])
    return SelfTest.Run();
if (args.Length != 0)
{
    Console.Error.WriteLine("usage: tweezers-worker [--self-test]\n\nStarted by tweezers; not for direct use.");
    return 2;
}

var utf8 = new UTF8Encoding(encoderShouldEmitUTF8Identifier: false);
using var input = new StreamReader(Console.OpenStandardInput(), utf8);
using var output = new StreamWriter(Console.OpenStandardOutput(), utf8) { AutoFlush = true, NewLine = "\n" };
var hyperv = new HyperV();

while (input.ReadLine() is { } line)
{
    var response = new Response();
    try
    {
        var request = JsonSerializer.Deserialize(line, ProtocolJson.Default.Request)
            ?? throw new OperationException("empty request");
        response.Id = request.Id;
        // An operation can consist of several jobs that each count from 0, but the front end sees one rising percentage.
        var reported = -1;
        hyperv.Progress = percent =>
        {
            if (percent <= reported)
                return;
            reported = percent;
            output.WriteLine(JsonSerializer.Serialize(new Response { Id = request.Id, Progress = percent }, ProtocolJson.Default.Response));
        };
        Handle(request, response);
    }
    catch (OperationException e)
    {
        response.Error = e.Message;
    }
    catch (Exception e) when (e is ManagementException or UnauthorizedAccessException or COMException)
    {
        response.Error = $"WMI error: {e.Message.Trim()} (the user must be in Hyper-V Administrators or Administrators)";
    }
    catch (Exception e)
    {
        // The message of a JSON error can quote the request, which may hold typed text.
        response.Error = $"internal error: {e.GetType().Name}";
    }
    output.WriteLine(JsonSerializer.Serialize(response, ProtocolJson.Default.Response));
}
return 0;

void Handle(Request r, Response response)
{
    switch (r.Op)
    {
        case "hello":
            response.Hello = new Hello { Protocol = ProtocolVersion, Version = Hello.OwnVersion };
            break;
        case "list":
            response.Vms = hyperv.List();
            break;
        case "status":
            response.Status = hyperv.ReadStatus(Vm(r));
            break;
        case "info":
            response.Info = hyperv.ReadInfo(Vm(r));
            break;
        case "switches":
            response.Switches = hyperv.Switches();
            break;
        case "screen":
            response.Screen = hyperv.Capture(Vm(r), r.SettleMs, r.TimeoutMs, r.Region);
            break;
        case "screen_changed":
            response.Changed = hyperv.ScreenChanged(Vm(r), r.Since, r.Region);
            break;
        case "type":
            response.Typed = hyperv.TypeText(Vm(r), r.Text ?? "", r.Layout ?? "", r.Slow);
            break;
        case "keys":
            hyperv.PressKeys(Vm(r), r.Modifiers ?? [], r.Key, r.Scancode);
            break;
        case "ctrl_alt_del":
            hyperv.CtrlAltDel(Vm(r));
            break;
        case "mouse":
            hyperv.Mouse(Vm(r), r.Action ?? "", r.X, r.Y, r.Delta, r.ToX, r.ToY);
            break;
        case "power":
            hyperv.Power(Vm(r), r.Action ?? "", r.TimeoutMs);
            break;
        case "dvd":
            hyperv.Dvd(Vm(r), r);
            break;
        case "network":
            hyperv.Network(Vm(r), r);
            break;
        case "configure":
            hyperv.Configure(Vm(r), r);
            break;
        case "host":
            response.Host = hyperv.Host();
            break;
        case "image":
            response.Image = hyperv.Image(r.Path ?? "");
            break;
        case "create":
            response.Created = hyperv.Create(r.Create ?? throw new OperationException("the VM to create is missing"), r.TimeoutMs);
            break;
        case "delete":
            hyperv.Delete(Vm(r), r.Path ?? "", r.TimeoutMs);
            break;
        case "checkpoints":
            response.Checkpoints = hyperv.Checkpoints(Vm(r));
            break;
        case "checkpoint_create":
            response.Checkpoints = [hyperv.CreateCheckpoint(Vm(r), r.Text ?? "", r.TimeoutMs)];
            break;
        case "checkpoint_apply":
            hyperv.ApplyCheckpoint(Vm(r), r.Checkpoint ?? "", r.TimeoutMs);
            break;
        case "checkpoint_delete":
            hyperv.DeleteCheckpoint(Vm(r), r.Checkpoint ?? "", r.TimeoutMs);
            break;
        default:
            throw new OperationException($"unknown operation: {r.Op}");
    }
}

static string Vm(Request r) => r.Vm ?? throw new OperationException("vm is required");
