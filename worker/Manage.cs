using System.Diagnostics;
using System.Management;

namespace Tweezers.Worker;

/// <summary>Power and checkpoint operations. They can take minutes.</summary>
internal sealed partial class HyperV
{
    /// <summary>Written to the notes of a checkpoint, so that tweezers can tell its own ones from others.</summary>
    private const string CheckpointMark = "Created by tweezers";

    public void Power(string vm, string action, int timeoutMs)
    {
        var clock = Stopwatch.StartNew();
        switch (action)
        {
            case "start":
                RequestState(vm, StateRunning, clock, timeoutMs);
                break;
            case "turn_off":
                RequestState(vm, StateOff, clock, timeoutMs);
                break;
            case "shutdown":
                AskGuest(vm, "InitiateShutdown");
                WaitForState(vm, StateOff, clock, timeoutMs);
                break;
            case "restart":
                AskGuest(vm, "InitiateReboot");
                break;
            default:
                throw new OperationException($"unknown power action: {action}");
        }
    }

    private void RequestState(string vm, ushort state, Stopwatch clock, int timeoutMs)
    {
        using var system = System(vm);
        if ((ushort)system["EnabledState"] == state)
            throw new OperationException($"the VM is already {StateName(state)}");
        CallJob(system, "RequestStateChange", clock, timeoutMs, ("RequestedState", state));
        WaitForState(vm, state, clock, timeoutMs);
    }

    private void AskGuest(string vm, string method)
    {
        using var system = Running(vm);
        using var component = Query($"SELECT * FROM Msvm_ShutdownComponent WHERE SystemName='{system["Name"]}'")
            ?? throw new OperationException("the guest does not offer the shutdown integration service; it may still be starting");
        // Not forced: the guest may refuse, for example because of unsaved work.
        Invoke(component, method, ("Force", false), ("Reason", "Requested through tweezers"));
    }

    private void WaitForState(string vm, ushort state, Stopwatch clock, int timeoutMs)
    {
        while (true)
        {
            using (var system = System(vm))
            {
                var now = (ushort)system["EnabledState"];
                if (now == state)
                    return;
                if (clock.ElapsedMilliseconds >= timeoutMs)
                    throw new OperationException($"the VM is not {StateName(state)} yet (state: {StateName(now)}); check vm_list and the screen");
            }
            Thread.Sleep(500);
        }
    }

    public List<CheckpointInfo> Checkpoints(string vm)
    {
        string? current;
        using (var active = ActiveSettings(vm))
            current = CheckpointId(active["Parent"] as string);
        var list = new List<CheckpointInfo>();
        // The active settings and the checkpoints differ in VirtualSystemType only.
        using var searcher = new ManagementObjectSearcher(Scope, new ObjectQuery(
            $"SELECT * FROM Msvm_VirtualSystemSettingData WHERE VirtualSystemIdentifier='{Id(vm)}'"));
        using var results = searcher.Get();
        foreach (ManagementBaseObject o in results)
        {
            using (o)
            {
                if (!IsCheckpoint(o))
                    continue;
                var id = CheckpointId((string)o["InstanceID"])!;
                list.Add(new CheckpointInfo
                {
                    Id = id,
                    Name = (string)o["ElementName"],
                    Parent = CheckpointId(o["Parent"] as string),
                    Created = ManagementDateTimeConverter.ToDateTime((string)o["CreationTime"]).ToString("yyyy-MM-ddTHH:mm:ssK"),
                    Current = id == current,
                    Own = o["Notes"] is string[] notes && notes.Contains(CheckpointMark),
                });
            }
        }
        list.Sort((a, b) => string.CompareOrdinal(a.Created, b.Created));
        return list;
    }

    public CheckpointInfo CreateCheckpoint(string vm, string name, int timeoutMs)
    {
        var clock = Stopwatch.StartNew();
        using (var system = System(vm))
        using (var snapshots = Service("Msvm_VirtualSystemSnapshotService"))
        {
            CallJob(snapshots, "CreateSnapshot", clock, timeoutMs,
                ("AffectedSystem", system.Path.Path), ("SnapshotSettings", ""), ("SnapshotType", (ushort)2));
        }
        // A new checkpoint becomes the parent of the active settings.
        var created = Checkpoints(vm).Find(c => c.Current) ?? throw new OperationException("the new checkpoint was not found");
        // Hyper-V names a checkpoint itself; the name and the mark are set afterwards.
        using (var checkpoint = Checkpoint(vm, created.Id))
        using (var service = Service("Msvm_VirtualSystemManagementService"))
        {
            checkpoint["ElementName"] = name;
            checkpoint["Notes"] = new[] { CheckpointMark };
            CallJob(service, "ModifySystemSettings", clock, timeoutMs, ("SystemSettings", checkpoint.GetText(TextFormat.WmiDtd20)));
        }
        return Checkpoints(vm).Find(c => c.Id == created.Id) ?? throw new OperationException("the new checkpoint was not found");
    }

    public void ApplyCheckpoint(string vm, string id, int timeoutMs)
    {
        using (var system = System(vm))
        {
            if ((ushort)system["EnabledState"] is not (StateOff or StateSaved))
                throw new OperationException("the VM must be off or saved before a checkpoint is applied; use vm_power turn_off first, since its current state is lost anyway");
        }
        using var checkpoint = Checkpoint(vm, id);
        using var snapshots = Service("Msvm_VirtualSystemSnapshotService");
        CallJob(snapshots, "ApplySnapshot", Stopwatch.StartNew(), timeoutMs, ("Snapshot", checkpoint.Path.Path));
    }

    public void DeleteCheckpoint(string vm, string id, int timeoutMs)
    {
        using var checkpoint = Checkpoint(vm, id);
        using var snapshots = Service("Msvm_VirtualSystemSnapshotService");
        CallJob(snapshots, "DestroySnapshot", Stopwatch.StartNew(), timeoutMs, ("AffectedSnapshot", checkpoint.Path.Path));
    }

    /// <summary>Returns a checkpoint of this VM, never one of another VM or the active settings.</summary>
    private ManagementObject Checkpoint(string vm, string id)
    {
        var found = Query($"SELECT * FROM Msvm_VirtualSystemSettingData WHERE InstanceID='Microsoft:{Id(id)}' AND VirtualSystemIdentifier='{Id(vm)}'");
        if (found is null || !IsCheckpoint(found))
            throw new OperationException("the checkpoint was not found");
        return found;
    }

    private static bool IsCheckpoint(ManagementBaseObject settings) =>
        ((string)settings["VirtualSystemType"]).StartsWith("Microsoft:Hyper-V:Snapshot:", StringComparison.Ordinal);

    /// <summary>Reads the GUID from an InstanceID ("Microsoft:GUID") or from a path that ends with one.</summary>
    internal static string? CheckpointId(string? instance)
    {
        if (instance is null)
            return null;
        var tail = instance.TrimEnd('"');
        tail = tail[(tail.LastIndexOf(':') + 1)..];
        return Guid.TryParse(tail, out var id) ? id.ToString() : null;
    }

    /// <summary>Calls a method and waits for the job that it may start.</summary>
    private void CallJob(ManagementObject target, string method, Stopwatch clock, int timeoutMs, params (string Name, object Value)[] args)
    {
        using var result = Call(target, method, args);
        if (Convert.ToUInt32(result["ReturnValue"]) != JobStarted)
            return;
        using var job = new ManagementObject(Scope, new ManagementPath((string)result["Job"]), null);
        while (true)
        {
            job.Get();
            switch ((ushort)job["JobState"])
            {
                case 7 or 32768: // completed, completed with warnings
                    return;
                case 8 or 9 or 10: // terminated, killed, exception
                    throw new OperationException($"{method} failed: {((string?)job["ErrorDescription"])?.Trim()}");
            }
            if (clock.ElapsedMilliseconds >= timeoutMs)
                throw new OperationException($"{method} is still running in Hyper-V; check its result before trying again");
            Thread.Sleep(200);
        }
    }
}
