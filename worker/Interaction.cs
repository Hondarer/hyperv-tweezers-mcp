using System.Management;

namespace Tweezers.Worker;

internal sealed partial class HyperV
{
    internal record Frame(int Width, int Height, Screen Half);

    private readonly Queue<(string Vm, string Id, Frame Frame)> _screens = new();

    internal string Remember(string vm, Frame frame)
    {
        string id = Guid.NewGuid().ToString("N");
        _screens.Enqueue((Id(vm), id, frame));
        if (_screens.Count > 8)
            _screens.Dequeue();
        return id;
    }

    internal Frame Previous(string vm, string? since)
    {
        string key = Id(vm);
        foreach (var entry in _screens)
            if (entry.Id == since && entry.Vm == key)
                return entry.Frame;
        throw new OperationException("unknown screen ID for this VM. Take a new screenshot");
    }

    public bool ScreenChanged(string vm, string? since, Region? region)
    {
        var previous = Previous(vm, since);
        using var system = Running(vm);
        using var video = Device(system, "Msvm_VideoHead");
        using var settings = ActiveSettings(vm);
        using var service = Service("Msvm_VirtualSystemManagementService");
        return !SameFrame(previous, CaptureHalf(service, settings, video, region), region);
    }

    internal static bool SameFrame(Frame a, Frame b, Region? region) =>
        a.Width == b.Width && a.Height == b.Height && SameScreen(a.Half, b.Half, region);

    private static Frame CaptureHalf(ManagementObject service, ManagementObject settings, ManagementObject video, Region? region)
    {
        video.Get();
        var (width, height) = Resolution(video);
        CheckRegion(region, width, height);
        return new Frame(width, height, CaptureOnce(service, settings, width / 2, height / 2));
    }

    internal static void CheckRegion(Region? r, int width, int height)
    {
        if (r != null && (r.X < 0 || r.Y < 0 || r.Width <= 0 || r.Height <= 0 ||
            r.X > width - r.Width || r.Y > height - r.Height))
            throw new OperationException($"choose a region inside the screen ({width}x{height})");
    }

    internal static void CheckPoint(int x, int y, int width, int height)
    {
        if (x < 0 || y < 0 || x >= width || y >= height)
            throw new OperationException($"({x}, {y}) is outside the screen ({width}x{height})");
    }

    private static void LeftButton(ManagementObject mouse, bool down) =>
        Invoke(mouse, "SetButtonState", ("buttonIndex", 1u), ("isDown", down));

    private static void Drag(ManagementObject mouse, int x, int y, int toX, int toY)
    {
        try
        {
            LeftButton(mouse, true);
            for (int i = 1; i <= 20; i++)
            {
                Thread.Sleep(25);
                Invoke(mouse, "SetAbsolutePosition", ("horizontalPosition", x + (toX - x) * i / 20),
                    ("verticalPosition", y + (toY - y) * i / 20));
            }
        }
        finally
        {
            LeftButton(mouse, false);
        }
    }
}
