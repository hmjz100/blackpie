package cli

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/hmjz100/blackpie/internal/agent"
)

// `blackpie claude-desktop launcher [add|remove]` is the isolated Claude
// Desktop (#5671, baranwang on X), as `blackpie claude launcher` is
// claude-blackpie: add makes ~/Applications/Claude Blackpie.app, which starts
// Claude Desktop on blackpie in a folder of its own, and moves a Desktop on
// blackpie there, so the user's own Claude.app stays signed in with
// Anthropic; remove puts it back. The GUI's switch on Claude Desktop's
// row does the same (agent.SetDesktopIsolated). macOS only.

const claudeDesktopLauncherUsage = `blackpie claude-desktop launcher [add|remove]
          Claude Blackpie.app (macOS): Claude Desktop on blackpie in a folder of
          its own, beside your own Claude Desktop signed in with Anthropic
blackpie claude-desktop launcher claude-dir [on|off]
          its Code tab's Claude Code on a folder of its own
          (CLAUDE_CONFIG_DIR=~/.claude-blackpie-desktop), or on ~/.claude
`

// claudeDesktopLaunchCmd is `blackpie claude-desktop launcher …`; ok false
// for another form.
func claudeDesktopLaunchCmd(args []string) (ok bool, err error) {
	if len(args) < 2 || args[0] != "claude-desktop" && args[0] != "claude-app" || args[1] != "launcher" {
		return false, nil
	}
	rest := args[2:]
	if len(rest) > 0 && slices.Contains([]string{"-h", "--help", "help"}, rest[0]) {
		fmt.Print(claudeDesktopLauncherUsage)
		return true, nil
	}
	return true, claudeDesktopLauncher(rest)
}

// setDesktopIsolated is agent.SetDesktopIsolated; tests set it.
var setDesktopIsolated = agent.SetDesktopIsolated

// desktopIsolatedHere is agent.DesktopIsolatedHere; tests set it.
var desktopIsolatedHere = agent.DesktopIsolatedHere

// setDesktopIsolatedClaude is agent.SetDesktopIsolatedClaude; tests set it.
var setDesktopIsolatedClaude = agent.SetDesktopIsolatedClaude

func claudeDesktopLauncher(args []string) error {
	what := "status"
	if len(args) > 0 {
		what = args[0]
	}
	if what == "claude-dir" {
		return claudeDesktopClaudeDir(args[1:])
	}
	if len(args) > 1 {
		return fmt.Errorf("blackpie claude-desktop launcher takes one word, not %q", args[1])
	}
	if what != "status" && what != "add" && what != "remove" {
		return fmt.Errorf("blackpie claude-desktop launcher: add, remove or nothing, not %q", what)
	}
	st, ok := desktopIsolatedHere()
	if !ok {
		return errors.New("Claude Desktop runs in a folder of its own on macOS only")
	}
	home, _ := os.UserHomeDir()
	switch what {
	case "add":
		p, err := setDesktopIsolated(home, true)
		if err != nil {
			return err
		}
		fmt.Println("Claude Blackpie:", p)
		fmt.Println("Open it to use Claude Desktop on blackpie; your own Claude Desktop stays signed in with Anthropic.")
		return nil
	case "remove":
		was := st.Launcher
		if _, err := setDesktopIsolated(home, false); err != nil {
			return err
		}
		if was != "" {
			fmt.Println("removed", was)
		}
		return nil
	}
	if st.On && st.Launcher != "" {
		fmt.Println(st.Launcher)
		return nil
	}
	fmt.Println("no Claude Blackpie app: run `blackpie claude-desktop launcher add`")
	return nil
}

// claudeDesktopClaudeDir is `blackpie claude-desktop launcher claude-dir
// [on|off]` (#6459): the Code tab of Claude Blackpie.app's Desktop on a
// Claude Code folder of its own, or on ~/.claude; nothing says which.
func claudeDesktopClaudeDir(args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("blackpie claude-desktop launcher claude-dir takes one word, not %q", args[1])
	}
	st, ok := desktopIsolatedHere()
	if !ok {
		return errors.New("Claude Desktop runs in a folder of its own on macOS only")
	}
	if len(args) == 0 {
		if st.Claude {
			fmt.Println(st.ClaudeDir)
		} else {
			fmt.Println("~/.claude: run `blackpie claude-desktop launcher claude-dir on` for a folder of its own")
		}
		return nil
	}
	if args[0] != "on" && args[0] != "off" {
		return fmt.Errorf("blackpie claude-desktop launcher claude-dir: on, off or nothing, not %q", args[0])
	}
	home, _ := os.UserHomeDir()
	if err := setDesktopIsolatedClaude(home, args[0] == "on"); err != nil {
		return err
	}
	if args[0] == "on" {
		fmt.Println("Claude Code in Claude Blackpie:", st.ClaudeDir)
	} else {
		fmt.Println("Claude Code in Claude Blackpie: ~/.claude")
	}
	if st.Launcher != "" {
		fmt.Println("Quit Claude Blackpie and open it again to use it.")
	}
	return nil
}
