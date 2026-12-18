package reward

import "github.com/charmbracelet/lipgloss"

var (
	// Authentic Award 4.51 / Modbin Color Palette
	colorAwardBlue   = lipgloss.Color("#0000AA")
	colorAwardYellow = lipgloss.Color("#FFFF55")
	colorAwardCyan   = lipgloss.Color("#55FFFF")
	colorAwardWhite  = lipgloss.Color("#FFFFFF")
	colorAwardDark   = lipgloss.Color("#000055")
	colorAwardRed    = lipgloss.Color("#FF5555")
	colorAwardBgRed  = lipgloss.Color("#AA0000")

	styleApp = lipgloss.NewStyle().
			Background(colorAwardBlue).
			Foreground(colorAwardWhite)

	// Top-level Menu Styles
	styleMainMenuBox = lipgloss.NewStyle().
				Border(lipgloss.DoubleBorder()).
				BorderForeground(colorAwardYellow).
				BorderBackground(colorAwardBlue).
				Background(colorAwardBlue)

	styleSelectedMenuItem = lipgloss.NewStyle().
				Background(colorAwardBgRed).
				Foreground(colorAwardWhite).
				Bold(true)

	styleNormalMenuItem = lipgloss.NewStyle().
				Background(colorAwardBlue).
				Foreground(colorAwardYellow).
				Bold(true)

	styleMenuKeyLabel = lipgloss.NewStyle().
				Background(colorAwardBlue).
				Foreground(colorAwardWhite).
				Bold(true)

	styleMenuKeyDesc = lipgloss.NewStyle().
				Background(colorAwardBlue).
				Foreground(colorAwardWhite)

	styleMenuSep = lipgloss.NewStyle().
			Background(colorAwardBlue).
			Foreground(colorAwardCyan)

	styleMenuDesc = lipgloss.NewStyle().
			Background(colorAwardBlue).
			Foreground(colorAwardYellow).
			Bold(true).
			Align(lipgloss.Center)

	styleSelectedRow = lipgloss.NewStyle().
				Background(colorAwardCyan).
				Foreground(colorAwardDark).
				Bold(true)

	styleNormalRow = lipgloss.NewStyle().
			Background(colorAwardBlue).
			Foreground(colorAwardWhite)

	styleTableHeader = lipgloss.NewStyle().
				Background(colorAwardBlue).
				Foreground(colorAwardYellow).
				Bold(true)

	styleHiddenBadge = lipgloss.NewStyle().
				Background(colorAwardBlue).
				Foreground(colorAwardRed).
				Bold(true)

	// Modal Confirmation Dialog Styles
	styleModalBox = lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(colorAwardYellow).
			BorderBackground(colorAwardBgRed).
			Background(colorAwardBgRed).
			Foreground(colorAwardWhite).
			Bold(true).
			Align(lipgloss.Center)
)
