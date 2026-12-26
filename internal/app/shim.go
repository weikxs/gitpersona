package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/weikxs/gitpersona/internal/config"
	"github.com/weikxs/gitpersona/internal/paths"
	"github.com/weikxs/gitpersona/internal/provider"
	"github.com/weikxs/gitpersona/internal/resolve"
)

const ghCommand = "gh"

// ghEntry is the gh link in the shim directory, which the shell integration
// puts first on PATH.
func (e Env) ghEntry() string { return filepath.Join(e.shimDir(), ghCommand) }

// ghEntryChange returns the change that makes the gh entry point at
// gitpersona, when some profile is on GitHub and the entry is not current.
func (e Env) ghEntryChange(cfg config.Config, exe string) (change, bool) {
	if !slices.ContainsFunc(cfg.Profiles, func(p config.Profile) bool { return p.Provider == config.ProviderGitHub }) {
		return change{}, false
	}
	if target, err := os.Readlink(e.ghEntry()); err == nil && target == exe {
		return change{}, false
	}
	_, err := os.Lstat(e.ghEntry())
	return change{path: e.ghEntry(), linkTo: exe, create: os.IsNotExist(err)}, true
}

// GHShim runs the real gh as the account of the current directory's profile.
// The profile's token goes only into the environment of that one gh process;
// it is never printed or stored. gh is left alone when the user set GH_TOKEN
// or GITHUB_TOKEN, targets another host, or no GitHub profile applies.
func GHShim(ctx context.Context, e Env, args []string) int {
	realGH, err := e.realGH()
	if err != nil {
		fmt.Fprintln(e.Stderr, "gitpersona: "+e.tr("%v", err))
		return exitCodeFailure
	}
	environ := withoutEmptyTokens(os.Environ())
	// gh auth manages accounts itself (and refuses to while GH_TOKEN is set).
	isAuth := len(args) > 0 && args[0] == "auth"
	if !isAuth {
		entry, ok := e.shimToken(ctx, realGH)
		if !ok {
			return exitCodeFailure
		}
		if entry != "" {
			environ = append(environ, entry)
		}
	}
	if err := e.Exec(realGH, append([]string{ghCommand}, args...), environ); err != nil {
		fmt.Fprintln(e.Stderr, "gitpersona: "+e.tr("run %s: %v", realGH, err))
		return exitCodeFailure
	}
	return 0
}

const exitCodeFailure = 1

// shimToken returns the environment entry that hands gh the token of the
// directory's GitHub account ("GH_TOKEN=..." or "GH_ENTERPRISE_TOKEN=..."),
// "" when GitPersona does not choose here, or false (after saying why) when
// the account is not signed in.
func (e Env) shimToken(ctx context.Context, realGH string) (string, bool) {
	account, host, ok := e.ghTarget()
	if !ok {
		return "", true
	}
	ctx, cancel := context.WithTimeout(ctx, credentialTimeout)
	defer cancel()
	token, err := provider.GitHub{GH: realGH, Run: e.Run}.Token(ctx, host, account)
	token = strings.TrimSpace(token)
	if err != nil || token == "" {
		// Never fall back to gh's active account here: acting as another
		// account is exactly what GitPersona exists to prevent.
		fmt.Fprintln(e.Stderr, "gitpersona: "+e.tr("%s is not signed in to gh on %s, and this directory uses it.\n"+
			"Sign in with `gh auth login --hostname %s`, or set GH_TOKEN to choose an account yourself.", account, host, host))
		return "", false
	}
	return ghTokenVariable(host) + "=" + token, true
}

// ghTokenVariable is the variable gh reads the token for host from. gh sends
// GH_TOKEN to github.com and GitHub Enterprise Cloud (*.ghe.com) only; for a
// GitHub Enterprise Server it reads GH_ENTERPRISE_TOKEN. Handing a server's
// token over as GH_TOKEN would send it to github.com whenever a gh command
// there targets github.com.
func ghTokenVariable(host string) string {
	host = strings.ToLower(host)
	if host == config.DefaultGitHubHost || strings.HasSuffix(host, ".ghe.com") {
		return "GH_TOKEN"
	}
	return "GH_ENTERPRISE_TOKEN"
}

// withoutEmptyTokens drops the token variables gh reads (GH_TOKEN,
// GITHUB_TOKEN, GH_ENTERPRISE_TOKEN, GITHUB_ENTERPRISE_TOKEN) with empty values.
// They choose nothing, but a process may read the first of two GH_TOKEN
// entries, so an empty one could hide the profile's token.
func withoutEmptyTokens(environ []string) []string {
	return slices.DeleteFunc(slices.Clone(environ), func(kv string) bool {
		return kv == "GH_TOKEN=" || kv == "GITHUB_TOKEN=" || kv == "GH_ENTERPRISE_TOKEN=" || kv == "GITHUB_ENTERPRISE_TOKEN="
	})
}

// ghTarget returns the account and host gh should use here, if GitPersona
// should choose at all.
func (e Env) ghTarget() (string, string, bool) {
	p, ok := e.shimProfile(config.ProviderGitHub)
	if !ok {
		return "", "", false
	}
	chosen := []string{"GH_TOKEN", "GITHUB_TOKEN"}
	if ghTokenVariable(p.Host) == "GH_ENTERPRISE_TOKEN" {
		chosen = []string{"GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"}
	}
	if slices.ContainsFunc(chosen, func(name string) bool { return os.Getenv(name) != "" }) {
		return "", "", false // the user chose a token explicitly
	}
	if host := os.Getenv("GH_HOST"); host != "" && !strings.EqualFold(host, p.Host) {
		return "", "", false
	}
	return p.Account, p.Host, true
}

// shimProfile returns the profile of the current directory when it is on
// provider: the repository's, or outside a repository the directory rule's
// (what gh or glab does there, such as clone, makes repositories that will
// belong to that profile).
func (e Env) shimProfile(provider string) (config.Profile, bool) {
	cfg, err := config.Load(e.configFile())
	if err != nil {
		return config.Profile{}, false
	}
	opts := resolve.Options{Home: e.Home, CaseInsensitive: e.CaseInsensitive, Canonicalize: paths.ResolveSymlinks}
	var r resolve.Result
	if gitDir, ok := findGitDir(e.WorkDir); ok {
		r = resolve.GitDir(cfg, paths.ResolveSymlinks(gitDir), opts)
	} else {
		r = resolve.Resolve(cfg, paths.ResolveSymlinks(e.WorkDir), opts)
	}
	if !r.Found || r.Profile.Provider != provider {
		return config.Profile{}, false
	}
	return r.Profile, true
}

// realGH finds gh on PATH, skipping the shim directory and anything that is
// gitpersona itself, so the shim never calls itself.
func (e Env) realGH() (string, error) {
	path, err := e.realTool(ghCommand)
	if err != nil {
		return "", e.trErr("%w; install it from https://cli.github.com", err)
	}
	return path, nil
}

// GHPath is the real gh, never GitPersona's own entry in the shim
// directory: GitPersona's own queries must not go through its shim.
func (e Env) GHPath() (string, error) { return e.realTool(ghCommand) }

// realTool finds a program on PATH, skipping the shim directory and
// anything that is gitpersona itself.
func (e Env) realTool(name string) (string, error) {
	// One stat per PATH entry finds the shim directory, however it is
	// written; resolving each entry's symbolic links would cost one lstat
	// per path component on every gh command.
	shim, shimErr := os.Stat(e.shimDir())
	self, selfErr := os.Stat(e.self())
	isShimOrSelf := func(dir string, info os.FileInfo) bool {
		if d, err := os.Stat(dir); err == nil && shimErr == nil && os.SameFile(d, shim) {
			return true
		}
		return selfErr == nil && os.SameFile(info, self)
	}
	if e.LookPath != nil {
		found, err := e.LookPath(name)
		if err != nil {
			return "", e.trErr("could not find the real %s on PATH (outside %s)", name, e.display(e.shimDir()))
		}
		// Usually the first one on PATH is the real one already.
		if info, err := os.Stat(found); err != nil || !isShimOrSelf(filepath.Dir(found), info) {
			return found, nil
		}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		// A relative entry ("", ".", "bin") names a folder of whatever
		// directory gh runs in, such as a cloned repository: running a gh
		// found there would hand it the profile's token.
		if !filepath.IsAbs(dir) {
			continue
		}
		candidate := filepath.Join(dir, name)
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() || info.Mode()&0o111 == 0 || isShimOrSelf(dir, info) {
			continue
		}
		return candidate, nil
	}
	return "", e.trErr("could not find the real %s on PATH (outside %s)", name, e.display(e.shimDir()))
}
