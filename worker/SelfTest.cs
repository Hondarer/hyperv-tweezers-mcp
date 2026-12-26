using System.Management;
using System.Text.Json;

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
            static string Item(string data) =>
                "<INSTANCE CLASSNAME=\"Msvm_KvpExchangeDataItem\"><PROPERTY NAME=\"Data\" TYPE=\"string\"><VALUE>" + data +
                "</VALUE></PROPERTY><PROPERTY NAME=\"Name\" TYPE=\"string\"><VALUE>OSPlatformId</VALUE></PROPERTY></INSTANCE>";
            return HyperV.KernelOf([Item("129")]) == HyperV.Kernel.OpenSource && HyperV.KernelOf([Item("2")]) == HyperV.Kernel.Windows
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
            return !Refused(HyperV.Kernel.Windows) && Refused(HyperV.Kernel.OpenSource) && Refused(HyperV.Kernel.Unknown);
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
        return ok ? 0 : 1;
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
