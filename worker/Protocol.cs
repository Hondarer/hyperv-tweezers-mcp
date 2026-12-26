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
}

internal sealed class Hello
{
    public int Protocol { get; set; }
}

internal sealed class VmInfo
{
    public string Id { get; set; } = "";
    public string Name { get; set; } = "";
    public string State { get; set; } = "";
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
}

[JsonSourceGenerationOptions(
    PropertyNamingPolicy = JsonKnownNamingPolicy.CamelCase,
    DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingNull)]
[JsonSerializable(typeof(Request))]
[JsonSerializable(typeof(Response))]
internal sealed partial class ProtocolJson : JsonSerializerContext;
