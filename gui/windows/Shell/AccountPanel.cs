// Who is signed in: name, plan, Switch account and Sign out. Shown in the
// title-bar account flyout and as the first card in Settings.

using System;
using System.Threading.Tasks;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace PurpleDisc;

internal static class AccountPanel
{
    private static Session Session => App.Session;

    public static string Name => Session.Account.Name.Length > 0 ? Session.Account.Name : Loc.S("Account_Title");

    public static string Plan =>
        !Session.AccountKnown ? Loc.S("Account_UnknownTier")
        : Session.IsFree ? Loc.S("Account_FreePlan")
        : Session.Account.Offer;

    // Switch account and Sign out, side by side and equally wide; a long label wraps.
    public static EqualPair Actions(Action done)
    {
        Button Action(string key, Action run)
        {
            var b = Ui.Button(Loc.S(key), () =>
            {
                done();
                run();
            });
            var label = Ui.Text(Loc.S(key), wrap: true);
            label.TextAlignment = TextAlignment.Center;
            b.Content = label;
            b.HorizontalAlignment = HorizontalAlignment.Stretch;
            b.VerticalAlignment = VerticalAlignment.Stretch;
            return b;
        }
        return new EqualPair { Spacing = Space.S, Children = { Action("Account_Switch", SwitchAccount), Action("Account_SignOut", SignOut) } };
    }

    // "Manage my plan": the plans page of deezer.com, in the app's language where Deezer has one.
    public static HyperlinkButton ManagePlan()
    {
        return Ui.Link(Loc.S("Account_ManagePlan"), async () =>
        {
            string lang = Loc.Culture.TwoLetterISOLanguageName is "fr" or "es" or "ru" or "ar" or "de" ? Loc.Culture.TwoLetterISOLanguageName : "en";
            await Windows.System.Launcher.LaunchUriAsync(new Uri($"https://www.deezer.com/{lang}/offers"));
        });
    }

    // The Family plan's members, asked for once per sign-in; empty without a Family plan.
    private static Task<FamilyProfile[]>? s_profiles;
    private static bool s_profilesHooked;

    private static Task<FamilyProfile[]> Profiles()
    {
        if (!s_profilesHooked)
        {
            s_profilesHooked = true;
            Session.AccountChanged += () => s_profiles = null;
        }
        return s_profiles ??= Task.Run(DeezerCore.Profiles);
    }

    // "Who's listening?": shown only on a Family plan with two members or more.
    public static Button ProfileButton(Action done)
    {
        var b = Ui.Button(Loc.S("Profile_Who"), () =>
        {
            done();
            PickProfile();
        }, Icons.People);
        b.HorizontalAlignment = HorizontalAlignment.Stretch;
        b.Visibility = Visibility.Collapsed;
        b.Loaded += async (_, _) =>
        {
            var ps = await Profiles();
            b.Visibility = Ui.Show(ps.Length > 1);
        };
        return b;
    }

    private static async void PickProfile()
    {
        var ps = await Profiles();
        if (ps.Length < 2) return;
        var list = new StackPanel { Spacing = Space.XS };
        var dlg = new ContentDialog
        {
            Title = Loc.S("Profile_Who"),
            Content = new ScrollViewer { Content = list },
            CloseButtonText = Loc.S("Btn_Cancel"),
            DefaultButton = ContentDialogButton.Close,
        };
        foreach (var p in ps)
        {
            // As the menus' rows: the member's picture (initials without one), name, a check on who listens now.
            var picture = Ui.Square(new PersonPicture { DisplayName = p.Name, ProfilePicture = Ui.Bitmap(p.Picture, Size.Avatar) }, Size.Avatar);
            var check = Ui.Icon(Icons.Check, IconSize.Normal, accent: true);
            check.Visibility = Ui.Show(p.Current);
            var text = Ui.Stack(0, Ui.Text(p.Name), p.Current ? Ui.Text(Loc.S("Profile_Current"), TextKind.SecondaryCaption) : null);
            text.VerticalAlignment = VerticalAlignment.Center;
            var row = new Button
            {
                Style = Ui.Styles.Subtle,
                MinHeight = Size.MenuRow,
                HorizontalAlignment = HorizontalAlignment.Stretch,
                Content = Ui.Grid("auto * auto", Space.M, picture, text, check),
            };
            Ui.Name(row, p.Current ? p.Name + ", " + Loc.S("Profile_Current") : p.Name);
            string id = p.UserId;
            bool current = p.Current;
            row.Click += async (_, _) =>
            {
                dlg.Hide();
                if (!current) await Session.SwitchProfileAsync(id);
            };
            list.Children.Add(row);
        }
        await Dialogs.Show(dlg);
    }

    public static void SwitchAccount()
    {
        if (Session.Busy) return;
        App.Navigator.Push<WebSignInView>(new Func<string, Task>(arl => Session.SignInAsync(arl)));
    }

    public static async void SignOut()
    {
        if (await Dialogs.Confirm(Loc.S("Dialog_SignOutTitle"), Loc.S("Account_SignOutConfirm"), Loc.S("Dialog_SignOutTitle"))) Session.SignOut();
    }

    public static Button TitleBarButton()
    {
        var picture = Ui.Square(new PersonPicture(), Size.Avatar);
        // The flyout: who, the account actions, then quick playback settings (the ones the player
        // bar does not have), which follow the Settings page. Built on the first opening; name and
        // plan refresh on each.
        var name = Ui.Text("", TextKind.Strong);
        var plan = Ui.Text("", TextKind.SecondaryCaption, wrap: true);
        Flyout? flyout = null;
        // A long name or plan wraps; the flyout takes the width its content needs, up to Size.FlyoutMax.
        var panel = new Border();
        flyout = Ui.Flyout(null, panel);
        flyout.Opening += (_, _) =>
        {
            if (panel.Child == null)
            {
                var quality = QuickSettings.Quality();
                var crossfade = QuickSettings.Crossfade();
                var replayGain = QuickSettings.ReplayGain();
                var privateSession = QuickSettings.Private();
                quality.Header = Loc.S("Settings_AudioQuality");
                crossfade.Header = Loc.S("Settings_Crossfade");
                // Two switches share the last row, or take a row each when a header would wrap in its half.
                replayGain.Header = Ui.Text(Loc.S("Quick_Normalize"), wrap: true);
                privateSession.Header = Ui.Text(Loc.S("Private_Title"), wrap: true);
                foreach (var c in new FrameworkElement[] { quality, crossfade, replayGain, privateSession })
                {
                    c.MinWidth = 0;
                    c.HorizontalAlignment = HorizontalAlignment.Stretch;
                }
                panel.Child = Ui.Stack(Space.S, Ui.Stack(0, name, plan, ManagePlan()), Actions(() => flyout!.Hide()), ProfileButton(() => flyout!.Hide()), new Border { Style = Ui.Styles.Get("DividerLine") },
                    quality, crossfade, Ui.Pair(replayGain, privateSession, Loc.S("Quick_Normalize"), Loc.S("Private_Title")));
            }
            name.Text = Name;
            plan.Text = Plan;
        };
        var button = Ui.Square(new Button { Style = Ui.Styles.IconButton, Content = picture, Flyout = flyout }, Size.IconButton);
        Ui.Name(button, Loc.S("Account_Title"));
        Session.AccountChanged += () =>
        {
            picture.DisplayName = Session.Account.Name;
            // No picture: the initials show.
            var image = Ui.Bitmap(Session.Account.Picture, Size.Avatar);
            if (image != null) image.ImageFailed += (_, _) => picture.ProfilePicture = null;
            picture.ProfilePicture = image;
            Ui.Name(button, Name);
        };
        button.VerticalAlignment = VerticalAlignment.Center;
        return button;
    }
}
