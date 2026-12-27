using System.Diagnostics;
using System.Management;
using System.Runtime.InteropServices;

namespace Tweezers.Worker;

/// <summary>Creates and deletes whole VMs. The front end creates and deletes the folder that holds one.</summary>
internal sealed partial class HyperV
{
    private const string SystemSettings = "Msvm_VirtualSystemSettingData";
    private const string DiskDrive = "Microsoft:Hyper-V:Synthetic Disk Drive";
    private const string VirtualDiskFile = "Microsoft:Hyper-V:Virtual Hard Disk";
    private const string ScsiController = "Microsoft:Hyper-V:Synthetic SCSI Controller";
    private const string EthernetPort = "Microsoft:Hyper-V:Synthetic Ethernet Port";
    private const string DiskName = "disk.vhdx";
    private const string NoGuardian = "this host has no certificate for virtual TPMs. The user can turn on the TPM of any generation 2 VM once in Hyper-V Manager, which creates it";

    /// <summary>
    /// First line of the notes while a VM is being created, with the name of its folder. Hyper-V chooses the ID of a new
    /// VM, so that the final mark can only be written afterwards.
    /// </summary>
    internal static string UnfinishedMark(string folder) => $"Creating by tweezers {folder}";

    /// <summary>Notes of a finished VM. The ID keeps a copy of the VM, which gets another one, from counting as created.</summary>
    internal static string FinishedMark(string id, string folder, string? template) =>
        $"Created by tweezers {id}\nFolder: {folder}" + (template == null ? "" : $"\nTemplate: {template}");

    /// <summary>Returns the lines that tweezers wrote. Other notes of the user stay in the worker.</summary>
    internal static string? MarkIn(string[] notes)
    {
        var lines = notes.SelectMany(n => n.Split('\n')).Select(l => l.Trim()).ToList();
        int first = lines.FindIndex(l => l.StartsWith("Created by tweezers ", StringComparison.Ordinal)
            || l.StartsWith("Creating by tweezers ", StringComparison.Ordinal));
        if (first < 0)
            return null;
        return string.Join('\n', lines.Skip(first).Take(1).Concat(lines.Skip(first + 1)
            .TakeWhile(l => l.StartsWith("Folder: ", StringComparison.Ordinal) || l.StartsWith("Template: ", StringComparison.Ordinal))));
    }

    public HostInfo Host()
    {
        using var settings = Service("Msvm_VirtualSystemManagementServiceSettingData");
        using var guardian = Guardian();
        return new HostInfo { DiskFolder = (string)settings["DefaultVirtualHardDiskPath"], Tpm = guardian != null };
    }

    /// <summary>Reads what kind of virtual disk a file is.</summary>
    public DiskInfo Image(string path)
    {
        using var images = Service("Msvm_ImageManagementService");
        return VirtualDisk(DiskData(images, path, "SettingData"), DiskData(images, path, "State"));
    }

    /// <summary>
    /// Creates a VM in the existing empty folder and returns its ID. When it fails, no VM remains, but files can: the
    /// front end deletes the folder.
    /// </summary>
    public string Create(Creation c, int timeoutMs)
    {
        var clock = Stopwatch.StartNew();
        string folder = Path.GetFileName(Path.TrimEndingDirectorySeparator(c.Folder));
        byte[]? protector = c.Tpm ? KeyProtector() : null;
        string disk = Path.Combine(c.Folder, DiskName);
        CreateDisk(c, disk, clock, timeoutMs);
        try
        {
            Define(c, folder, clock, timeoutMs);
            string vm = Unfinished(folder) ?? throw new OperationException("the new VM was not found");
            Equip(vm, c, disk, protector, timeoutMs);
            Rename(vm, FinishedMark(vm, folder, c.Template), clock, timeoutMs);
            return vm;
        }
        catch (Exception e) when (e is OperationException or ManagementException or COMException or UnauthorizedAccessException)
        {
            try
            {
                if (Unfinished(folder) is { } vm)
                    Destroy(vm, clock, timeoutMs + 60000);
            }
            catch (Exception)
            {
                throw new OperationException($"{e.Message.Trim()}. The unfinished VM \"{c.Name}\" remains; the user can delete it in Hyper-V Manager");
            }
            throw;
        }
    }

    private void CreateDisk(Creation c, string path, Stopwatch clock, int timeoutMs)
    {
        using var images = Service("Msvm_ImageManagementService");
        using var settings = NewInstance("Msvm_VirtualHardDiskSettingData");
        settings["Path"] = path;
        settings["Format"] = (ushort)3; // VHDX
        settings["Type"] = (ushort)(c.Source != null && !c.FullCopy ? 4 : 3); // differencing, dynamic
        if (c.Source == null)
            settings["MaxInternalSize"] = (ulong)c.DiskGb << 30;
        else if (!c.FullCopy)
            settings["ParentPath"] = c.Source;
        string text = settings.GetText(TextFormat.WmiDtd20);
        if (c.FullCopy)
            CallJob(images, "ConvertVirtualHardDisk", clock, timeoutMs, ("SourcePath", c.Source!), ("VirtualDiskSettingData", text));
        else
            CallJob(images, "CreateVirtualHardDisk", clock, timeoutMs, ("VirtualDiskSettingData", text));
    }

    private void Define(Creation c, string folder, Stopwatch clock, int timeoutMs)
    {
        using var settings = NewInstance(SystemSettings);
        settings["ElementName"] = c.Name;
        settings["VirtualSystemSubType"] = $"Microsoft:Hyper-V:SubType:{c.Generation}";
        settings["ConfigurationDataRoot"] = settings["SnapshotDataRoot"] = settings["SwapFileDataRoot"] = c.Folder;
        settings["Notes"] = new[] { UnfinishedMark(folder) };
        settings["AutomaticSnapshotsEnabled"] = false;
        if (c.Generation == 2)
        {
            settings["SecureBootEnabled"] = c.SecureBoot != "off";
            if (c.SecureBoot != "off")
                settings["SecureBootTemplateId"] = SecureBootTemplate(c.SecureBoot);
        }
        else
        {
            settings["BootOrder"] = new ushort[] { 2, 1, 3, 0 }; // hard disk, CD, network, floppy
        }
        using var service = Service("Msvm_VirtualSystemManagementService");
        CallJob(service, "DefineSystem", clock, timeoutMs, ("SystemSettings", settings.GetText(TextFormat.WmiDtd20)));
    }

    internal static string SecureBootTemplate(string name) => name switch
    {
        "windows" => "1734c6e8-3154-4dda-ba5f-a874cc483422",
        "linux" => "272e7447-90a4-4563-a4b9-8e4ab00526ce", // Microsoft UEFI Certificate Authority
        _ => throw new OperationException("unknown secure boot template"),
    };

    private void Equip(string vm, Creation c, string disk, byte[]? protector, int timeoutMs)
    {
        var m = new MemoryInfo { Mode = "static", StartupMb = c.MemoryMb, MinimumMb = c.MemoryMb, MaximumMb = c.MemoryMb };
        Configure(vm, new Request { Cpu = c.Cpu, Memory = m, TimeoutMs = timeoutMs });
        if (c.Generation == 2)
        {
            using var controller = DefaultSetting(Resources, ScsiController);
            Add(vm, controller, timeoutMs);
        }
        // The disk comes first, so that the VM starts from it once a system is installed there.
        var (parent, slot) = FreeSlot(vm, c.Generation, StateOff);
        using (var drive = DefaultSetting(Resources, DiskDrive))
        {
            drive["Parent"] = parent;
            drive["AddressOnParent"] = slot;
            Add(vm, drive, timeoutMs);
        }
        using (var file = DefaultSetting(Storage, VirtualDiskFile))
        {
            file["Parent"] = Rows(Resources, vm, DiskDrive).Select(o => o.Path.Path).Single();
            file["HostResource"] = new[] { disk };
            Add(vm, file, timeoutMs);
        }
        if (c.Iso != null)
            Dvd(vm, new Request { Path = c.Iso, TimeoutMs = timeoutMs });
        // Without a switch the adapter stays unconnected, so that vm_network can connect it later.
        using (var adapter = Query($"SELECT * FROM Msvm_SyntheticEthernetPortSettingData WHERE ResourceSubType='{EthernetPort}' AND InstanceID LIKE '%Default'")
            ?? throw new OperationException("Hyper-V has no default settings for a network adapter"))
        {
            adapter["ElementName"] = "Network Adapter";
            adapter["VirtualSystemIdentifiers"] = new[] { Guid.NewGuid().ToString("B") };
            Add(vm, adapter, timeoutMs);
        }
        if (c.Switch != null)
            Network(vm, new Request { Device = Adapters(vm).Select(o => (string)o["InstanceID"]).Single(), Switch = c.Switch, TimeoutMs = timeoutMs });
        if (protector != null)
            EnableTpm(vm, protector, timeoutMs);
    }

    private void Rename(string vm, string notes, Stopwatch clock, int timeoutMs)
    {
        using var settings = ActiveSettings(vm);
        settings["Notes"] = new[] { notes };
        using var service = Service("Msvm_VirtualSystemManagementService");
        CallJob(service, "ModifySystemSettings", clock, timeoutMs, ("SystemSettings", settings.GetText(TextFormat.WmiDtd20)));
    }

    private void EnableTpm(string vm, byte[] protector, int timeoutMs)
    {
        using var service = Service("Msvm_SecurityService");
        using (var security = Setting(vm, "Msvm_SecuritySettingData"))
            CallJob(service, "SetKeyProtector", Stopwatch.StartNew(), timeoutMs, ("SecuritySettingData", security.GetText(TextFormat.WmiDtd20)), ("KeyProtector", protector));
        using var changed = Setting(vm, "Msvm_SecuritySettingData");
        changed["TpmEnabled"] = true;
        CallJob(service, "ModifySecuritySettings", Stopwatch.StartNew(), timeoutMs, ("SecuritySettingData", changed.GetText(TextFormat.WmiDtd20)));
    }

    /// <summary>Returns a guardian of this host whose private key is here, or null.</summary>
    private static ManagementObject? Guardian()
    {
        ManagementObject? found = null;
        try
        {
            using var searcher = new ManagementObjectSearcher(@"root\Microsoft\Windows\Hgs", "SELECT * FROM MSFT_HgsGuardian");
            using var results = searcher.Get();
            foreach (ManagementObject o in results)
            {
                // Hyper-V Manager creates the one with this name.
                if (o["HasPrivateSigningKey"] is true && (found == null || (string)o["Name"] == "UntrustedGuardian"))
                    found = o;
            }
        }
        catch (ManagementException)
        {
            // Some editions of Windows lack the namespace.
        }
        return found;
    }

    private static byte[] KeyProtector()
    {
        using var guardian = Guardian() ?? throw new OperationException(NoGuardian);
        using var protectors = new ManagementClass(@"root\Microsoft\Windows\Hgs", "MSFT_HgsKeyProtector", null);
        using var input = protectors.GetMethodParameters("NewByGuardians");
        input["Owner"] = guardian;
        input["AllowUntrustedRoot"] = true; // the certificate is self-signed
        using var result = protectors.InvokeMethod("NewByGuardians", input, null);
        return (result["cmdletOutput"] as ManagementBaseObject)?["RawData"] as byte[]
            ?? throw new OperationException("Windows created no key protector for the virtual TPM");
    }

    private static string? RealizedId(ManagementBaseObject settings) =>
        IsCheckpoint(settings) ? null : CheckpointId((string)settings["InstanceID"]);

    private string? Unfinished(string folder)
    {
        string mark = UnfinishedMark(folder);
        return Rows(SystemSettings).Where(o => RealizedId(o) != null && MarkIn(Notes(o)) == mark).Select(RealizedId).SingleOrDefault();
    }

    /// <summary>Turns the VM off and deletes it with its checkpoints. The files of its disks can remain.</summary>
    public void Delete(string vm, string folder, int timeoutMs)
    {
        using (var settings = ActiveSettings(vm))
        {
            if (!SameFolder((string)settings["ConfigurationDataRoot"], folder))
                throw new OperationException("the folder of the VM changed. Check it in Hyper-V Manager");
        }
        Destroy(vm, Stopwatch.StartNew(), timeoutMs);
    }

    internal static bool SameFolder(string a, string b) =>
        string.Equals(Path.TrimEndingDirectorySeparator(a), Path.TrimEndingDirectorySeparator(b), StringComparison.OrdinalIgnoreCase);

    private void Destroy(string vm, Stopwatch clock, int timeoutMs)
    {
        using var system = System(vm);
        if ((ushort)system["EnabledState"] != StateOff)
        {
            CallJob(system, "RequestStateChange", clock, timeoutMs, ("RequestedState", StateOff));
            WaitForState(vm, StateOff, clock, timeoutMs);
        }
        using var service = Service("Msvm_VirtualSystemManagementService");
        CallJob(service, "DestroySystem", clock, timeoutMs, ("AffectedSystem", system.Path.Path));
    }

    private ManagementObject NewInstance(string cls)
    {
        using var type = new ManagementClass(Scope, new ManagementPath(cls), null);
        return type.CreateInstance();
    }
}
