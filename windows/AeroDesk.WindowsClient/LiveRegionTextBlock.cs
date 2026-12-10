using System.Windows;
using System.Windows.Automation;
using System.Windows.Automation.Peers;
using System.Windows.Automation.Provider;
using System.Windows.Controls;

namespace AeroDesk.WindowsClient;

public sealed class LiveRegionTextBlock : TextBlock
{
    static LiveRegionTextBlock()
    {
        TextProperty.OverrideMetadata(typeof(LiveRegionTextBlock),
            new FrameworkPropertyMetadata(string.Empty, OnTextChanged));
    }

    protected override AutomationPeer OnCreateAutomationPeer() => new LiveRegionTextBlockAutomationPeer(this);

    private static void OnTextChanged(DependencyObject sender, DependencyPropertyChangedEventArgs args)
    {
        if (sender is not LiveRegionTextBlock textBlock ||
            !AutomationPeer.ListenerExists(AutomationEvents.LiveRegionChanged))
            return;

        var peer = UIElementAutomationPeer.FromElement(textBlock) ??
            UIElementAutomationPeer.CreatePeerForElement(textBlock);
        peer?.RaiseAutomationEvent(AutomationEvents.LiveRegionChanged);
    }
}

internal sealed class LiveRegionTextBlockAutomationPeer(LiveRegionTextBlock owner) : TextBlockAutomationPeer(owner)
{
    protected override AutomationLiveSetting GetLiveSettingCore() => AutomationLiveSetting.Polite;

    internal IRawElementProviderSimple GetProviderForTesting() => ProviderFromPeer(this);
}
