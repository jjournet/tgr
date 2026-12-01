package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/jjournet/tgr/github"
	"github.com/jjournet/tgr/tui/constants"
)

// LoginModel asks for a GitHub token, verifies it, and saves it.
type LoginModel struct {
	authService *github.AuthService
	input       textinput.Model
	err         error
	verifying   bool
	success     bool
	result      github.ResolvedToken
}

type tokenVerifiedMsg struct {
	result github.ResolvedToken
	err    error
}

func NewLoginModel(authService *github.AuthService, token string) LoginModel {
	t := textinput.New()
	t.Cursor.Style = constants.CursorStyle
	t.CharLimit = 255
	t.Placeholder = "GitHub Token"
	t.SetValue(token)
	t.EchoMode = textinput.EchoPassword
	t.EchoCharacter = '•'
	t.PromptStyle = constants.FocusedStyle
	t.TextStyle = constants.FocusedStyle
	t.Focus()

	return LoginModel{authService: authService, input: t}
}

func (m LoginModel) Init() tea.Cmd {
	return textinput.Blink
}

func verifyCmd(token string) tea.Cmd {
	return func() tea.Msg {
		res, err := github.VerifyToken(context.Background(), token)
		res.Token = token
		return tokenVerifiedMsg{result: res, err: err}
	}
}

func (m LoginModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tokenVerifiedMsg:
		m.verifying = false
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		if err := m.authService.SaveToken(msg.result.Token); err != nil {
			m.err = err
			return m, nil
		}
		m.result = msg.result
		m.success = true
		return m, tea.Quit

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			return m, tea.Quit
		case "enter":
			if m.verifying {
				return m, nil
			}
			token := strings.TrimSpace(m.input.Value())
			if token == "" {
				m.err = fmt.Errorf("a token is required")
				return m, nil
			}
			m.err = nil
			m.verifying = true
			return m, verifyCmd(token)
		}
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m LoginModel) View() string {
	if m.success {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n  Welcome to tgr!\n\n")
	b.WriteString("  No GitHub token was found in GH_TOKEN/GITHUB_TOKEN or the GitHub CLI.\n")
	b.WriteString("  Either run `gh auth login` and restart tgr, or paste a token below.\n")
	fmt.Fprintf(&b, "  Token requires %s scopes.\n\n", quoteScopes(github.RequiredScopes))

	b.WriteString(m.input.View())

	status := "[ Submit ]"
	if m.verifying {
		status = "Verifying…"
	}
	fmt.Fprintf(&b, "\n\n  %s\n\n", constants.FocusedStyle.Render(status))

	if m.err != nil {
		b.WriteString(constants.ErrorStyle.Render(fmt.Sprintf("  Error: %v", m.err)))
	}
	return b.String()
}

func quoteScopes(scopes []string) string {
	q := make([]string, len(scopes))
	for i, s := range scopes {
		q[i] = "'" + s + "'"
	}
	return strings.Join(q, ", ")
}

// Success reports whether a token was verified and saved.
func (m LoginModel) Success() bool { return m.success }

// Result returns the verified token details (valid only if Success()).
func (m LoginModel) Result() github.ResolvedToken { return m.result }
