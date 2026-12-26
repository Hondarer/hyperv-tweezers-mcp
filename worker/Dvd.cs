using System.Management;

namespace Tweezers.Worker;

internal sealed partial class HyperV
{
    private static string? Iso(ManagementObject? media)
    {
        if (media == null)
            return null;
        if ((string)media["ResourceSubType"] != IsoDisk)
            throw new OperationException("check the DVD media in Hyper-V Manager");
        return HostResource(media);
    }

    private List<DvdInfo> Dvds(string vm)
    {
        var list = new List<DvdInfo>();
        foreach (var drive in Rows(Resources, vm, DvdDrive))
        {
            using var media = Child(vm, Storage, drive.Path.Path);
            list.Add(new DvdInfo { Id = (string)drive["InstanceID"], Path = Iso(media) });
        }
        return list;
    }

    public void Dvd(string vm, Request r)
    {
        using var system = System(vm);
        var state = (ushort)system["EnabledState"];
        CheckDeviceState(state);
        foreach (var drive in Rows(Resources, vm, DvdDrive))
        {
            if (r.Device == null)
                throw new OperationException("the VM already has a DVD drive. Check vm_info");
            if ((string)drive["InstanceID"] != r.Device)
                continue;
            using var media = Child(vm, Storage, drive.Path.Path);
            Expect(r.Expect, Iso(media));
            if (r.Path == null)
            {
                if (media == null)
                    throw new OperationException("the DVD drive is empty");
                Remove(media.Path.Path, r.TimeoutMs);
            }
            else if (media == null)
                Insert(vm, drive.Path.Path, r.Path, r.TimeoutMs);
            else
            {
                // Replace in one operation so a rejected ISO leaves the old one mounted.
                media["HostResource"] = new[] { r.Path };
                Modify([media.GetText(TextFormat.WmiDtd20)], r.TimeoutMs);
            }
            return;
        }
        if (r.Device != null || r.Expect != null || r.Path == null)
            throw new OperationException("the DVD drive was not found. Check vm_info");

        using var settings = ActiveSettings(vm);
        int generation = Generation(settings);
        var (controller, slot) = FreeSlot(vm, generation, state);
        using var added = DefaultSetting(Resources, DvdDrive);
        added["Parent"] = controller;
        added["AddressOnParent"] = slot;
        string? reported = null;
        Add(vm, added, r.TimeoutMs, (result, job) =>
        {
            if (result["ResultingResourceSettings"] is string[] { Length: 1 } paths)
                reported = paths[0];
            else if (job != null)
            {
                using var affected = job.GetRelated(Resources, "Msvm_AffectedJobElement", null, null, null, null, false, null);
                foreach (ManagementObject o in affected)
                {
                    using (o)
                        if ((string)o["ResourceSubType"] == DvdDrive && SamePath((string)o["Parent"], controller)
                            && (string)o["AddressOnParent"] == slot)
                            reported = o.Path.Path;
                }
            }
        });
        string drivePath = Rows(Resources, vm, DvdDrive)
            .Where(o => SamePath((string)o["Parent"], controller) && (string)o["AddressOnParent"] == slot
                && (reported == null || SamePath(reported, o.Path.Path)))
            .Select(o => o.Path.Path).SingleOrDefault()
            ?? throw new OperationException("could not identify the new DVD drive. Check Hyper-V Manager");
        try
        {
            Insert(vm, drivePath, r.Path, r.TimeoutMs);
        }
        catch (Exception e) when (e is not OperationException { JobPending: true })
        {
            // Do not remove a drive that another program has filled or a pending job may still use.
            try
            {
                using var media = Child(vm, Storage, drivePath);
                if (media == null)
                    Remove(drivePath, r.TimeoutMs);
            }
            catch (Exception)
            {
                throw new OperationException("insertion failed and the added DVD drive may remain. Check Hyper-V Manager");
            }
            throw;
        }
    }

    private void Insert(string vm, string drive, string path, int timeoutMs)
    {
        using var iso = DefaultSetting(Storage, IsoDisk);
        iso["Parent"] = drive;
        iso["HostResource"] = new[] { path };
        Add(vm, iso, timeoutMs);
    }

    internal static int SlotCount(int generation, ushort state) => generation switch
    {
        2 => 64,
        1 when state == StateOff => 2,
        1 => throw new OperationException("turn off the generation 1 VM before adding a DVD drive"),
        _ => throw new OperationException("check the VM generation in Hyper-V Manager"),
    };

    private (string Controller, string Slot) FreeSlot(string vm, int generation, ushort state)
    {
        int count = SlotCount(generation, state);
        string type = generation == 2 ? "Microsoft:Hyper-V:Synthetic SCSI Controller" : "Microsoft:Hyper-V:Emulated IDE Controller";
        foreach (var controller in Rows(Resources, vm, type))
        {
            string path = controller.Path.Path;
            var used = Rows(Resources, vm).Where(o => SamePath((string?)o["Parent"], path))
                .Select(o => (string)o["AddressOnParent"]).ToHashSet();
            for (int i = 0; i < count; i++)
                if (!used.Contains(i.ToString()))
                    return (path, i.ToString());
        }
        throw new OperationException("no free controller slot. Check the VM in Hyper-V Manager");
    }
}
