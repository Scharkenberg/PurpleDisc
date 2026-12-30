// The modal dialogs: confirm, a form, a message, a one-line prompt and a code.

using System;
using System.Threading;
using System.Threading.Tasks;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Automation;
using Microsoft.UI.Xaml.Automation.Peers;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Input;

namespace PurpleDisc;

internal static class Dialogs
{
    // WinUI allows one open ContentDialog; later ones wait here instead of throwing.
    private static readonly SemaphoreSlim s_gate = new(1, 1);

    public static XamlRoot? Root { get; set; }

    // The theme settings.json asks for ("" follows Windows), on the window's content.
    public static void ApplyTheme()
    {
        if (Root?.Content is FrameworkElement root)
            root.RequestedTheme = App.Settings.Theme switch { "light" => ElementTheme.Light, "dark" => ElementTheme.Dark, _ => ElementTheme.Default };
    }

    public static async Task<bool> Confirm(string title, string body, string okText)
    {
        var dlg = new ContentDialog
        {
            Title = title,
            Content = Ui.Text(body, TextKind.Body, wrap: true),
            PrimaryButtonText = okText,
            CloseButtonText = Loc.S("Btn_Cancel"),
            DefaultButton = ContentDialogButton.Close,
        };
        return await Show(dlg) == ContentDialogResult.Primary;
    }

    // A form: true when its OK was chosen.
    public static async Task<bool> Form(string title, UIElement content, string okText) => await Show(new ContentDialog
    {
        Title = title,
        Content = content,
        PrimaryButtonText = okText,
        CloseButtonText = Loc.S("Btn_Cancel"),
        DefaultButton = ContentDialogButton.Primary,
    }) == ContentDialogResult.Primary;

    // A text to read, with Close.
    public static async Task Message(string title, string body)
    {
        var dlg = new ContentDialog
        {
            Title = title,
            Content = new ScrollViewer { Content = Ui.Text(body, TextKind.Body, wrap: true) },
            CloseButtonText = Loc.S("Btn_Close"),
            DefaultButton = ContentDialogButton.Close,
        };
        await Show(dlg);
    }

    // The entered text, trimmed; "" when canceled.
    public static async Task<string> Prompt(string title, string placeholder, string initial)
    {
        var box = new TextBox { PlaceholderText = placeholder, Text = initial };
        var dlg = new ContentDialog
        {
            Title = title,
            Content = box,
            PrimaryButtonText = Loc.S("Btn_OK"),
            CloseButtonText = Loc.S("Btn_Cancel"),
            DefaultButton = ContentDialogButton.Primary,
        };
        return await Show(dlg) == ContentDialogResult.Primary ? box.Text.Trim() : "";
    }

    // A short code to type: accept takes it, and a refused one keeps the dialog open with `wrong`
    // under the field. False when canceled.
    public static async Task<bool> Code(string title, string body, string okText, string wrong, Func<string, Task<bool>> accept)
    {
        var box = new TextBox { InputScope = new InputScope { Names = { new InputScopeName(InputScopeNameValue.Number) } } };
        AutomationProperties.SetName(box, body);
        var error = Ui.Text("", TextKind.SecondaryCaption, wrap: true);
        var dlg = new ContentDialog
        {
            Title = title,
            Content = Ui.Stack(Space.S, Ui.Text(body, TextKind.Body, wrap: true), box, error),
            PrimaryButtonText = okText,
            CloseButtonText = Loc.S("Btn_Cancel"),
            DefaultButton = ContentDialogButton.Primary,
            IsPrimaryButtonEnabled = false,
        };
        AutomationProperties.SetLiveSetting(error, AutomationLiveSetting.Assertive);
        box.TextChanged += (_, _) => dlg.IsPrimaryButtonEnabled = box.Text.Trim().Length > 0;
        dlg.PrimaryButtonClick += async (_, e) =>
        {
            var wait = e.GetDeferral();
            dlg.IsPrimaryButtonEnabled = false;
            error.Text = "";
            e.Cancel = !await accept(box.Text.Trim());
            if (e.Cancel)
            {
                error.Text = wrong;
                dlg.IsPrimaryButtonEnabled = true;
                box.SelectAll();
            }
            wait.Complete();
        };
        return await Show(dlg) == ContentDialogResult.Primary;
    }

    internal static async Task<ContentDialogResult> Show(ContentDialog dlg)
    {
        dlg.XamlRoot = Root;
        dlg.FlowDirection = Loc.FlowDirection;
        await s_gate.WaitAsync();
        try { return await dlg.ShowAsync(); }
        finally { s_gate.Release(); }
    }
}
