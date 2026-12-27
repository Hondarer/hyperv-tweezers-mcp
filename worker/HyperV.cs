using System.Buffers.Binary;
using System.Diagnostics;
using System.Management;
using System.Runtime.InteropServices;

namespace Tweezers.Worker;

/// <summary>An operation that failed for a reason worth telling the agent.</summary>
internal sealed class OperationException(string message) : Exception(message)
{
    public bool JobPending { get; init; }
}

/// <summary>Hyper-V operations through the WMI v2 provider.</summary>
internal sealed partial class HyperV
{
    // Pixels that may differ between two half-size captures of a still screen, such as a blinking caret.
    private const int StillPixels = 32;
    private const int PollMs = 100;
    // One step of the wheel (WHEEL_DELTA). The guest ignores smaller values without an error.
    private const int WheelStep = 120;
    private const int WheelStepMs = 10;
    // Linux drops a second click that comes within a few milliseconds, as if the button bounced.
    private const int DoubleClickMs = 100;
    private const uint JobStarted = 4096;
    private const ushort StateRunning = 2;
    private const ushort StateOff = 3;
    private const ushort StateSaved = 6;
    private const ushort StatePaused = 9;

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
        var marks = new Dictionary<string, (string Mark, string Folder)>();
        foreach (var settings in Rows(SystemSettings))
        {
            if (RealizedId(settings) is { } marked && MarkIn(Notes(settings)) is { } mark)
                marks[marked] = (mark, (string)settings["ConfigurationDataRoot"]);
        }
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
                var found = marks.GetValueOrDefault(id.ToString());
                vms.Add(new VmInfo
                {
                    Id = id.ToString(),
                    Name = (string)o["ElementName"],
                    State = StateName((ushort)o["EnabledState"]),
                    Mark = found.Mark,
                    Folder = found.Folder,
                });
            }
        }
        return vms;
    }

    public Screen Capture(string vm, int settleMs, int timeoutMs, Region? region)
    {
        using var system = Running(vm);
        using var video = Device(system, "Msvm_VideoHead");
        using var settings = ActiveSettings(vm);
        using var service = Service("Msvm_VirtualSystemManagementService");

        bool settled = settleMs <= 0 || WaitUntilStill(service, settings, video, settleMs, timeoutMs, region);
        // A change between the two captures must still count on the next comparison.
        var half = CaptureHalf(service, settings, video, region);
        video.Get();
        var (width, height) = Resolution(video);
        CheckRegion(region, width, height);
        var screen = CaptureOnce(service, settings, width, height);
        screen.Id = Remember(vm, half);
        screen.Settled = settled;
        return screen;
    }

    /// <summary>
    /// Waits until the screen stops changing. It compares half-size captures, which the provider returns
    /// about ten times faster than full ones. The caller captures the result afterwards, so a change that
    /// is too small to count, such as one typed character, is still in it.
    /// </summary>
    private static bool WaitUntilStill(ManagementObject service, ManagementObject settings, ManagementObject video, int settleMs, int timeoutMs, Region? region)
    {
        var clock = Stopwatch.StartNew();
        // Each frame is compared with the frame of the last visible change, so that slow changes add up.
        var baseline = CaptureHalf(service, settings, video, region);
        long still = clock.ElapsedMilliseconds;
        while (clock.ElapsedMilliseconds - still < settleMs)
        {
            if (clock.ElapsedMilliseconds >= timeoutMs)
                return false;
            Thread.Sleep(PollMs);
            var frame = CaptureHalf(service, settings, video, region);
            if (!SameFrame(baseline, frame, region))
            {
                baseline = frame;
                still = clock.ElapsedMilliseconds;
            }
        }
        return true;
    }

    /// <summary>Presses a key by its scan code, or by its virtual-key code if there is no scan code.</summary>
    public void PressKeys(string vm, uint[] modifiers, uint key, uint scancode)
    {
        if (scancode >= Released)
            throw new OperationException("invalid scan code");
        using var system = Running(vm);
        using var keyboard = Device(system, "Msvm_Keyboard");
        var pressed = new Stack<uint>();
        try
        {
            foreach (uint m in modifiers)
            {
                pressed.Push(m);
                Invoke(keyboard, "PressKey", ("keyCode", m));
            }
            if (scancode != 0)
                Invoke(keyboard, "TypeScancodes", ("scancodes", KeyPress((byte)scancode)));
            else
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
        using var system = Running(vm);
        using var keyboard = Device(system, "Msvm_Keyboard");
        Invoke(keyboard, "TypeCtrlAltDel");
    }

    public void Mouse(string vm, string action, int x, int y, int delta, int toX, int toY)
    {
        using var system = Running(vm);
        using var video = Device(system, "Msvm_VideoHead");
        var (width, height) = Resolution(video);
        using var mouse = Device(system, "Msvm_SyntheticMouse");
        // A worker killed during a drag cannot release the button in its finally block.
        using (var result = Call(mouse, "GetButtonState", ("buttonIndex", 1u)))
        {
            if ((bool)result["IsDown"])
                LeftButton(mouse, false);
        }
        CheckPoint(x, y, width, height);
        if (action == "drag")
            CheckPoint(toX, toY, width, height);

        Invoke(mouse, "SetAbsolutePosition", ("horizontalPosition", x), ("verticalPosition", y));
        if (action == "move")
            return;
        Thread.Sleep(100); // lets the guest see the pointer at the new position before the button
        switch (action)
        {
            case "drag":
                Drag(mouse, x, y, toX, toY);
                break;
            case "click":
                Invoke(mouse, "ClickButton", ("buttonIndex", 1u));
                break;
            case "double_click":
                Invoke(mouse, "ClickButton", ("buttonIndex", 1u));
                Thread.Sleep(DoubleClickMs);
                Invoke(mouse, "ClickButton", ("buttonIndex", 1u));
                break;
            case "right_click":
                Invoke(mouse, "ClickButton", ("buttonIndex", 2u));
                break;
            case "scroll":
                // Step by step, as a wheel turns: some Linux programs ignore the first event after the pointer
                // entered their window, which would otherwise be the whole distance.
                for (int i = 0; i < Math.Abs(delta); i++)
                {
                    if (i > 0)
                        Thread.Sleep(WheelStepMs);
                    Invoke(mouse, "SetScrollPosition", ("scrollPositionDelta", Math.Sign(delta) * WheelStep));
                }
                break;
            default:
                throw new OperationException($"unknown mouse action: {action}");
        }
    }

    private static Screen CaptureOnce(ManagementObject service, ManagementObject settings, int width, int height)
    {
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

    internal static bool SameScreen(Screen a, Screen b, Region? region = null)
    {
        if (a.Width != b.Width || a.Height != b.Height)
            return false;
        if (ExactlySame(a, b))
            return true;
        var p = MemoryMarshal.Cast<byte, ushort>(a.Rgb565);
        var q = MemoryMarshal.Cast<byte, ushort>(b.Rgb565);
        int changed = 0;
        int left = region?.X / 2 ?? 0, top = region?.Y / 2 ?? 0;
        int right = region == null ? a.Width : Math.Min(a.Width, (region.X + region.Width + 1) / 2);
        int bottom = region == null ? a.Height : Math.Min(a.Height, (region.Y + region.Height + 1) / 2);
        for (int y = top; y < bottom; y++)
        {
            for (int i = y * a.Width + left; i < y * a.Width + right; i++)
            {
                if (p[i] != q[i] && ++changed > StillPixels)
                    return false;
            }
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

    private ManagementObject Service(string cls) =>
        Query($"SELECT * FROM {cls}") ?? throw new OperationException($"{cls} was not found");

    private ManagementObject System(string vm) =>
        Query($"SELECT * FROM Msvm_ComputerSystem WHERE Name='{Id(vm)}'") ?? throw new OperationException("the VM was not found");

    private ManagementObject Running(string vm)
    {
        var system = System(vm);
        var state = (ushort)system["EnabledState"];
        if (state != StateRunning)
        {
            system.Dispose();
            if (state == StatePaused)
                throw new OperationException("the VM is paused. Use vm_power resume");
            throw new OperationException($"the VM is not running (state: {StateName(state)})");
        }
        return system;
    }

    // Queries by key are several times faster than following the associations of the VM.
    private ManagementObject Device(ManagementObject system, string cls) =>
        Query($"SELECT * FROM {cls} WHERE SystemName='{system["Name"]}'") ?? throw new OperationException($"the VM has no {cls}");

    private ManagementObject ActiveSettings(string vm) =>
        Query($"SELECT * FROM Msvm_VirtualSystemSettingData WHERE InstanceID='Microsoft:{Id(vm)}'")
            ?? throw new OperationException("the VM has no active settings");

    private ManagementObject? Query(string query)
    {
        using var searcher = new ManagementObjectSearcher(Scope, new ObjectQuery(query));
        return First(searcher.Get());
    }

    /// <summary>Returns the GUID as Hyper-V writes it. The round trip also keeps the value from changing a query.</summary>
    private static string Id(string id) =>
        Guid.TryParse(id, out var guid) ? guid.ToString().ToUpperInvariant() : throw new OperationException("the ID is not a GUID");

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
        if (code != 0 && code != JobStarted)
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
        StateSaved => "saved",
        9 => "paused",
        10 => "starting",
        _ => $"other ({state})",
    };
}
