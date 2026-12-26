using System.Management;
using System.Text;
using System.Xml.Linq;

namespace Tweezers.Worker;

/// <summary>Typing text, either as characters or as presses of the keys that give them.</summary>
internal sealed partial class HyperV
{
    private const byte ShiftScancode = 0x2A;
    private const byte Released = 0x80;

    /// <summary>
    /// The wait after each character of slow typing. Notepad of Windows 11 loses some of the faster input, sent
    /// as characters or as keys: lines broke with waits of up to 30 ms, and none did with 45 ms.
    /// </summary>
    private const int SlowMs = 50;

    // Keys by scan code (set 1): the character without and with shift.
    private static readonly (byte Code, string Chars)[] LetterKeys =
    [
        .. Row(0x10, "qQ wW eE rR tT yY uU iI oO pP"),
        .. Row(0x1E, "aA sS dD fF gG hH jJ kK lL"),
        .. Row(0x2C, "zZ xX cC vV bB nN mM ,< .> /?"),
        (0x39, " "),
    ];
    private static readonly Dictionary<string, Dictionary<char, byte[]>> Layouts = new()
    {
        ["us"] = Scancodes(
        [
            .. LetterKeys,
            .. Row(0x02, "1! 2@ 3# 4$ 5% 6^ 7& 8* 9( 0) -_ =+"),
            .. Row(0x1A, "[{ ]}"), .. Row(0x27, ";: '\" `~"), (0x2B, "\\|"),
        ]),
        ["jp"] = Scancodes(
        [
            .. LetterKeys,
            .. Row(0x02, "1! 2\" 3# 4$ 5% 6& 7' 8( 9) 0 -= ^~"),
            .. Row(0x1A, "@` [{"), .. Row(0x27, ";+ :*"), (0x2B, "]}"),
            (0x73, "\\_"), (0x7D, "\\|"),
        ]),
    };

    /// <summary>
    /// Types text and returns how: "characters", or the layout whose keys were pressed. Hyper-V sends characters,
    /// which do not depend on the keyboard layout of the guest, but the keyboard driver of Linux takes them for
    /// scan codes and types something else. Such guests get key presses instead, for the given layout. An empty
    /// layout means characters, or "us" for such guests.
    /// </summary>
    public string TypeText(string vm, string text, string layout, bool slow)
    {
        using var system = Running(vm);
        using var keyboard = Device(system, "Msvm_Keyboard");
        if (layout == "")
        {
            var kernel = KernelOf(system);
            if (!Ascii.IsValid(text))
                RequireWindows(kernel);
            if (TakesKeys(kernel))
                layout = "us";
        }
        if (layout == "")
        {
            foreach (var part in slow ? Characters(text) : [text])
            {
                Invoke(keyboard, "TypeText", ("asciiText", part));
                if (slow)
                    Thread.Sleep(SlowMs);
            }
            return "characters";
        }
        // One call per character: from somewhere between 12 and 24 codes per call, Hyper-V drops the first ones.
        foreach (var codes in KeyPresses(text, layout))
        {
            Invoke(keyboard, "TypeScancodes", ("scancodes", codes));
            if (slow)
                Thread.Sleep(SlowMs);
        }
        return layout;
    }

    /// <summary>
    /// Refuses text that is not ASCII unless the guest is known to run Windows. A Linux guest whose kernel is not
    /// known yet would take the characters for scan codes, and so for keys such as Enter.
    /// </summary>
    internal static void RequireWindows(Kernel kernel)
    {
        if (TakesKeys(kernel))
            throw new OperationException("this guest takes key presses, which can type ASCII text only");
        if (kernel != Kernel.Windows)
            throw new OperationException("it is not known yet whether this guest runs Windows, so only ASCII text can be typed; wait until the guest has started");
    }

    /// <summary>Splits text into characters. The two halves of a surrogate pair stay together.</summary>
    internal static IEnumerable<string> Characters(string text) => text.EnumerateRunes().Select(r => r.ToString());

    /// <summary>Returns the scan codes of each character. All of them are looked up before any is sent.</summary>
    internal static List<byte[]> KeyPresses(string text, string layout)
    {
        if (!Layouts.TryGetValue(layout, out var keys))
            throw new OperationException("unknown keyboard layout");
        var presses = new List<byte[]>(text.Length);
        foreach (char c in text)
            presses.Add(keys.TryGetValue(c, out var codes) ? codes : throw new OperationException("the text has a character that the layout does not have"));
        return presses;
    }

    internal enum Kernel { Unknown, Windows, Linux, Other }

    /// <summary>The keyboard drivers of these guests read characters as scan codes.</summary>
    private static bool TakesKeys(Kernel kernel) => kernel is Kernel.Linux or Kernel.Other;

    internal static string? KernelName(Kernel kernel) => kernel switch
    {
        Kernel.Windows => "windows",
        Kernel.Linux => "linux",
        Kernel.Other => "other",
        _ => null,
    };

    private Kernel KernelOf(ManagementObject system)
    {
        using var kvp = Query($"SELECT * FROM Msvm_KvpExchangeComponent WHERE SystemName='{system["Name"]}'");
        return kvp?["GuestIntrinsicExchangeItems"] is string[] items ? KernelOf(items) : Kernel.Unknown;
    }

    /// <summary>
    /// Tells as what the kernel of the guest identified itself to Hyper-V. Hyper-V fills in OSPlatformId without a
    /// daemon in the guest: 2 for Windows, 129 for Linux. The top bit means open source. There is no value at first
    /// after the start, or while the integration service for key-value pairs is disabled.
    /// Some Ubuntu kernels, such as 7.0.0-30 of the 26.04 installer, leave out the bit for open source in their ID
    /// (https://bugs.launchpad.net/bugs/2158462). Hyper-V then shows no OSPlatformId but the vendor of the kernel, 128
    /// for Canonical. Firmware has the vendor 0.
    /// </summary>
    internal static Kernel KernelOf(string[] items)
    {
        uint vendor = 0;
        foreach (var item in items)
        {
            string? name = null, data = null;
            foreach (var property in XElement.Parse(item).Elements("PROPERTY"))
            {
                switch ((string?)property.Attribute("NAME"))
                {
                    case "Name": name = (string?)property.Element("VALUE"); break;
                    case "Data": data = (string?)property.Element("VALUE"); break;
                }
            }
            if (name == "OSPlatformId" && uint.TryParse(data, out uint id))
                return id == 129 ? Kernel.Linux : (id & 0x80) != 0 ? Kernel.Other : id == 2 ? Kernel.Windows : Kernel.Unknown;
            if (name == "OSVendor")
                uint.TryParse(data, out vendor);
        }
        return vendor >= 128 ? Kernel.Linux : Kernel.Unknown;
    }

    private static IEnumerable<(byte Code, string Chars)> Row(byte first, string keys) =>
        keys.Split(' ').Select((chars, i) => ((byte)(first + i), chars));

    private static Dictionary<char, byte[]> Scancodes((byte Code, string Chars)[] keys)
    {
        var codes = new Dictionary<char, byte[]>();
        foreach (var (code, chars) in keys)
        {
            codes.TryAdd(chars[0], KeyPress(code));
            if (chars.Length > 1)
                codes.TryAdd(chars[1], [ShiftScancode, .. KeyPress(code), ShiftScancode | Released]);
        }
        return codes;
    }

    internal static byte[] KeyPress(byte code) => [code, (byte)(code | Released)];
}
