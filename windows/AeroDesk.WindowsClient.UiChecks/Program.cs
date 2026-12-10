using System.Text.Json;
using System.Diagnostics;
using System.Runtime.InteropServices;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Automation.Peers;
using System.Windows.Automation.Provider;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Threading;
using AeroDesk.WindowsClient;

internal static class Program
{
    private static readonly string PairId = new('a', 32);
    private static readonly string HostId = new('b', 64);
    private static readonly string SessionId = new('c', 32);
    private const uint KeyboardInputType = 1;
    private const uint KeyUpFlag = 0x0002;
    private const ushort TabVirtualKey = 0x0009;
    private const ushort EnterVirtualKey = 0x000D;

    [DllImport("user32.dll")]
    private static extern nint GetForegroundWindow();

    [DllImport("user32.dll")]
    private static extern nint GetFocus();

    [DllImport("user32.dll")]
    private static extern nint SetFocus(nint windowHandle);

    [DllImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static extern bool SetForegroundWindow(nint windowHandle);

    [DllImport("user32.dll", SetLastError = true)]
    private static extern uint SendInput(uint inputCount, NativeInput[] inputs, int inputSize);

    [StructLayout(LayoutKind.Sequential)]
    private struct NativeInput
    {
        public uint Type;
        public InputUnion Data;
    }

    [StructLayout(LayoutKind.Explicit)]
    private struct InputUnion
    {
        [FieldOffset(0)] public KeyboardInput Keyboard;
        [FieldOffset(0)] public MouseInput Mouse;
        [FieldOffset(0)] public HardwareInput Hardware;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct KeyboardInput
    {
        public ushort VirtualKey;
        public ushort ScanCode;
        public uint Flags;
        public uint Time;
        public nuint ExtraInfo;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct MouseInput
    {
        public int X;
        public int Y;
        public uint Data;
        public uint Flags;
        public uint Time;
        public nuint ExtraInfo;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct HardwareInput
    {
        public uint Message;
        public ushort ParameterLow;
        public ushort ParameterHigh;
    }

    [STAThread]
    private static int Main(string[] args)
    {
        if (args.Length > 0)
        {
            if (args.Length == 2 && args[0] == "--verify-installed-app" &&
                int.TryParse(args[1], out var processId) && processId > 0)
                return VerifyInstalledApp(processId);

            Console.Error.WriteLine("Usage: AeroDesk.WindowsClient.UiChecks [--verify-installed-app PID]");
            return 2;
        }

        AppContext.TryGetSwitch("Switch.UseLegacyAccessibilityFeatures", out var legacyAccessibility);
        Console.WriteLine($"Legacy WPF accessibility compatibility: {legacyAccessibility}");
        var client = new FakeClientProcess();
        var clipboard = new FakeClipboardService();
        var app = new App { ShutdownMode = ShutdownMode.OnExplicitShutdown };
        app.InitializeComponent();
        var window = new MainWindow(initializeViewer: true, client, clipboard);
        app.MainWindow = window;
        var exitCode = 0;
        window.Loaded += async (_, _) =>
        {
            try
            {
                await RunChecksAsync(window, client, clipboard);
                Console.WriteLine("Windows WPF accessibility, keyboard, session, and clipboard checks passed.");
            }
            catch (Exception error)
            {
                Console.Error.WriteLine($"Windows UI check failed: {error}");
                exitCode = 1;
            }
            finally
            {
                if (window.IsVisible)
                    window.Close();
                app.Shutdown();
            }
        };
        app.Run(window);
        return exitCode;
    }

    private static int VerifyInstalledApp(int processId)
    {
        try
        {
            using var process = Process.GetProcessById(processId);
            var timeout = Stopwatch.StartNew();
            while (timeout.Elapsed < TimeSpan.FromSeconds(30))
            {
                process.Refresh();
                if (process.HasExited)
                    throw new InvalidOperationException("Installed AeroDesk exited before its remote viewer became ready.");

                if (process.MainWindowHandle != 0)
                {
                    try
                    {
                        var root = AutomationElement.FromHandle(process.MainWindowHandle);
                        var viewer = root.FindFirst(TreeScope.Descendants,
                            new PropertyCondition(AutomationElement.AutomationIdProperty, "remote-viewer"));
                        var helpText = viewer?.Current.HelpText;
                        if (helpText == MainWindow.ViewerReadyAutomationHelpText)
                        {
                            Console.WriteLine("Installed AeroDesk WebView2 page is ready.");
                            return 0;
                        }
                        if (helpText == MainWindow.ViewerInitializationFailedAutomationHelpText)
                            throw new InvalidOperationException("Installed AeroDesk reported a WebView2 initialization failure.");
                    }
                    catch (ElementNotAvailableException)
                    {
                        // The WPF automation tree can be rebuilt during startup; try again.
                    }
                }

                Thread.Sleep(250);
            }

            throw new TimeoutException("Installed AeroDesk did not report a ready WebView2 page within 30 seconds.");
        }
        catch (Exception error)
        {
            Console.Error.WriteLine($"Installed app readiness check failed: {error.Message}");
            return 1;
        }
    }

    private static async Task RunChecksAsync(MainWindow window, FakeClientProcess client, FakeClipboardService clipboard)
    {
        window.AddHandler(Keyboard.PreviewKeyDownEvent, new System.Windows.Input.KeyEventHandler((_, e) =>
        {
            if (e.Key is Key.Tab or Key.Enter)
                Console.WriteLine($"UI check observed {e.Key} preview: handled={e.Handled}, " +
                    $"pickerWithin={window.HostPicker.IsKeyboardFocusWithin}, " +
                    $"refreshWithin={window.RefreshButton.IsKeyboardFocusWithin}, " +
                    $"focused={DescribeFocusedElement()}");
        }), handledEventsToo: true);
        InputManager.Current.PreProcessInput += (_, e) => LogKeyboardInputManagerEvent("pre", e);
        InputManager.Current.PostProcessInput += (_, e) => LogKeyboardInputManagerEvent("post", e);
        await WaitUntilAsync(() => window.Devices.Count == 1, "paired device load");
        await WaitUntilAsync(() => window.Viewer.CoreWebView2 is not null && window.ViewerReady,
            "WebView2 viewer page and message bridge initialization", TimeSpan.FromSeconds(30),
            () => $"CoreWebView2 initialized: {window.Viewer.CoreWebView2 is not null}; status: {window.SessionStatus.Text}");
        Assert(System.Windows.Application.Current.Windows.Count == 1,
            "UI checks start only the injected test window");
        window.UpdateLayout();

        var root = AutomationElement.FromHandle(new WindowInteropHelper(window).Handle);
        var picker = Find(root, "paired-host-picker");
        var refresh = Find(root, "refresh-devices-button");
        var pairButton = Find(root, "pair-device-button");
        var status = Find(root, "session-status");
        var action = Find(root, "session-action-button");
        var sendText = Find(root, "send-clipboard-button");
        var requestClipboard = Find(root, "request-host-clipboard-button");
        var copyClipboard = Find(root, "copy-clipboard-button");
        var inputToggle = Find(root, "remote-input-toggle");
        var viewer = Find(root, "remote-viewer");

        Assert(viewer.Current.HelpText == MainWindow.ViewerReadyAutomationHelpText,
            "WebView2 readiness is exposed to UI Automation");
        Assert(picker.Current.ControlType == ControlType.ComboBox, "paired host picker exposes a ComboBox role");
        Assert(picker.Current.Name == "연결할 PC", "paired host picker has a localized accessible name");
        Assert(refresh.Current.Name == "기기 새로 고침", "refresh button has an accessible name");
        Assert(pairButton.Current.ControlType == ControlType.Button && pairButton.Current.Name == "새 PC 등록",
            "first-run pairing has an accessible button");
        Assert(status.Current.ControlType == ControlType.Text && status.Current.Name.Contains("Virtual Windows Host"), "session state is exposed as live text");
        var liveSettingProperty = AutomationElementIdentifiers.LiveSettingProperty;
        var statusPeer = UIElementAutomationPeer.FromElement(window.SessionStatus);
        var statusProvider = (statusPeer as LiveRegionTextBlockAutomationPeer)?.GetProviderForTesting();
        var liveSetting = liveSettingProperty is null
            ? null
            : statusProvider?.GetPropertyValue(liveSettingProperty.Id);
        object? clientValue;
        try
        {
            clientValue = liveSettingProperty is null
                ? AutomationElement.NotSupported
                : status.GetCurrentPropertyValue(liveSettingProperty, true);
        }
        catch (Exception error)
        {
            clientValue = error;
        }
        Console.WriteLine($"LiveSetting property: {liveSettingProperty?.ProgrammaticName ?? "unavailable"}; " +
            $"WPF peer: {statusPeer?.GetType().FullName ?? "unavailable"}; " +
            $"raw provider value: {liveSetting ?? "null"}; .NET UIA client result: {clientValue}");
        Assert(Equals(liveSetting, AutomationLiveSetting.Polite) ||
            liveSetting is int liveSettingValue && liveSettingValue == (int)AutomationLiveSetting.Polite,
            $"session provider exposes a polite live-region setting; actual value: {liveSetting} ({liveSetting?.GetType().FullName ?? "null"})");
        var liveRegionChanged = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
        AutomationEventHandler liveRegionHandler = (_, _) => liveRegionChanged.TrySetResult(true);
        Automation.AddAutomationEventHandler(AutomationElementIdentifiers.LiveRegionChangedEvent,
            status, TreeScope.Element, liveRegionHandler);
        try
        {
            window.SessionStatus.Text = "UI Automation live-region event probe";
            await WaitUntilAsync(() => liveRegionChanged.Task.IsCompleted,
                "session status text change raises a live-region event");
        }
        finally
        {
            Automation.RemoveAutomationEventHandler(AutomationElementIdentifiers.LiveRegionChangedEvent,
                status, liveRegionHandler);
        }
        Assert(action.Current.ControlType == ControlType.Button && action.Current.Name == "선택한 PC에 연결 요청", "session request has a named button role");
        Assert(sendText.Current.Name == "호스트로 보내기" && requestClipboard.Current.Name == "호스트 텍스트 요청", "clipboard actions have accessible names");
        Assert(copyClipboard.Current.Name == "클립보드에 복사" && viewer.Current.Name == "원격 화면", "remote view and copy action have accessible names");

        Exception? pairingDialogFailure = null;
        var pairingDialog = new PairingDialog(window.PairDeviceAsync) { Owner = window };
        pairingDialog.Loaded += async (_, _) =>
        {
            try
            {
                var dialogRoot = AutomationElement.FromHandle(new WindowInteropHelper(pairingDialog).Handle);
                Assert(Find(dialogRoot, "pair-directory-url").Current.Name == "디렉터리 주소",
                    "pairing dialog exposes the directory address");
                Assert(Find(dialogRoot, "pair-display-name").Current.Name == "PC 이름",
                    "pairing dialog exposes the display name");
                Assert(Find(dialogRoot, "pair-one-time-code").Current.Name == "1회 페어링 코드",
                    "pairing dialog exposes the one-time code as a password field");
                pairingDialog.DirectoryUrlInput.Text = "https://directory.example.test/api/directory";
                pairingDialog.DisplayNameInput.Text = "Office PC";
                pairingDialog.PairingCodeInput.Password = new string('e', 32);
                client.PairingFailure = "directory API returned HTTP 404";
                await pairingDialog.SubmitAsync();
                Assert(pairingDialog.IsVisible && pairingDialog.PairingCodeInput.Password.Length == 0 &&
                    pairingDialog.PairStatus.Text.Contains("만료되었거나 디렉터리 주소"),
                    "not found/expired pairing code is reported and cleared for safe retry");

                pairingDialog.PairingCodeInput.Password = new string('n', 32);
                client.PairingFailure = "dial tcp: network is unreachable";
                await pairingDialog.SubmitAsync();
                Assert(pairingDialog.IsVisible && pairingDialog.PairingCodeInput.Password.Length == 0 &&
                    pairingDialog.PairStatus.Text.Contains("네트워크를 확인"),
                    "directory failure is reported and the dialog remains retryable");

                pairingDialog.PairingCodeInput.Password = new string('v', 32);
                client.PairingFailure = null;
                await pairingDialog.SubmitAsync();
            }
            catch (Exception error)
            {
                pairingDialogFailure = error;
                pairingDialog.Close();
            }
        };
        var pairingResult = pairingDialog.ShowDialog();
        if (pairingDialogFailure is not null)
            throw pairingDialogFailure;
        Assert(pairingResult == true && client.PairingSucceeded && window.Devices.Count == 2,
            "successful first-run pairing closes the dialog and refreshes the saved PC list");
        Assert(client.LastPairingCode == new string('v', 32) && client.LastPairArguments is not null &&
            !client.LastPairArguments.Contains(new string('v', 32)),
            "one-time pairing code is sent through standard input rather than process arguments");

        window.FontSize = 22;
        window.HostPicker.FontSize = 22;
        window.SessionStatus.FontSize = 22;
        window.ClipboardInput.FontSize = 22;
        window.RemoteClipboardText.FontSize = 22;
        window.Width = 480;
        window.Height = 640;
        window.UpdateLayout();
        await Dispatcher.Yield(DispatcherPriority.ApplicationIdle);
        Assert(window.ActualWidth >= 460 && window.ActualHeight >= 600, "window respects a usable minimum layout at large text size");
        Assert(Find(root, "session-status").Current.BoundingRectangle.Width > 0, "status remains visible at large text size");
        Assert(Find(root, "remote-viewer").Current.BoundingRectangle.Height > 0, "remote view remains visible at large text size");

        window.Activate();
        var windowHandle = new WindowInteropHelper(window).Handle;
        var foregroundRequestSucceeded = SetForegroundWindow(windowHandle);
        await WaitUntilAsync(() => window.IsActive && GetForegroundWindow() == windowHandle,
            "Windows client becomes the native foreground window",
            diagnostic: () => $"window active={window.IsActive}, SetForegroundWindow returned {foregroundRequestSucceeded}, " +
                $"foreground=0x{GetForegroundWindow().ToInt64():X}, window=0x{windowHandle.ToInt64():X}");
        picker.SetFocus();
        await WaitUntilAsync(() => FocusedAutomationId() == "paired-host-picker" && window.HostPicker.IsKeyboardFocusWithin,
            "paired host picker receives UI Automation and WPF keyboard focus",
            diagnostic: () => $"{DescribeFocusedElement()} WPF focus: {Keyboard.FocusedElement?.GetType().Name ?? "none"}; " +
                $"picker contains WPF focus: {window.HostPicker.IsKeyboardFocusWithin}.");
        var previousNativeFocus = SetFocus(windowHandle);
        await Dispatcher.Yield(DispatcherPriority.ApplicationIdle);
        await WaitUntilAsync(() => GetFocus() == windowHandle && FocusedAutomationId() == "paired-host-picker" &&
            window.HostPicker.IsKeyboardFocusWithin,
            "native WPF window and paired host picker retain keyboard focus",
            diagnostic: () => $"previous native focus=0x{previousNativeFocus.ToInt64():X}, " +
                $"native focus=0x{GetFocus().ToInt64():X}, foreground=0x{GetForegroundWindow().ToInt64():X}, " +
                $"window=0x{windowHandle.ToInt64():X}; {DescribeFocusedElement()} WPF focus: " +
                $"{Keyboard.FocusedElement?.GetType().Name ?? "none"}; picker contains WPF focus: " +
                $"{window.HostPicker.IsKeyboardFocusWithin}.");
        Console.WriteLine($"Keyboard flow starting at PC picker: refresh enabled={window.RefreshButton.IsEnabled}, " +
            $"tabStop={window.RefreshButton.IsTabStop}, visible={window.RefreshButton.IsVisible}, " +
            $"width={window.RefreshButton.ActualWidth}, focused={DescribeFocusedElement()}, " +
            $"WPF focus={Keyboard.FocusedElement?.GetType().Name ?? "none"}, " +
            $"native focus=0x{GetFocus().ToInt64():X}, " +
            $"native foreground=0x{GetForegroundWindow().ToInt64():X}/0x{windowHandle.ToInt64():X}");
        SendKeyboardKey(windowHandle, TabVirtualKey);
        await WaitUntilAsync(() => FocusedAutomationId() == "refresh-devices-button",
            "Tab moves from PC selection to refresh", diagnostic: DescribeFocusedElement);
        SendKeyboardKey(windowHandle, TabVirtualKey);
        await WaitUntilAsync(() => FocusedAutomationId() == "pair-device-button",
            "Tab moves to first-run PC registration", diagnostic: DescribeFocusedElement);
        SendKeyboardKey(windowHandle, TabVirtualKey);
        await WaitUntilAsync(() => FocusedAutomationId() == "session-action-button",
            "Tab moves to the session action without a pointer", diagnostic: DescribeFocusedElement);

        action = Find(root, "session-action-button");
        SendKeyboardKey(windowHandle, EnterVirtualKey);
        await WaitUntilAsync(() => client.LastSessionCommand == "request" &&
            Find(root, "session-action-button").Current.Name == "요청 취소" &&
            Find(root, "session-status").Current.Name.Contains("호스트 승인을 기다리고"), "session request and live status update");

        window.HandleViewerMessage("{\"type\":\"status\",\"state\":\"connected\"}");
        Assert(Find(root, "remote-input-toggle").Current.IsEnabled, "input toggle becomes available after viewer connection");
        window.HandleViewerMessage("{\"type\":\"clipboard-text\",\"text\":\"host clipboard text\"}");
        Assert(clipboard.Value is null, "host clipboard text is not copied automatically");
        copyClipboard = Find(root, "copy-clipboard-button");
        Assert(copyClipboard.Current.IsEnabled, "copy action becomes available after receiving text");
        ((InvokePattern)copyClipboard.GetCurrentPattern(InvokePattern.Pattern)).Invoke();
        await WaitUntilAsync(() => clipboard.Value == "host clipboard text",
            "explicit copy action writes the local clipboard adapter");

        action = Find(root, "session-action-button");
        await FocusForKeyboardInputAsync(window, action, "session-action-button", windowHandle);
        SendKeyboardKey(windowHandle, EnterVirtualKey);
        await WaitUntilAsync(() => client.LastSessionCommand == "cancel" &&
            Find(root, "session-action-button").Current.Name == "선택한 PC에 연결 요청", "session cancellation command",
            diagnostic: () => $"command={client.LastSessionCommand ?? "none"}; {DescribeFocusedElement()} " +
                $"WPF focus={Keyboard.FocusedElement?.GetType().Name ?? "none"}; " +
                $"foreground=0x{GetForegroundWindow().ToInt64():X}/0x{windowHandle.ToInt64():X}");

        var blockedSessionRequest = new TaskCompletionSource<string>(TaskCreationOptions.RunContinuationsAsynchronously);
        client.BlockNextSessionRequest = blockedSessionRequest;
        action = Find(root, "session-action-button");
        await FocusForKeyboardInputAsync(window, action, "session-action-button", windowHandle);
        SendKeyboardKey(windowHandle, EnterVirtualKey);
        await WaitUntilAsync(() => client.LastSessionCommand == "request", "second request start",
            diagnostic: () => $"command={client.LastSessionCommand ?? "none"}; {DescribeFocusedElement()} " +
                $"WPF focus={Keyboard.FocusedElement?.GetType().Name ?? "none"}; " +
                $"foreground=0x{GetForegroundWindow().ToInt64():X}/0x{windowHandle.ToInt64():X}");
        window.Close();
        Assert(window.IsVisible, "closing waits while the session request outcome is unknown");
        client.CancelFailuresRemaining = 2;
        blockedSessionRequest.SetResult(JsonSerializer.Serialize(
            new SessionResult(SessionId, PairId, HostId, "pending")));
        await WaitUntilAsync(() => client.CancelRequests >= 2 && window.IsVisible &&
            Find(root, "session-status").Current.Name.Contains("세션 종료를 확인하지 못했습니다"),
            "failed cancellation keeps the pending session window open");
        window.Close();
        await WaitUntilAsync(() => client.CancelRequests >= 3 && window.IsVisible &&
            Find(root, "session-status").Current.Name.Contains("세션 종료를 확인하지 못했습니다"),
            "a second cancellation failure still keeps the window open");
        window.Close();
        await WaitUntilAsync(() => client.CancelRequests >= 4 && !window.IsVisible,
            "successful retry cancels the request before deferred window close");
    }

    private static AutomationElement Find(AutomationElement root, string automationId) =>
        root.FindFirst(TreeScope.Descendants,
            new PropertyCondition(AutomationElement.AutomationIdProperty, automationId))
        ?? throw new InvalidOperationException($"UI Automation element '{automationId}' was not found.");

    private static string? FocusedAutomationId() => AutomationElement.FocusedElement?.Current.AutomationId;

    private static string DescribeFocusedElement()
    {
        try
        {
            var focused = AutomationElement.FocusedElement;
            return focused is null
                ? "No UI Automation element has focus."
                : $"Focused automation ID '{focused.Current.AutomationId}', name '{focused.Current.Name}'.";
        }
        catch (Exception error)
        {
            return $"Unable to read focused element: {error.GetType().Name}: {error.Message}";
        }
    }

    private static void LogKeyboardInputManagerEvent(string phase, ProcessInputEventArgs args)
    {
        if (args.StagingItem.Input is System.Windows.Input.KeyEventArgs key && key.Key is Key.Tab or Key.Enter)
            Console.WriteLine($"UI check InputManager {phase} {key.Key}: routedEvent={key.RoutedEvent?.Name ?? "none"}, " +
                $"handled={key.Handled}, source={key.OriginalSource?.GetType().Name ?? "none"}");
    }

    private static async Task FocusForKeyboardInputAsync(MainWindow window, AutomationElement target,
        string automationId, nint windowHandle)
    {
        window.Activate();
        var foregroundRequestSucceeded = SetForegroundWindow(windowHandle);
        await WaitUntilAsync(() => window.IsActive && GetForegroundWindow() == windowHandle,
            "Windows client becomes foreground before keyboard input",
            diagnostic: () => $"window active={window.IsActive}, SetForegroundWindow returned {foregroundRequestSucceeded}, " +
                $"foreground=0x{GetForegroundWindow().ToInt64():X}/0x{windowHandle.ToInt64():X}");
        target.SetFocus();
        await WaitUntilAsync(() => FocusedAutomationId() == automationId &&
            GetForegroundWindow() == windowHandle,
            $"'{automationId}' receives keyboard focus",
            diagnostic: () => $"{DescribeFocusedElement()}, WPF focus={Keyboard.FocusedElement?.GetType().Name ?? "none"}, " +
                $"foreground=0x{GetForegroundWindow().ToInt64():X}/0x{windowHandle.ToInt64():X}");
    }

    private static void SendKeyboardKey(nint windowHandle, ushort virtualKey)
    {
        var foregroundWindow = GetForegroundWindow();
        if (foregroundWindow != windowHandle)
            throw new InvalidOperationException($"Refusing to send keyboard input: foreground window 0x{foregroundWindow.ToInt64():X} " +
                $"does not match the Windows client 0x{windowHandle.ToInt64():X}.");

        var inputs = new[]
        {
            new NativeInput
            {
                Type = KeyboardInputType,
                Data = new InputUnion { Keyboard = new KeyboardInput { VirtualKey = virtualKey } },
            },
            new NativeInput
            {
                Type = KeyboardInputType,
                Data = new InputUnion { Keyboard = new KeyboardInput { VirtualKey = virtualKey, Flags = KeyUpFlag } },
            },
        };
        var sent = SendInput((uint)inputs.Length, inputs, Marshal.SizeOf<NativeInput>());
        if (sent == inputs.Length) return;

        var sendError = Marshal.GetLastWin32Error();
        uint keyUpSent = 0;
        var keyUpError = 0;
        if (sent == 1 && GetForegroundWindow() == windowHandle)
        {
            var keyUp = new NativeInput
            {
                Type = KeyboardInputType,
                Data = new InputUnion { Keyboard = new KeyboardInput { VirtualKey = virtualKey, Flags = KeyUpFlag } },
            };
            keyUpSent = SendInput(1, [keyUp], Marshal.SizeOf<NativeInput>());
            keyUpError = Marshal.GetLastWin32Error();
        }

        throw new InvalidOperationException($"SendInput accepted {sent}/{inputs.Length} keyboard events for virtual key 0x{virtualKey:X4}; " +
            $"Win32 error {sendError}. Compensating key-up accepted {keyUpSent}/1 event (Win32 error {keyUpError}).");
    }

    private static async Task WaitUntilAsync(Func<bool> predicate, string label, TimeSpan? timeout = null,
        Func<string>? diagnostic = null)
    {
        var until = DateTime.UtcNow + (timeout ?? TimeSpan.FromSeconds(5));
        while (DateTime.UtcNow < until)
        {
            if (predicate()) return;
            await Task.Delay(25);
        }
        var details = diagnostic is null ? string.Empty : $" ({diagnostic()})";
        throw new TimeoutException($"Timed out waiting for {label}.{details}");
    }

    private static void Assert(bool condition, string message)
    {
        if (!condition) throw new InvalidOperationException(message);
    }

    private sealed class FakeClientProcess : IClientProcess
    {
        public string? LastSessionCommand { get; private set; }
        public TaskCompletionSource<string>? BlockNextSessionRequest { get; set; }
        public int CancelFailuresRemaining { get; set; }
        public int CancelRequests { get; private set; }

        public bool PairingSucceeded { get; private set; }
        public string? PairingFailure { get; set; }
        public string? LastPairingCode { get; private set; }
        public string[]? LastPairArguments { get; private set; }

        public Task<string> RunAsync(
            IReadOnlyList<string> arguments,
            CancellationToken cancellationToken = default,
            string? standardInput = null)
        {
            if (arguments.Count > 0 && arguments[0] == "pair")
            {
                LastPairArguments = arguments.ToArray();
                LastPairingCode = standardInput?.Trim();
                if (PairingFailure is not null)
                    throw new InvalidOperationException(PairingFailure);
                if (LastPairingCode is null)
                    throw new InvalidOperationException("Pairing code was not sent through standard input.");
                PairingSucceeded = true;
                return Task.FromResult("Saved Office PC.");
            }
            if (arguments.SequenceEqual(["devices", "--json"]))
            {
                var devices = new List<PairedDevice>
                {
                    new(PairId, HostId, "https://directory.example.test/api/directory", "Virtual Windows Host",
                        DateTimeOffset.UtcNow, "approved", "online", false, true),
                };
                if (PairingSucceeded)
                    devices.Add(new(new string('d', 32), new string('e', 64),
                        "https://directory.example.test/api/directory", "Office PC",
                        DateTimeOffset.UtcNow, "pending", "offline", false, true));
                return Task.FromResult(JsonSerializer.Serialize(new { devices }));
            }
            if (arguments.Count > 1 && arguments[0] == "session")
            {
                LastSessionCommand = arguments[1];
                if (arguments[1] == "request" && BlockNextSessionRequest is { } blockedRequest)
                {
                    BlockNextSessionRequest = null;
                    return blockedRequest.Task;
                }
                if (arguments[1] == "cancel" && CancelFailuresRemaining > 0)
                {
                    CancelRequests++;
                    CancelFailuresRemaining--;
                    throw new InvalidOperationException("Simulated directory cancellation failure.");
                }
                if (arguments[1] == "cancel")
                    CancelRequests++;
                var result = arguments[1] switch
                {
                    "request" => new SessionResult(SessionId, PairId, HostId, "pending"),
                    "status" => new SessionResult(SessionId, PairId, HostId, "pending"),
                    "cancel" => new SessionResult(SessionId, PairId, null, "ended"),
                    _ => throw new InvalidOperationException("Unexpected session command."),
                };
                return Task.FromResult(JsonSerializer.Serialize(result));
            }
            throw new InvalidOperationException("Unexpected AeroDesk CLI command.");
        }
    }

    private sealed class FakeClipboardService : IClipboardService
    {
        public string? Value { get; private set; }
        public void SetText(string text) => Value = text;
    }
}
