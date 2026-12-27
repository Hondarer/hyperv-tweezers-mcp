using System.Management;
using System.Text.Json;
using System.Xml.Linq;

namespace Tweezers.Worker;

/// <summary>
/// Checks, without Hyper-V, what trimming can break in the published exe: a WMI query, a method call that
/// returns a byte array (as the screen does), and the JSON protocol.
/// </summary>
internal static class SelfTest
{
    public static int Run()
    {
        bool ok = Check("WMI query", () =>
        {
            using var searcher = new ManagementObjectSearcher(@"root\cimv2", "SELECT Version FROM Win32_OperatingSystem");
            using var results = searcher.Get();
            return results.Count == 1;
        });
        ok &= Check("WMI method with a byte array", () =>
        {
            using var registry = new ManagementClass(@"root\default", "StdRegProv", null);
            using var input = registry.GetMethodParameters("GetBinaryValue");
            input["hDefKey"] = 0x80000002u; // HKEY_LOCAL_MACHINE
            input["sSubKeyName"] = @"SOFTWARE\Microsoft\Windows NT\CurrentVersion";
            input["sValueName"] = "DigitalProductId";
            using var output = registry.InvokeMethod("GetBinaryValue", input, null);
            return Convert.ToUInt32(output["ReturnValue"]) == 0 && output["uValue"] is byte[] { Length: > 0 };
        });
        ok &= Check("screen data", () =>
        {
            var pixels = HyperV.Pixels([0, 0, 0, 8, 1, 2, 3, 4], 2, 1);
            var a = new Screen { Width = 2, Height = 1, Rgb565 = pixels };
            return pixels is [1, 2, 3, 4] && HyperV.SameScreen(a, a);
        });
        ok &= Check("screen changes", () =>
        {
            var a = new Screen { Width = 10, Height = 10, Rgb565 = new byte[200] };
            var b = new Screen { Width = 10, Height = 10, Rgb565 = new byte[200] };
            var region = new Region { X = 8, Y = 8, Width = 12, Height = 12 };
            HyperV.CheckRegion(region, 20, 20);
            Array.Fill(b.Rgb565, (byte)1);
            for (int i = 96; i < 100; i++)
                b.Rgb565[2 * i] = b.Rgb565[2 * i + 1] = 0;
            if (HyperV.SameScreen(a, b) || !HyperV.SameScreen(a, b, region))
                return false;
            b.Rgb565[193] = 1;
            var frame = new HyperV.Frame(20, 20, a);
            return !HyperV.SameScreen(a, b, region) && !HyperV.SameFrame(frame, frame with { Width = 21 }, null)
                && Refused(() => HyperV.CheckRegion(region, 19, 20))
                && Refused(() => HyperV.CheckRegion(region, 20, 19))
                && Refused(() => HyperV.CheckRegion(new Region { X = int.MaxValue, Width = 2, Height = 1 }, 20, 20))
                && Refused(() => HyperV.CheckRegion(new Region(), 20, 20));
        });
        ok &= Check("screen IDs", () =>
        {
            string vm = Guid.NewGuid().ToString();
            var worker = new HyperV();
            var frame = new HyperV.Frame(2, 2, new Screen());
            var ids = Enumerable.Range(0, 9).Select(_ => worker.Remember(vm, frame)).ToArray();
            var next = new HyperV();
            return ids.Distinct().Count() == 9 && !ids.Contains(next.Remember(vm, frame))
                && ids.Skip(1).All(id => worker.Previous(vm.ToUpperInvariant(), id) == frame)
                && Refused(() => worker.Previous(vm, ids[0]), "new screenshot")
                && Refused(() => worker.Previous(Guid.NewGuid().ToString(), ids[8]), "new screenshot")
                && Refused(() => next.Previous(vm, ids[8]), "new screenshot");
        });
        ok &= Check("mouse bounds", () =>
        {
            HyperV.CheckPoint(0, 9, 10, 10);
            return Refused(() => HyperV.CheckPoint(-1, 0, 10, 10)) && Refused(() => HyperV.CheckPoint(10, 0, 10, 10))
                && Refused(() => HyperV.CheckPoint(0, -1, 10, 10)) && Refused(() => HyperV.CheckPoint(0, 10, 10, 10));
        });
        ok &= Check("power states", () =>
        {
            foreach (ushort state in new ushort[] { 2, 3, 6, 9, 10 })
            {
                if (Refused(() => HyperV.PowerTarget("pause", state)) != (state != 2)
                    || Refused(() => HyperV.PowerTarget("resume", state)) != (state != 9)
                    || Refused(() => HyperV.PowerTarget("save", state)) != (state is not (2 or 9)))
                    return false;
            }
            return HyperV.PowerTarget("save", 9) == 6 && HyperV.PowerTarget("pause", 2) == 9
                && HyperV.PowerTarget("resume", 9) == 2 && Refused(() => HyperV.PowerTarget("start", 9), "resume");
        });
        ok &= Check("devices", () =>
        {
            HyperV.Expect(null, null);
            HyperV.Expect("same", "same");
            foreach (ushort state in new ushort[] { 2, 3, 9 })
                HyperV.CheckDeviceState(state);
            return Refused(() => HyperV.Expect(null, "new")) && Refused(() => HyperV.Expect("old", null))
                && Refused(() => HyperV.Expect("old", "new")) && Refused(() => HyperV.CheckDeviceState(6))
                && Refused(() => HyperV.CheckDeviceState(10)) && Refused(() => HyperV.SlotCount(1, 2), "turn off")
                && HyperV.SlotCount(1, 3) == 2 && HyperV.SlotCount(2, 2) == 64;
        });
        ok &= Check("configuration", () =>
        {
            var m = new MemoryInfo { Mode = "static", StartupMb = 512, MinimumMb = 512, MaximumMb = 512 };
            HyperV.CheckConfiguration(3, 2, m);
            m.MinimumMb = 256;
            if (!Refused(() => HyperV.CheckConfiguration(3, 0, m)))
                return false;
            m.Mode = "dynamic";
            HyperV.CheckConfiguration(3, 0, m);
            m.MinimumMb = 255;
            if (!Refused(() => HyperV.CheckConfiguration(3, 0, m)))
                return false;
            m.MinimumMb = 514;
            return Refused(() => HyperV.CheckConfiguration(3, 0, m)) && Refused(() => HyperV.CheckConfiguration(3, 0, null))
                && Refused(() => HyperV.CheckConfiguration(2, 1, null)) && Refused(() => HyperV.CheckConfiguration(9, 1, null))
                && Refused(() => HyperV.CheckConfiguration(6, 1, null));
        });
        ok &= Check("restart time", () =>
        {
            var worker = new HyperV();
            var end = new DateTime(2026, 1, 1, 0, 0, 10, DateTimeKind.Utc);
            return worker.Started("vm", end, 9001) == "2026-01-01T00:00:00Z"
                && worker.Started("vm", end.AddSeconds(1), 9999) == "2026-01-01T00:00:00Z"
                && worker.Started("vm", end.AddSeconds(2), 1000) == "2026-01-01T00:00:11Z";
        });
        ok &= Check("VM information", () =>
        {
            static string Property(string name, string data) => $"<PROPERTY NAME='{name}'><VALUE>{data}</VALUE></PROPERTY>";
            static string Item(string name, string data) => $"<INSTANCE>{Property("Name", name)}{Property("Data", data)}</INSTANCE>";
            var info = new Info();
            HyperV.ReadField(info, "memory", () => throw new ManagementException());
            HyperV.ReadField(info, "guest", () => info.Guest = HyperV.Guest([Item("OSName", "Test"),
                Item("NetworkAddressIPv4", "192.0.2.1;192.0.2.2;"), Item("NetworkAddressIPv6", "::1")]));
            var disk = HyperV.VirtualDisk(XElement.Parse($"<INSTANCE>{Property("Type", "4")}{Property("MaxInternalSize", "4294967296")}</INSTANCE>"),
                XElement.Parse($"<INSTANCE>{Property("FileSize", "123")}</INSTANCE>"));
            return HyperV.Heartbeat([2, 12]) == "ok" && HyperV.Heartbeat([12]) == "no_contact" && HyperV.Heartbeat([6]) == "error"
                && info.Unavailable is ["memory"] && info.Guest is { OsName: "Test", Addresses: ["192.0.2.1", "192.0.2.2", "::1"] }
                && disk is { Type: "differencing", MaxBytes: 4294967296, FileBytes: 123 };
        });
        ok &= Check("stage 3 JSON", () =>
        {
            var r = JsonSerializer.Deserialize("""{"op":"screen_changed","since":"a","region":{"x":2,"y":4,"width":50,"height":60}}""", ProtocolJson.Default.Request);
            var response = new Response { Changed = false, Info = new Info { State = "off", Unavailable = ["dvds"] } };
            var line = JsonSerializer.Serialize(response, ProtocolJson.Default.Response);
            return r is { Since: "a", Region: { X: 2, Y: 4, Width: 50, Height: 60 } }
                && JsonSerializer.Deserialize(line, ProtocolJson.Default.Response) is { Changed: false, Info: { State: "off", Unavailable: ["dvds"] } };
        });
        ok &= Check("embedded instance", () =>
        {
            // Naming a checkpoint sends a modified instance as text.
            using var env = new ManagementClass(@"root\cimv2", "Win32_Environment", null);
            using var instance = env.CreateInstance();
            instance["Name"] = "tweezers-self-test"; // not saved
            return instance.GetText(TextFormat.WmiDtd20).Contains("tweezers-self-test");
        });
        ok &= Check("checkpoint ID", () =>
            HyperV.CheckpointId("Microsoft:0CF90289-2A83-40CF-A4FF-A6897207CF17") == "0cf90289-2a83-40cf-a4ff-a6897207cf17"
            && HyperV.CheckpointId("\\\\HOST\\root\\virtualization\\v2:Msvm_VirtualSystemSettingData.InstanceID=\"Microsoft:0CF90289-2A83-40CF-A4FF-A6897207CF17\"") == "0cf90289-2a83-40cf-a4ff-a6897207cf17"
            && HyperV.CheckpointId(null) is null);
        ok &= Check("created checkpoint", () =>
        {
            // The one that Hyper-V reports counts, else the only new one. Two new ones without a report are uncertain.
            HashSet<string> before = ["a"];
            return HyperV.Created(before, ["c"], ["a", "b", "c"]) == "c" && HyperV.Created(before, [], ["a", "b"]) == "b"
                && HyperV.Created(before, [null], ["a", "b"]) == "b" && HyperV.Created(before, ["a"], ["a", "b"]) == "b"
                && HyperV.Created(before, [], ["a", "b", "c"]) is null && HyperV.Created(before, ["b", "c"], ["a", "b", "c"]) is null
                && HyperV.Created(before, ["a"], ["a"]) is null;
        });
        ok &= Check("marks of created VMs", () =>
        {
            const string id = "0cf90289-2a83-40cf-a4ff-a6897207cf17";
            string mark = HyperV.FinishedMark(id, "folder", "win11");
            return mark == $"Created by tweezers {id}\nFolder: folder\nTemplate: win11"
                && HyperV.MarkIn(["my secret\r\n" + mark.Replace("\n", "\r\n") + "\r\nanother secret"]) == mark
                && HyperV.MarkIn([HyperV.FinishedMark(id, "folder", null)]) == $"Created by tweezers {id}\nFolder: folder"
                && HyperV.MarkIn([HyperV.UnfinishedMark("folder")]) == "Creating by tweezers folder"
                && HyperV.MarkIn(["my secret", ""]) is null && HyperV.MarkIn([]) is null
                && HyperV.SameFolder(@"D:\VMs\a\", @"d:\vms\A") && !HyperV.SameFolder(@"D:\VMs\a", @"D:\VMs\b")
                && HyperV.SecureBootTemplate("windows") != HyperV.SecureBootTemplate("linux") && Refused(() => HyperV.SecureBootTemplate("other"));
        });
        ok &= Check("stage 5 JSON", () =>
        {
            var r = JsonSerializer.Deserialize("""{"op":"create","create":{"name":"a","folder":"f","source":"s","fullCopy":true,"generation":2,"secureBoot":"linux","tpm":true,"cpu":2,"memoryMb":4096}}""", ProtocolJson.Default.Request);
            var line = JsonSerializer.Serialize(new Response { Created = "id", Host = new HostInfo { DiskFolder = "d", Tpm = true } }, ProtocolJson.Default.Response);
            return r is { Op: "create", Create: { Name: "a", Folder: "f", Source: "s", FullCopy: true, Iso: null, Generation: 2, SecureBoot: "linux", Tpm: true, Cpu: 2, MemoryMb: 4096 } }
                && line.Contains("\"created\":\"id\"") && line.Contains("\"host\":{\"diskFolder\":\"d\",\"tpm\":true}");
        });
        ok &= Check("WMI association", () =>
        {
            // The job that creates a checkpoint is asked in this way what it affected.
            using var searcher = new ManagementObjectSearcher(@"root\cimv2", "SELECT * FROM Win32_ComputerSystem");
            using var results = searcher.Get();
            foreach (ManagementObject computer in results)
            {
                using (computer)
                using (var related = computer.GetRelated("Win32_OperatingSystem", "Win32_SystemOperatingSystem", null, null, null, null, false, null))
                    return related.Count == 1;
            }
            return false;
        });
        ok &= Check("key presses", () =>
        {
            var ascii = string.Concat(Enumerable.Range(0x20, 0x5F).Select(i => (char)i));
            return HyperV.KeyPresses(ascii, "us").Count == ascii.Length && HyperV.KeyPresses(ascii, "jp").Count == ascii.Length
                && HyperV.KeyPress(0x73) is [0x73, 0xF3]
                && HyperV.KeyPresses("a", "us") is [[0x1E, 0x9E]]
                && HyperV.KeyPresses("@_", "us") is [[0x2A, 0x03, 0x83, 0xAA], [0x2A, 0x0C, 0x8C, 0xAA]]
                && HyperV.KeyPresses("@_", "jp") is [[0x1A, 0x9A], [0x2A, 0x73, 0xF3, 0xAA]];
        });
        ok &= Check("guest kernel", () =>
        {
            static string Item(string data, string name = "OSPlatformId") =>
                "<INSTANCE CLASSNAME=\"Msvm_KvpExchangeDataItem\"><PROPERTY NAME=\"Data\" TYPE=\"string\"><VALUE>" + data +
                "</VALUE></PROPERTY><PROPERTY NAME=\"Name\" TYPE=\"string\"><VALUE>" + name + "</VALUE></PROPERTY></INSTANCE>";
            return HyperV.KernelOf([Item("129")]) == HyperV.Kernel.Linux && HyperV.KernelOf([Item("2")]) == HyperV.Kernel.Windows
                && HyperV.KernelOf([Item("130")]) == HyperV.Kernel.Other
                && HyperV.KernelOf([Item("7", "OSMajorVersion"), Item("128", "OSVendor")]) == HyperV.Kernel.Linux
                && HyperV.KernelOf([Item("0", "OSVendor")]) == HyperV.Kernel.Unknown
                && HyperV.KernelOf([Item("128", "OSVendor"), Item("2")]) == HyperV.Kernel.Windows
                && HyperV.KernelName(HyperV.Kernel.Linux) == "linux" && HyperV.KernelName(HyperV.Kernel.Unknown) == null
                && HyperV.KernelOf([Item("0")]) == HyperV.Kernel.Unknown && HyperV.KernelOf([Item("")]) == HyperV.Kernel.Unknown
                && HyperV.KernelOf([]) == HyperV.Kernel.Unknown;
        });
        ok &= Check("text that is not ASCII", () =>
        {
            static bool Refused(HyperV.Kernel kernel)
            {
                try
                {
                    HyperV.RequireWindows(kernel);
                    return false;
                }
                catch (OperationException)
                {
                    return true;
                }
            }
            return !Refused(HyperV.Kernel.Windows) && Refused(HyperV.Kernel.Linux) && Refused(HyperV.Kernel.Other) && Refused(HyperV.Kernel.Unknown);
        });
        ok &= Check("characters", () => HyperV.Characters("aあ😀𠮷").SequenceEqual(["a", "あ", "😀", "𠮷"]));
        ok &= Check("JSON", () =>
        {
            var request = JsonSerializer.Deserialize("""{"id":7,"op":"keys","modifiers":[91],"key":82,"scancode":53,"slow":true}""", ProtocolJson.Default.Request);
            var line = JsonSerializer.Serialize(new Response { Id = 7, Screen = new Screen { Rgb565 = [1] } }, ProtocolJson.Default.Response);
            var progress = JsonSerializer.Serialize(new Response { Id = 7, Progress = 0 }, ProtocolJson.Default.Response);
            return progress == """{"id":7,"progress":0}""" && !line.Contains("progress")
                && request is { Id: 7, Op: "keys", Modifiers: [91], Key: 82, Scancode: 53, Slow: true } && line.Contains("\"rgb565\":\"AQ==\"") && !line.Contains("error");
        });
        ok &= Check("version", () => Hello.OwnVersion.Length > 0);
        return ok ? 0 : 1;
    }

    private static bool Refused(Action action, string message = "")
    {
        try
        {
            action();
            return false;
        }
        catch (OperationException e)
        {
            return e.Message.Contains(message);
        }
    }

    private static bool Check(string name, Func<bool> test)
    {
        string result;
        bool ok = false;
        try
        {
            ok = test();
            result = ok ? "ok" : "FAIL";
        }
        catch (Exception e)
        {
            result = $"FAIL {e.GetType().Name}: {e.Message}";
        }
        Console.WriteLine($"{name}: {result}");
        return ok;
    }
}
