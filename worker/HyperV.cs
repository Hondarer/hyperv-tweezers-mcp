using System.Buffers.Binary;
using System.Diagnostics;
using System.Management;
using System.Runtime.InteropServices;

namespace Tweezers.Worker;

/// <summary>An operation that failed for a reason worth telling the agent.</summary>
internal sealed class OperationException(string message) : Exception(message);

/// <summary>Hyper-V operations through the WMI v2 provider.</summary>
internal sealed class HyperV
{
    // Pixels that may differ between two captures of a still screen, such as a blinking caret.
    private const int StillPixels = 128;
    private const int PollMs = 100;
    // One step of the wheel (WHEEL_DELTA). The guest ignores smaller values without an error.
    private const int WheelStep = 120;

    private ManagementScope? _scope;

    private ManagementScope Scope
    {
        get
        {
            if (_scope is null)
            {
                var scope = new ManagementScope(@"\\.\root\virtualization\v2");
                scope.Connect();
                _scope = scope;
            }
            return _scope;
        }
    }

    public List<VmInfo> List()
    {
        var vms = new List<VmInfo>();
        using var searcher = new ManagementObjectSearcher(Scope,
            new ObjectQuery("SELECT Name, ElementName, EnabledState FROM Msvm_ComputerSystem"));
        using var results = searcher.Get();
        foreach (ManagementBaseObject o in results)
        {
            using (o)
            {
                // The host is an Msvm_ComputerSystem too; only VMs have a GUID as the name.
                // Caption tells them apart as well, but it is localized.
                if (!Guid.TryParse((string)o["Name"], out var id))
                    continue;
                vms.Add(new VmInfo
                {
                    Id = id.ToString(),
                    Name = (string)o["ElementName"],
                    State = StateName((ushort)o["EnabledState"]),
                });
            }
        }
        return vms;
    }

    public Screen Capture(string vm, int settleMs, int timeoutMs)
    {
        using var system = System(vm);
        using var video = Device(system, "Msvm_VideoHead");
        using var settings = Related(system, "Msvm_VirtualSystemSettingData", "Msvm_SettingsDefineState")
            ?? throw new OperationException("the VM has no active settings");
        using var service = Service();

        var clock = Stopwatch.StartNew();
        // Each frame is compared with the frame of the last visible change, so that slow changes add up.
        // The newest frame is returned: a change too small to count, such as one typed character, is still in it.
        var newest = CaptureOnce(service, settings, video);
        var baseline = newest;
        long still = clock.ElapsedMilliseconds;
        while (clock.ElapsedMilliseconds - still < settleMs)
        {
            if (clock.ElapsedMilliseconds >= timeoutMs)
                return newest;
            Thread.Sleep(PollMs);
            newest = CaptureOnce(service, settings, video);
            if (!SameScreen(baseline, newest))
            {
                baseline = newest;
                still = clock.ElapsedMilliseconds;
            }
        }
        newest.Settled = true;
        return newest;
    }

    public void TypeText(string vm, string text)
    {
        using var system = System(vm);
        using var keyboard = Device(system, "Msvm_Keyboard");
        Invoke(keyboard, "TypeText", ("asciiText", text));
    }

    public void PressKeys(string vm, uint[] modifiers, uint key)
    {
        using var system = System(vm);
        using var keyboard = Device(system, "Msvm_Keyboard");
        var pressed = new Stack<uint>();
        try
        {
            foreach (uint m in modifiers)
            {
                pressed.Push(m);
                Invoke(keyboard, "PressKey", ("keyCode", m));
            }
            Invoke(keyboard, "TypeKey", ("keyCode", key));
        }
        finally
        {
            // A modifier left down would change every later input.
            while (pressed.TryPop(out uint m))
                Invoke(keyboard, "ReleaseKey", ("keyCode", m));
        }
    }

    public void CtrlAltDel(string vm)
    {
        using var system = System(vm);
        using var keyboard = Device(system, "Msvm_Keyboard");
        Invoke(keyboard, "TypeCtrlAltDel");
    }

    public void Mouse(string vm, string action, int x, int y, int delta)
    {
        using var system = System(vm);
        using var video = Device(system, "Msvm_VideoHead");
        var (width, height) = Resolution(video);
        if (x < 0 || y < 0 || x >= width || y >= height)
            throw new OperationException($"({x}, {y}) is outside the screen ({width}x{height})");
        using var mouse = Device(system, "Msvm_SyntheticMouse");

        Invoke(mouse, "SetAbsolutePosition", ("horizontalPosition", x), ("verticalPosition", y));
        if (action == "move")
            return;
        Thread.Sleep(100); // lets the guest see the pointer at the new position before the button
        switch (action)
        {
            case "click":
                Invoke(mouse, "ClickButton", ("buttonIndex", 1u));
                break;
            case "double_click":
                Invoke(mouse, "ClickButton", ("buttonIndex", 1u));
                Invoke(mouse, "ClickButton", ("buttonIndex", 1u));
                break;
            case "right_click":
                Invoke(mouse, "ClickButton", ("buttonIndex", 2u));
                break;
            case "scroll":
                Invoke(mouse, "SetScrollPosition", ("scrollPositionDelta", delta * WheelStep));
                break;
            default:
                throw new OperationException($"unknown mouse action: {action}");
        }
    }

    private static Screen CaptureOnce(ManagementObject service, ManagementObject settings, ManagementObject video)
    {
        // The provider rejects sizes above the current resolution, which the guest can change at any time.
        video.Get();
        var (width, height) = Resolution(video);
        using var result = Call(service, "GetVirtualSystemThumbnailImage",
            ("TargetSystem", settings.Path.Path), ("WidthPixels", (ushort)width), ("HeightPixels", (ushort)height));
        var data = (byte[]?)result["ImageData"];
        return new Screen { Width = width, Height = height, Rgb565 = Pixels(data, width, height) };
    }

    /// <summary>Strips the 4-byte header, which holds the length of the whole array in big endian.</summary>
    internal static byte[] Pixels(byte[]? data, int width, int height)
    {
        int size = width * height * 2;
        if (data is null || data.Length != size + 4 || BinaryPrimitives.ReadUInt32BigEndian(data) != data.Length)
            throw new OperationException($"unexpected screen data: {data?.Length ?? 0} bytes for {width}x{height}");
        return data[4..];
    }

    private static bool ExactlySame(Screen a, Screen b) => a.Rgb565.AsSpan().SequenceEqual(b.Rgb565);

    internal static bool SameScreen(Screen a, Screen b)
    {
        if (a.Width != b.Width || a.Height != b.Height)
            return false;
        if (ExactlySame(a, b))
            return true;
        var p = MemoryMarshal.Cast<byte, ushort>(a.Rgb565);
        var q = MemoryMarshal.Cast<byte, ushort>(b.Rgb565);
        int changed = 0;
        for (int i = 0; i < p.Length; i++)
        {
            if (p[i] != q[i] && ++changed > StillPixels)
                return false;
        }
        return true;
    }

    private static (int Width, int Height) Resolution(ManagementObject video)
    {
        int width = Convert.ToInt32(video["CurrentHorizontalResolution"]);
        int height = Convert.ToInt32(video["CurrentVerticalResolution"]);
        if (width <= 0 || height <= 0)
            throw new OperationException("the VM has no screen now");
        return (width, height);
    }

    private ManagementObject Service()
    {
        using var searcher = new ManagementObjectSearcher(Scope,
            new ObjectQuery("SELECT * FROM Msvm_VirtualSystemManagementService"));
        return First(searcher.Get()) ?? throw new OperationException("the Hyper-V management service was not found");
    }

    private ManagementObject System(string vm)
    {
        // The GUID round trip also keeps the value from changing the query.
        if (!Guid.TryParse(vm, out var id))
            throw new OperationException("the VM ID is not a GUID");
        using var searcher = new ManagementObjectSearcher(Scope,
            new ObjectQuery($"SELECT * FROM Msvm_ComputerSystem WHERE Name='{id.ToString().ToUpperInvariant()}'"));
        var system = First(searcher.Get()) ?? throw new OperationException("the VM was not found");
        var state = (ushort)system["EnabledState"];
        if (state != 2)
        {
            system.Dispose();
            throw new OperationException($"the VM is not running (state: {StateName(state)})");
        }
        return system;
    }

    private static ManagementObject Device(ManagementObject system, string cls) =>
        Related(system, cls, null) ?? throw new OperationException($"the VM has no {cls}");

    private static ManagementObject? Related(ManagementObject system, string cls, string? association) =>
        First(system.GetRelated(cls, association, null, null, null, null, false, null));

    private static ManagementObject? First(ManagementObjectCollection items)
    {
        using (items)
        {
            foreach (ManagementObject o in items)
                return o;
            return null;
        }
    }

    private static void Invoke(ManagementObject target, string method, params (string Name, object Value)[] args)
    {
        using var _ = Call(target, method, args);
    }

    internal static ManagementBaseObject Call(ManagementObject target, string method, params (string Name, object Value)[] args)
    {
        // GetMethodParameters returns null for a method without input parameters.
        using ManagementBaseObject? input = args.Length == 0 ? null : target.GetMethodParameters(method);
        foreach (var (name, value) in args)
            input![name] = value;
        var result = target.InvokeMethod(method, input, null);
        uint code = Convert.ToUInt32(result["ReturnValue"]);
        if (code != 0)
        {
            result.Dispose();
            throw new OperationException($"{method} failed: {code}{Explain(code)}");
        }
        return result;
    }

    private static string Explain(uint code) => code switch
    {
        32769 => " (access denied)",
        32770 => " (not supported)",
        32773 => " (invalid parameter)",
        32775 => " (invalid state)",
        _ => "",
    };

    private static string StateName(ushort state) => state switch
    {
        2 => "running",
        3 => "off",
        4 => "stopping",
        6 => "saved",
        9 => "paused",
        10 => "starting",
        _ => $"other ({state})",
    };
}
