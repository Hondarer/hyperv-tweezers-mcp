using System.Reflection;
using System.Text.Json.Serialization;

namespace Tweezers.Worker;

/// <summary>One request line. Fields that an operation does not use are left out.</summary>
internal sealed class Request
{
    public long Id { get; set; }
    public string Op { get; set; } = "";
    /// <summary>VM ID (GUID). Names are resolved by the front end, which also enforces the allowlist.</summary>
    public string? Vm { get; set; }
    public string? Text { get; set; }
    /// <summary>Keyboard layout for typing with key presses. Empty lets the worker choose.</summary>
    public string? Layout { get; set; }
    /// <summary>Wait after each character of the text.</summary>
    public bool Slow { get; set; }
    public string? Checkpoint { get; set; }
    public uint[]? Modifiers { get; set; }
    public uint Key { get; set; }
    /// <summary>Scan code (set 1) of a key to press instead of Key, for symbols.</summary>
    public uint Scancode { get; set; }
    public string? Action { get; set; }
    public int X { get; set; }
    public int Y { get; set; }
    /// <summary>Wheel steps for the scroll action, positive up.</summary>
    public int Delta { get; set; }
    /// <summary>How long the screen must stay still before it is returned. 0 returns the current screen.</summary>
    public int SettleMs { get; set; }
    public int TimeoutMs { get; set; }
    /// <summary>End of a drag.</summary>
    public int ToX { get; set; }
    public int ToY { get; set; }
    /// <summary>ID of the screen to compare with.</summary>
    public string? Since { get; set; }
    /// <summary>Part of the screen that is compared. Null means the whole screen.</summary>
    public Region? Region { get; set; }
    /// <summary>ID of a DVD drive or a network adapter. For dvd, null adds a drive.</summary>
    public string? Device { get; set; }
    /// <summary>
    /// What the device holds according to the front end, which checked it: the path of the ISO or the ID of the
    /// switch, or null for nothing. A change is refused when the device holds something else by now.
    /// </summary>
    public string? Expect { get; set; }
    /// <summary>The ISO to insert. Null ejects.</summary>
    public string? Path { get; set; }
    /// <summary>ID of the switch to connect to. Null disconnects.</summary>
    public string? Switch { get; set; }
    /// <summary>0 leaves the processors as they are.</summary>
    public int Cpu { get; set; }
    /// <summary>All memory settings, also those that stay. Null leaves them as they are.</summary>
    public MemoryInfo? Memory { get; set; }
    /// <summary>The VM to create.</summary>
    public Creation? Create { get; set; }
}

/// <summary>A VM to create. The front end checked the values and holds the files open.</summary>
internal sealed class Creation
{
    public string Name { get; set; } = "";
    /// <summary>Existing empty folder for the configuration and the disk. Its name is part of the mark in the notes.</summary>
    public string Folder { get; set; } = "";
    /// <summary>Name of the template, for the mark. Null for an ISO.</summary>
    public string? Template { get; set; }
    /// <summary>Virtual disk of the template. Null creates an empty disk.</summary>
    public string? Source { get; set; }
    /// <summary>Copies the whole template instead of creating a differencing disk.</summary>
    public bool FullCopy { get; set; }
    public int DiskGb { get; set; }
    public string? Iso { get; set; }
    public int Generation { get; set; }
    /// <summary>windows, linux or off.</summary>
    public string SecureBoot { get; set; } = "";
    public bool Tpm { get; set; }
    public int Cpu { get; set; }
    public int MemoryMb { get; set; }
    /// <summary>ID of the switch. Null leaves the adapter unconnected.</summary>
    public string? Switch { get; set; }
}

/// <summary>A part of the screen in pixels.</summary>
internal sealed class Region
{
    public int X { get; set; }
    public int Y { get; set; }
    public int Width { get; set; }
    public int Height { get; set; }
}

/// <summary>One response line. Error is set when the operation failed.</summary>
internal sealed class Response
{
    public long Id { get; set; }
    /// <summary>Percentage of the work that is done. A line with it comes before the response and holds nothing else.</summary>
    public int? Progress { get; set; }
    public string? Error { get; set; }
    public Hello? Hello { get; set; }
    public List<VmInfo>? Vms { get; set; }
    public Screen? Screen { get; set; }
    /// <summary>How the text was typed: "characters", or the layout whose keys were pressed.</summary>
    public string? Typed { get; set; }
    public List<CheckpointInfo>? Checkpoints { get; set; }
    public bool? Changed { get; set; }
    public Status? Status { get; set; }
    public Info? Info { get; set; }
    public List<SwitchInfo>? Switches { get; set; }
    public HostInfo? Host { get; set; }
    public DiskInfo? Image { get; set; }
    /// <summary>ID of the VM that was created.</summary>
    public string? Created { get; set; }
}

/// <summary>What creating a VM needs to know about the host.</summary>
internal sealed class HostInfo
{
    /// <summary>Folder for virtual disks in the settings of Hyper-V.</summary>
    public string DiskFolder { get; set; } = "";
    /// <summary>The host has a certificate for virtual TPMs.</summary>
    public bool Tpm { get; set; }
}

/// <summary>What tells whether a VM is ready. It is quick to read.</summary>
internal class Status
{
    public string State { get; set; } = "";
    /// <summary>ok, no_contact, error, or off (the VM does not run, or the service is disabled).</summary>
    public string Heartbeat { get; set; } = "";
    /// <summary>RFC 3339 with seconds. Only while the VM runs or is paused.</summary>
    public string? Started { get; set; }
    public long? UptimeSeconds { get; set; }
    /// <summary>windows, linux or other. Null while it is not known.</summary>
    public string? Kernel { get; set; }
}

/// <summary>Describes a VM. Unavailable names the JSON fields that could not be read.</summary>
internal sealed class Info : Status
{
    public int Generation { get; set; }
    public string Version { get; set; } = "";
    public int Cpu { get; set; }
    public MemoryInfo? Memory { get; set; }
    /// <summary>What the VM has now. 0 while it does not run.</summary>
    public int AssignedMemoryMb { get; set; }
    public List<ServiceInfo> Services { get; set; } = [];
    public List<NetworkInfo> Networks { get; set; } = [];
    public List<DiskInfo> Disks { get; set; } = [];
    public List<DvdInfo> Dvds { get; set; } = [];
    public CheckpointSettings? Checkpoints { get; set; }
    public GuestInfo? Guest { get; set; }
    public List<string> Unavailable { get; set; } = [];
}

/// <summary>With static memory all three sizes are the same.</summary>
internal sealed class MemoryInfo
{
    /// <summary>dynamic or static.</summary>
    public string Mode { get; set; } = "";
    public int StartupMb { get; set; }
    public int MinimumMb { get; set; }
    public int MaximumMb { get; set; }
}

internal sealed class ServiceInfo
{
    /// <summary>heartbeat, shutdown, time, key_value, vss or guest_service.</summary>
    public string Name { get; set; } = "";
    public bool Enabled { get; set; }
}

internal sealed class NetworkInfo
{
    public string Id { get; set; } = "";
    public string Name { get; set; } = "";
    /// <summary>Null when the adapter is not connected, even if Hyper-V remembers a switch.</summary>
    public string? SwitchId { get; set; }
    public string? SwitchName { get; set; }
    /// <summary>12 hexadecimal digits.</summary>
    public string? Mac { get; set; }
}

/// <summary>A virtual hard disk or a disk of the host. Its path is not sent.</summary>
internal sealed class DiskInfo
{
    /// <summary>fixed, dynamic, differencing or physical.</summary>
    public string Type { get; set; } = "";
    public long MaxBytes { get; set; }
    public long FileBytes { get; set; }
}

internal sealed class DvdInfo
{
    public string Id { get; set; } = "";
    /// <summary>Null when the drive is empty.</summary>
    public string? Path { get; set; }
}

internal sealed class CheckpointSettings
{
    /// <summary>disabled, production, production_only or standard.</summary>
    public string Type { get; set; } = "";
    public bool Automatic { get; set; }
}

/// <summary>What the guest reports about itself. A program in the guest can change it.</summary>
internal sealed class GuestInfo
{
    public string? OsName { get; set; }
    public string? OsVersion { get; set; }
    public string? ComputerName { get; set; }
    public List<string> Addresses { get; set; } = [];
}

internal sealed class SwitchInfo
{
    public string Id { get; set; } = "";
    public string Name { get; set; } = "";
}

internal sealed class Hello
{
    public int Protocol { get; set; }
    public string Version { get; set; } = "";

    /// <summary>The version that the build put into this exe.</summary>
    internal static string OwnVersion =>
        typeof(Hello).Assembly.GetCustomAttribute<AssemblyInformationalVersionAttribute>()?.InformationalVersion ?? "";
}

internal sealed class VmInfo
{
    public string Id { get; set; } = "";
    public string Name { get; set; } = "";
    public string State { get; set; } = "";
    /// <summary>The lines that tweezers wrote into the notes. Null when there are none.</summary>
    public string? Mark { get; set; }
    /// <summary>Folder of the configuration, only together with Mark.</summary>
    public string? Folder { get; set; }
}

internal sealed class CheckpointInfo
{
    public string Id { get; set; } = "";
    public string Name { get; set; } = "";
    public string? Parent { get; set; }
    public string Created { get; set; } = "";
    /// <summary>The VM runs on from this checkpoint.</summary>
    public bool Current { get; set; }
    /// <summary>Created by tweezers.</summary>
    public bool Own { get; set; }
}

internal sealed class Screen
{
    public int Width { get; set; }
    public int Height { get; set; }
    /// <summary>False when the screen was still changing at the timeout.</summary>
    public bool Settled { get; set; }
    /// <summary>RGB565 little endian, Width * Height * 2 bytes, without padding.</summary>
    public byte[] Rgb565 { get; set; } = [];
    /// <summary>For Request.Since. The worker keeps the newest screens.</summary>
    public string? Id { get; set; }
}

[JsonSourceGenerationOptions(
    PropertyNamingPolicy = JsonKnownNamingPolicy.CamelCase,
    DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingNull)]
[JsonSerializable(typeof(Request))]
[JsonSerializable(typeof(Response))]
internal sealed partial class ProtocolJson : JsonSerializerContext;
