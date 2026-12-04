package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/dhruvasagar/dropgitbox/internal/client"
	"github.com/dhruvasagar/dropgitbox/internal/server"
)

func (a *app) repoCmd() *cobra.Command {
	cmd := groupCmd(&cobra.Command{
		Use:   "repo",
		Short: "List, add and delete repos",
		Long: `A repo is what dropgitbox syncs: a git repository on the server, with a
copy in a directory on each device that syncs it.

On a device, "repo list" shows the repos on the server and "repo add" syncs
one into a directory. On the server node, "repo delete" deletes one: it
works on the server's data directory directly, so no device can delete a
repo.`,
		Example: `  dropgitbox repo list
  dropgitbox repo add Notes ~/Notes
  sudo dropgitbox repo delete Notes`,
	})
	cmd.AddCommand(a.repoListCmd(), a.repoAddCmd(), a.repoDeleteCmd())
	return cmd
}

func (a *app) repoListCmd() *cobra.Command {
	var srvURL string
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List the repos on the server",
		Long: `List the repos on the server, with each one's latest commit and the
directory it is synced in on this device ("-" if it isn't).`,
		Example: `  dropgitbox repo list`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.repoList(cmd, srvURL)
		},
	}
	cmd.Flags().StringVar(&srvURL, "server", "", "ask the server at `URL` (config: client.server)")
	return cmd
}

func (a *app) repoList(cmd *cobra.Command, srvURL string) error {
	e, err := loadClient(a.cfgPath, false)
	if err != nil {
		return err
	}
	if !cmd.Flags().Changed("server") {
		srvURL = e.cfg.Client.Server
	}
	if srvURL == "" {
		return errors.New("no server configured: run `dropgitbox join INVITE` first, or pass --server")
	}
	repos, err := client.ListRepos(cmd.Context(), srvURL, e.token)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "REPO\tHEAD\tDIR")
	for _, r := range repos {
		local := "-"
		for _, c := range e.cfg.Repos {
			if c.Name == r.Name {
				local = c.Dir
			}
		}
		head := r.Head
		if len(head) > 10 {
			head = head[:10]
		}
		if head == "" {
			head = "(empty)"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", r.Name, head, local)
	}
	return tw.Flush()
}

// repoAddFlags are the flags shared by "repo add" and the old "setup".
type repoAddFlags struct {
	srvURL, token, device string
	noRegister            bool
}

func (o *repoAddFlags) register(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVar(&o.srvURL, "server", "", "use the server at `URL` (config: client.server)")
	f.StringVar(&o.token, "token", "", "authenticate with `TOKEN` ($DROPGITBOX_TOKEN, config: client.token_file)")
	f.StringVar(&o.device, "device", "", "name this device `NAME` in commit messages (config: client.device, default: hostname)")
	f.BoolVar(&o.noRegister, "no-register", false, "don't add the repo to the config file")
}

// run sets up repo in dir, filling unset flags in from the config.
func (o *repoAddFlags) run(a *app, cmd *cobra.Command, repo, dir string) error {
	e, err := loadClient(a.cfgPath, false)
	if err != nil {
		return err
	}
	f := cmd.Flags()
	srvURL, device := o.srvURL, o.device
	if !f.Changed("server") {
		srvURL = e.cfg.Client.Server
	}
	tok, fromConfig := e.token, e.tokenFromConfig
	if f.Changed("token") {
		tok, fromConfig = o.token, false
	}
	if !f.Changed("device") {
		device = e.cfg.Client.Device
	}
	return a.setup(cmd.Context(), e, setupArgs{srvURL, repo, tok, fromConfig, device, dir, o.noRegister})
}

func (a *app) repoAddCmd() *cobra.Command {
	var o repoAddFlags
	cmd := &cobra.Command{
		Use:   "add NAME [DIR]",
		Short: "Sync a repo into a directory on this device",
		Long: `Sync the repo NAME into the directory DIR (default: NAME, in the current
directory), creating the repo on the server if it doesn't exist yet.

DIR is created if it doesn't exist. If it does, the files already in it are
kept and merged with what is on the server, so an existing directory can be
turned into a repo: "dropgitbox repo add Notes ." syncs the current
directory. The repo is then added to the config, so the daemon keeps it in
sync; a running daemon picks it up within seconds.

A repo's directory can't be inside another repo's, and can't contain other
git repositories: their files wouldn't sync.`,
		Example: `  dropgitbox repo add Notes ~/Notes
  cd ~/Photos && dropgitbox repo add Photos .
  dropgitbox repo add scratch /tmp/scratch --no-register`,
		Args: argsRange(1, 2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return a.completeRepos(cmd, args, toComplete)
			}
			if len(args) == 1 {
				return nil, cobra.ShellCompDirectiveFilterDirs
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if !server.ValidRepoName(name) {
				return usageErrorf("invalid repo name %q: use letters, digits, '.', '_' and '-', "+
					"starting with a letter or digit, without a .git ending", name)
			}
			dir := name
			if len(args) == 2 {
				dir = args[1]
			}
			return o.run(a, cmd, name, dir)
		},
	}
	o.register(cmd)
	return cmd
}

func (a *app) repoDeleteCmd() *cobra.Command {
	var (
		data       string
		yes, purge bool
	)
	cmd := &cobra.Command{
		Use:   "delete NAME",
		Short: "Delete a repo from the server (on the server node)",
		Long: `Delete the repo NAME from the server. Run it on the server node, as the
server's user or with sudo: it works on the server's data directory, and
takes effect on the running server at once.

It asks you to type the repo's name to confirm; --yes skips that, for
scripts. The repo is moved to the trash directory in the data directory
(trash/NAME-TIME.git), from where it can be restored by moving it back;
nothing empties the trash. --purge deletes it for good instead.

Devices keep their copies, with the full history, but stop syncing the repo
and show it as STOPPED. Remove it from [[repos]] in their configs first: a
device that lists the repo but hasn't set it up yet would create it again,
empty, when its daemon starts.`,
		Example: `  sudo dropgitbox repo delete Notes
  sudo dropgitbox repo delete --yes --purge scratch`,
		Args:              argsRange(1, 1),
		ValidArgsFunction: a.completeServerRepos(&data),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.repoDelete(cmd.InOrStdin(), args[0], data, yes, purge)
		},
	}
	f := cmd.Flags()
	f.StringVar(&data, "data", "", "the server's data directory `DIR` (config: server.data_dir)")
	f.BoolVar(&yes, "yes", false, "don't ask for confirmation")
	f.BoolVar(&purge, "purge", false, "delete the repo for good instead of moving it to the trash")
	_ = cmd.MarkFlagDirname("data")
	return cmd
}

func (a *app) repoDelete(in io.Reader, name, data string, yes, purge bool) error {
	if !server.ValidRepoName(name) {
		return usageErrorf("invalid repo name %q", name)
	}
	st, err := loadServerSettings(a.cfgPath, data)
	if err != nil {
		return err
	}
	if !server.RepoExists(st.dataDir, name) {
		return fmt.Errorf("repo %s not found in %s (run this on the server node; --data or server.data_dir picks the data directory)",
			name, st.dataDir)
	}
	if !yes {
		if !stdinIsTerminal(in) {
			return errors.New("confirmation needed: stdin is not a terminal; pass --yes to delete")
		}
		what := "moved to the trash"
		if purge {
			what = "deleted for good"
		}
		fmt.Printf("The repo %s will be %s. Devices keep their copies but stop syncing it.\n", name, what)
		fmt.Printf("Type the repo name (%s) to delete it: ", name)
		line, _ := bufio.NewReader(in).ReadString('\n')
		if strings.TrimSpace(line) != name {
			return errors.New("not deleted: the name didn't match")
		}
	}
	trashed, err := server.DeleteRepo(st.dataDir, name, purge)
	if err != nil {
		return err
	}
	if purge {
		fmt.Printf("Deleted the repo %s for good.\n", name)
		return nil
	}
	fmt.Printf("Deleted the repo %s: moved it to %s\n", name, trashed)
	fmt.Printf("To restore it: mv %s %s\n", trashed, filepath.Join(st.dataDir, name+".git"))
	return nil
}

// stdinIsTerminal is isTerminal, replaceable in tests.
var stdinIsTerminal = isTerminal

// isTerminal reports whether r is an interactive terminal.
func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// completeServerRepos completes repo names from the server's data
// directory.
func (a *app) completeServerRepos(data *string) cobra.CompletionFunc {
	return func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		st, err := loadServerSettings(a.cfgPath, *data)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		entries, err := os.ReadDir(st.dataDir)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		var names []string
		for _, e := range entries {
			if n, ok := strings.CutSuffix(e.Name(), ".git"); ok && server.RepoExists(st.dataDir, n) {
				names = append(names, n)
			}
		}
		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// ---- the commands "repo" replaced ---------------------------------------

// setupCmd is the old name of "repo add", with its old flags: kept so
// existing scripts work, but hidden.
func (a *app) setupCmd() *cobra.Command {
	var o repoAddFlags
	var repo, dir string
	cmd := &cobra.Command{
		Use:        "setup [--repo NAME] [--dir DIR]",
		Short:      "Sync a repo into a directory (now \"repo add\")",
		Long:       `The old name of "dropgitbox repo add NAME DIR".`,
		Example:    `  dropgitbox setup --repo Notes --dir ~/Notes`,
		Hidden:     true,
		Deprecated: `use "dropgitbox repo add NAME [DIR]" instead`,
		Args:       cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if repo == "" {
				abs, err := filepath.Abs(dir)
				if err != nil {
					return err
				}
				if repo = filepath.Base(abs); !server.ValidRepoName(repo) {
					return fmt.Errorf("cannot use the directory name %q as a repo name; pass --repo", repo)
				}
			}
			return o.run(a, cmd, repo, dir)
		},
	}
	cmd.Flags().StringVar(&repo, "repo", "", "sync the repo `NAME` (default: the directory's name)")
	dirFlag(cmd, &dir, ".", "sync it in `DIR`")
	o.register(cmd)
	return cmd
}

// reposCmd is the old name of "repo list".
func (a *app) reposCmd() *cobra.Command {
	var srvURL string
	cmd := &cobra.Command{
		Use:        "repos",
		Short:      "List the repos on the server (now \"repo list\")",
		Long:       `The old name of "dropgitbox repo list".`,
		Example:    `  dropgitbox repos`,
		Hidden:     true,
		Deprecated: `use "dropgitbox repo list" instead`,
		Args:       cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.repoList(cmd, srvURL)
		},
	}
	cmd.Flags().StringVar(&srvURL, "server", "", "ask the server at `URL` (config: client.server)")
	return cmd
}
