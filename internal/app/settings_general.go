// INPUT: config 设置项、终端图标与系统更新 / 登录启动开关。
// OUTPUT: 设置窗口的通用、外观、编辑器、通知与终端面板。
// POS: 从 settings.go 按面板拆出的核心用户偏好页。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/terminalide"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

func (a *App) appearancePane(c *ui.Context) {
	s := &a.settings
	switch a.cfg.Appearance {
	case "light":
		s.appearance = 1
	case "dark":
		s.appearance = 2
	default:
		s.appearance = 0
	}
	card(c,
		func() {
			labeled(c, locales.Appearance(), locales.MsgFollowsTheSystemOrStaysLightOrDark())
			if ui.Segmented(c, &s.appearance, locales.System(), locales.Light(), locales.Dark()).Label(locales.Appearance()).Changed() {
				a.chooseAppearance([]string{"", "light", "dark"}[s.appearance])
				a.post.Post(func() {})
			}
		},
	)
	heading(c, locales.InterfaceFont())
	card(c, func() {
		labeled(c, locales.UseCustomFont(), "")
		if ui.Switch(c, &a.cfg.CustomUIFont).Label(locales.UseCustomFont()).Changed() {
			a.interfaceFontChanged()
		}
	})
	if a.cfg.CustomUIFont {
		card(c, func() { a.fontPicker(c, fontInterface) }, func() {
			a.cfg.UIFontSize = a.cfg.InterfaceFontSize()
			labeled(c, locales.MsgFontSize(), "")
			ui.Text(c, fmt.Sprintf("%g pt", a.cfg.UIFontSize)).TextColor(theme.Of(c).Muted)
			if ui.Stepper(c, &a.cfg.UIFontSize, 10, 20, 1).Label(locales.MsgFontSize()).Changed() {
				a.interfaceFontChanged()
			}
		})
	}
}

func (a *App) interfaceFontChanged() {
	a.settingsChanged()
	for _, w := range mygo.Windows() {
		w.Update(func() {})
	}
}

func (a *App) generalPane(c *ui.Context) {
	s := &a.settings
	card(c,
		func() {
			if !s.languageChoiceSet {
				switch a.cfg.Language {
				case "en":
					s.languageChoice = 1
				case "zh-Hans":
					s.languageChoice = 2
				}
				s.languageChoiceSet = true
			}
			labeled(c, locales.Language(), locales.LanguageDescription())
			if ui.Segmented(c, &s.languageChoice, locales.System(), "English", "简体中文").Label(locales.Language()).Changed() {
				a.cfg.Language = []string{"", "en", "zh-Hans"}[s.languageChoice]
				mygo.App.SetLocale(a.cfg.Language)
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgReopenTheLastFolderAtLaunch(), locales.MsgOtherwiseTheWelcomeWindowShowsWithTheFolders())
			if ui.Switch(c, &a.cfg.ReopenLast).Label(locales.MsgReopenTheLastFolderAtLaunch()).Changed() {
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgAskBeforeClosingUnsavedFiles(), locales.MsgRevtrailAsksBeforeClosingATabOrWindow())
			if ui.Switch(c, &a.cfg.ConfirmClose).Label(locales.MsgAskBeforeClosing()).Changed() {
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgGitStatusInTheNavigator(), locales.GitFileNameColors())
			if ui.Switch(c, &a.cfg.GitStatus).Label(locales.MsgGitStatus()).Changed() {
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.GitAutoFetch(), locales.GitAutoFetchDetail())
			if ui.Switch(c, &a.cfg.GitAutoFetch).Label(locales.GitAutoFetch()).Changed() {
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgHiddenNames(), locales.MsgHideMatchingFilesAndFoldersInTheProject())
			if ui.TextInput(c, &a.cfg.HiddenNames).Label(locales.MsgHiddenNames()).Placeholder(".DS_Store").Width(200).Changed() {
				a.filter.forQuery = ""
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgDiffLayout(), locales.MsgShowDiffsInlineOrSideBySide())
			layout := 0
			if a.cfg.DiffLayout == "unified" || (a.cfg.DiffLayout == "" && a.cfg.DiffUnified) {
				layout = 1
			} else if a.cfg.DiffLayout == "split" {
				layout = 2
			}
			if ui.Segmented(c, &layout, locales.MsgAuto(), locales.MsgUnified(), locales.MsgSplit()).Label(locales.MsgDiffLayout()).Changed() {
				a.cfg.DiffLayout = []string{"auto", "unified", "split"}[layout]
				a.cfg.DiffUnified = a.cfg.DiffLayout == "unified"
				a.applyEditorPrefsAll()
				a.settingsChanged()
			}
		},
	)
	heading(c, locales.Autosave())
	card(c,
		func() {
			labeled(c, locales.SaveOnDeactivate(), "")
			if ui.Switch(c, &a.cfg.SaveOnDeactivate).Label(locales.SaveOnDeactivate()).Changed() {
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.SaveOnIdle(), "")
			if ui.Switch(c, &a.cfg.SaveOnIdle).Label(locales.SaveOnIdle()).Changed() {
				a.settingsChanged()
			}
			ui.Text(c, fmt.Sprintf("%g s", a.cfg.IdleSaveSeconds)).TextColor(theme.Of(c).Muted)
			if ui.Stepper(c, &a.cfg.IdleSaveSeconds, 1, 300, 1).Disabled(!a.cfg.SaveOnIdle).Label(locales.IdleDelay()).Changed() {
				a.settingsChanged()
			}
		},
	)
	heading(c, locales.MsgShellCommand())
	card(c, func() {
		detail := "Install revtrail in ~/.local/bin to open files and folders from a terminal. Add ~/.local/bin to your PATH if needed."
		if s.shellCommandMessage != "" {
			detail = s.shellCommandMessage
		}
		labeled(c, locales.MsgRevtrailCommand(), detail)
		ui.Button(c.Key("install-revtrail"), locales.Install()).Label(locales.MsgInstallRevtrailCommand()).OnClick(func() {
			a.installRevtrail()
			s.shellCommandMessage = a.notice
		})
		ui.Button(c.Key("uninstall-revtrail"), locales.MsgUninstall()).Label(locales.MsgUninstallRevtrailCommand()).OnClick(func() {
			a.uninstallRevtrail()
			s.shellCommandMessage = a.notice
		})
	})
	heading(c, locales.MsgRecentFolders())
	card(c, func() {
		n := len(a.cfg.Recent)
		labeled(c, locales.MsgDRecentFolderS(n), locales.MsgShownOnTheWelcomeWindow())
		if ui.Button(c, locales.MsgClearRecents()).Disabled(n == 0).Clicked() {
			a.cfg.ClearRecent()
			a.settingsChanged()
		}
	})
	if !a.settings.sysFlagsLoaded {
		a.settings.sysFlagsLoaded = true
		a.settings.openAtLogin = mygo.App.OpenAtLogin()
		a.settings.autoChecks = updater.AutomaticChecks()
	}
	heading(c, locales.MsgStartup())
	card(c,
		func() {
			labeled(c, locales.MsgOpenAtLogin(), locales.MsgStartRevtrailWhenYouLogIn())
			if ui.Switch(c, &a.settings.openAtLogin).Label(locales.MsgOpenAtLogin()).Changed() {
				_ = mygo.App.SetOpenAtLogin(a.settings.openAtLogin)
				a.settingsChanged()
			}
		},
	)
	heading(c, locales.MsgUpdates())
	card(c,
		func() {
			labeled(c, locales.MsgAutomaticChecks(), locales.MsgCheckForNewVersionsInTheBackground())
			if ui.Switch(c, &a.settings.autoChecks).Label(locales.MsgAutomaticChecks()).Changed() {
				updater.SetAutomaticChecks(a.settings.autoChecks)
				a.settingsChanged()
			}
		},
	)
}

func (a *App) initFontValues() {
	s := &a.settings
	if s.fontValuesSet {
		return
	}
	s.fontValuesSet = true
	s.fontSize = a.cfg.EditorFontSize()
	s.termFontSize = a.cfg.TerminalFontSize()
	s.termWeight = float64(a.cfg.TermFontWeight)
	if s.termWeight < 100 || s.termWeight > 900 {
		s.termWeight = 400
	}
	s.termHeight = a.cfg.TermLineHeight
}

func (a *App) editorPane(c *ui.Context) {
	s := &a.settings
	a.initFontValues()
	s.lineNumbers = a.cfg.LineNumbers
	heading(c, locales.MsgTypography())
	a.fontPreview(c, false)
	card(c,
		func() { a.fontPicker(c, fontEditor) },
		func() {
			labeled(c, locales.MsgFontSize(), locales.MsgTheEditorSFontSize())
			ui.Text(c, fmt.Sprintf("%g pt", s.fontSize)).TextColor(theme.Of(c).Muted)
			if ui.Stepper(c, &s.fontSize, 9, 28, 1).Label(locales.MsgFontSize()).Changed() {
				a.cfg.FontSize = s.fontSize
				a.applyEditorPrefsAll()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgFontWeight(), locales.MsgTheWeightOfRegularEditorText())
			weight := float64(a.cfg.EditorFontWeight)
			if weight == 0 {
				weight = 400
			}
			ui.Text(c, fmt.Sprintf("%g", weight)).TextColor(theme.Of(c).Muted)
			if ui.Stepper(c, &weight, 100, 900, 100).Label(locales.MsgEditorFontWeight()).Changed() {
				a.cfg.EditorFontWeight = int(weight)
				a.applyEditorPrefsAll()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgLineHeight(), locales.MsgExtraSpaceBetweenEditorRows())
			height := a.cfg.EditorLineHeight
			if height == 0 {
				height = 1.5
			}
			ui.Text(c, fmt.Sprintf("%g", height)).TextColor(theme.Of(c).Muted)
			if ui.Stepper(c, &height, 1, 3, 0.1).Label(locales.MsgEditorLineHeight()).Changed() {
				a.cfg.EditorLineHeight = height
				a.applyEditorPrefsAll()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgLigatures(), locales.MsgCombineSupportedCharacterSequences())
			enabled := !a.cfg.EditorNoLigatures
			ui.Switch(c, &enabled).Label(locales.MsgLigatures()).OnClick(func() { a.cfg.EditorNoLigatures = !enabled; a.applyEditorPrefsAll(); a.settingsChanged() })
		},
		func() {
			labeled(c, locales.MsgFontSmoothing(), locales.MsgDrawEditorTextWithAThickerStrokeOn())
			if ui.Switch(c, &a.cfg.EditorThicken).Label(locales.MsgFontSmoothing()).Changed() {
				a.applyEditorPrefsAll()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgFontFeatures(), locales.MsgCommaSeparatedOpenTypeFeatures())
			if a.settings.editorFeaturesDraft == "" && len(a.cfg.EditorFontFeatures) > 0 {
				a.settings.editorFeaturesDraft = strings.Join(a.cfg.EditorFontFeatures, ", ")
			}
			if ui.TextInput(c, &a.settings.editorFeaturesDraft).Label(locales.MsgEditorFontFeatures()).Width(170).Changed() {
				a.cfg.EditorFontFeatures = parseCSV(a.settings.editorFeaturesDraft)
				a.applyEditorPrefsAll()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgLineNumbers(), locales.MsgRelativeNumbersCountFromTheCaretSLine())
			if ui.Segmented(c, &s.lineNumbers, "On", locales.MsgRelative(), locales.MsgOff()).Label(locales.MsgLineNumbers()).Changed() {
				a.cfg.LineNumbers = s.lineNumbers
				a.applyEditorPrefsAll()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgWrapLines(), locales.MsgLongLinesWrapAtTheEditorSWidth())
			if ui.Switch(c, &a.cfg.SoftWrap).Label(locales.MsgWrapLines()).Changed() {
				a.applyEditorPrefsAll()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.PreviewTab(), locales.PreviewTabDetail())
			if ui.Switch(c, &a.cfg.PreviewTab).Label(locales.PreviewTab()).Changed() {
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.OpenSingleClick(), locales.OpenSingleClickDetail())
			if ui.Switch(c, &a.cfg.OpenSingleClick).Label(locales.OpenSingleClick()).Changed() {
				a.settingsChanged()
			}
		},
	)
}

func (a *App) notificationsPane(c *ui.Context) {
	card(c,
		func() {
			labeled(c, locales.MsgNotifyWhenWaiting(), locales.MsgNotifyWhenATerminalOrAgentNeedsYou())
			if ui.Switch(c, &a.cfg.NotifyWaiting).Label(locales.MsgNotifyWaiting()).Changed() {
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgNotifyWhenDone(), locales.MsgNotifyWhenATaskFinishes())
			if ui.Switch(c, &a.cfg.NotifyDone).Label(locales.MsgNotifyDone()).Changed() {
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgNotifyOnFailure(), locales.MsgNotifyWhenSomethingFails())
			if ui.Switch(c, &a.cfg.NotifyFailed).Label(locales.MsgNotifyFailed()).Changed() {
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgPlaySound(), locales.MsgPlayASoundWithNotifications())
			if ui.Switch(c, &a.cfg.NotifySound).Label(locales.MsgPlaySound()).Changed() {
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgDockBadge(), locales.MsgShowABadgeOnTheAppIcon())
			if ui.Switch(c, &a.cfg.DockBadge).Label(locales.MsgDockBadge()).Changed() {
				if !a.cfg.DockBadge {
					a.clearNotificationBadges()
				}
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgDockBounce(), locales.MsgBounceTheAppIconWhenNotifying())
			if ui.Switch(c, &a.cfg.BounceDock).Label(locales.MsgDockBounce()).Changed() {
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgTestNotification(), locales.MsgSendATestNotification())
			if ui.Button(c, locales.MsgTest()).Clicked() {
				n := mygo.NewNotification(mygo.NotificationOptions{Title: "Revtrail", Body: "Test notification", Silent: !a.cfg.NotifySound})
				go func() { _ = n.Show() }()
			}
		},
	)
}

func (a *App) terminalPane(c *ui.Context) {
	s := &a.settings
	a.initFontValues()
	statusCard(c, glyph.ShellPrompt, theme.TileGraphite, shellName(),
		"Terminals run your login shell in the open folder, with Ghostty's emulator.", nil)
	a.cfg.ExternalTerminal = externalTerminalName(a.cfg.ExternalTerminal)
	heading(c, locales.MsgExternalTerminal())
	rows := []func(){func() {
		labeled(c, locales.MsgTerminalApp(), locales.MsgOpenTheCurrentFolderWith()+commandLabel("Open in External Terminal")+".")
		a.externalTerminalPicker(c)
	}}
	if a.cfg.ExternalTerminal == "Custom App" {
		rows = append(rows, func() {
			labeled(c, locales.MsgAppPath(), locales.MsgPathToATerminalApplicationThatCanOpen())
			ui.TextInput(c, &a.cfg.ExternalTerminalPath).Label(locales.MsgExternalTerminalAppPath()).Placeholder("/Applications/Terminal.app").Width(200).OnChange(func() {
				delete(a.settings.terminalIcons, "Custom App")
				a.settingsChanged()
				if strings.HasSuffix(strings.ToLower(a.cfg.ExternalTerminalPath), ".app") {
					a.host.LoadTerminalIcon(a.cfg.ExternalTerminalPath)
				}
			}).OnSubmit(func() {
				a.host.LoadTerminalIcon(a.cfg.ExternalTerminalPath)
			})
			if ui.Button(c, locales.MsgChoose()).Clicked() {
				a.host.PickTerminalApp()
			}
		})
	}
	card(c, rows...)
	heading(c, "Codex CLI")
	card(c, func() {
		hint := locales.CodexHookHint()
		if s.codexHookMessage != "" {
			hint = s.codexHookMessage
		}
		labeled(c, locales.CodexSelection(), hint)
		for _, action := range []struct {
			label   string
			install bool
		}{{locales.Install(), true}, {locales.MsgUninstall(), false}} {
			if ui.Button(c.Key(action.label), action.label).Clicked() {
				if err := terminalide.ConfigureCodexHook(a.cfg.TermEnv, action.install); err != nil {
					s.codexHookMessage = err.Error()
				} else if action.install {
					s.codexHookMessage = locales.CodexHookReview()
				} else {
					s.codexHookMessage = locales.CodexHookRemoved()
				}
			}
		}
	})
	heading(c, locales.MsgTypography())
	a.fontPreview(c, true)
	card(c,
		func() { a.fontPicker(c, fontTerminal) },
		func() {
			labeled(c, locales.MsgFontSize(), locales.MsgTheTerminalFontSize())
			ui.Text(c, fmt.Sprintf("%g pt", s.termFontSize)).TextColor(theme.Of(c).Muted)
			if ui.Stepper(c, &s.termFontSize, 9, 28, 1).Label(locales.MsgTerminalFontSize()).Changed() {
				a.cfg.TermFontSize = s.termFontSize
				a.applyTerminalPrefs()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgFallbackFonts(), locales.MsgCommaSeparatedFamiliesUsedForMissingCharacters())
			if ui.TextInput(c, &a.cfg.TermFontFallback).Label(locales.MsgFallbackFonts()).Placeholder(locales.MsgSystemFallback()).Width(170).Changed() {
				a.applyTerminalPrefs()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgFontWeight(), locales.MsgTheWeightOfRegularTerminalText())
			weight := &s.termWeight
			ui.Text(c, fmt.Sprintf("%g", *weight)).TextColor(theme.Of(c).Muted)
			if ui.Stepper(c, weight, 100, 900, 100).Label(locales.MsgTerminalFontWeight()).Changed() {
				a.cfg.TermFontWeight = int(*weight)
				a.applyTerminalPrefs()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgFontSmoothing(), locales.MsgDrawTerminalTextWithAThickerStrokeOn())
			if ui.Switch(c, &a.cfg.TermThicken).Label(locales.MsgFontSmoothing()).Changed() {
				a.applyTerminalPrefs()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgLigatures(), locales.MsgCombineSupportedCharacterSequences())
			enabled := !a.cfg.TermNoLigatures
			ui.Switch(c, &enabled).Label(locales.MsgLigatures()).OnClick(func() { a.cfg.TermNoLigatures = !enabled; a.applyTerminalPrefs(); a.settingsChanged() })
		},
		func() {
			labeled(c, locales.MsgFontFeatures(), locales.MsgCommaSeparatedOpenTypeFeatures())
			if a.settings.termFeaturesDraft == "" && len(a.cfg.TermFontFeatures) > 0 {
				a.settings.termFeaturesDraft = strings.Join(a.cfg.TermFontFeatures, ", ")
			}
			if ui.TextInput(c, &a.settings.termFeaturesDraft).Label(locales.MsgTerminalFontFeatures()).Width(170).Changed() {
				a.cfg.TermFontFeatures = parseCSV(a.settings.termFeaturesDraft)
				a.applyTerminalPrefs()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgLineHeight(), locales.MsgExtraSpaceBetweenTerminalRows())
			height := &s.termHeight
			ui.Text(c, fmt.Sprintf("%g %%", *height)).TextColor(theme.Of(c).Muted)
			if ui.Stepper(c, height, -20, 100, 5).Label(locales.MsgTerminalLineHeight()).Changed() {
				a.cfg.TermLineHeight = *height
				a.applyTerminalPrefs()
				a.settingsChanged()
			}
		},
	)
	heading(c, locales.MsgBehavior())
	card(c,
		func() {
			labeled(c, locales.MsgCopyOnSelect(), locales.MsgSelectingTextCopiesItToTheClipboardAs())
			if ui.Switch(c, &a.cfg.TermCopyOnSelect).Label(locales.MsgCopyOnSelect()).Changed() {
				a.applyTerminalPrefs()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgCursor(), locales.MsgTheShapeOfTheTerminalCursor())
			cursor := 0
			switch a.cfg.TermCursor {
			case "bar":
				cursor = 1
			case "underline":
				cursor = 2
			}
			if ui.Segmented(c, &cursor, locales.MsgBlock(), locales.MsgBar(), locales.MsgUnderline()).Label(locales.MsgCursor()).Changed() {
				a.cfg.TermCursor = []string{"block", "bar", "underline"}[cursor]
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgCursorBlink(), locales.MsgLetTheCursorBlink())
			enabled := !a.cfg.TermCursorNoBlink
			if ui.Switch(c, &enabled).Label(locales.MsgCursorBlink()).Changed() {
				a.cfg.TermCursorNoBlink = !enabled
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgOptionAsAlt(), locales.MsgMakeOptionTheAltMetaKeyOnMacOS())
			if ui.Switch(c, &a.cfg.TermOptionAsAlt).Label(locales.MsgOptionAsAlt()).Changed() {
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgRightClick(), locales.MsgWhatASecondaryClickDoes())
			rc := 0
			switch a.cfg.TermRightClick {
			case "paste":
				rc = 1
			case "copyOrPaste":
				rc = 2
			}
			if ui.Segmented(c, &rc, locales.MsgMenu(), locales.MsgPaste(), locales.MsgCopyPaste()).Label(locales.MsgRightClick()).Changed() {
				a.cfg.TermRightClick = []string{"menu", "paste", "copyOrPaste"}[rc]
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgClipboardRead(), locales.MsgWhetherProgramsMayReadTheClipboard())
			cb := 0
			switch a.cfg.TermClipboard {
			case "allow":
				cb = 1
			case "deny":
				cb = 2
			}
			if ui.Segmented(c, &cb, locales.MsgAsk(), locales.MsgAllow(), locales.MsgDeny()).Label(locales.MsgClipboard()).Changed() {
				a.cfg.TermClipboard = []string{"ask", "allow", "deny"}[cb]
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgDimUnfocused(), locales.MsgFadeTerminalsThatDoNotHaveTheFocus())
			if ui.Switch(c, &a.cfg.TermDimUnfocused).Label(locales.MsgDimUnfocused()).Changed() {
				a.settingsChanged()
			}
		},
	)
	heading(c, locales.MsgScrolling())
	card(c,
		func() {
			labeled(c, locales.MsgWheelScroll(), locales.MsgRowsAMouseWheelNotchScrolls())
			v := a.cfg.TermScrollDiscrete
			if v == 0 {
				v = 3
			}
			ui.Text(c, fmt.Sprintf("%g", v)).TextColor(theme.Of(c).Muted)
			if ui.Stepper(c, &v, 1, 10, 1).Label(locales.MsgWheelScroll()).Changed() {
				a.cfg.TermScrollDiscrete = v
				a.applyTerminalPrefs()
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgTrackpadScroll(), locales.MsgMultiplierForTrackpadScrolling())
			v := a.cfg.TermScrollPrecision
			if v == 0 {
				v = 1
			}
			ui.Text(c, fmt.Sprintf("%g", v)).TextColor(theme.Of(c).Muted)
			if ui.Stepper(c, &v, 0.25, 3, 0.25).Label(locales.MsgTrackpadScroll()).Changed() {
				a.cfg.TermScrollPrecision = v
				a.applyTerminalPrefs()
				a.settingsChanged()
			}
		},
	)
	heading(c, locales.MsgShell())
	card(c,
		func() {
			labeled(c, locales.MsgShell(), locales.MsgTheShellTerminalsRun())
			if ui.TextInput(c, &a.cfg.TermShell).Label(locales.MsgTerminalShell()).Placeholder(locales.MsgLoginShell()).Width(200).Changed() {
				a.term.profiles = nil
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgScrollback(), locales.MsgMegabytesOfOutputKeptAboveTheScreen())
			v := float64(a.cfg.TermScrollback)
			if v == 0 {
				v = 4
			}
			ui.Text(c, fmt.Sprintf("%d MB", int(v))).TextColor(theme.Of(c).Muted)
			if ui.Stepper(c, &v, 0, 64, 1).Label(locales.MsgScrollback()).Changed() {
				a.cfg.TermScrollback = int(v)
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgEnvironment(), locales.MsgExtraEnvironmentVariablesKEYValue())
			for i, kv := range a.cfg.TermEnv {
				idx := i
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, kv).FontSize(widget.FontSize(c, 12)).Grow(1).SingleLine().Ellipsis("…").MinWidth(0)
					if ui.Button(c, locales.Remove()).Label(locales.MsgRemove() + kv).Clicked() {
						a.cfg.TermEnv = slices.Delete(slices.Clone(a.cfg.TermEnv), idx, idx+1)
						a.settingsChanged()
					}
				})
			}
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &a.settings.envDraft).Label(locales.MsgEnvironmentVariable()).Placeholder("KEY=value").Width(200)
				if ui.Button(c, locales.MsgAdd()).Clicked() {
					if kv := strings.TrimSpace(a.settings.envDraft); strings.Contains(kv, "=") {
						a.cfg.TermEnv = append(slices.Clone(a.cfg.TermEnv), kv)
						a.settings.envDraft = ""
						a.settingsChanged()
					}
				}
			})
		},
	)
}

func (a *App) externalTerminalPicker(c *ui.Context) {
	t := c.Theme()
	sel := ui.SelectBase(c, &a.cfg.ExternalTerminal)
	label := func(name string) {
		if icon := a.settings.terminalIcons[name]; icon != nil {
			ui.Image(c, icon).Size(18, 18).Shrink(0)
		} else {
			glyph.Draw(c, glyph.Prompt, 18, theme.Of(c).Muted).Shrink(0)
		}
		display := name
		if name == "Custom App" && a.cfg.ExternalTerminalPath != "" {
			display = strings.TrimSuffix(filepath.Base(a.cfg.ExternalTerminalPath), ".app")
		}
		ui.Text(c, display).SingleLine()
	}
	sel.Trigger.Label(locales.MsgExternalTerminalApp()).Gap(8).Padding(6, 10).Radius(8).Background(t.Surface).Border(1, t.Border).AlignItems(ui.Center).Children(func() {
		label(a.cfg.ExternalTerminal)
		glyph.Draw(c, glyph.Chevron, 10, theme.Of(c).Muted)
	})
	sel.Trigger.OnChange(a.settingsChanged)
	sel.Popup(func(panel ui.Element) {
		panel.Padding(4).Radius(10).Background(t.Background).Border(1, t.Border).Shadow(0, 8, 24, 0, theme.Shade(0.15))
		for _, name := range externalTerminalNames {
			item := sel.Item(name).Gap(8).Padding(6, 10).Radius(6).AlignItems(ui.Center)
			if item.Highlighted() {
				item.Background(t.Accent).TextColor(t.AccentText)
			}
			item.Children(func() { label(name) })
		}
	})
}
