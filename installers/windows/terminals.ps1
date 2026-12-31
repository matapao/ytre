# Watches this desktop for terminal windows, also minimised ones. Dot-source it, and call Start-Watch with the
# identity of the distribution to watch: it opens terminals to test the watch, and fails if the watch misses one
# that stays a second. One that ends at once can be gone before Windows has drawn it: it says how many of those it
# saw. Get-Terminals then gives those seen since the last time, and Get-OtherTerminals those the computer itself
# opened: started by Windows' own programs, with nothing of ours or the test between. Get-Windows gives every other
# window of ours and of what we started that was seen since the last time, and Windows' own questions about a program or
# a file, each with its last title. Press presses a button in a program's window, as a click does. Windows logs every program's
# start for this, as what opened one may have ended: run it as an administrator, on a computer made for the test alone.
Add-Type -IgnoreWarnings @'
using System; using System.Collections.Generic; using System.Runtime.InteropServices; using System.Text; using System.Threading;
public static class Terminals {
  delegate bool Each(IntPtr w, IntPtr p);
  [DllImport("user32.dll")] static extern bool EnumWindows(Each each, IntPtr p);
  [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr w);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr w, StringBuilder s, int n);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetWindowText(IntPtr w, StringBuilder s, int n);
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr w, out uint pid);
  [DllImport("winmm.dll")] static extern uint timeBeginPeriod(uint ms);
  [StructLayout(LayoutKind.Sequential)] struct Rect { public int left, top, right, bottom; }
  [DllImport("user32.dll")] static extern bool GetWindowRect(IntPtr w, out Rect r);
  [DllImport("dwmapi.dll")] static extern int DwmGetWindowAttribute(IntPtr w, int what, out int value, int size);
  [DllImport("user32.dll")] static extern bool EnumChildWindows(IntPtr w, Each each, IntPtr p);
  [DllImport("user32.dll")] static extern bool IsWindowEnabled(IntPtr w);
  [DllImport("user32.dll")] static extern bool PostMessage(IntPtr w, uint message, IntPtr a, IntPtr b);
  static HashSet<IntPtr> open = new HashSet<IntPtr>();
  public class Terminal { public DateTime At; public uint Pid; public string Title, Program; }
  static readonly List<Terminal> seen = new List<Terminal>();
  [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)] struct Entry {
    public uint size, usage, pid; public IntPtr heap; public uint module, threads, parent; public int priority; public uint flags;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 260)] public string name;
  }
  [DllImport("kernel32.dll")] static extern IntPtr CreateToolhelp32Snapshot(uint what, uint pid);
  [DllImport("kernel32.dll", CharSet = CharSet.Unicode)] static extern bool Process32FirstW(IntPtr h, ref Entry e);
  [DllImport("kernel32.dll", CharSet = CharSet.Unicode)] static extern bool Process32NextW(IntPtr h, ref Entry e);
  [DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr h);
  // The program and those that started it, the nearest first, as far back as they still run.
  public static string[] Line(uint pid) {
    var all = new Dictionary<uint, Entry>(); var line = new List<string>();
    IntPtr h = CreateToolhelp32Snapshot(2, 0);
    var e = new Entry(); e.size = (uint)Marshal.SizeOf(typeof(Entry));
    for (bool more = Process32FirstW(h, ref e); more; more = Process32NextW(h, ref e)) all[e.pid] = e;
    CloseHandle(h);
    while (line.Count < 20 && pid != 0 && all.TryGetValue(pid, out e)) { line.Add(e.name.ToLowerInvariant()); pid = e.parent; }
    return line.ToArray();
  }
  // Edge names an app's window after its address until the page has a title. Unnamed is for how long that was seen.
  public class Window { public DateTime At; public string Title, Kind, Size; public string[] Line; public int Unnamed; public bool Named, Gone; }
  static bool IsName(string title) { return !title.StartsWith("_/") && !title.StartsWith("127.0.0.1"); }
  static void Name(Window w, string title) {
    if (title.Length > 0) w.Title = title;
    w.Named = IsName(w.Title);
    if (w.Title.Length > 0 && !w.Named) w.Unnamed = (int)(DateTime.Now - w.At).TotalMilliseconds;
  }
  // Whether a window that is still there has only its address yet.
  public static bool Waits { get { lock (seen) return windows.Exists(w => !w.Named && !w.Gone); } }
  static readonly Dictionary<IntPtr, Window> shown = new Dictionary<IntPtr, Window>();
  static readonly List<Window> windows = new List<Window>();
  static int looks;
  // Any window that isn't a terminal, once it can be seen: Windows keeps some that are open and drawn nowhere.
  static void Watch(IntPtr w, string kind, bool first, HashSet<IntPtr> still) {
    still.Add(w);
    Window known;
    if (shown.TryGetValue(w, out known)) {
      if (known == null || (known.Named && looks % 50 != 0)) return;
      var now = new StringBuilder(300); GetWindowText(w, now, 300);
      lock (seen) Name(known, now.ToString());
      return;
    }
    if (first) { shown[w] = null; return; }
    Rect r; int hidden;
    if (!GetWindowRect(w, out r) || r.right - r.left < 2 || r.bottom - r.top < 2) return;
    if (DwmGetWindowAttribute(w, 14, out hidden, 4) == 0 && hidden != 0) return;
    uint pid; GetWindowThreadProcessId(w, out pid);
    var title = new StringBuilder(300); GetWindowText(w, title, 300);
    known = new Window { At = DateTime.Now, Title = title.ToString(), Kind = kind, Line = Line(pid),
      Size = (r.right - r.left) + "x" + (r.bottom - r.top) };
    Name(known, "");
    shown[w] = known;
    lock (seen) windows.Add(known);
  }
  public static Window[] TakeWindows() { lock (seen) { var all = windows.ToArray(); windows.Clear(); return all; } }
  // The first button that can be pressed and has one of the names, in a window of a program whose name begins so.
  public static string Press(string program, string[] names) {
    string pressed = null;
    EnumWindows((w, p) => {
      if (pressed != null || !IsWindowVisible(w)) return pressed == null;
      uint pid; GetWindowThreadProcessId(w, out pid);
      var line = Line(pid);
      if (line.Length == 0 || !line[0].StartsWith(program, StringComparison.OrdinalIgnoreCase)) return true;
      EnumChildWindows(w, (c, q) => {
        var text = new StringBuilder(100); GetWindowText(c, text, 100);
        string name = text.ToString().Replace("&", "");
        if (Array.IndexOf(names, name) < 0 || !IsWindowVisible(c) || !IsWindowEnabled(c)) return true;
        PostMessage(c, 0x00F5, IntPtr.Zero, IntPtr.Zero); // BM_CLICK
        pressed = name;
        return false;
      }, IntPtr.Zero);
      return pressed == null;
    }, IntPtr.Zero);
    return pressed;
  }
  static int count;
  static void Saw(IntPtr w) {
    uint pid; GetWindowThreadProcessId(w, out pid);
    var title = new StringBuilder(300); GetWindowText(w, title, 300);
    var at = DateTime.Now; var line = Line(pid);
    lock (seen) seen.Add(new Terminal { At = at, Pid = pid, Title = title.ToString(), Program = line.Length > 0 ? line[0] : null });
  }
  static void Look(bool first) {
    var now = new HashSet<IntPtr>(); var still = new HashSet<IntPtr>(); looks++;
    EnumWindows((w, p) => {
      var kind = new StringBuilder(64); GetClassName(w, kind, 64);
      string k = kind.ToString();
      if (!IsWindowVisible(w)) return true;
      if (k == "ConsoleWindowClass" || k == "CASCADIA_HOSTING_WINDOW_CLASS") {
        now.Add(w);
        if (!first && !open.Contains(w)) Saw(w);
      } else Watch(w, k, first, still);
      return true;
    }, IntPtr.Zero);
    open = now; count = now.Count;
    foreach (var gone in new List<IntPtr>(shown.Keys)) if (!still.Contains(gone)) {
      if (shown[gone] != null) lock (seen) shown[gone].Gone = true;
      shown.Remove(gone);
    }
  }
  public static int Open { get { return count; } }
  public static void Watch() {
    timeBeginPeriod(1); // else a short sleep takes 16 ms
    Look(true);
    var t = new Thread(() => { while (true) { Look(false); Thread.Sleep(3); } });
    t.IsBackground = true; t.Priority = ThreadPriority.Highest; t.Start();
  }
  public static Terminal[] Take() { lock (seen) { var all = seen.ToArray(); seen.Clear(); return all; } }
}
'@

$hosts = 'conhost.exe', 'openconsole.exe', 'windowsterminal.exe'
$ours = 'claude.exe', 'codex.exe', 'node.exe', 'msedge.exe', 'chrome.exe', 'powershell.exe', 'pwsh.exe' # and the distribution's
$theirs = New-Object Collections.Generic.List[string]
# The program and those that started it, the nearest first, from the log, and from where the log begins, what still runs.
# Windows gives a number again once its program has ended, so the log can have an earlier one's start under it: a start
# of another program than the one seen is not the one to go by.
function Get-Line($id, $at, $program) {
    $until = (Get-Date).AddSeconds(10)
    do { # the log can be a moment behind
        $starts = @(Get-WinEvent -FilterHashtable @{ LogName = 'Security'; Id = 4688; StartTime = $began } -ErrorAction SilentlyContinue)
        $logged = $starts | Where-Object { [uint32]$_.Properties[4].Value -eq $id -and $_.TimeCreated -le $at } | Select-Object -First 1
        if ($logged -and $program -and (Split-Path -Leaf $logged.Properties[5].Value) -ne $program) { $logged = $null }
        if (-not $logged) { Start-Sleep -Milliseconds 250 }
    } until ($logged -or (Get-Date) -gt $until)
    $line = @(); $commands = @(); $parent = $null
    if (-not $logged) { $starts = @() }
    while ($line.Count -lt 20) {
        $start = $starts | Where-Object { [uint32]$_.Properties[4].Value -eq $id -and $_.TimeCreated -le $at } | Select-Object -First 1
        if (-not $start) { break }
        $line += (Split-Path -Leaf $start.Properties[5].Value).ToLowerInvariant()
        $commands += $start.Properties[8].Value
        $id = [uint32]$start.Properties[7].Value; $at = $start.TimeCreated; $parent = $start.Properties[13].Value
    }
    $running = @([Terminals]::Line($id))
    if ($running) { $line += $running } elseif ($parent) { $line += (Split-Path -Leaf $parent).ToLowerInvariant() }
    @{ Line = $line; Commands = $commands }
}
# Windows Terminal says nothing of whose window it shows, and a line that breaks off could be anyone's: both count.
function Get-Terminals {
    foreach ($seen in [Terminals]::Take()) {
        $from = Get-Line $seen.Pid $seen.At $seen.Program
        $line = $from.Line
        $about = "$($seen.At.ToString('HH:mm:ss.fff')) '$($seen.Title)' of $($line -join ' < ') ($($from.Commands -join ' < '))"
        $computers = $line.Count -gt 1 -and $line[0] -notin $hosts -and -not ($line | Where-Object { $_ -in $ours }) -and
            ($line | Where-Object { $_ -in 'services.exe', 'explorer.exe', 'wininit.exe' -or $_ -like 'provjobd.exe*' }) # GitHub's own updates
        if ($computers) { $theirs.Add($about) } else { $about }
    }
}
# Windows' own questions, which it asks in a program of its own: what to open a file with, whether to trust a program.
$asks = 'openwith.exe', 'smartscreen.exe', 'consent.exe', 'werfault.exe', 'pickerhost.exe'
function Get-Windows {
    $until = (Get-Date).AddSeconds(15)
    while ([Terminals]::Waits -and (Get-Date) -lt $until) { Start-Sleep -Milliseconds 100 }
    foreach ($w in [Terminals]::TakeWindows()) {
        if ($w.Gone -and -not $w.Named) { continue } # closed before its page was there
        $of = @($w.Line)[0]
        if ($of -in $asks -or ($w.Line | Where-Object { $_ -in $distributions -or $_ -in 'claude.exe', 'codex.exe', 'node.exe', 'msedge.exe', 'chrome.exe' -or $_ -like '*setup*' -or $_ -like '*unins*' -or $_ -like '_iu*' })) {
            [pscustomobject]@{ Program = $of; Kind = $w.Kind; Title = $w.Title
                Unnamed = $w.Unnamed
                About = "$($w.At.ToString('HH:mm:ss.fff')) '$($w.Title)' $($w.Kind) $($w.Size) of $($w.Line -join ' < '), its address for $($w.Unnamed) ms" }
        }
    }
}
function Get-OtherTerminals { $theirs.ToArray(); $theirs.Clear() }

function Open-Test($style, $arguments) {
    Start-Process cmd.exe $arguments -WindowStyle $style -Wait
    Start-Sleep -Milliseconds 500
    Get-Terminals
}
function Start-Watch($identity) {
    $script:distributions = @(foreach ($program in $identity.window, $identity.program) { "$program.exe".ToLowerInvariant() })
    $script:ours += $distributions
    $script:began = Get-Date
    & auditpol.exe /set /subcategory:'{0CCE922B-69AE-11D9-BED3-505054503030}' /success:enable | Out-Null # starts of programs
    if ($LASTEXITCODE) { throw "Windows does not log what starts: $LASTEXITCODE" }
    $policy = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System\Audit'
    New-Item $policy -Force | Out-Null
    Set-ItemProperty $policy ProcessCreationIncludeCmdLine_Enabled 1
    [Terminals]::Watch()
    foreach ($style in 'Normal', 'Minimized') {
        $seen = Open-Test $style '/c ping -n 2 127.0.0.1'
        if (-not $seen) { throw "the watch missed a terminal ($style) that was there" }
        $short = @(1..5 | Where-Object { Open-Test $style '/c exit' }).Count
        "The watch saw the $style terminal opened to test it, and $short of 5 that ended at once: $seen"
    }
    Start-Sleep 1
    Get-Terminals | Out-Null
    [Terminals]::TakeWindows() | Out-Null
}
