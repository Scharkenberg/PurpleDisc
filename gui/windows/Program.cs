// Entry point: a second launch hands its activation to the running instance and exits,
// so only one engine uses the config files, control port and discovery. --install and
// --uninstall (Setup/Installer.cs) run before the Windows App SDK is loaded or any WinRT call.

using System;
using System.Threading;
using System.Threading.Tasks;
using Microsoft.UI.Dispatching;
using Microsoft.UI.Xaml;
using Microsoft.Windows.AppLifecycle;

namespace PurpleDisc;

public static partial class Program
{
    // The engine DLL (packed with UPX in a release) unpacks as it loads, 0.1 to 0.3 s: started on
    // a thread-pool thread first thing, that runs while the window comes up. The first DZ* call
    // finds the module loaded, or waits on the loader lock until it is (docs/UPX.md).
    private static void PreloadEngine() => ThreadPool.UnsafeQueueUserWorkItem(static _ =>
    {
        try { System.Runtime.InteropServices.NativeLibrary.Load(System.IO.Path.Combine(AppContext.BaseDirectory, "libdeezercore.dll")); }
        catch (Exception) { } // missing or refused: the first DZ* call reports it as before
    }, null);

    [STAThread]
    private static int Main(string[] args)
    {
        if (args is ["--install"] or ["--uninstall"])
        {
            try { return args[0] == "--install" ? Installer.Install() : Installer.Uninstall(); }
            catch (Exception ex)
            {
                SetupText.Tell(string.Format(SetupText.T.Failed, ex.Message));
                return 1;
            }
        }
        LoadWindowsAppSdk();
        WinRT.ComWrappersSupport.InitializeComWrappers();
        if (RedirectIfSecondary()) return 0; // a second start hands over without unpacking the engine
        PreloadEngine();
        Installer.CleanUp();

        Application.Start(p =>
        {
            SynchronizationContext.SetSynchronizationContext(new SafeSyncContext(DispatcherQueue.GetForCurrentThread()));
            _ = new App();
        });
        return 0;
    }

    // What the Windows App SDK's undocked reg-free WinRT initializer does as a module initializer,
    // turned off in the csproj so that purpledisc-setup.exe (Installer.SetupExe: PurpleDisc.exe without the SDK's files) runs:
    // the base directory for its side-by-side redirection, stamped with this process id, then
    // loading Microsoft.WindowsAppRuntime.dll (the call itself does nothing).
    private static void LoadWindowsAppSdk()
    {
        Environment.SetEnvironmentVariable("MICROSOFT_WINDOWSAPPRUNTIME_BASE_DIRECTORY", AppContext.BaseDirectory);
        Environment.SetEnvironmentVariable("MICROSOFT_WINDOWSAPPRUNTIME_BASE_DIRECTORY_PID",
            Environment.ProcessId.ToString(System.Globalization.CultureInfo.InvariantCulture));
        WindowsAppRuntime_EnsureIsLoaded();
    }

    [System.Runtime.InteropServices.LibraryImport("Microsoft.WindowsAppRuntime.dll")]
    private static partial int WindowsAppRuntime_EnsureIsLoaded();

    // The UI-thread context. An exception in an async void handler surfaces through Post
    // and would end the process without reaching Application.UnhandledException.
    private sealed class SafeSyncContext : SynchronizationContext
    {
        private readonly DispatcherQueue _dq;
        public SafeSyncContext(DispatcherQueue dq) => _dq = dq;

        public override void Post(SendOrPostCallback d, object? state) =>
            _dq.TryEnqueue(() =>
            {
                try { d(state); }
                catch (Exception ex) { App.ReportException(ex); }
            });

        public override void Send(SendOrPostCallback d, object? state)
        {
            if (_dq.HasThreadAccess) { d(state); return; }
            throw new NotSupportedException("Send to the UI thread is not supported.");
        }

        public override SynchronizationContext CreateCopy() => new SafeSyncContext(_dq);
    }

    private static bool RedirectIfSecondary()
    {
        AppInstance key;
        try { key = AppInstance.FindOrRegisterForKey("PurpleDisc.Main"); }
        catch (Exception ex) { AppLog.Write("single-instance check failed: " + ex.Message); return false; }

        if (key.IsCurrent)
        {
            key.Activated += (_, _) => App.OnSecondInstance();
            return false;
        }

        // Let the primary take the foreground when it restores its window.
        NativeMethods.AllowSetForegroundWindow(key.ProcessId);
        var activation = AppInstance.GetCurrent().GetActivatedEventArgs();
        IntPtr done = NativeMethods.CreateEventW(IntPtr.Zero, true, false, null);
        // RedirectActivationToAsync must not block this STA thread directly.
        Task.Run(() =>
        {
            try { key.RedirectActivationToAsync(activation).AsTask().Wait(); }
            catch (Exception ex) { AppLog.Write("redirect failed: " + ex.Message); }
            NativeMethods.SetEvent(done);
        });
        NativeMethods.CoWaitForMultipleObjects(0, 0xFFFFFFFF, 1, new[] { done }, out _);
        return true;
    }
}
