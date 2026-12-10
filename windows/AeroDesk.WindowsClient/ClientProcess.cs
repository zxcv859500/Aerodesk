using System.Diagnostics;
using System.IO;
using System.Windows;

namespace AeroDesk.WindowsClient;

internal interface IClientProcess
{
    Task<string> RunAsync(
        IReadOnlyList<string> arguments,
        CancellationToken cancellationToken = default,
        string? standardInput = null);
}

internal sealed class ClientProcess : IClientProcess
{
    public async Task<string> RunAsync(
        IReadOnlyList<string> arguments,
        CancellationToken cancellationToken = default,
        string? standardInput = null)
    {
        var executable = Path.Combine(AppContext.BaseDirectory, "aerodesk-client.exe");
        if (!File.Exists(executable))
        {
            throw new InvalidOperationException("aerodesk-client.exe를 찾을 수 없습니다. 앱 패키지와 함께 제공되는지 확인하세요.");
        }

        var startInfo = new ProcessStartInfo(executable)
        {
            UseShellExecute = false,
            CreateNoWindow = true,
            RedirectStandardInput = standardInput is not null,
            RedirectStandardOutput = true,
            RedirectStandardError = true,
        };
        foreach (var argument in arguments)
            startInfo.ArgumentList.Add(argument);

        using var process = new Process { StartInfo = startInfo };
        if (!process.Start())
            throw new InvalidOperationException("AeroDesk 세션 도구를 시작하지 못했습니다.");

        var outputTask = process.StandardOutput.ReadToEndAsync(cancellationToken);
        var errorTask = process.StandardError.ReadToEndAsync(cancellationToken);
        try
        {
            if (standardInput is not null)
            {
                await process.StandardInput.WriteLineAsync(standardInput);
                process.StandardInput.Close();
            }
            await process.WaitForExitAsync(cancellationToken);
        }
        catch
        {
            try
            {
                if (!process.HasExited)
                    process.Kill(entireProcessTree: true);
            }
            catch (InvalidOperationException) { }
            try { await Task.WhenAll(outputTask, errorTask); }
            catch (OperationCanceledException) { }
            catch (IOException) { }
            throw;
        }

        var output = await outputTask;
        var error = await errorTask;
        if (output.Length > 1_048_576)
            throw new InvalidDataException("AeroDesk 세션 도구가 허용량보다 큰 응답을 반환했습니다.");
        if (process.ExitCode != 0)
        {
            var message = error.Trim();
            throw new InvalidOperationException(string.IsNullOrEmpty(message) ? "AeroDesk 세션 작업에 실패했습니다." : message);
        }
        return output;
    }
}

internal interface IClipboardService
{
    void SetText(string text);
}

internal sealed class WindowsClipboardService : IClipboardService
{
    public void SetText(string text) => Clipboard.SetText(text);
}

public sealed record PairedDevice(
    string PairId,
    string HostId,
    string DirectoryUrl,
    string DisplayName,
    DateTimeOffset AddedAt,
    string State,
    string Presence,
    bool IdentityChanged,
    bool StatusAvailable);

internal sealed record DeviceListResponse(IReadOnlyList<PairedDevice> Devices);

internal sealed record SessionResult(
    string SessionId = "",
    string PairId = "",
    string? HostId = null,
    string State = "",
    DateTimeOffset? ExpiresAt = null,
    string? Authorization = null,
    bool OutcomeUnknown = false);
