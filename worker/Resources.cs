using System.Diagnostics;
using System.Management;

namespace Tweezers.Worker;

internal sealed partial class HyperV
{
    private const string Resources = "Msvm_ResourceAllocationSettingData";
    private const string Storage = "Msvm_StorageAllocationSettingData";
    private const string Port = "Msvm_EthernetPortAllocationSettingData";
    private const string DvdDrive = "Microsoft:Hyper-V:Synthetic DVD Drive";
    private const string IsoDisk = "Microsoft:Hyper-V:Virtual CD/DVD Disk";

    private IEnumerable<ManagementObject> Rows(string cls, string? vm = null, string? subtype = null)
    {
        var query = $"SELECT * FROM {cls}";
        if (vm != null)
            query += $" WHERE InstanceID LIKE 'Microsoft:{Id(vm)}%'";
        if (subtype != null)
            query += $" AND ResourceSubType='{subtype}'";
        using var searcher = new ManagementObjectSearcher(Scope, new ObjectQuery(query));
        using var results = searcher.Get();
        foreach (ManagementObject row in results)
        {
            using (row)
                yield return row;
        }
    }

    private ManagementObject Setting(string vm, string cls) =>
        Query($"SELECT * FROM {cls} WHERE InstanceID LIKE 'Microsoft:{Id(vm)}%'")
            ?? throw new OperationException($"the VM has no {cls}");

    private ManagementObject DefaultSetting(string cls, string subtype) =>
        Query($"SELECT * FROM {cls} WHERE ResourceSubType='{subtype}' AND InstanceID LIKE '%Default'")
            ?? throw new OperationException($"Hyper-V has no default settings for {subtype}");

    private static bool SamePath(string? a, string b) => !string.IsNullOrEmpty(a) &&
        string.Equals(new ManagementPath(a).RelativePath, new ManagementPath(b).RelativePath, StringComparison.OrdinalIgnoreCase);

    private ManagementObject? Child(string vm, string cls, string parent)
    {
        var path = Rows(cls, vm).Where(o => SamePath((string?)o["Parent"], parent))
            .Select(o => o.Path.Path).SingleOrDefault();
        return path == null ? null : new ManagementObject(Scope, new ManagementPath(path), null);
    }

    private static string HostResource(ManagementObject o) =>
        o["HostResource"] is string[] { Length: 1 } paths && !string.IsNullOrEmpty(paths[0]) ? paths[0]
            : throw new OperationException("cannot identify the attached resource. Check Hyper-V Manager");

    internal static void Expect(string? expected, string? actual)
    {
        if (expected != actual)
            throw new OperationException("the device changed. Check vm_info before trying again");
    }

    private void Modify(string[] settings, int timeoutMs)
    {
        using var service = Service("Msvm_VirtualSystemManagementService");
        CallJob(service, "ModifyResourceSettings", Stopwatch.StartNew(), timeoutMs, ("ResourceSettings", settings));
    }

    private void Add(string vm, ManagementObject item, int timeoutMs, Action<ManagementBaseObject, ManagementObject?>? done = null)
    {
        using var active = ActiveSettings(vm);
        using var service = Service("Msvm_VirtualSystemManagementService");
        CallJob(service, "AddResourceSettings", Stopwatch.StartNew(), timeoutMs, done,
            ("AffectedConfiguration", active.Path.Path), ("ResourceSettings", new[] { item.GetText(TextFormat.WmiDtd20) }));
    }

    private void Remove(string path, int timeoutMs)
    {
        using var service = Service("Msvm_VirtualSystemManagementService");
        CallJob(service, "RemoveResourceSettings", Stopwatch.StartNew(), timeoutMs, ("ResourceSettings", new[] { path }));
    }

    internal static void CheckConfiguration(ushort state, int cpu, MemoryInfo? m)
    {
        if (state != StateOff)
            throw new OperationException("turn off the VM before changing CPU or memory");
        if (cpu < 0 || (cpu == 0 && m == null))
            throw new OperationException("specify a positive CPU count or memory settings");
        if (m == null)
            return;
        if (m.Mode is not ("dynamic" or "static") || m.MinimumMb <= 0 || m.MinimumMb > m.StartupMb ||
            m.StartupMb > m.MaximumMb || (m.Mode == "static" && m.MinimumMb != m.MaximumMb) ||
            (m.MinimumMb | m.StartupMb | m.MaximumMb) % 2 != 0)
            throw new OperationException("use even, positive memory sizes in MB in minimum, startup, maximum order and equal sizes for static memory");
    }

    public void Configure(string vm, Request r)
    {
        using var system = System(vm);
        CheckConfiguration((ushort)system["EnabledState"], r.Cpu, r.Memory);
        var settings = new List<string>();
        if (r.Cpu != 0)
        {
            using var cpu = Setting(vm, "Msvm_ProcessorSettingData");
            cpu["VirtualQuantity"] = (ulong)r.Cpu;
            settings.Add(cpu.GetText(TextFormat.WmiDtd20));
        }
        if (r.Memory is { } m)
        {
            using var memory = Setting(vm, "Msvm_MemorySettingData");
            memory["DynamicMemoryEnabled"] = m.Mode == "dynamic";
            memory["VirtualQuantity"] = (ulong)m.StartupMb;
            memory["Reservation"] = (ulong)m.MinimumMb;
            memory["Limit"] = (ulong)m.MaximumMb;
            settings.Add(memory.GetText(TextFormat.WmiDtd20));
        }
        Modify(settings.ToArray(), r.TimeoutMs);
    }

    public List<SwitchInfo> Switches() => Rows("Msvm_VirtualEthernetSwitch")
        .Select(o => new SwitchInfo { Id = (string)o["Name"], Name = (string)o["ElementName"] }).ToList();

    private IEnumerable<ManagementObject> Adapters(string vm) =>
        Rows("Msvm_SyntheticEthernetPortSettingData", vm).Concat(Rows("Msvm_EmulatedEthernetPortSettingData", vm));

    private NetworkInfo Adapter(ManagementObject adapter, ManagementObject? port)
    {
        var info = new NetworkInfo { Id = (string)adapter["InstanceID"], Name = (string)adapter["ElementName"], Mac = (string?)adapter["Address"] };
        if (port == null || (ushort)port["EnabledState"] == 3)
            return info;
        if ((ushort)port["EnabledState"] != 2)
            throw new OperationException("check the adapter state in Hyper-V Manager");
        string path = HostResource(port);
        foreach (var sw in Rows("Msvm_VirtualEthernetSwitch"))
        {
            if (SamePath(path, sw.Path.Path))
            {
                info.SwitchId = (string)sw["Name"];
                info.SwitchName = (string)sw["ElementName"];
                return info;
            }
        }
        throw new OperationException("the connected switch was not found. Check Hyper-V Manager");
    }

    private List<NetworkInfo> Networks(string vm)
    {
        var list = new List<NetworkInfo>();
        foreach (var adapter in Adapters(vm))
        {
            using var port = Child(vm, Port, adapter.Path.Path);
            list.Add(Adapter(adapter, port));
        }
        return list;
    }

    internal static void CheckDeviceState(ushort state)
    {
        if (state is not (StateRunning or StatePaused or StateOff))
            throw new OperationException("the VM must be running, paused or off to change devices");
    }

    public void Network(string vm, Request r)
    {
        using var system = System(vm);
        CheckDeviceState((ushort)system["EnabledState"]);
        foreach (var adapter in Adapters(vm))
        {
            if ((string)adapter["InstanceID"] != r.Device)
                continue;
            using var port = Child(vm, Port, adapter.Path.Path);
            Expect(r.Expect, Adapter(adapter, port).SwitchId);
            if (r.Switch == null)
            {
                if (r.Expect == null || port == null)
                    throw new OperationException("the adapter is already disconnected");
                port["EnabledState"] = (ushort)3;
                Modify([port.GetText(TextFormat.WmiDtd20)], r.TimeoutMs);
                return;
            }
            using var sw = Query($"SELECT * FROM Msvm_VirtualEthernetSwitch WHERE Name='{Id(r.Switch)}'")
                ?? throw new OperationException("the switch was not found. Check the switch ID");
            using var allocation = port ?? DefaultSetting(Port, "Microsoft:Hyper-V:Ethernet Connection");
            allocation["Parent"] = adapter.Path.Path;
            allocation["HostResource"] = new[] { sw.Path.Path };
            allocation["EnabledState"] = (ushort)2;
            if (port == null)
                Add(vm, allocation, r.TimeoutMs);
            else
                Modify([allocation.GetText(TextFormat.WmiDtd20)], r.TimeoutMs);
            return;
        }
        throw new OperationException("the adapter was not found. Check vm_info");
    }
}
