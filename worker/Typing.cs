using System.Management;
using System.Xml.Linq;

namespace Tweezers.Worker;

/// <summary>Typing text, either as characters or as presses of the keys that give them.</summary>
internal sealed partial class HyperV
{
    private const byte ShiftScancode = 0x2A;
    private const byte Released = 0x80;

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
    /// Types ASCII text. Hyper-V sends characters, which do not depend on the keyboard layout of the guest, but
    /// the keyboard driver of Linux takes them for scan codes and types something else. Such guests get key
    /// presses instead, for the given layout. An empty layout means characters, or "us" for such guests.
    /// </summary>
    public void TypeText(string vm, string text, string layout)
    {
        using var system = Running(vm);
        using var keyboard = Device(system, "Msvm_Keyboard");
        if (layout == "" && NeedsKeyPresses(system))
            layout = "us";
        if (layout == "")
        {
            Invoke(keyboard, "TypeText", ("asciiText", text));
            return;
        }
        // One call per character: from somewhere between 12 and 24 codes per call, Hyper-V drops the first ones.
        foreach (var codes in KeyPresses(text, layout))
            Invoke(keyboard, "TypeScancodes", ("scancodes", codes));
    }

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

    private bool NeedsKeyPresses(ManagementObject system)
    {
        using var kvp = Query($"SELECT * FROM Msvm_KvpExchangeComponent WHERE SystemName='{system["Name"]}'");
        return kvp?["GuestIntrinsicExchangeItems"] is string[] items && IsOpenSource(items);
    }

    /// <summary>
    /// Tells whether the kernel of the guest identified itself to Hyper-V as an open source one. Hyper-V fills in
    /// OSPlatformId without a daemon in the guest: 2 for Windows, 129 for Linux. The top bit means open source.
    /// </summary>
    internal static bool IsOpenSource(string[] items)
    {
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
            if (name == "OSPlatformId")
                return uint.TryParse(data, out uint id) && (id & 0x80) != 0;
        }
        return false;
    }

    private static IEnumerable<(byte Code, string Chars)> Row(byte first, string keys) =>
        keys.Split(' ').Select((chars, i) => ((byte)(first + i), chars));

    private static Dictionary<char, byte[]> Scancodes((byte Code, string Chars)[] keys)
    {
        var codes = new Dictionary<char, byte[]>();
        foreach (var (code, chars) in keys)
        {
            byte up = (byte)(code | Released);
            codes.TryAdd(chars[0], [code, up]);
            if (chars.Length > 1)
                codes.TryAdd(chars[1], [ShiftScancode, code, up, ShiftScancode | Released]);
        }
        return codes;
    }
}
