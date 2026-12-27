using System.Diagnostics;
using System.Management;
using System.Runtime.InteropServices;

namespace Tweezers.Worker;

/// <summary>Power and checkpoint operations. They can take minutes.</summary>
internal sealed partial class HyperV
{
    /// <summary>Gets the percentage that Hyper-V reports while an operation runs. The steps are coarse.</summary>
    public Action<int>? Progress { get; set; }

    /// <summary>
    /// The line in the notes of a checkpoint that tells the ones of tweezers from others. It holds the ID of the
    /// checkpoint, so that notes which someone copied to another checkpoint do not make that one deletable.
    /// </summary>
    private static string CheckpointMark(string id) => $"Created by tweezers {id}";

    public void Power(string vm, string action, int timeoutMs)
    {
        var clock = Stopwatch.StartNew();
        switch (action)
        {
            case "start" or "turn_off" or "save" or "pause" or "resume":
                RequestState(vm, action, clock, timeoutMs);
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

    internal static ushort PowerTarget(string action, ushort current)
    {
        if (current == StatePaused && action == "start")
            throw new OperationException("the VM is paused. Use vm_power resume");
        return action switch
        {
            "start" => StateRunning,
            "turn_off" => StateOff,
            "save" when current is StateRunning or StatePaused => StateSaved,
            "pause" when current == StateRunning => StatePaused,
            "resume" when current == StatePaused => StateRunning,
            "save" => throw new OperationException("save requires a running or paused VM"),
            "pause" => throw new OperationException("pause requires a running VM"),
            _ => throw new OperationException("resume requires a paused VM"),
        };
    }

    private void RequestState(string vm, string action, Stopwatch clock, int timeoutMs)
    {
        using var system = System(vm);
        var current = (ushort)system["EnabledState"];
        ushort state = PowerTarget(action, current);
        if (current == state)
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
                    Own = Notes(o).SelectMany(n => n.Split('\n')).Any(line => line.Trim() == CheckpointMark(id)),
                });
            }
        }
        list.Sort((a, b) => string.CompareOrdinal(a.Created, b.Created));
        return list;
    }

    private static string[] Notes(ManagementBaseObject settings) => settings["Notes"] as string[] ?? [];

    public CheckpointInfo CreateCheckpoint(string vm, string name, int timeoutMs)
    {
        var clock = Stopwatch.StartNew();
        var before = Checkpoints(vm).Select(c => c.Id).ToHashSet();
        var reported = new HashSet<string?>();
        using (var system = System(vm))
        using (var snapshots = Service("Msvm_VirtualSystemSnapshotService"))
        {
            CallJob(snapshots, "CreateSnapshot", clock, timeoutMs, (result, job) => reported = Reported(result, job),
                ("AffectedSystem", system.Path.Path), ("SnapshotSettings", ""), ("SnapshotType", (ushort)2));
        }
        string? id = null;
        try
        {
            id = Created(before, reported, Checkpoints(vm).Select(c => c.Id));
            if (id is null)
                throw new OperationException("it could not be told from others that were created at the same time");
            // Hyper-V names a checkpoint itself; the name and the mark are set afterwards.
            using (var checkpoint = Checkpoint(vm, id))
            using (var service = Service("Msvm_VirtualSystemManagementService"))
            {
                checkpoint["ElementName"] = name;
                checkpoint["Notes"] = new[] { string.Join('\n', Notes(checkpoint).Append(CheckpointMark(id)).Where(n => n != "")) };
                CallJob(service, "ModifySystemSettings", clock, timeoutMs, ("SystemSettings", checkpoint.GetText(TextFormat.WmiDtd20)));
            }
            return Checkpoints(vm).Find(c => c.Id == id) ?? throw new OperationException("it was not found afterwards");
        }
        catch (Exception e) when (e is OperationException or ManagementException or COMException)
        {
            // Without this the agent might create another one.
            throw new OperationException($"the checkpoint was created{(id is null ? "" : $" (ID {id})")}, but it may lack its name and the mark of tweezers: "
                + $"{e.Message.Trim()}; do not create it again. If it is not needed, the user can delete it in Hyper-V Manager");
        }
    }

    /// <summary>
    /// Returns the ID of the created checkpoint, or null if that is uncertain. The parent of the active settings would
    /// be a wrong answer when another program created a checkpoint right afterwards.
    /// </summary>
    internal static string? Created(HashSet<string> before, HashSet<string?> reported, IEnumerable<string> after)
    {
        var added = after.Where(id => !before.Contains(id)).ToList();
        var known = added.Where(reported.Contains).ToList();
        return known.Count == 1 ? known[0] : known.Count == 0 && added.Count == 1 ? added[0] : null;
    }

    /// <summary>Returns the IDs that Hyper-V reports for a new checkpoint.</summary>
    private static HashSet<string?> Reported(ManagementBaseObject result, ManagementObject? job)
    {
        if (job is null)
            return [CheckpointId(result["ResultingSnapshot"] as string)];
        // ResultingSnapshot stays empty when a job creates the checkpoint. The job knows what it affected.
        var ids = new HashSet<string?>();
        using var affected = job.GetRelated("Msvm_VirtualSystemSettingData", "Msvm_AffectedJobElement", null, null, null, null, false, null);
        foreach (ManagementBaseObject o in affected)
        {
            using (o)
                ids.Add(CheckpointId((string)o["InstanceID"]));
        }
        return ids;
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

    // The type can be missing right after a VM was created.
    private static bool IsCheckpoint(ManagementBaseObject settings) =>
        settings["VirtualSystemType"] is string type && type.StartsWith("Microsoft:Hyper-V:Snapshot:", StringComparison.Ordinal);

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
    private void CallJob(ManagementObject target, string method, Stopwatch clock, int timeoutMs, params (string Name, object Value)[] args) =>
        CallJob(target, method, clock, timeoutMs, null, args);

    /// <summary>Does the same and passes the result, and the job if there was one, to <paramref name="done"/>.</summary>
    private void CallJob(ManagementObject target, string method, Stopwatch clock, int timeoutMs,
        Action<ManagementBaseObject, ManagementObject?>? done, params (string Name, object Value)[] args)
    {
        using var result = Call(target, method, args);
        if (Convert.ToUInt32(result["ReturnValue"]) != JobStarted)
        {
            done?.Invoke(result, null);
            return;
        }
        using var job = new ManagementObject(Scope, new ManagementPath((string)result["Job"]), null);
        while (true)
        {
            job.Get();
            if (job["PercentComplete"] is ushort percent)
                Progress?.Invoke(percent);
            switch ((ushort)job["JobState"])
            {
                case 7 or 32768: // completed, completed with warnings
                    done?.Invoke(result, job);
                    return;
                case 8 or 9 or 10: // terminated, killed, exception
                    throw new OperationException($"{method} failed: {((string?)job["ErrorDescription"])?.Trim()}");
            }
            if (clock.ElapsedMilliseconds >= timeoutMs)
                throw new OperationException($"{method} is still running in Hyper-V; check its result before trying again") { JobPending = true };
            Thread.Sleep(200);
        }
    }
}
