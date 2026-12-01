package github

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"strings"

	ghconfig "github.com/cli/go-gh/v2/pkg/config"
	"github.com/cli/safeexec"
	gh "github.com/google/go-github/v69/github"
)

const defaultHost = "github.com"

// RequiredScopes are the classic OAuth scopes tgr relies on.
var RequiredScopes = []string{"repo", "workflow", "read:org", "user"}

// TokenSource describes where a token came from, for logging and UI hints.
type TokenSource string

const (
	SourceEnv    TokenSource = "environment"
	SourceStored TokenSource = "tgr credential store"
	SourceGhCLI  TokenSource = "GitHub CLI (gh)"
	SourceNone   TokenSource = ""
)

// ResolvedToken is a token that was found and, when possible, verified.
type ResolvedToken struct {
	Token         string
	Source        TokenSource
	Login         string   // GitHub login of the token owner, if verification succeeded
	MissingScopes []string // classic scopes tgr wants but the token lacks
}

// candidate is a lazily evaluated token lookup.
type candidate struct {
	source TokenSource
	lookup func() string
}

// ResolveToken looks for a usable GitHub token, in order:
//  1. GH_TOKEN / GITHUB_TOKEN environment variables
//  2. a token previously saved by tgr's login screen
//  3. the GitHub CLI's credentials (hosts.yml or the OS keyring via `gh auth token`)
//
// Each candidate is checked against the API; a token GitHub rejects (401) is
// skipped so a stale entry doesn't block a working one further down the list.
// It returns SourceNone when nothing usable was found and the caller should
// prompt the user.
func ResolveToken(authService *AuthService) ResolvedToken {
	candidates := []candidate{
		{SourceEnv, tokenFromEnv},
		{SourceStored, func() string {
			if authService == nil {
				return ""
			}
			token, err := authService.GetToken()
			if err != nil {
				slog.Warn("Could not read stored token", "error", err)
			}
			return token
		}},
		{SourceGhCLI, tokenFromGhCLI},
	}

	for _, c := range candidates {
		token := strings.TrimSpace(c.lookup())
		if token == "" {
			continue
		}
		res, err := VerifyToken(context.Background(), token)
		if errors.Is(err, ErrInvalidToken) {
			slog.Warn("Skipping rejected token", "source", c.source)
			continue
		}
		if err != nil {
			// Network trouble etc.: don't throw away a token we can't check.
			slog.Warn("Could not verify token, using it anyway", "source", c.source, "error", err)
		}
		res.Token = token
		res.Source = c.source
		slog.Info("Using GitHub token", "source", c.source, "login", res.Login)
		if len(res.MissingScopes) > 0 {
			slog.Warn("Token is missing scopes; some features may fail",
				"missing", res.MissingScopes,
				"hint", "gh auth refresh -s "+strings.Join(res.MissingScopes, ","))
		}
		return res
	}
	return ResolvedToken{Source: SourceNone}
}

// tokenEnvVars are read by tokenFromEnv and hidden from the gh lookup, so a
// rejected env token doesn't shadow gh's own stored credentials.
var tokenEnvVars = []string{"GH_TOKEN", "GITHUB_TOKEN"}

// tokenFromGhCLI returns the GitHub CLI's token for github.com: first from
// gh's hosts.yml (insecure storage), then via `gh auth token`, which reads the
// OS keyring (macOS Keychain, Windows Credential Manager, Secret Service).
func tokenFromGhCLI() string {
	if cfg, err := ghconfig.Read(nil); err == nil {
		if token, err := cfg.Get([]string{"hosts", defaultHost, "oauth_token"}); err == nil && token != "" {
			slog.Debug("Found token in GitHub CLI hosts.yml")
			return token
		}
	}

	ghExe := os.Getenv("GH_PATH")
	if ghExe == "" {
		ghExe, _ = safeexec.LookPath("gh")
	}
	if ghExe == "" {
		slog.Debug("GitHub CLI not found")
		return ""
	}

	cmd := exec.Command(ghExe, "auth", "token", "--secure-storage", "--hostname", defaultHost)
	cmd.Env = envWithout(os.Environ(), tokenEnvVars)
	out, err := cmd.Output()
	if err != nil {
		slog.Debug("gh auth token returned no token", "error", err)
		return ""
	}
	slog.Debug("Found token via gh auth token")
	return strings.TrimSpace(string(out))
}

func envWithout(env, keys []string) []string {
	out := env[:0:0]
	for _, kv := range env {
		drop := false
		for _, k := range keys {
			if strings.HasPrefix(kv, k+"=") {
				drop = true
				break
			}
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}

func tokenFromEnv() string {
	for _, k := range tokenEnvVars {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// ErrInvalidToken means GitHub rejected the token outright.
var ErrInvalidToken = errors.New("GitHub rejected the token (401 Unauthorized)")

// VerifyToken calls GET /user to confirm the token works, and reports the
// owner's login and any missing classic scopes. Fine-grained tokens don't
// report scopes, so MissingScopes stays empty for them.
func VerifyToken(ctx context.Context, token string) (ResolvedToken, error) {
	client := gh.NewClient(nil).WithAuthToken(token)
	user, resp, err := client.Users.Get(ctx, "")
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return ResolvedToken{}, ErrInvalidToken
		}
		return ResolvedToken{}, fmt.Errorf("verifying token: %w", err)
	}

	res := ResolvedToken{Login: user.GetLogin()}
	if header, ok := resp.Header["X-Oauth-Scopes"]; ok {
		res.MissingScopes = missingScopes(strings.Join(header, ","))
	}
	return res, nil
}

// missingScopes compares a comma-separated X-OAuth-Scopes header with
// RequiredScopes. A broader scope satisfies its narrower variant
// (e.g. "admin:org" covers "read:org").
func missingScopes(header string) []string {
	granted := map[string]bool{}
	for _, s := range strings.Split(header, ",") {
		if s = strings.TrimSpace(s); s != "" {
			granted[s] = true
		}
	}
	implied := map[string][]string{
		"read:org": {"write:org", "admin:org"},
	}

	var missing []string
	for _, want := range RequiredScopes {
		ok := granted[want]
		for _, alt := range implied[want] {
			ok = ok || granted[alt]
		}
		if !ok {
			missing = append(missing, want)
		}
	}
	return missing
}
