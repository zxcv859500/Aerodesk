using System.ComponentModel;
using System.Text;
using System.Windows;
using System.Windows.Automation;

namespace AeroDesk.WindowsClient;

internal sealed record PairingRequest(string DirectoryUrl, string DisplayName, string Code);

public partial class PairingDialog : Window
{
    private readonly Func<PairingRequest, CancellationToken, Task<string?>> _pairAsync;
    private bool _busy;

    internal PairingDialog(Func<PairingRequest, CancellationToken, Task<string?>> pairAsync)
    {
        InitializeComponent();
        _pairAsync = pairAsync;
    }

    internal async Task SubmitAsync()
    {
        if (_busy)
            return;

        var directoryUrl = DirectoryUrlInput.Text.Trim();
        var displayName = DisplayNameInput.Text.Trim();
        var code = PairingCodeInput.Password.Trim();
        if (!Uri.TryCreate(directoryUrl, UriKind.Absolute, out var directoryUri) ||
            directoryUri.Scheme != Uri.UriSchemeHttps || string.IsNullOrEmpty(directoryUri.Host) ||
            directoryUri.UserInfo.Length > 0 || directoryUri.Query.Length > 0 || directoryUri.Fragment.Length > 0)
        {
            PairStatus.Text = "HTTPS 디렉터리 주소를 입력하세요. 주소에 사용자 이름, 비밀번호 또는 추가 쿼리를 넣지 마세요.";
            DirectoryUrlInput.Focus();
            return;
        }
        if (displayName.Length == 0 || Encoding.UTF8.GetByteCount(displayName) > 128)
        {
            PairStatus.Text = "PC 이름은 1~128 UTF-8 바이트여야 합니다.";
            DisplayNameInput.Focus();
            return;
        }
        if (code.Length == 0)
        {
            PairStatus.Text = "호스트의 1회 페어링 코드를 입력하세요.";
            PairingCodeInput.Focus();
            return;
        }
        if (code.Length != 32 || code.Any(character =>
                !char.IsAsciiLetterOrDigit(character) && character is not '-' and not '_'))
        {
            PairStatus.Text = "페어링 코드는 영문·숫자·- 또는 _로 된 32자여야 합니다.";
            PairingCodeInput.Focus();
            return;
        }

        _busy = true;
        SubmitButton.IsEnabled = false;
        CancelButton.IsEnabled = false;
        DirectoryUrlInput.IsEnabled = false;
        DisplayNameInput.IsEnabled = false;
        PairingCodeInput.IsEnabled = false;
        PairStatus.Text = "디렉터리에 연결하고 PC를 등록하고 있습니다…";
        AutomationProperties.SetLiveSetting(PairStatus, AutomationLiveSetting.Polite);
        using var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(45));
        try
        {
            var error = await _pairAsync(new PairingRequest(directoryUri.ToString().TrimEnd('/'), displayName, code), timeout.Token);
            PairingCodeInput.Clear();
            if (error is null)
            {
                _busy = false;
                DialogResult = true;
                return;
            }

            PairStatus.Text = FriendlyPairingError(error);
        }
        catch (OperationCanceledException)
        {
            PairStatus.Text = "요청 시간이 초과되었습니다. 연결을 확인하고 다시 시도하세요.";
        }
        catch (Exception error)
        {
            PairStatus.Text = SafeMessage(error);
        }
        finally
        {
            _busy = false;
            if (IsVisible)
            {
                SubmitButton.IsEnabled = true;
                CancelButton.IsEnabled = true;
                DirectoryUrlInput.IsEnabled = true;
                DisplayNameInput.IsEnabled = true;
                PairingCodeInput.IsEnabled = true;
                PairingCodeInput.Focus();
            }
        }
    }

    private async void SubmitButton_Click(object sender, RoutedEventArgs e) => await SubmitAsync();

    private void CancelButton_Click(object sender, RoutedEventArgs e) => Close();

    private void Window_Closing(object? sender, CancelEventArgs e)
    {
        if (_busy)
        {
            e.Cancel = true;
            PairStatus.Text = "등록 요청이 끝날 때까지 기다려 주세요.";
        }
    }

    private static string SafeMessage(Exception error)
    {
        var message = error.Message.Replace('\r', ' ').Replace('\n', ' ').Trim();
        return message.Length <= 300 ? message : message[..300];
    }

    private static string FriendlyPairingError(string error)
    {
        if (error.Contains("HTTP 400", StringComparison.OrdinalIgnoreCase) ||
            error.Contains("invalid directory client argument", StringComparison.OrdinalIgnoreCase))
            return "코드가 유효하지 않거나 만료되었습니다. 호스트에서 새 코드를 만들어 주세요.";

        if (error.Contains("HTTP 404", StringComparison.OrdinalIgnoreCase))
            return "코드가 만료되었거나 디렉터리 주소가 잘못되었습니다. 주소를 확인하고 호스트에서 새 코드를 만들어 주세요.";

        if (error.Contains("timeout", StringComparison.OrdinalIgnoreCase) ||
            error.Contains("network", StringComparison.OrdinalIgnoreCase) ||
            error.Contains("no such host", StringComparison.OrdinalIgnoreCase) ||
            error.Contains("connection refused", StringComparison.OrdinalIgnoreCase))
            return "디렉터리에 연결하지 못했습니다. 주소와 네트워크를 확인한 뒤 다시 시도하세요.";

        return "PC를 등록하지 못했습니다. " + (error.Length <= 260 ? error : error[..260]);
    }
}
