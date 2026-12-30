// Scrobbling: ListenBrainz's card as the engine reports it (DZScrobbleJSON), taking the user token;
// connected, it names the account, with Disconnect; the service's refusal shows under it. Then
// Last.fm's line: Deezer's own connection scrobbles what plays here, set up on the account page.

using System;
using System.Collections.Generic;
using System.Threading.Tasks;
using CommunityToolkit.WinUI.Controls;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace PurpleDisc;

internal sealed class ScrobbleSettings
{
    private readonly SettingsCard _card;
    private readonly TextBox _field;
    private readonly Button _action;
    private Scrobbling _state = new();

    public List<SettingsCard> Cards { get; } = new();

    public ScrobbleSettings()
    {
        _field = new TextBox { Width = Size.FieldMin, PlaceholderText = Loc.S("Scrobble_TokenField") };
        Ui.Name(_field, _field.PlaceholderText);
        _action = Ui.Button("", async () =>
        {
            _action!.IsEnabled = false; // set by the time the button is clicked
            await Act();
            _action.IsEnabled = true;
        });
        _card = Ui.Setting("Scrobble_Title", null, Icons.Share, Ui.Row(Space.S, _field, _action));
        _card.Header = "ListenBrainz";
        var open = Ui.Button(Loc.S("Scrobble_OpenDeezer"), async () =>
        {
            if (_state.Lastfm.Length > 0) await Windows.System.Launcher.LaunchUriAsync(new Uri(_state.Lastfm));
        });
        var lastfm = Ui.Setting("Scrobble_Title", null, Icons.Share, open);
        lastfm.Header = "Last.fm";
        lastfm.Description = Loc.S("Scrobble_LastFMLine");
        Cards.Add(_card);
        Cards.Add(lastfm);
    }

    // On each visit, and after every action.
    public async Task RefreshAsync()
    {
        _state = await Task.Run(PageReads.Scrobble);
        bool connected = _state.Name.Length > 0;
        _field.Visibility = Ui.Show(!connected);
        _action.Content = Loc.S(connected ? "Scrobble_Disconnect" : "Scrobble_Connect");
        string? line = connected ? Loc.Format("Scrobble_ConnectedAsFormat", _state.Name) : null;
        _card.Description = _state.Error.Length == 0 ? line! : line == null ? _state.Error : line + "\n" + _state.Error;
    }

    private async Task Act()
    {
        string token = _field.Text;
        bool connected = _state.Name.Length > 0;
        string error = await Task.Run(() => connected ? DeezerCore.ScrobbleDisconnect() : DeezerCore.ScrobbleConnect(token));
        // "token": the engine's code for a user token the service refused.
        if (error.Length > 0) Toast.Error(Loc.S("Scrobble_Title"), error == "token" ? Loc.S("Scrobble_BadToken") : error);
        _field.Text = "";
        await RefreshAsync();
    }
}
