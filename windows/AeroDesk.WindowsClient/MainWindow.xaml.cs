using System.Collections.ObjectModel;
using System.ComponentModel;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;
using System.Text.Json;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Threading;
using Microsoft.Web.WebView2.Core;

namespace AeroDesk.WindowsClient;

public partial class MainWindow : Window
{
    private static readonly JsonSerializerOptions JsonOptions = new() { PropertyNameCaseInsensitive = true };
    internal const string ViewerReadyAutomationHelpText = "원격 화면이 준비되었습니다.";
    internal const string ViewerInitializationFailedAutomationHelpText = "원격 화면 초기화에 실패했습니다.";
    private readonly IClientProcess _clientProcess;
    private readonly IClipboardService _clipboard;
    private readonly bool _initializeViewer;
    private readonly DispatcherTimer _sessionTimer = new() { Interval = TimeSpan.FromSeconds(1) };
    private TaskCompletionSource<bool> _viewerReadySignal = NewViewerReadySignal();
    private CancellationTokenSource? _operationCancellation;
    private string? _sessionId;
    private string? _sessionPairId;
    private string _sessionState = "idle";
    private bool _busy;
    private bool _viewerReady;
    private bool _viewerInitializationFailed;
    private bool _viewerConnected;
    private bool _allowClose;
    private bool _closePending;

    public ObservableCollection<PairedDevice> Devices { get; } = [];
    internal bool ViewerReady => _viewerReady;

    public MainWindow() : this(initializeViewer: true, clientProcess: null, clipboard: null)
    {
    }

    internal MainWindow(bool initializeViewer, IClientProcess? clientProcess, IClipboardService? clipboard)
    {
        InitializeComponent();
        _initializeViewer = initializeViewer;
        _clientProcess = clientProcess ?? new ClientProcess();
        _clipboard = clipboard ?? new WindowsClipboardService();
        DataContext = this;
        _sessionTimer.Tick += async (_, _) => await PollSessionAsync();
    }

    private async void Window_Loaded(object sender, RoutedEventArgs e)
    {
        if (_initializeViewer)
            await InitializeViewerAsync();
        await RefreshDevicesAsync();
    }

    private void Window_Deactivated(object? sender, EventArgs e)
    {
        if (InputToggle.IsChecked == true)
            InputToggle.IsChecked = false;
        else if (Viewer.CoreWebView2 is not null && _viewerReady)
            _ = Viewer.CoreWebView2.ExecuteScriptAsync("window.aeroDeskViewer.setControl(false)");
    }

    private void Window_PreviewKeyDown(object sender, KeyEventArgs e)
    {
        if (e.Key != Key.Tab || (Keyboard.Modifiers & ModifierKeys.Control) != 0)
            return;

        var backwards = (Keyboard.Modifiers & ModifierKeys.Shift) != 0;
        if (!backwards && HostPicker.IsKeyboardFocusWithin)
        {
            e.Handled = RefreshButton.Focus();
            return;
        }

        if (!RefreshButton.IsKeyboardFocusWithin && !PairButton.IsKeyboardFocusWithin)
            return;

        if (RefreshButton.IsKeyboardFocusWithin || PairButton.IsKeyboardFocusWithin)
        {
            UIElement next;
            if (backwards)
                next = PairButton.IsKeyboardFocusWithin ? RefreshButton : HostPicker;
            else if (RefreshButton.IsKeyboardFocusWithin)
                next = PairButton;
            else
                next = InputToggle.IsEnabled && InputToggle.IsTabStop
                    ? InputToggle
                    : SessionActionButton.IsEnabled && SessionActionButton.IsTabStop
                        ? SessionActionButton
                        : Viewer;
            e.Handled = next.Focus();
        }
    }

    private async Task InitializeViewerAsync()
    {
        try
        {
            var webRoot = Path.Combine(AppContext.BaseDirectory, "web");
            if (!File.Exists(Path.Combine(webRoot, "windows-viewer.html")))
                throw new FileNotFoundException("원격 화면 파일을 앱 패키지에서 찾을 수 없습니다.");

            await Viewer.EnsureCoreWebView2Async();
            Viewer.DefaultBackgroundColor = System.Drawing.Color.FromArgb(255, 17, 24, 39);
            Viewer.CoreWebView2.NavigationCompleted += (_, args) =>
            {
                if (!args.IsSuccess)
                {
                    SetViewerInitializationFailure("원격 화면 페이지를 불러오지 못했습니다. " + args.WebErrorStatus);
                }
            };
            Viewer.CoreWebView2.WebMessageReceived += Viewer_WebMessageReceived;
            Viewer.CoreWebView2.SetVirtualHostNameToFolderMapping(
                "aerodesk-client.invalid", webRoot, CoreWebView2HostResourceAccessKind.DenyCors);
            Viewer.CoreWebView2.Navigate("https://aerodesk-client.invalid/windows-viewer.html");
        }
        catch (Exception error)
        {
            SetViewerInitializationFailure(
                "원격 화면을 초기화하지 못했습니다. Microsoft Edge WebView2 Runtime 설치를 확인하세요. " + SafeMessage(error));
        }
    }

    private async void RefreshButton_Click(object sender, RoutedEventArgs e) => await RefreshDevicesAsync();

    private void PairButton_Click(object sender, RoutedEventArgs e)
    {
        if (_busy || _sessionId is not null)
            return;
        var dialog = new PairingDialog(PairDeviceAsync) { Owner = this };
        dialog.ShowDialog();
    }

    internal async Task<string?> PairDeviceAsync(PairingRequest request, CancellationToken cancellationToken)
    {
        if (_busy || _sessionId is not null)
            return "세션 작업이 진행 중입니다. 완료한 뒤 PC를 등록하세요.";
        if (!Uri.TryCreate(request.DirectoryUrl, UriKind.Absolute, out var directoryUri) ||
            directoryUri.Scheme != Uri.UriSchemeHttps || string.IsNullOrEmpty(directoryUri.Host) ||
            directoryUri.UserInfo.Length > 0 || directoryUri.Query.Length > 0 || directoryUri.Fragment.Length > 0)
            return "HTTPS 디렉터리 주소를 확인하세요.";
        if (request.DisplayName.Length == 0 || Encoding.UTF8.GetByteCount(request.DisplayName) > 128)
            return "PC 이름은 1~128 UTF-8 바이트여야 합니다.";
        if (request.Code.Length == 0)
            return "호스트의 1회 페어링 코드를 입력하세요.";

        SetBusy(true);
        try
        {
            await _clientProcess.RunAsync(
                ["pair", "--directory", directoryUri.ToString().TrimEnd('/'), "--name", request.DisplayName],
                cancellationToken,
                standardInput: request.Code);
        }
        catch (OperationCanceledException) when (cancellationToken.IsCancellationRequested)
        {
            throw;
        }
        catch (Exception error)
        {
            return SafeMessage(error);
        }
        finally
        {
            SetBusy(false);
        }

        await RefreshDevicesAsync();
        SessionStatus.Text = $"{request.DisplayName}를 등록했습니다. 호스트가 승인하면 연결할 수 있습니다.";
        return null;
    }

    internal async Task RefreshDevicesAsync()
    {
        if (_busy || _sessionId is not null)
            return;
        SetBusy(true);
        try
        {
            var json = await _clientProcess.RunAsync(["devices", "--json"]);
            var response = JsonSerializer.Deserialize<DeviceListResponse>(json, JsonOptions)
                ?? throw new InvalidDataException("저장된 PC 목록 응답이 비어 있습니다.");
            var selectedPairId = HostPicker.SelectedValue as string;
            Devices.Clear();
            foreach (var device in response.Devices)
                Devices.Add(device);
            HostPicker.SelectedValue = Devices.Any(device => device.PairId == selectedPairId)
                ? selectedPairId
                : Devices.FirstOrDefault()?.PairId;
            if (!_viewerInitializationFailed)
            {
                if (Devices.Count == 0)
                    SessionStatus.Text = "저장된 PC가 없습니다. PC 추가를 눌러 등록하세요.";
                else if (HostPicker.SelectedItem is PairedDevice selected)
                    ShowDeviceStatus(selected);
            }
        }
        catch (Exception error)
        {
            if (!_viewerInitializationFailed)
                SessionStatus.Text = SafeMessage(error);
        }
        finally
        {
            SetBusy(false);
            UpdateSessionAction();
        }
    }

    private void HostPicker_SelectionChanged(object sender, SelectionChangedEventArgs e)
    {
        if (_sessionId is null && HostPicker.SelectedItem is PairedDevice device)
            ShowDeviceStatus(device);
        UpdateSessionAction();
    }

    private void ShowDeviceStatus(PairedDevice device)
    {
        if (device.IdentityChanged)
            SessionStatus.Text = "저장된 페어링의 호스트 identity가 바뀌었습니다. 안전을 위해 연결을 막았습니다.";
        else if (!device.StatusAvailable)
            SessionStatus.Text = $"{device.DisplayName} · 디렉터리 상태를 확인할 수 없습니다.";
        else
            SessionStatus.Text = $"{device.DisplayName} · {StateLabel(device.State)} · {PresenceLabel(device.Presence)}";
    }

    private async void SessionActionButton_Click(object sender, RoutedEventArgs e)
    {
        if (_sessionId is null)
            await RequestSessionAsync();
        else if (_sessionState is "pending" or "unknown")
            await EndSessionAsync(cancel: true);
        else
            await EndSessionAsync(cancel: false);
    }

    internal async Task RequestSessionAsync()
    {
        if (_busy || HostPicker.SelectedItem is not PairedDevice device)
            return;
        if (device.IdentityChanged)
        {
            SessionStatus.Text = "저장된 호스트 identity가 바뀌어 연결을 요청하지 않았습니다.";
            return;
        }

        SetBusy(true);
        _operationCancellation = new CancellationTokenSource(TimeSpan.FromSeconds(60));
        try
        {
            var json = await _clientProcess.RunAsync(
                ["session", "request", "--pair-id", device.PairId], _operationCancellation.Token);
            var requested = DeserializeSession(json);
            if (requested.PairId != device.PairId || requested.SessionId.Length == 0 ||
                requested.State is not ("pending" or "unknown"))
                throw new InvalidDataException("세션 요청 응답이 저장된 PC와 일치하지 않습니다.");

            _sessionId = requested.SessionId;
            _sessionPairId = requested.PairId;
            _sessionState = requested.State;
            SessionStatus.Text = requested.OutcomeUnknown || requested.State == "unknown"
                ? "세션 요청 결과를 확인하고 있습니다. 중복 요청은 보내지 않습니다."
                : "호스트 승인을 기다리고 있습니다.";
            _sessionTimer.Start();
        }
        catch (Exception error)
        {
            SessionStatus.Text = SafeMessage(error);
        }
        finally
        {
            _operationCancellation?.Dispose();
            _operationCancellation = null;
            SetBusy(false);
            UpdateSessionAction();
        }
        if (_closePending)
            await CompleteDeferredCloseAsync();
    }

    private async Task PollSessionAsync()
    {
        if (_busy || _sessionId is null || _sessionPairId is null)
            return;
        var sessionId = _sessionId;
        var pairId = _sessionPairId;
        SetBusy(true);
        try
        {
            var json = await _clientProcess.RunAsync(
                ["session", "status", "--pair-id", pairId, "--session-id", sessionId]);
            var status = DeserializeSession(json);
            if (status.State == "missing")
            {
                ClearSession("디렉터리에서 요청을 찾지 못했습니다. 다시 연결을 요청할 수 있습니다.");
                return;
            }
            if (status.SessionId != sessionId || status.PairId != pairId)
                throw new InvalidDataException("세션 상태 응답이 현재 요청과 일치하지 않습니다.");

            _sessionState = status.State;
            switch (status.State)
            {
                case "pending":
                    SessionStatus.Text = "호스트 승인을 기다리고 있습니다.";
                    break;
                case "approved":
                    if (string.IsNullOrEmpty(status.Authorization) || string.IsNullOrEmpty(status.HostId))
                        throw new InvalidDataException("승인된 세션에 유효한 연결 권한이 없습니다.");
                    _sessionTimer.Stop();
                    if (HostPicker.SelectedItem is not PairedDevice device || device.PairId != pairId || device.HostId != status.HostId)
                        throw new InvalidDataException("세션의 호스트가 선택한 페어링 identity와 다릅니다.");
                    SessionStatus.Text = "호스트가 승인했습니다. 원격 화면에 연결하고 있습니다.";
                    await StartViewerAsync(device, sessionId, status.Authorization);
                    break;
                case "denied":
                    ClearSession("호스트가 연결 요청을 거절했습니다.");
                    break;
                case "revoked":
                    ClearSession("페어링이 취소되어 세션이 종료되었습니다.");
                    break;
                case "expired":
                    ClearSession("세션 요청이 만료되었습니다. 다시 연결할 수 있습니다.");
                    break;
                case "ended":
                    ClearSession("세션이 종료되었습니다.");
                    break;
                default:
                    throw new InvalidDataException("알 수 없는 세션 상태입니다.");
            }
        }
        catch (Exception error)
        {
            SessionStatus.Text = "세션 상태를 확인하지 못했습니다. 다시 확인합니다. " + SafeMessage(error);
        }
        finally
        {
            SetBusy(false);
            UpdateSessionAction();
        }
    }

    private async Task StartViewerAsync(PairedDevice device, string sessionId, string authorization)
    {
        if (Viewer.CoreWebView2 is null)
            throw new InvalidOperationException("원격 화면을 초기화하지 못했습니다. 창을 다시 열어주세요.");

        if (!Uri.TryCreate(device.DirectoryUrl, UriKind.Absolute, out var directoryUri) ||
            directoryUri.Scheme != Uri.UriSchemeHttps || string.IsNullOrEmpty(directoryUri.Host))
            throw new InvalidOperationException("Windows 뷰어에는 HTTPS 디렉터리 주소가 필요합니다.");

        if (!_viewerReady)
        {
            using var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(15));
            await _viewerReadySignal.Task.WaitAsync(timeout.Token);
        }
        var relayUrl = JsonSerializer.Serialize(device.DirectoryUrl);
        var encodedSession = JsonSerializer.Serialize(sessionId);
        var encodedAuthorization = JsonSerializer.Serialize(authorization);
        await Viewer.CoreWebView2.ExecuteScriptAsync(
            $"window.aeroDeskViewer.start({relayUrl},{encodedSession},{encodedAuthorization});");
    }

    private void Viewer_WebMessageReceived(object? sender, CoreWebView2WebMessageReceivedEventArgs e)
    {
        HandleViewerMessage(e.WebMessageAsJson);
    }

    internal void HandleViewerMessage(string json)
    {
        try
        {
            using var document = JsonDocument.Parse(json);
            var root = document.RootElement;
            if (!root.TryGetProperty("type", out var typeValue))
                return;
            switch (typeValue.GetString())
            {
                case "ready":
                    _viewerReady = true;
                    AutomationProperties.SetHelpText(Viewer, ViewerReadyAutomationHelpText);
                    _viewerReadySignal.TrySetResult(true);
                    break;
                case "status":
                    HandleViewerStatus(root);
                    break;
                case "clipboard-text":
                    if (!root.TryGetProperty("text", out var textValue) || textValue.ValueKind != JsonValueKind.String)
                        return;
                    var text = textValue.GetString() ?? string.Empty;
                    if (Encoding.UTF8.GetByteCount(text) > 8 * 1024)
                    {
                        SessionStatus.Text = "호스트에서 받은 텍스트가 8,192바이트를 넘어서 표시하지 않았습니다.";
                        return;
                    }
                    RemoteClipboardText.Text = text;
                    CopyClipboardButton.IsEnabled = text.Length > 0;
                    SessionStatus.Text = "호스트에서 텍스트를 받았습니다. 복사를 눌러 로컬 클립보드에 넣을 수 있습니다.";
                    break;
                case "error":
                    _viewerConnected = false;
                    SessionStatus.Text = "원격 화면 오류: " + ReadString(root, "message", "화면 연결을 완료하지 못했습니다.");
                    RefreshConnectionControls();
                    break;
            }
        }
        catch (JsonException)
        {
            SessionStatus.Text = "원격 화면이 올바르지 않은 상태 응답을 보냈습니다.";
        }
    }

    private void HandleViewerStatus(JsonElement root)
    {
        var state = ReadString(root, "state", string.Empty);
        switch (state)
        {
            case "connected":
                _viewerConnected = true;
                SessionStatus.Text = "원격 화면에 연결되었습니다. 입력을 켜면 키보드와 포인터를 사용할 수 있습니다.";
                break;
            case "connecting":
                _viewerConnected = false;
                SessionStatus.Text = "원격 화면에 연결하고 있습니다.";
                break;
            case "recovering":
                _viewerConnected = false;
                SessionStatus.Text = ReadString(root, "message", "원격 화면 연결을 다시 시도하고 있습니다.");
                break;
            case "disconnected":
            case "failed":
                _viewerConnected = false;
                SessionStatus.Text = ReadString(root, "message", "원격 화면 연결이 종료되었습니다.");
                break;
            case "control-disabled":
                InputToggle.IsChecked = false;
                _viewerConnected = ReadBoolean(root, "connected");
                SessionStatus.Text = "창이 비활성화되어 원격 입력을 멈췄습니다.";
                break;
        }
        RefreshConnectionControls();
    }

    private async Task<bool> EndSessionAsync(bool cancel)
    {
        if (_busy || _sessionId is null || _sessionPairId is null)
            return false;
        SetBusy(true);
        _sessionTimer.Stop();
        await StopViewerAsync();
        try
        {
            var sessionId = _sessionId;
            var pairId = _sessionPairId;
            await _clientProcess.RunAsync(["session", "cancel", "--pair-id", pairId, "--session-id", sessionId]);
            ClearSession(cancel ? "세션 요청을 취소했습니다." : "세션을 종료했습니다.");
            return true;
        }
        catch (Exception error)
        {
            SessionStatus.Text = "세션 종료를 확인하지 못했습니다. " + SafeMessage(error);
            if (_sessionState is "pending" or "unknown" or "approved")
                _sessionTimer.Start();
            return false;
        }
        finally
        {
            SetBusy(false);
            UpdateSessionAction();
        }
    }

    private async Task StopViewerAsync()
    {
        _viewerConnected = false;
        if (Viewer.CoreWebView2 is not null)
        {
            try { await Viewer.CoreWebView2.ExecuteScriptAsync("window.aeroDeskViewer?.stop()"); }
            catch (InvalidOperationException) { }
        }
        RefreshConnectionControls();
    }

    private void InputToggle_Changed(object sender, RoutedEventArgs e)
    {
        if (Viewer.CoreWebView2 is null || !_viewerReady)
            return;
        var enabled = InputToggle.IsChecked == true && _viewerConnected;
        var script = enabled ? "window.aeroDeskViewer.setControl(true)" : "window.aeroDeskViewer.setControl(false)";
        _ = Viewer.CoreWebView2.ExecuteScriptAsync(script);
    }

    private void SendClipboardButton_Click(object sender, RoutedEventArgs e)
    {
        var text = ClipboardInput.Text;
        if (string.IsNullOrEmpty(text) || Encoding.UTF8.GetByteCount(text) > 8 * 1024 ||
            Viewer.CoreWebView2 is null || !_viewerConnected)
        {
            SessionStatus.Text = "보낼 텍스트는 1~8,192 UTF-8 바이트여야 하며 화면 연결이 필요합니다.";
            return;
        }
        var encoded = JsonSerializer.Serialize(text);
        _ = Viewer.CoreWebView2.ExecuteScriptAsync($"window.aeroDeskViewer.sendClipboardText({encoded})");
        SessionStatus.Text = "텍스트를 호스트로 보냈습니다.";
    }

    private void RequestClipboardButton_Click(object sender, RoutedEventArgs e)
    {
        if (Viewer.CoreWebView2 is null || !_viewerConnected)
            return;
        _ = Viewer.CoreWebView2.ExecuteScriptAsync("window.aeroDeskViewer.requestHostClipboardText()");
        SessionStatus.Text = "호스트에 클립보드 텍스트를 요청했습니다.";
    }

    private void CopyClipboardButton_Click(object sender, RoutedEventArgs e)
    {
        if (RemoteClipboardText.Text.Length == 0)
            return;
        try
        {
            _clipboard.SetText(RemoteClipboardText.Text);
            SessionStatus.Text = "호스트 텍스트를 로컬 클립보드에 복사했습니다.";
        }
        catch (ExternalException)
        {
            SessionStatus.Text = "로컬 클립보드를 열 수 없습니다. 잠시 뒤 다시 시도하세요.";
        }
        catch (InvalidOperationException error)
        {
            SessionStatus.Text = SafeMessage(error);
        }
    }

    private void Window_Closing(object? sender, CancelEventArgs e)
    {
        _sessionTimer.Stop();
        if (_closePending)
        {
            e.Cancel = true;
            return;
        }
        if (_operationCancellation is not null)
        {
            e.Cancel = true;
            _closePending = true;
            SessionStatus.Text = "연결 요청이 끝나면 요청을 취소하고 창을 닫습니다.";
            return;
        }
        if (_allowClose || _sessionId is null || _sessionPairId is null)
        {
            _ = StopViewerAsync();
            return;
        }

        e.Cancel = true;
        _closePending = true;
        var sessionId = _sessionId;
        var pairId = _sessionPairId;
        _ = StopViewerAsync();
        _ = Task.Run(async () =>
        {
            using var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(4));
            string? cancellationFailure = null;
            try
            {
                await _clientProcess.RunAsync(
                    ["session", "cancel", "--pair-id", pairId, "--session-id", sessionId], timeout.Token);
            }
            catch (Exception error)
            {
                cancellationFailure = SafeMessage(error);
            }
            await Dispatcher.InvokeAsync(() =>
            {
                _closePending = false;
                if (cancellationFailure is not null)
                {
                    SessionStatus.Text = "세션 종료를 확인하지 못했습니다. " + cancellationFailure;
                    if (_sessionId is not null)
                        _sessionTimer.Start();
                    return;
                }
                _allowClose = true;
                Close();
            });
        });
    }

    private async Task CompleteDeferredCloseAsync()
    {
        if (_sessionId is not null && _sessionPairId is not null)
        {
            if (!await EndSessionAsync(cancel: true))
            {
                _closePending = false;
                return;
            }
        }
        else
            await StopViewerAsync();
        _allowClose = true;
        _closePending = false;
        Close();
    }

    private void ClearSession(string message)
    {
        _sessionTimer.Stop();
        _sessionId = null;
        _sessionPairId = null;
        _sessionState = "idle";
        _viewerConnected = false;
        InputToggle.IsChecked = false;
        RemoteClipboardText.Clear();
        CopyClipboardButton.IsEnabled = false;
        SessionStatus.Text = message;
    }

    private void SetBusy(bool value)
    {
        _busy = value;
        RefreshButton.IsEnabled = !value && _sessionId is null;
        PairButton.IsEnabled = !value && _sessionId is null;
        HostPicker.IsEnabled = !value && _sessionId is null;
        UpdateSessionAction();
    }

    private void UpdateSessionAction()
    {
        if (SessionActionButton is null)
            return;
        var label = _sessionId is null
            ? "선택한 PC에 연결 요청"
            : _sessionState is "pending" or "unknown" ? "요청 취소" : "세션 종료";
        SessionActionButton.Content = label;
        AutomationProperties.SetName(SessionActionButton, label);
        var canRequest = HostPicker.SelectedItem is PairedDevice device &&
            !device.IdentityChanged && device.StatusAvailable && device.State == "approved";
        SessionActionButton.IsEnabled = !_busy && (_sessionId is not null || canRequest);
    }

    private void RefreshConnectionControls()
    {
        InputToggle.IsEnabled = _viewerConnected;
        RequestClipboardButton.IsEnabled = _viewerConnected;
        if (!_viewerConnected)
            InputToggle.IsChecked = false;
        SendClipboardButton.IsEnabled = _viewerConnected && ClipboardInput.Text.Length > 0 && Encoding.UTF8.GetByteCount(ClipboardInput.Text) <= 8 * 1024;
    }

    private void ClipboardInput_TextChanged(object sender, TextChangedEventArgs e) => RefreshConnectionControls();

    private static SessionResult DeserializeSession(string json) =>
        JsonSerializer.Deserialize<SessionResult>(json, JsonOptions)
        ?? throw new InvalidDataException("세션 응답이 비어 있습니다.");

    private static TaskCompletionSource<bool> NewViewerReadySignal() =>
        new(TaskCreationOptions.RunContinuationsAsynchronously);

    private void SetViewerInitializationFailure(string message)
    {
        _viewerInitializationFailed = true;
        AutomationProperties.SetHelpText(Viewer, ViewerInitializationFailedAutomationHelpText);
        SessionStatus.Text = message;
    }

    private static string ReadString(JsonElement root, string name, string fallback) =>
        root.TryGetProperty(name, out var value) && value.ValueKind == JsonValueKind.String
            ? value.GetString() ?? fallback
            : fallback;

    private static bool ReadBoolean(JsonElement root, string name) =>
        root.TryGetProperty(name, out var value) && value.ValueKind == JsonValueKind.True;

    private static string StateLabel(string value) => value switch
    {
        "approved" => "승인됨",
        "pending" => "승인 대기",
        "revoked" => "페어링 취소됨",
        _ => "상태 알 수 없음",
    };

    private static string PresenceLabel(string value) => value switch
    {
        "online" => "온라인",
        "offline" => "오프라인",
        _ => "연결 상태 알 수 없음",
    };

    private static string SafeMessage(Exception error)
    {
        var message = error.Message.Replace('\r', ' ').Replace('\n', ' ').Trim();
        return message.Length <= 300 ? message : message[..300];
    }
}
