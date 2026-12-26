using System.Diagnostics;
using System.Management;
using System.Xml.Linq;

namespace Tweezers.Worker;

internal sealed partial class HyperV
{
    internal static void ReadField(Info info, string field, Action read)
    {
        try
        {
            read();
        }
        catch (Exception)
        {
            info.Unavailable.Add(field);
        }
    }

    public Status ReadStatus(string vm)
    {
        using var system = System(vm);
        var status = new Status();
        FillStatus(vm, system, status);
        return status;
    }

    private void FillStatus(string vm, ManagementObject system, Status status)
    {
        var state = (ushort)system["EnabledState"];
        status.State = StateName(state);
        status.Heartbeat = "off";
        if (state is not (StateRunning or StatePaused))
            return;
        try
        {
            var ms = (ulong)system["OnTimeInMilliseconds"];
            status.UptimeSeconds = (long)(ms / 1000);
            // Uptime stops while paused. Use the time of the pause in that case.
            var end = state == StatePaused
                ? ManagementDateTimeConverter.ToDateTime((string)system["TimeOfLastStateChange"]).ToUniversalTime()
                : DateTime.UtcNow;
            status.Started = Started(vm, end, ms);
        }
        catch (Exception)
        {
            if (status is Info info)
            {
                info.Unavailable.Add("started");
                if (status.UptimeSeconds == null)
                    info.Unavailable.Add("uptimeSeconds");
            }
        }
        if (state == StatePaused)
            return;
        try
        {
            status.Kernel = KernelName(KernelOf(system));
        }
        catch (Exception)
        {
            // Not known, as right after the start.
        }
        try
        {
            if (ServiceEnabled(vm, "Heartbeat"))
            {
                using var heartbeat = Device(system, "Msvm_HeartbeatComponent");
                status.Heartbeat = Heartbeat((ushort[])heartbeat["OperationalStatus"]);
            }
        }
        catch (Exception)
        {
            status.Heartbeat = "error";
            if (status is Info info)
                info.Unavailable.Add("heartbeat");
        }
    }

    private readonly Dictionary<string, DateTime> _starts = new(StringComparer.OrdinalIgnoreCase);

    internal string Started(string vm, DateTime end, ulong milliseconds)
    {
        // WMI latency can move the estimate across a second boundary and falsely signal a restart.
        var start = end.AddMilliseconds(-(double)milliseconds);
        if (_starts.TryGetValue(vm, out var previous) && (start - previous).Duration() < TimeSpan.FromSeconds(1))
            start = previous;
        _starts[vm] = start;
        return start.ToString("yyyy-MM-ddTHH:mm:ssZ");
    }

    internal static string Heartbeat(ushort[] values) => values switch
    {
        [2, ..] => "ok",
        [12, ..] => "no_contact",
        _ => "error",
    };

    public Info ReadInfo(string vm)
    {
        using var system = System(vm);
        var info = new Info();
        ReadField(info, "state", () => FillStatus(vm, system, info));
        if (info.State == "")
            info.Unavailable.AddRange(["heartbeat", "started", "uptimeSeconds", "assignedMemoryMb"]);
        ReadField(info, "generation", () =>
        {
            using var active = ActiveSettings(vm);
            info.Generation = Generation(active);
        });
        ReadField(info, "version", () =>
        {
            using var active = ActiveSettings(vm);
            info.Version = (string?)active["Version"] ?? throw new InvalidOperationException();
        });
        ReadField(info, "cpu", () =>
        {
            using var cpu = Setting(vm, "Msvm_ProcessorSettingData");
            info.Cpu = checked((int)(ulong)cpu["VirtualQuantity"]);
        });
        ReadField(info, "memory", () =>
        {
            using var memory = Setting(vm, "Msvm_MemorySettingData");
            info.Memory = new MemoryInfo
            {
                Mode = (bool)memory["DynamicMemoryEnabled"] ? "dynamic" : "static",
                StartupMb = checked((int)(ulong)memory["VirtualQuantity"]),
                MinimumMb = checked((int)(ulong)memory["Reservation"]),
                MaximumMb = checked((int)(ulong)memory["Limit"]),
            };
        });
        if (info.State is "running" or "paused")
        {
            ReadField(info, "assignedMemoryMb", () =>
            {
                using var memory = Device(system, "Msvm_Memory");
                info.AssignedMemoryMb = checked((int)(Bytes(memory) / (1024 * 1024)));
            });
        }
        ReadField(info, "services", () => info.Services = Services(vm));
        ReadField(info, "networks", () => info.Networks = Networks(vm));
        ReadField(info, "disks", () => info.Disks = Disks(vm));
        ReadField(info, "dvds", () => info.Dvds = Dvds(vm));
        ReadField(info, "checkpoints", () =>
        {
            using var active = ActiveSettings(vm);
            info.Checkpoints = new CheckpointSettings
            {
                Type = (ushort)active["UserSnapshotType"] switch
                {
                    2 => "disabled",
                    3 => "production",
                    4 => "production_only",
                    5 => "standard",
                    _ => throw new InvalidOperationException(),
                },
                Automatic = (bool)active["AutomaticSnapshotsEnabled"],
            };
        });
        ReadField(info, "guest", () =>
        {
            using var kvp = Device(system, "Msvm_KvpExchangeComponent");
            info.Guest = Guest((string[])kvp["GuestIntrinsicExchangeItems"]);
        });
        return info;
    }

    private static int Generation(ManagementObject active) => (string)active["VirtualSystemSubType"] switch
    {
        "Microsoft:Hyper-V:SubType:1" => 1,
        "Microsoft:Hyper-V:SubType:2" => 2,
        _ => throw new OperationException("check the VM generation in Hyper-V Manager"),
    };

    private bool ServiceEnabled(string vm, string component)
    {
        using var setting = Setting(vm, $"Msvm_{component}ComponentSettingData");
        return (ushort)setting["EnabledState"] == 2;
    }

    private List<ServiceInfo> Services(string vm) =>
    [
        new() { Name = "heartbeat", Enabled = ServiceEnabled(vm, "Heartbeat") },
        new() { Name = "shutdown", Enabled = ServiceEnabled(vm, "Shutdown") },
        new() { Name = "time", Enabled = ServiceEnabled(vm, "TimeSync") },
        new() { Name = "key_value", Enabled = ServiceEnabled(vm, "KvpExchange") },
        new() { Name = "vss", Enabled = ServiceEnabled(vm, "Vss") },
        new() { Name = "guest_service", Enabled = ServiceEnabled(vm, "GuestServiceInterface") },
    ];

    internal static GuestInfo Guest(string[] items)
    {
        var guest = new GuestInfo();
        foreach (var item in items)
        {
            var xml = XElement.Parse(item);
            var data = Value(xml, "Data");
            if (string.IsNullOrEmpty(data))
                continue;
            switch (Value(xml, "Name"))
            {
                case "OSName": guest.OsName = data; break;
                case "OSVersion": guest.OsVersion = data; break;
                case "FullyQualifiedDomainName": guest.ComputerName = data; break;
                case "NetworkAddressIPv4" or "NetworkAddressIPv6":
                    guest.Addresses.AddRange(data.Split(';', StringSplitOptions.TrimEntries | StringSplitOptions.RemoveEmptyEntries));
                    break;
            }
        }
        if (guest.OsName == null && guest.OsVersion == null && guest.ComputerName == null && guest.Addresses.Count == 0)
            throw new InvalidOperationException();
        return guest;
    }

    private static string? Value(XElement xml, string name) =>
        (string?)xml.Elements("PROPERTY").FirstOrDefault(p => (string?)p.Attribute("NAME") == name)?.Element("VALUE");

    private static long Bytes(ManagementObject extent) =>
        checked((long)((ulong)extent["BlockSize"] * (ulong)extent["NumberOfBlocks"]));

    private List<DiskInfo> Disks(string vm)
    {
        var disks = new List<DiskInfo>();
        foreach (var disk in Rows(Storage, vm, "Microsoft:Hyper-V:Virtual Hard Disk"))
        {
            using var images = Service("Msvm_ImageManagementService");
            string path = HostResource(disk);
            var settings = DiskData(images, path, "SettingData");
            var state = DiskData(images, path, "State");
            disks.Add(VirtualDisk(settings, state));
        }
        foreach (var disk in Rows(Resources, vm, "Microsoft:Hyper-V:Physical Disk Drive"))
        {
            using var physical = new ManagementObject(Scope, new ManagementPath(HostResource(disk)), null);
            disks.Add(new DiskInfo { Type = "physical", MaxBytes = Bytes(physical) });
        }
        return disks;
    }

    private XElement DiskData(ManagementObject images, string path, string field)
    {
        string? xml = null;
        CallJob(images, "GetVirtualHardDisk" + field, Stopwatch.StartNew(), 5000,
            (result, job) => xml = (string?)result[field], ("Path", path));
        return XElement.Parse(xml ?? throw new InvalidOperationException());
    }

    internal static DiskInfo VirtualDisk(XElement settings, XElement state) => new()
    {
        Type = Value(settings, "Type") switch
        {
            "2" => "fixed",
            "3" => "dynamic",
            "4" => "differencing",
            _ => throw new InvalidOperationException(),
        },
        MaxBytes = long.Parse(Value(settings, "MaxInternalSize")!),
        FileBytes = long.Parse(Value(state, "FileSize")!),
    };
}
