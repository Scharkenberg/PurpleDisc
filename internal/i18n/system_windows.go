//go:build windows

package i18n

import "golang.org/x/sys/windows"

// systemLanguages are the user's Windows display languages, preferred first ("fr-FR").
func systemLanguages() []string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return nil
	}
	return langs
}
