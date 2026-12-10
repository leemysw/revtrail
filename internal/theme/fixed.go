// INPUT: 无。
// OUTPUT: 两种外观共用的颜色：OnAccent 系列、Shade / Glow、设置图标底色、当前分支、仓库色、项目徽标色与提交图的泳道色。
// POS: Palette 之外的固定颜色；界面里不写色值，都从这里或 Palette 取。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package theme

import s "github.com/egoist/mygo/style"

// Colors drawn the same in both appearances.
var (
	// OnAccent is text and icons on the accent or on a colored tile;
	// OnAccentMuted is the secondary text beside it.
	OnAccent      = s.RGB(0xff, 0xff, 0xff)
	OnAccentMuted = s.RGBA(0xff, 0xff, 0xff, 0.78)

	// HoverWash is a neutral hover over content of either appearance.
	HoverWash = s.RGBA(128, 128, 128, 0.25)

	// CurrentBranch tints the current branch's icon, as IntelliJ's star.
	CurrentBranch = s.RGB(220, 171, 65)

	// The tiles of Settings' panes, after macOS's system colors.
	TileGray     = s.RGB(0x8e, 0x8e, 0x93)
	TileDarkGray = s.RGB(0x63, 0x63, 0x66)
	TileGraphite = s.RGB(0x2c, 0x2c, 0x2e)
	TileBlue     = s.RGB(0x0a, 0x84, 0xff)
	TileOrange   = s.RGB(0xff, 0x95, 0x00)
	TileTeal     = s.RGB(0x49, 0x76, 0x88)
	TilePurple   = s.RGB(0x83, 0x6a, 0xab)
	TileIndigo   = s.RGB(0x5e, 0x5c, 0xe6)
	TileGit      = s.RGB(0xf0, 0x50, 0x33)
	TileGo       = s.Hex("#00ADD8") // the Go gopher's blue
	TilePython   = s.Hex("#3776AB") // the Python logo's blue

	// RepoColors tell a project's repositories apart, by index.
	RepoColors = [...]s.Color{s.RGB(139, 94, 109), s.RGB(68, 106, 76), s.RGB(98, 84, 155), s.RGB(132, 99, 77), s.RGB(72, 132, 135), s.RGB(141, 124, 77)}

	// ProjectBadges are the tiles of projects' initials, as IntelliJ's.
	ProjectBadges = [...]s.Color{
		s.Hex("#4E9A57"), s.Hex("#3D7FD6"), s.Hex("#C9573C"), s.Hex("#8C5BC7"),
		s.Hex("#D08A2E"), s.Hex("#2E9C9A"), s.Hex("#C24E7E"),
	}

	// GraphLanes are the commit graph's lanes, by column.
	GraphLanes = [...]s.Color{
		s.RGB(0x0a, 0x84, 0xff), s.RGB(0xff, 0x9f, 0x0a), s.RGB(0x30, 0xd1, 0x58), s.RGB(0xbf, 0x5a, 0xf2),
		s.RGB(0xff, 0x37, 0x5f), s.RGB(0x64, 0xd2, 0xff), s.RGB(0xff, 0xd6, 0x0a), s.RGB(0xac, 0x8e, 0x68),
	}
)

// Shade is black at alpha: the scrim behind a modal dialog, and shadows.
func Shade(alpha float32) s.Color { return s.RGBA(0, 0, 0, alpha) }

// Glow is white at alpha: the lit edge of a raised tile.
func Glow(alpha float32) s.Color { return s.RGBA(0xff, 0xff, 0xff, alpha) }
