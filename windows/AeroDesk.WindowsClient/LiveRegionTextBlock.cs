using System.Windows.Automation;
using System.Windows.Automation.Peers;
using System.Windows.Controls;

namespace AeroDesk.WindowsClient;

public sealed class LiveRegionTextBlock : TextBlock
{
    protected override AutomationPeer OnCreateAutomationPeer() => new LiveRegionTextBlockAutomationPeer(this);
}

internal sealed class LiveRegionTextBlockAutomationPeer(LiveRegionTextBlock owner) : TextBlockAutomationPeer(owner)
{
    protected override AutomationLiveSetting GetLiveSettingCore() => AutomationLiveSetting.Polite;
}
