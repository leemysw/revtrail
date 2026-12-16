// INPUT: config 设置项、终端图标与系统更新 / 登录启动开关。
// OUTPUT: 设置窗口的通用、外观、编辑器、通知与终端面板；绑定设置项的行 switchRow / stepperRow / choiceRow / textRow。
// POS: 从 settings.go 按面板拆出的核心用户偏好页。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/config"
	"revtrail/internal/glyph"
	"revtrail/internal/terminalide"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// ----- Rows bound to settings -----

// switchRow is a row of a label, its description and a switch turning *p
// on and off, then running changed.
func (a *App) switchRow(label, detail, name string, p *bool, changed func()) func() {
	return func() {
		labeled(label, detail)
		ui.Switch(bind(a, p, changed), "").Label(name)
	}
}

// invertedSwitchRow is switchRow of a setting that turns something off.
func (a *App) invertedSwitchRow(label, detail string, p *bool, changed func()) func() {
	return func() {
		labeled(label, detail)
		ui.Switch(bindFunc(a, func() bool { return !*p }, func(on bool) {
			*p = !on
			changed()
		}), "").Label(label)
	}
}

// stepperRow is a row with a stepper of a number, shown in format, that
// get reads and set writes.
func (a *App) stepperRow(label, detail, name, format string, lo, hi, step float64, get func() float64, set func(float64)) func() {
	return func() {
		labeled(label, detail)
		ui.Text(a.text(func() string { return fmt.Sprintf(format, get()) })).Style(style.TextColor(theme.Of().Muted))
		ui.Stepper(bindFunc(a, get, set), lo, hi, step).Label(name)
	}
}

// choiceRow is a row with segments of labels, of which values says what
// each sets: get reads the value chosen, set writes it.
func (a *App) choiceRow(label, detail, name string, values []string, get func() string, set func(string), labels ...string) func() {
	return func() {
		labeled(label, detail)
		ui.Segmented(bindFunc(a, func() int { return max(slices.Index(values, get()), 0) }, func(i int) { set(values[i]) }), labels...).Label(name)
	}
}

// textRow is a row with a field of *p, running changed as it is typed in.
func (a *App) textRow(label, detail, name, placeholder string, width float32, p *string, changed func()) func() {
	return func() {
		labeled(label, detail)
		ui.TextInput(bind(a, p, changed)).Placeholder(placeholder).Label(name).Style(style.Width(width))
	}
}

// ----- Panes -----

func (a *App) appearancePane() {
	card(a.choiceRow(locales.Appearance(), locales.MsgFollowsTheSystemOrStaysLightOrDark(), locales.Appearance(),
		[]string{"", "light", "dark"}, func() string { return a.cfg.Appearance }, a.chooseAppearance,
		locales.System(), locales.Light(), locales.Dark()))
	heading(locales.ColorTheme())
	a.colorThemePicker()
	footnote(locales.ColorThemeDetail())
	heading(locales.InterfaceFont())
	card(a.switchRow(locales.UseCustomFont(), "", locales.UseCustomFont(), &a.cfg.CustomUIFont, a.settingsChanged))
	a.when(func() bool { return a.cfg.CustomUIFont }, func() {
		card(func() { a.fontPicker(fontInterface) },
			a.stepperRow(locales.MsgFontSize(), "", locales.MsgFontSize(), "%g pt", 10, 20, 1,
				a.cfg.InterfaceFontSize, func(v float64) { a.cfg.UIFontSize = v; a.settingsChanged() }))
	})
}

func themePresetDesc(id string) string {
	switch id {
	case theme.PresetYouMind:
		return locales.ThemeDescYouMind()
	case theme.PresetAtelier:
		return locales.ThemeDescAtelier()
	case theme.PresetJuniper:
		return locales.ThemeDescJuniper()
	default:
		return locales.ThemeDescIntelliJ()
	}
}

func (a *App) colorThemePicker() {
	pal := theme.Of()
	presets := theme.Presets()
	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		for rowStart := 0; rowStart < len(presets); rowStart += 2 {
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Stretch)).Children(func() {
				for i := rowStart; i < min(rowStart+2, len(presets)); i++ {
					p := presets[i]
					selected := a.colorThemeKey() == p.ID
					bg := pal.Card
					border := pal.Separator
					var borderW float32 = 1
					if selected {
						bg = pal.SelectedRow
						border = pal.TabIndicator
						borderW = 1.5
					}
					btn := ui.ButtonBase().Key("theme-"+p.ID).Label(p.Name).Style(
						style.Grow(1), style.Basis(0), style.MinWidth(0),
						style.Padding(10, 12), style.Gap(10), style.Radius(10),
						style.Align(style.Center), style.Justify(style.Start),
						style.Background(bg), style.BorderWidth(borderW), style.BorderColor(border),
						style.Hover(style.Background(pal.SelectedRow)), style.Cursor(style.CursorPointer),
					)
					btn.OnClick(func() { a.chooseColorTheme(p.ID) })
					btn.Children(func() {
						// Split dark/light miniature palette preview.
						ui.Row().Style(
							style.Width(52), style.Height(34), style.NoShrink(true),
							style.Radius(6), style.Overflow(style.Clip), style.Align(style.Stretch),
							style.BorderWidth(1), style.BorderColor(pal.Separator),
						).Children(func() {
							themeSwatchHalf(p.Dark)
							themeSwatchHalf(p.Light)
						})
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
							ui.Text(p.Name).Style(
								style.FontSize(widget.FontSize(13)), style.FontWeight(style.Semibold),
								style.TextColor(pal.Text), style.SingleLine(true),
							)
							ui.Text(themePresetDesc(p.ID)).Style(
								style.FontSize(widget.FontSize(11)), style.LineHeight(1.35),
								style.TextColor(pal.Muted), style.MaxLines(2),
							)
						})
					})
				}
			})
		}
	})
}

func themeSwatchHalf(p theme.Palette) {
	ui.Row().Style(style.Grow(1), style.Basis(0), style.Height(style.Fill), style.Align(style.Stretch), style.Background(p.Editor)).Children(func() {
		ui.Box().Style(style.Width(6), style.Height(style.Fill), style.NoShrink(true), style.Background(p.Sidebar))
		ui.Column().Style(style.Grow(1), style.Padding(5, 4), style.Gap(3), style.Justify(style.Center)).Children(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(3), style.Radius(1.5), style.Background(p.Text))
			ui.Box().Style(style.Width(11), style.Height(2.5), style.Radius(1.25), style.Background(p.ReaderLink))
			ui.Box().Style(style.Width(13), style.Height(2.5), style.Radius(1.25), style.Background(p.TabIndicator))
		})
	})
}

func (a *App) generalPane() {
	st := &a.settings
	card(
		a.choiceRow(locales.Language(), locales.LanguageDescription(), locales.Language(),
			[]string{"", "en", "zh-Hans"}, func() string { return a.cfg.Language }, func(lang string) {
				a.cfg.Language = lang
				mygo.App.SetLocale(lang)
				a.settingsChanged()
			}, locales.System(), "English", "简体中文"),
		a.switchRow(locales.MsgReopenTheLastFolderAtLaunch(), locales.MsgOtherwiseTheWelcomeWindowShowsWithTheFolders(), locales.MsgReopenTheLastFolderAtLaunch(), &a.cfg.ReopenLast, a.settingsChanged),
		a.switchRow(locales.MsgAskBeforeClosingUnsavedFiles(), locales.MsgRevtrailAsksBeforeClosingATabOrWindow(), locales.MsgAskBeforeClosing(), &a.cfg.ConfirmClose, a.settingsChanged),
		a.textRow(locales.MsgHiddenNames(), locales.MsgHideMatchingFilesAndFoldersInTheProject(), locales.MsgHiddenNames(), config.DefaultHiddenNames, 200, &a.cfg.HiddenNames, func() {
			a.filter.forQuery = ""
			a.settingsChanged()
		}),
		a.choiceRow(locales.MsgDiffLayout(), locales.MsgShowDiffsInlineOrSideBySide(), locales.MsgDiffLayout(),
			[]string{"auto", "unified", "split"}, func() string {
				switch {
				case a.cfg.DiffLayout == "unified" || (a.cfg.DiffLayout == "" && a.cfg.DiffUnified):
					return "unified"
				case a.cfg.DiffLayout == "split":
					return "split"
				}
				return "auto"
			}, func(layout string) {
				a.cfg.DiffLayout = layout
				a.cfg.DiffUnified = layout == "unified"
				a.applyEditorPrefsAll()
				a.settingsChanged()
			}, locales.MsgAuto(), locales.MsgUnified(), locales.MsgSplit()),
	)
	heading(locales.Autosave())
	card(
		a.switchRow(locales.SaveOnDeactivate(), "", locales.SaveOnDeactivate(), &a.cfg.SaveOnDeactivate, a.settingsChanged),
		func() {
			labeled(locales.SaveOnIdle(), "")
			ui.Switch(bind(a, &a.cfg.SaveOnIdle, a.settingsChanged), "").Label(locales.SaveOnIdle())
			ui.Text(a.text(func() string { return fmt.Sprintf("%g s", a.cfg.IdleSaveSeconds) })).Style(style.TextColor(theme.Of().Muted))
			ui.Stepper(bind(a, &a.cfg.IdleSaveSeconds, a.settingsChanged), 1, 300, 1).Disabled(a.flag(func() bool { return !a.cfg.SaveOnIdle })).Label(locales.IdleDelay())
		},
	)
	heading(locales.MsgShellCommand())
	card(func() {
		labeled(locales.MsgRevtrailCommand(), a.text(func() string {
			if st.shellCommandMessage != "" {
				return st.shellCommandMessage
			}
			return "Install revtrail in ~/.local/bin to open files and folders from a terminal. Add ~/.local/bin to your PATH if needed."
		}))
		ui.Button(locales.Install()).Key("install-revtrail").Label(locales.MsgInstallRevtrailCommand()).OnClick(a.do(func() {
			a.installRevtrail()
			st.shellCommandMessage = a.notice
		}))
		ui.Button(locales.MsgUninstall()).Key("uninstall-revtrail").Label(locales.MsgUninstallRevtrailCommand()).OnClick(a.do(func() {
			a.uninstallRevtrail()
			st.shellCommandMessage = a.notice
		}))
	})
	heading(locales.MsgRecentFolders())
	card(func() {
		labeled(a.text(func() string { return locales.MsgDRecentFolderS(len(a.cfg.Recent)) }), locales.MsgShownOnTheWelcomeWindow())
		ui.Button(locales.MsgClearRecents()).Disabled(a.flag(func() bool { return len(a.cfg.Recent) == 0 })).OnClick(a.do(func() {
			a.cfg.ClearRecent()
			a.settingsChanged()
		}))
	})
	if !st.sysFlagsLoaded {
		st.sysFlagsLoaded = true
		st.openAtLogin = mygo.App.OpenAtLogin()
		st.autoChecks = updater.AutomaticChecks()
	}
	heading(locales.MsgStartup())
	card(a.switchRow(locales.MsgOpenAtLogin(), locales.MsgStartRevtrailWhenYouLogIn(), locales.MsgOpenAtLogin(), &st.openAtLogin, func() {
		_ = mygo.App.SetOpenAtLogin(st.openAtLogin)
		a.settingsChanged()
	}))
	heading(locales.MsgUpdates())
	card(a.switchRow(locales.MsgAutomaticChecks(), locales.MsgCheckForNewVersionsInTheBackground(), locales.MsgAutomaticChecks(), &st.autoChecks, func() {
		updater.SetAutomaticChecks(st.autoChecks)
		a.settingsChanged()
	}))
}

// csvRow is a row with a field of a comma-separated list: get reads the
// list, set writes it.
func (a *App) csvRow(label, detail, name, placeholder string, get func() []string, set func([]string)) func() {
	return func() {
		labeled(label, detail)
		draft := ui.NewSignal(strings.Join(get(), ", "))
		ui.TextInput(draft).Placeholder(placeholder).Label(name).Style(style.Width(170)).OnChange(a.do(func() {
			set(parseCSV(draft.Peek()))
		}))
	}
}

func (a *App) editorPane() {
	editorChanged := func() {
		a.applyEditorPrefsAll()
		a.settingsChanged()
	}
	heading(locales.MsgTypography())
	a.fontPreview(false)
	card(
		func() { a.fontPicker(fontEditor) },
		a.stepperRow(locales.MsgFontSize(), locales.MsgTheEditorSFontSize(), locales.MsgFontSize(), "%g pt", 9, 28, 1,
			a.cfg.EditorFontSize, func(v float64) { a.cfg.FontSize = v; editorChanged() }),
		a.stepperRow(locales.MsgFontWeight(), locales.MsgTheWeightOfRegularEditorText(), locales.MsgEditorFontWeight(), "%g", 100, 900, 100,
			func() float64 {
				if a.cfg.EditorFontWeight == 0 {
					return 400
				}
				return float64(a.cfg.EditorFontWeight)
			}, func(v float64) { a.cfg.EditorFontWeight = int(v); editorChanged() }),
		a.stepperRow(locales.MsgLineHeight(), locales.MsgExtraSpaceBetweenEditorRows(), locales.MsgEditorLineHeight(), "%g", 1, 3, 0.1,
			func() float64 {
				if a.cfg.EditorLineHeight == 0 {
					return 1.5
				}
				return a.cfg.EditorLineHeight
			}, func(v float64) { a.cfg.EditorLineHeight = v; editorChanged() }),
		a.invertedSwitchRow(locales.MsgLigatures(), locales.MsgCombineSupportedCharacterSequences(), &a.cfg.EditorNoLigatures, editorChanged),
		a.csvRow(locales.MsgFontFeatures(), locales.MsgCommaSeparatedOpenTypeFeatures(), locales.MsgEditorFontFeatures(), "",
			func() []string { return a.cfg.EditorFontFeatures }, func(v []string) { a.cfg.EditorFontFeatures = v; editorChanged() }),
		func() {
			labeled(locales.MsgLineNumbers(), locales.MsgRelativeNumbersCountFromTheCaretSLine())
			ui.Segmented(bindFunc(a, func() int { return a.cfg.LineNumbers }, func(v int) { a.cfg.LineNumbers = v; editorChanged() }),
				"On", locales.MsgRelative(), locales.MsgOff()).Label(locales.MsgLineNumbers())
		},
		a.switchRow(locales.MsgWrapLines(), locales.MsgLongLinesWrapAtTheRightMargin(), locales.MsgWrapLines(), &a.cfg.SoftWrap, editorChanged),
		a.stepperRow(locales.MsgRightMargin(), locales.MsgRightMarginDetail(), locales.MsgRightMargin(), "%g", 20, 500, 1,
			func() float64 { return float64(a.cfg.EditorRightMargin()) }, func(v float64) { a.cfg.RightMargin = int(v); editorChanged() }),
		a.invertedSwitchRow(locales.MsgShowRightMargin(), locales.MsgShowRightMarginDetail(), &a.cfg.NoRightMargin, editorChanged),
		a.switchRow(locales.PreviewTab(), locales.PreviewTabDetail(), locales.PreviewTab(), &a.cfg.PreviewTab, a.settingsChanged),
		a.switchRow(locales.OpenSingleClick(), locales.OpenSingleClickDetail(), locales.OpenSingleClick(), &a.cfg.OpenSingleClick, a.settingsChanged),
	)
	heading(locales.ReaderSettingsHeading())
	card(
		a.stepperRow(locales.ReaderFontSizeLabel(), locales.ReaderFontSizeDetail(), locales.ReaderFontSizeLabel(), "%g pt", 13, 22, 0.5,
			a.cfg.MarkdownFontSize, func(v float64) {
				a.cfg.ReaderFontSize = v
				a.settingsChanged()
			}),
		a.switchRow(locales.ReaderWideLabel(), locales.ReaderWideDetail(), locales.ReaderWideLabel(), &a.cfg.ReaderWide, a.settingsChanged),
	)
}

func (a *App) notificationsPane() {
	card(
		a.switchRow(locales.MsgNotifyWhenWaiting(), locales.MsgNotifyWhenATerminalOrAgentNeedsYou(), locales.MsgNotifyWaiting(), &a.cfg.NotifyWaiting, a.settingsChanged),
		a.switchRow(locales.MsgNotifyWhenDone(), locales.MsgNotifyWhenATaskFinishes(), locales.MsgNotifyDone(), &a.cfg.NotifyDone, a.settingsChanged),
		a.switchRow(locales.MsgNotifyOnFailure(), locales.MsgNotifyWhenSomethingFails(), locales.MsgNotifyFailed(), &a.cfg.NotifyFailed, a.settingsChanged),
		a.switchRow(locales.MsgPlaySound(), locales.MsgPlayASoundWithNotifications(), locales.MsgPlaySound(), &a.cfg.NotifySound, a.settingsChanged),
		a.switchRow(locales.MsgDockBadge(), locales.MsgShowABadgeOnTheAppIcon(), locales.MsgDockBadge(), &a.cfg.DockBadge, func() {
			if !a.cfg.DockBadge {
				a.clearNotificationBadges()
			}
			a.settingsChanged()
		}),
		a.switchRow(locales.MsgDockBounce(), locales.MsgBounceTheAppIconWhenNotifying(), locales.MsgDockBounce(), &a.cfg.BounceDock, a.settingsChanged),
		func() {
			labeled(locales.MsgTestNotification(), locales.MsgSendATestNotification())
			ui.Button(locales.MsgTest()).OnClick(a.do(func() {
				n := mygo.NewNotification(mygo.NotificationOptions{Title: "Revtrail", Body: "Test notification", Silent: !a.cfg.NotifySound})
				go func() { _ = n.Show() }()
			}))
		},
	)
}

func (a *App) terminalPane() {
	st := &a.settings
	termChanged := func() {
		a.applyTerminalPrefs()
		a.settingsChanged()
	}
	statusCard(glyph.ShellPrompt, theme.TileGraphite, shellName(),
		"Terminals run your login shell in the open folder, with Ghostty's emulator.", nil)
	a.cfg.ExternalTerminal = externalTerminalName(a.cfg.ExternalTerminal)
	heading(locales.MsgExternalTerminal())
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		on(a, func() bool { return a.cfg.ExternalTerminal == "Custom App" }, func(custom bool) {
			rows := []func(){func() {
				labeled(locales.MsgTerminalApp(), locales.MsgOpenTheCurrentFolderWith()+commandLabel("Open in External Terminal")+".")
				a.externalTerminalPicker()
			}}
			if custom {
				rows = append(rows, func() {
					labeled(locales.MsgAppPath(), locales.MsgPathToATerminalApplicationThatCanOpen())
					ui.TextInput(bind(a, &a.cfg.ExternalTerminalPath, func() {
						delete(a.settings.terminalIcons, "Custom App")
						a.settingsChanged()
						if strings.HasSuffix(strings.ToLower(a.cfg.ExternalTerminalPath), ".app") {
							a.host.LoadTerminalIcon(a.cfg.ExternalTerminalPath)
						}
					})).Placeholder("/Applications/Terminal.app").
						OnSubmit(func() {
							a.host.LoadTerminalIcon(a.cfg.ExternalTerminalPath)
						}).Label(locales.MsgExternalTerminalAppPath()).Style(style.Width(200))
					ui.Button(locales.MsgChoose()).OnClick(a.do(func() {
						a.host.PickTerminalApp()
					}))
				})
			}
			card(rows...)
		})
	})
	heading("Codex CLI")
	card(func() {
		labeled(locales.CodexSelection(), a.text(func() string {
			if st.codexHookMessage != "" {
				return st.codexHookMessage
			}
			return locales.CodexHookHint()
		}))
		for _, action := range []struct {
			label   string
			install bool
		}{{locales.Install(), true}, {locales.MsgUninstall(), false}} {
			ui.Button(action.label).Key(action.label).OnClick(a.do(func() {
				if err := terminalide.ConfigureCodexHook(a.cfg.TermEnv, action.install); err != nil {
					st.codexHookMessage = err.Error()
				} else if action.install {
					st.codexHookMessage = locales.CodexHookReview()
				} else {
					st.codexHookMessage = locales.CodexHookRemoved()
				}
			}))
		}
	})
	if runtime.GOOS != "windows" {
		heading("Antigravity CLI")
		card(func() {
			labeled(locales.CodexSelection(), a.text(func() string {
				if st.agyHookMessage != "" {
					return st.agyHookMessage
				}
				return locales.AgyHookHint()
			}))
			for _, action := range []struct {
				label   string
				install bool
			}{{locales.Install(), true}, {locales.MsgUninstall(), false}} {
				ui.Button(action.label).Key("agy " + action.label).OnClick(a.do(func() {
					if err := terminalide.ConfigureAgyHook(action.install); err != nil {
						st.agyHookMessage = err.Error()
					} else if action.install {
						st.agyHookMessage = locales.AgyHookInstalled()
					} else {
						st.agyHookMessage = locales.AgyHookRemoved()
					}
				}))
			}
		})
	}
	heading(locales.MsgTypography())
	a.fontPreview(true)
	card(
		func() { a.fontPicker(fontTerminal) },
		a.stepperRow(locales.MsgFontSize(), locales.MsgTheTerminalFontSize(), locales.MsgTerminalFontSize(), "%g pt", 9, 28, 1,
			a.cfg.TerminalFontSize, func(v float64) { a.cfg.TermFontSize = v; termChanged() }),
		a.textRow(locales.MsgFallbackFonts(), locales.MsgCommaSeparatedFamiliesUsedForMissingCharacters(), locales.MsgFallbackFonts(), locales.MsgSystemFallback(), 170, &a.cfg.TermFontFallback, termChanged),
		a.stepperRow(locales.MsgFontWeight(), locales.MsgTheWeightOfRegularTerminalText(), locales.MsgTerminalFontWeight(), "%g", 100, 900, 100,
			func() float64 {
				if w := a.cfg.TermFontWeight; w >= 100 && w <= 900 {
					return float64(w)
				}
				return 400
			}, func(v float64) { a.cfg.TermFontWeight = int(v); termChanged() }),
		a.switchRow(locales.MsgFontSmoothing(), locales.MsgDrawTerminalTextWithAThickerStrokeOn(), locales.MsgFontSmoothing(), &a.cfg.TermThicken, termChanged),
		a.invertedSwitchRow(locales.MsgLigatures(), locales.MsgCombineSupportedCharacterSequences(), &a.cfg.TermNoLigatures, termChanged),
		a.csvRow(locales.MsgFontFeatures(), locales.MsgCommaSeparatedOpenTypeFeatures(), locales.MsgTerminalFontFeatures(), "",
			func() []string { return a.cfg.TermFontFeatures }, func(v []string) { a.cfg.TermFontFeatures = v; termChanged() }),
		a.stepperRow(locales.MsgLineHeight(), locales.MsgExtraSpaceBetweenTerminalRows(), locales.MsgTerminalLineHeight(), "%g %%", -20, 100, 5,
			func() float64 { return a.cfg.TermLineHeight }, func(v float64) { a.cfg.TermLineHeight = v; termChanged() }),
	)
	heading(locales.MsgBehavior())
	card(
		a.switchRow(locales.MsgCopyOnSelect(), locales.MsgSelectingTextCopiesItToTheClipboardAs(), locales.MsgCopyOnSelect(), &a.cfg.TermCopyOnSelect, termChanged),
		a.choiceRow(locales.MsgCursor(), locales.MsgTheShapeOfTheTerminalCursor(), locales.MsgCursor(),
			[]string{"block", "bar", "underline"}, func() string { return a.cfg.TermCursor }, func(v string) { a.cfg.TermCursor = v; a.settingsChanged() },
			locales.MsgBlock(), locales.MsgBar(), locales.MsgUnderline()),
		a.invertedSwitchRow(locales.MsgCursorBlink(), locales.MsgLetTheCursorBlink(), &a.cfg.TermCursorNoBlink, a.settingsChanged),
		a.switchRow(locales.MsgOptionAsAlt(), locales.MsgMakeOptionTheAltMetaKeyOnMacOS(), locales.MsgOptionAsAlt(), &a.cfg.TermOptionAsAlt, a.settingsChanged),
		a.choiceRow(locales.MsgRightClick(), locales.MsgWhatASecondaryClickDoes(), locales.MsgRightClick(),
			[]string{"menu", "paste", "copyOrPaste"}, func() string { return a.cfg.TermRightClick }, func(v string) { a.cfg.TermRightClick = v; a.settingsChanged() },
			locales.MsgMenu(), locales.MsgPaste(), locales.MsgCopyPaste()),
		a.choiceRow(locales.MsgClipboardRead(), locales.MsgWhetherProgramsMayReadTheClipboard(), locales.MsgClipboard(),
			[]string{"ask", "allow", "deny"}, func() string { return a.cfg.TermClipboard }, func(v string) { a.cfg.TermClipboard = v; a.settingsChanged() },
			locales.MsgAsk(), locales.MsgAllow(), locales.MsgDeny()),
		a.switchRow(locales.MsgDimUnfocused(), locales.MsgFadeTerminalsThatDoNotHaveTheFocus(), locales.MsgDimUnfocused(), &a.cfg.TermDimUnfocused, a.settingsChanged),
		a.invertedSwitchRow(locales.TermActivateVenv(), locales.TermActivateVenvHint(), &a.cfg.TermNoVenv, a.settingsChanged),
	)
	heading(locales.MsgScrolling())
	card(
		a.stepperRow(locales.MsgWheelScroll(), locales.MsgRowsAMouseWheelNotchScrolls(), locales.MsgWheelScroll(), "%g", 1, 10, 1,
			func() float64 {
				if a.cfg.TermScrollDiscrete == 0 {
					return 3
				}
				return a.cfg.TermScrollDiscrete
			}, func(v float64) { a.cfg.TermScrollDiscrete = v; termChanged() }),
		a.stepperRow(locales.MsgTrackpadScroll(), locales.MsgMultiplierForTrackpadScrolling(), locales.MsgTrackpadScroll(), "%g", 0.25, 3, 0.25,
			func() float64 {
				if a.cfg.TermScrollPrecision == 0 {
					return 1
				}
				return a.cfg.TermScrollPrecision
			}, func(v float64) { a.cfg.TermScrollPrecision = v; termChanged() }),
	)
	heading(locales.MsgShell())
	card(
		a.textRow(locales.MsgShell(), locales.MsgTheShellTerminalsRun(), locales.MsgTerminalShell(), locales.MsgLoginShell(), 200, &a.cfg.TermShell, func() {
			a.term.profiles = nil
			a.settingsChanged()
		}),
		a.stepperRow(locales.MsgScrollback(), locales.MsgMegabytesOfOutputKeptAboveTheScreen(), locales.MsgScrollback(), "%g MB", 0, 64, 1,
			func() float64 {
				if a.cfg.TermScrollback == 0 {
					return 4
				}
				return float64(a.cfg.TermScrollback)
			}, func(v float64) { a.cfg.TermScrollback = int(v); a.settingsChanged() }),
		func() {
			labeled(locales.MsgEnvironment(), locales.MsgExtraEnvironmentVariablesKEYValue())
			ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				a.live(func() {
					for i, kv := range a.cfg.TermEnv {
						ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
							ui.Text(kv).Style(style.FontSize(widget.FontSize(12)), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
							ui.Button(locales.Remove()).Label(locales.MsgRemove() + kv).OnClick(a.do(func() {
								a.cfg.TermEnv = slices.Delete(slices.Clone(a.cfg.TermEnv), i, i+1)
								a.settingsChanged()
							}))
						})
					}
				})
				draft := ui.NewSignal("")
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.TextInput(draft).Placeholder("KEY=value").Label(locales.MsgEnvironmentVariable()).Style(style.Width(200))
					ui.Button(locales.MsgAdd()).OnClick(a.do(func() {
						if kv := strings.TrimSpace(draft.Peek()); strings.Contains(kv, "=") {
							a.cfg.TermEnv = append(slices.Clone(a.cfg.TermEnv), kv)
							draft.Set("")
							a.settingsChanged()
						}
					}))
				})
			})
		},
	)
}

func (a *App) externalTerminalPicker() {
	sel := ui.SelectBase(bind(a, &a.cfg.ExternalTerminal, a.settingsChanged))
	label := func(name func() string) {
		a.live(func() {
			n := name()
			if icon := a.settings.terminalIcons[n]; icon != nil {
				ui.Image(icon).Style(style.Width(18), style.Height(18), style.NoShrink(true))
			} else {
				glyph.Draw(glyph.Prompt, 18, theme.Of().Muted).Style(style.Shrink(0))
			}
			display := n
			if n == "Custom App" && a.cfg.ExternalTerminalPath != "" {
				display = strings.TrimSuffix(filepath.Base(a.cfg.ExternalTerminalPath), ".app")
			}
			ui.Text(display).Style(style.SingleLine(true))
		})
	}
	sel.Trigger.Label(locales.MsgExternalTerminalApp()).Style(style.Gap(8), style.Padding(6, 10), style.Radius(8), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Align(style.Center)).Children(func() {
		label(func() string { return a.cfg.ExternalTerminal })
		glyph.Draw(glyph.Chevron, 10, theme.Of().Muted)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(style.Padding(4), style.Radius(10), style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Color: theme.Shade(0.15)}))
		for _, name := range externalTerminalNames {
			sel.Item(name).Label(name).Style(style.Gap(8), style.Padding(6, 10), style.Radius(6), style.Align(style.Center),
				style.Focused(style.Background(style.Palette.Accent), style.TextColor(style.Palette.AccentText))).
				Children(func() { label(func() string { return name }) })
		}
	})
}
