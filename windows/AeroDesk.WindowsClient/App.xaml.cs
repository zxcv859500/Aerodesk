using System.Windows;

namespace AeroDesk.WindowsClient;

public partial class App : Application
{
    protected override void OnStartup(StartupEventArgs e)
    {
        base.OnStartup(e);
        if (MainWindow is not null)
            return;

        MainWindow = new MainWindow();
        MainWindow.Show();
    }
}
