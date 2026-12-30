// The Remote control settings: the control API (network access, token) and the
// phone remote with its pairing QR code, code and address.

using System;
using System.Security.Cryptography;
using System.Threading.Tasks;
using CommunityToolkit.WinUI.Controls;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media.Imaging;
using Windows.Storage.Streams;

namespace PurpleDisc;

internal sealed class RemoteControl
{
    private static readonly string LanAddress = ":" + Count.ControlPort;

    private readonly ToggleSwitch _on, _lan, _phone, _requirePairing;
    private readonly PasswordBox _token = new() { PlaceholderText = Loc.S("Settings_AccessToken"), PasswordRevealMode = PasswordRevealMode.Peek, MinWidth = Size.FieldMin };
    private readonly Button _generate;
    private readonly Image _qr = new() { Width = Size.QrCode, Height = Size.QrCode };
    private readonly TextBlock _code = new() { Style = Ui.Styles.Get("PairingCodeText") };
    private readonly TextBlock _url = Ui.Text("", TextKind.SecondaryCaption, wrap: true);
    private readonly SettingsCard _pairing;
    private (bool On, string Addr, string Token) _applied;
    private readonly LatestValuePump<(bool On, string Addr, string Token)> _send =
        new(c => Task.Run(() => DeezerCore.DZSetControlConfig(c.On ? 1 : 0, c.Addr, c.Token)));

    public SettingsExpander Root { get; }

    public RemoteControl()
    {
        _on = Ui.Switch(false, "Settings_RemoteControl", _ => Apply());
        _lan = Ui.Switch(false, "Settings_RemoteLanOn", _ => Apply());
        _phone = Ui.Switch(false, "Settings_PhoneRemote", SetPhone);
        _requirePairing = Ui.Switch(false, "Settings_RequirePairing", SetRequirePairing);
        _token.LostFocus += (_, _) => Apply();
        _token.KeyDown += (_, e) =>
        {
            if (e.Key == Windows.System.VirtualKey.Enter) Apply();
        };
        _generate = Ui.Button(Loc.S("Btn_Generate"), () =>
        {
            _token.Password = Convert.ToHexString(RandomNumberGenerator.GetBytes(Count.TokenBytes)).ToLowerInvariant();
            _token.PasswordRevealMode = PasswordRevealMode.Visible; // so it can be typed on the phone
            Apply();
        });
        // The QR code, and beside it the code to type and the address to open.
        var text = Ui.Stack(Space.S, _code, _url);
        text.VerticalAlignment = VerticalAlignment.Center;
        var pairing = Ui.Grid("auto *", Space.L, _qr, text);
        _pairing = Ui.Compact(new SettingsCard
        {
            Content = pairing,
            ContentAlignment = ContentAlignment.Left,
            HorizontalContentAlignment = HorizontalAlignment.Stretch,
            Visibility = Visibility.Collapsed,
        });
        Root = Ui.Compact(new SettingsExpander
        {
            Header = Loc.S("Settings_RemoteControl"),
            Description = Loc.S("Settings_RemoteDesc"),
            HeaderIcon = new FontIcon { Glyph = Icons.Phone },
            Content = _on,
        });
        Root.Items.Add(Ui.Setting("Settings_RemoteLanOn", "Settings_RemoteLanCaption", null, _lan));
        Root.Items.Add(Ui.Setting("Settings_AccessToken", null, null, Ui.Grid("* auto", Space.S, _token, _generate)));
        Root.Items.Add(Ui.Setting("Settings_PhoneRemote", "PhoneRemote_Instructions", null, _phone));
        Root.Items.Add(_pairing);
        Root.Items.Add(Ui.Setting("Settings_RequirePairing", "Settings_RequirePairingLine", null, _requirePairing));
        Root.Items.Add(Ui.Setting("Settings_PairDevice", null, null, Ui.Button(Loc.S("Settings_PairDevice"), PairDevice)));
    }

    public async void Set(ControlConfig c)
    {
        // A config read while a change is still being sent predates it: the switches keep the change.
        if (!_send.Busy)
        {
            _applied = (c.Enabled, c.Lan ? LanAddress : "", c.Token);
            Ui.Quietly(_on, () => _on.IsOn = c.Enabled);
            Ui.Quietly(_lan, () => _lan.IsOn = c.Lan);
            _token.Password = c.Token;
            Root.IsExpanded = c.Enabled;
            EnableParts();
        }
        var (info, required) = await Task.Run(() => (DeezerCore.WebRemoteInfo(), DeezerCore.DZRequirePairing() != 0));
        Ui.Quietly(_requirePairing, () => _requirePairing.IsOn = required);
        Ui.Quietly(_phone, () => _phone.IsOn = info.Enabled);
        if (info.Enabled) await ShowPairing(info);
        else _pairing.Visibility = Visibility.Collapsed;
    }

    private void EnableParts()
    {
        _lan.IsEnabled = _on.IsOn;
        _token.IsEnabled = _on.IsOn;
        _generate.IsEnabled = _on.IsOn;
    }

    // DZSetControlConfig restarts the control server and drops paired phones: no-op changes are
    // skipped, and one call runs at a time (back-to-back rebuilds can fail to bind).
    private void Apply()
    {
        EnableParts();
        var want = (_on.IsOn, _lan.IsOn ? LanAddress : "", _token.Password);
        if (want == _applied) return;
        _applied = want;
        _send.Post(want);
    }

    // The switch shows what holds after the save: the environment variable wins over it.
    private async void SetRequirePairing(bool on)
    {
        bool now = await Task.Run(() =>
        {
            DeezerCore.DZSetRequirePairing(on ? 1 : 0);
            return DeezerCore.DZRequirePairing() != 0;
        });
        Ui.Quietly(_requirePairing, () => _requirePairing.IsOn = now);
    }

    private static async void PairDevice()
    {
        var (text, forget) = await Task.Run(DeezerCore.PairingHost);
        var dlg = new ContentDialog
        {
            Title = Loc.S("Settings_PairDevice"),
            Content = new TextBlock { Text = text, TextWrapping = TextWrapping.Wrap, IsTextSelectionEnabled = true },
            CloseButtonText = Loc.S("Btn_Close"),
            SecondaryButtonText = forget,
            DefaultButton = ContentDialogButton.Close,
        };
        if (await Dialogs.Show(dlg) == ContentDialogResult.Secondary) await Task.Run(DeezerCore.DZForgetPairedDevices);
    }

    private async void SetPhone(bool on)
    {
        await Task.Run(() => DeezerCore.DZWebRemoteSetEnabled(on ? 1 : 0));
        if (!on)
        {
            _pairing.Visibility = Visibility.Collapsed;
            return;
        }
        var info = await Task.Run(DeezerCore.WebRemoteInfo);
        Ui.Quietly(_phone, () => _phone.IsOn = info.Enabled); // a failed bind leaves it off
        if (info.Enabled) await ShowPairing(info);
        else
        {
            _pairing.Visibility = Visibility.Collapsed;
            Toast.Error(Loc.S("PhoneRemote_StartFailed"), Loc.S("PhoneRemote_StartFailedBody"));
        }
    }

    // The code and address the QR picture shows: it is fetched and decoded again only when they change.
    private (string Code, string Url) _qrFor;

    // info: the phone remote's state as last read.
    private async Task ShowPairing(WebRemoteInfo info)
    {
        _code.Text = info.Code;
        _url.Text = info.Url;
        _pairing.Visibility = Visibility.Visible;
        if (_qrFor == (info.Code, info.Url) && _qr.Source != null) return;
        _qrFor = (info.Code, info.Url);
        using var stream = await Task.Run(DeezerCore.WebRemoteQRStream);
        if (stream == null) return;
        var bmp = new BitmapImage();
        _qr.Source = bmp;
        await bmp.SetSourceAsync(stream);
    }
}
