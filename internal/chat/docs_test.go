package chat

import (
	"os"
	"strings"
	"testing"
)

// commandTable is the command list in docs/reference.md, built from the
// registry, so the docs can't drift from the bot.
func commandTable() string {
	var b strings.Builder
	b.WriteString("| Command | Who | What it does |\n|---|---|---|\n")
	for _, c := range Commands() {
		cmd := c.Name
		if c.Usage != "" {
			cmd += " " + c.Usage
		}
		who := c.Role
		if c.Private {
			who += ", in private"
		}
		names := "`" + strings.ReplaceAll(cmd, "|", `\|`) + "`"
		if len(c.Aliases) > 0 {
			names += " (" + strings.Join(c.Aliases, ", ") + ")"
		}
		b.WriteString("| " + names + " | " + who + " | " + c.Summary + " |\n")
	}
	return b.String()
}

func TestDocsListEveryCommand(t *testing.T) {
	raw, err := os.ReadFile("../../docs/reference.md")
	if err != nil {
		t.Fatal(err)
	}
	want := commandTable()
	if !strings.Contains(string(raw), want) {
		if os.Getenv("PRINT_COMMANDS") != "" {
			t.Log("\n" + want)
		}
		t.Fatal("docs/reference.md's IRC command table doesn't match the registry; run with PRINT_COMMANDS=1 to see it")
	}
}
