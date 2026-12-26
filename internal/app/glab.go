package app

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/weikxs/gitpersona/internal/config"
)

const glabCommand = "glab"

// glabEnvTokens are the variables glab reads a token from; when the user
// sets one, they chose the account themselves.
var glabEnvTokens = []string{"GITLAB_TOKEN", "GITLAB_ACCESS_TOKEN", "OAUTH_TOKEN"}

// glabEntry is the glab link in the shim directory, which the shell
// integration puts first on PATH.
func (e Env) glabEntry() string { return filepath.Join(e.shimDir(), glabCommand) }

// glabEntryChange returns the change that makes the glab entry point at
// gitpersona, when some profile is on GitLab and the entry is not current.
func (e Env) glabEntryChange(cfg config.Config, exe string) (change, bool) {
	if !slices.ContainsFunc(cfg.Profiles, func(p config.Profile) bool { return p.Provider == config.ProviderGitLab }) {
		return change{}, false
	}
	if target, err := os.Readlink(e.glabEntry()); err == nil && target == exe {
		return change{}, false
	}
	_, err := os.Lstat(e.glabEntry())
	return change{path: e.glabEntry(), linkTo: exe, create: os.IsNotExist(err)}, true
}

// GlabShim runs the real glab as the account of the current directory's
// GitLab profile. glab keeps one account per host; GitPersona takes that
// account's token from the user's own credential store (see AuthLogin) and
// puts it only into the environment of that one glab process, with the
// profile's host. glab is left alone when the user set a token or another
// host, runs `glab auth`, or no GitLab profile applies.
func GlabShim(ctx context.Context, e Env, args []string) int {
	realGlab, err := e.realTool(glabCommand)
	if err != nil {
		fmt.Fprintln(e.Stderr, e.tr("gitpersona: %v; install it from https://gitlab.com/gitlab-org/cli", err))
		return exitCodeFailure
	}
	environ := withoutEmptyGlabVars(os.Environ())
	isAuth := len(args) > 0 && args[0] == "auth"
	if p, ok := e.glabTarget(); ok && !isAuth {
		token, err := e.profileToken(ctx, p)
		if err != nil {
			// Never fall back to glab's own account: acting as another account
			// is exactly what GitPersona exists to prevent.
			fmt.Fprintln(e.Stderr, e.tr("gitpersona: there is no token for %s on %s, and this directory uses it.\n"+
				"Save one with `gitpersona auth login --profile %s`, or set GITLAB_TOKEN to choose an account yourself.",
				p.Account, p.Host, p.ID))
			return exitCodeFailure
		}
		environ = append(environ, "GITLAB_TOKEN="+strings.TrimSpace(token), "GITLAB_HOST="+p.Host)
	}
	if err := e.Exec(realGlab, append([]string{glabCommand}, args...), environ); err != nil {
		fmt.Fprintln(e.Stderr, e.tr("gitpersona: run %s: %v", realGlab, err))
		return exitCodeFailure
	}
	return 0
}

// withoutEmptyGlabVars drops the token and host variables glab reads when
// their values are empty. They choose nothing, but glab reads the first of two
// entries, so an empty one would hide the profile's token or host.
func withoutEmptyGlabVars(environ []string) []string {
	names := append(slices.Clone(glabEnvTokens), "GITLAB_HOST", "GITLAB_URI", "GL_HOST")
	return slices.DeleteFunc(slices.Clone(environ), func(kv string) bool {
		name, value, _ := strings.Cut(kv, "=")
		return value == "" && slices.Contains(names, name)
	})
}

// bareHost returns the host of a value such as gitlab.com,
// https://gitlab.com/ or https://gitlab.com/api/v4.
func bareHost(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if !strings.Contains(v, "://") {
		v = "https://" + v
	}
	u, err := url.Parse(v)
	if err != nil {
		return ""
	}
	if u.Scheme != "https" {
		return u.Scheme + "://" + u.Host // plain http is another server than the profile's
	}
	return strings.TrimSuffix(u.Host, ":443") // the default port
}

// glabTarget returns the GitLab profile glab should use here, if GitPersona
// should choose at all.
func (e Env) glabTarget() (config.Profile, bool) {
	if slices.ContainsFunc(glabEnvTokens, func(name string) bool { return os.Getenv(name) != "" }) {
		return config.Profile{}, false
	}
	p, ok := e.shimProfile(config.ProviderGitLab)
	if !ok {
		return config.Profile{}, false
	}
	for _, name := range []string{"GITLAB_HOST", "GITLAB_URI", "GL_HOST"} {
		if host := os.Getenv(name); host != "" && !strings.EqualFold(bareHost(host), p.Host) {
			return config.Profile{}, false
		}
	}
	return p, true
}
