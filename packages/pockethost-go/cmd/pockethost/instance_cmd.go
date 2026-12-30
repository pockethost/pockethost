package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/pockethost/pockethost/packages/pockethost-go/edge"
	"github.com/spf13/cobra"
	clicmdv1 "pocketone.dev/ext/contracts/cli/commands/v1"
	"pocketone.dev/ext/contracts/remote/v1/remoteclient"
)

// instanceCommands are the commands for managing an instance (instance_client.go says how they work).
func instanceCommands() []*cobra.Command {
	return []*cobra.Command{createCommand(), deleteCommand(), domainCommand(), listCommand(), powerCommand(), renameCommand(), secretsCommand(),
		showCommand(), webhooksCommand()}
}

// openFunc finds the command's instance. A command calls it after it has checked its arguments.
type openFunc func() (*instanceClient, error)

// instanceCommand gives cmd the --remote flag and has it run on the instance that names.
func instanceCommand(cmd *cobra.Command, run func(cmd *cobra.Command, args []string, open openFunc) error) *cobra.Command {
	clicmdv1.RemoteFlag(cmd)
	cmd.Flags().Lookup("remote").Usage = "the instance: a linked remote's `name` (--remote=prod) or a URL; without it, the project's default remote"
	cmd.SilenceUsage = true
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		name, err := remoteOf(cmd)
		if err != nil {
			return err
		}
		if cmd.Flags().Changed("remote") && name == "" {
			if err := strayRemote(args); err != nil {
				return err
			}
		}
		return run(cmd, args, func() (*instanceClient, error) { return openInstance(cmd.Context(), name) })
	}
	return cmd
}

// strayRemote catches `--remote prod`, which reads as the default remote and an argument.
func strayRemote(args []string) error {
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	p, err := remoteclient.LoadProject(wd)
	if err != nil {
		return err
	}
	for _, a := range args {
		if p.Get(a) != nil || strings.Contains(a, "://") {
			return fmt.Errorf("write --remote=%s", a)
		}
	}
	return nil
}

// groupCommand only holds the commands under it.
func groupCommand(name, short string) *cobra.Command {
	return &cobra.Command{Use: name, Short: short, SilenceUsage: true, RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return fmt.Errorf("unknown command %q: run 'pockethost %s --help'", args[0], name)
		}
		return cmd.Help()
	}}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// flag names the instance in a command to run next.
func (c *instanceClient) flag() string { return " --remote=" + c.remote.Name }

// ---------------------------------------------------------------------------------------------------------------
// list, show, power

func listCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "Lists your PocketHost instances: name, power, version and address",
		Long: "Lists the instances your PocketHost API token reaches: name, power, version and address. It uses the token in " + tokenEnv +
			", the one saved for the project's default remote, or one you paste when asked. A read-only token is enough.",
		Args: cobra.NoArgs, SilenceUsage: true,
	}
	asJSON := cmd.Flags().Bool("json", false, "print JSON")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		p, err := remoteclient.LoadProject(wd)
		if err != nil {
			return err
		}
		token, source, err := projectToken(cmd, p, "a PocketHost API token")
		if err != nil {
			return err
		}
		c := &instanceClient{api: mothershipClient(token, source)}
		recs, err := c.all(cmd.Context())
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if *asJSON {
			views := make([]map[string]any, 0, len(recs))
			for _, r := range recs {
				views = append(views, r.view())
			}
			b, err := json.MarshalIndent(views, "", "  ")
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(out, string(b))
			return err
		}
		if len(recs) == 0 {
			fmt.Fprintln(cmd.ErrOrStderr(), "Your token reaches no instances.")
			return nil
		}
		w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "NAME\tPOWER\tVERSION\tADDRESS")
		for _, r := range recs {
			address := instanceURL(r.Subdomain)
			if r.Cname != "" {
				address = "https://" + r.Cname
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", r.Subdomain, r.powerText(), r.Version, address)
		}
		return w.Flush()
	}
	return cmd
}

func showCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "show", Short: "Shows a PocketHost instance: power, addresses, version, settings, webhooks and the names of its secrets", Args: cobra.NoArgs}
	asJSON := cmd.Flags().Bool("json", false, "print JSON")
	return instanceCommand(cmd, func(cmd *cobra.Command, _ []string, open openFunc) error {
		c, err := open()
		if err != nil {
			return err
		}
		if *asJSON {
			b, err := json.MarshalIndent(c.rec.view(), "", "  ")
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), string(b))
			return err
		}
		return c.rec.print(cmd.OutOrStdout())
	})
}

// view is what `show --json` prints.
func (i *instanceRecord) view() map[string]any {
	hooks := make([]map[string]any, 0, len(i.Webhooks))
	for _, w := range i.Webhooks {
		hooks = append(hooks, map[string]any{"endpoint": w["endpoint"], "schedule": w["value"]})
	}
	return map[string]any{"id": i.ID, "name": i.Subdomain, "url": instanceURL(i.Subdomain), "domain": i.Cname, "version": i.Version,
		"power": i.Power, "status": i.Status, "suspension": i.Suspension, "dev": i.Dev, "autoVacuum": i.AutoVacuum,
		"secretNames": append([]string{}, i.Secrets...), "webhooks": hooks}
}

// powerText is "off", or on with what the instance is doing: "on (running)".
func (i *instanceRecord) powerText() string {
	if !i.Power && i.off() {
		return "off"
	}
	status := strings.ToLower(i.Status)
	if status == "" {
		status = "idle"
	}
	return onOff(i.Power) + " (" + status + ")"
}

func (i *instanceRecord) print(out io.Writer) error {
	or := func(s, none string) string {
		if s == "" {
			return none
		}
		return s
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	row := func(k, v string) { fmt.Fprintf(w, "%s\t%s\n", k, v) }
	row("Name", i.Subdomain)
	row("ID", i.ID)
	row("Power", i.powerText())
	if i.Suspension != "" {
		row("Suspended", i.Suspension)
	}
	row("URL", instanceURL(i.Subdomain))
	row("Admin", instanceURL(i.Subdomain)+"/_/")
	row("Custom domain", or(i.Cname, "none"))
	row("Version", or(i.Version, "unknown"))
	row("Dev mode", onOff(i.Dev))
	row("Auto-vacuum", onOff(i.AutoVacuum))
	row("Secrets", or(strings.Join(i.Secrets, ", "), "none"))
	if len(i.Webhooks) == 0 {
		row("Webhooks", "none")
	}
	for n, h := range i.Webhooks {
		label := ""
		if n == 0 {
			label = "Webhooks"
		}
		row(label, fmt.Sprintf("%v  %v", h["value"], h["endpoint"]))
	}
	return w.Flush()
}

// powerPoll is how often `power off --wait` looks, and powerWait how long.
var powerPoll, powerWait = 2 * time.Second, 2 * time.Minute

func powerCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "power <on|off>", Short: "Powers a PocketHost instance on or off", Args: cobra.ExactArgs(1), ValidArgs: []string{"on", "off"}}
	wait := cmd.Flags().Bool("wait", false, "with off: wait until the instance has stopped")
	return instanceCommand(cmd, func(cmd *cobra.Command, args []string, open openFunc) error {
		if args[0] != "on" && args[0] != "off" {
			return errors.New("write power on or power off")
		}
		on, out := args[0] == "on", cmd.OutOrStdout()
		c, err := open()
		if err != nil {
			return err
		}
		if c.rec.Power == on && (on || c.rec.off()) {
			fmt.Fprintf(out, "%s is already %s.\n", c.rec.Subdomain, args[0])
			return nil
		}
		if c.rec.Power != on {
			if err := c.update(cmd.Context(), map[string]any{"power": on}); err != nil {
				return err
			}
		}
		switch {
		case on:
			fmt.Fprintf(out, "%s is on. It starts on its next request: %s\n", c.rec.Subdomain, instanceURL(c.rec.Subdomain))
		case !*wait:
			fmt.Fprintf(out, "%s is powering off.\n", c.rec.Subdomain)
		default:
			if err := c.waitOff(cmd.Context()); err != nil {
				return err
			}
			fmt.Fprintf(out, "%s is off.\n", c.rec.Subdomain)
		}
		return nil
	})
}

func (c *instanceClient) waitOff(ctx context.Context) error {
	for end := time.Now().Add(powerWait); ; {
		if err := c.reload(ctx); err != nil {
			return err
		}
		if c.rec.off() {
			return nil
		}
		if time.Now().After(end) {
			return fmt.Errorf("%s hasn't stopped after %s (status: %s)", c.rec.Subdomain, powerWait, c.rec.Status)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(powerPoll):
		}
	}
}

// ---------------------------------------------------------------------------------------------------------------
// rename, create, delete

func renameCommand() *cobra.Command {
	return instanceCommand(&cobra.Command{
		Use: "rename <new-name>", Short: "Changes a PocketHost instance's name, and so its address",
		Long: "Changes an instance's name, and so its address: https://<new-name>.pockethost.io. The old address stops working and " +
			"anyone can take the old name. A running instance restarts. The project's remotes that use the old address, and " +
			"your saved login, move to the new one.",
		Args: cobra.ExactArgs(1),
	}, func(cmd *cobra.Command, args []string, open openFunc) error {
		name, out := args[0], cmd.OutOrStdout()
		if msg := instanceNameError(name); msg != "" {
			return errors.New(msg)
		}
		c, err := open()
		if err != nil {
			return err
		}
		old := c.rec.Subdomain
		if name == old {
			fmt.Fprintf(out, "%s already has that name.\n", old)
			return nil
		}
		if err := c.update(cmd.Context(), map[string]any{"subdomain": name}); err != nil {
			return err
		}
		fmt.Fprintf(out, "Renamed %s to %s: %s\n", old, name, instanceURL(name))
		if err := moveRemotes(out, instanceURL(old), instanceURL(name)); err != nil {
			return fmt.Errorf("the instance is renamed, but this project still has its old address: %w", err)
		}
		return nil
	})
}

// moveRemotes points the project's remotes at oldURL to newURL, and moves the saved login.
func moveRemotes(out io.Writer, oldURL, newURL string) error {
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	p, err := remoteclient.LoadProject(wd)
	if err != nil {
		return err
	}
	var moved []string
	for _, n := range sortedKeys(p.Remotes) {
		if p.Remotes[n].URL == oldURL {
			p.Remotes[n].URL = newURL
			moved = append(moved, n)
		}
	}
	if len(moved) > 0 {
		if err := p.Save(); err != nil {
			return err
		}
		fmt.Fprintf(out, "Updated %s in .pocketbase/remotes.json.\n", strings.Join(moved, ", "))
	}
	for _, n := range sortedKeys(p.Local) {
		if p.Local[n].URL == oldURL {
			fmt.Fprintf(out, "%s in .pocketbase/remotes.local.json still has the old address: change it to %s.\n", n, newURL)
		}
	}
	creds, err := remoteclient.LoadCredentials()
	if err != nil {
		return err
	}
	cr := creds.ByURL[oldURL]
	if cr == nil {
		return nil
	}
	delete(creds.ByURL, oldURL)
	if cr.Via == "oauth" { // it renews itself at the old address
		remote := newURL
		if len(moved) > 0 {
			remote = moved[0]
		}
		fmt.Fprintf(out, "Sign in again: run 'pockethost login %s'.\n", remote)
	} else {
		creds.ByURL[newURL] = cr
	}
	return creds.Save()
}

func createCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use: "create [name]", Short: "Creates a PocketHost instance",
		Long: "Creates an instance at https://<name>.pockethost.io; without a name, it gets a free one. It counts toward your plan. " +
			"It needs a PocketHost API token with write access to all instances: the one in " + tokenEnv + ", the one saved for the " +
			"project's default remote, or one you paste when asked.",
		Args: cobra.MaximumNArgs(1), SilenceUsage: true,
	}
	region := cmd.Flags().String("region", "", "the region's short code, such as fra (default "+defaultRegion+"; see https://pockethost.io/docs/regions)")
	link := cmd.Flags().Bool("link", false, "link this folder to the new instance, as its default remote")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		name := ""
		if len(args) > 0 {
			name = args[0]
			if msg := instanceNameError(name); msg != "" {
				return errors.New(msg)
			}
		}
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		p, err := remoteclient.LoadProject(wd)
		if err != nil {
			return err
		}
		if *link && p.Get(remoteclient.DefaultName) != nil {
			return fmt.Errorf("this project already has a remote named %s. Create the instance without --link, then link it with 'pockethost link <url> --name <name>'", remoteclient.DefaultName)
		}
		token, source, err := projectToken(cmd, p, "a PocketHost API token with write access to all instances")
		if err != nil {
			return err
		}
		c := &instanceClient{api: mothershipClient(token, source)}
		if name == "" {
			var free struct {
				Name any `json:"instanceName"`
			}
			if err := c.call(ctx, http.MethodGet, "/api/signup", nil, &free); err != nil {
				return err
			}
			name, _ = free.Name.(string)
			if name == "" {
				return errors.New("PocketHost suggested no name; give one: pockethost create <name>")
			}
		}
		var made struct {
			Instance instanceRecord `json:"instance"`
		}
		body := map[string]any{"subdomain": name, "region": *region}
		if err := c.call(ctx, http.MethodPost, "/api/instance", body, &made); err != nil {
			return err
		}
		out, address := cmd.OutOrStdout(), instanceURL(made.Instance.Subdomain)
		fmt.Fprintf(out, "Created %s: %s\n", made.Instance.Subdomain, address)
		if !*link {
			return nil
		}
		r, err := p.Add(remoteclient.DefaultName, address)
		if err != nil {
			return err
		}
		p.Default = r.Name
		if err := p.Save(); err != nil {
			return err
		}
		if source != tokenEnv && source != remoteclient.EnvVar("TOKEN") {
			err = remoteclient.SaveLogin(&remoteclient.Client{Remote: r}, &remoteclient.LoginResult{Credential: &remoteclient.Credential{
				Token: token, Via: "token", Collection: "users", Created: time.Now().UTC()}})
			if err != nil {
				return err
			}
		}
		fmt.Fprintf(out, "Linked %s → %s\n", r.Name, r.URL)
		return nil
	}
	return cmd
}

// projectToken is the token for a command that isn't about one instance: the one in the environment, else the one saved
// for the project's default remote, else it asks for one. need says what kind of token.
func projectToken(cmd *cobra.Command, p *remoteclient.Project, need string) (token, source string, err error) {
	r, err := p.Resolve("")
	if err != nil {
		r = &remoteclient.Remote{Name: remoteclient.DefaultName} // no remote: only the environment has one
	}
	if token, source, err = accountToken(r); err == nil {
		return token, source, nil
	}
	need += ", from " + tokensPage
	in := cmd.InOrStdin()
	if !remoteclient.IsTerminal(in) {
		return "", "", fmt.Errorf("set %s to %s", tokenEnv, need)
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "This needs %s.\n", need)
	token, err = promptHidden(cmd, in, "Paste the token: ")
	if token = strings.TrimSpace(token); err == nil && token == "" {
		err = errors.New("no token given")
	}
	return token, "pasted token", err
}

func deleteCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use: "delete <remote>", Short: "Deletes a PocketHost instance and all its data",
		Long: "Deletes the instance you name, a linked remote or a URL, and all its data. Power it off first. It asks you to type the " +
			"instance's name; --yes skips that.",
		Example: "  pockethost delete staging\n  pockethost delete https://my-instance.pockethost.io",
		Args:    cobra.ExactArgs(1), SilenceUsage: true,
	}
	yes := cmd.Flags().Bool("yes", false, "delete it without asking")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if args[0] == "" { // an unset variable in a script; not the default remote
			return errors.New("name the instance to delete")
		}
		c, err := openInstance(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		name := c.rec.Subdomain
		if !c.rec.off() {
			return fmt.Errorf("%s must be off first: run 'pockethost power off%s --wait'", name, c.flag())
		}
		if !*yes {
			in := cmd.InOrStdin()
			if !remoteclient.IsTerminal(in) {
				return fmt.Errorf("pass --yes to delete %s", name)
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "This deletes %s and all its data. Type its name to confirm: ", name)
			line, err := bufio.NewReader(in).ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			if strings.TrimSpace(line) != name {
				return errors.New("that isn't its name, so nothing was deleted")
			}
		}
		if err := c.call(cmd.Context(), http.MethodDelete, "/api/instance/"+url.PathEscape(c.rec.ID), nil, nil); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Deleted %s.\n", name)
		if c.remote.Name != c.remote.URL {
			fmt.Fprintf(cmd.OutOrStdout(), "The project still lists it: run 'pockethost unlink %s'.\n", c.remote.Name)
		}
		return nil
	}
	return cmd
}

// ---------------------------------------------------------------------------------------------------------------
// domain, webhooks

var domainRe = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$`)

func domainCommand() *cobra.Command {
	group := groupCommand("domain", "Sets or clears a PocketHost instance's custom domain")
	group.AddCommand(
		instanceCommand(&cobra.Command{
			Use: "set <domain>", Short: "Serves the instance at a custom domain too",
			Long: "Serves the instance at a custom domain too, in place of the one it has. Make a CNAME record for the domain that points " +
				"to <instance>.pockethost.io first.",
			Args: cobra.ExactArgs(1),
		}, func(cmd *cobra.Command, args []string, open openFunc) error {
			domain := strings.ToLower(strings.TrimSpace(args[0]))
			if !domainRe.MatchString(domain) {
				return fmt.Errorf("%q isn't a domain name, such as api.example.com", args[0])
			}
			c, err := open()
			if err != nil {
				return err
			}
			if err := c.update(cmd.Context(), map[string]any{"cname": domain}); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s uses https://%s. Its DNS needs a CNAME record that points to %s%s; the certificate can take a few minutes after that.\n",
				c.rec.Subdomain, domain, c.rec.Subdomain, instanceDomain)
			return nil
		}),
		instanceCommand(&cobra.Command{Use: "clear", Short: "Stops serving the instance at its custom domain", Args: cobra.NoArgs},
			func(cmd *cobra.Command, _ []string, open openFunc) error {
				c, err := open()
				if err != nil {
					return err
				}
				if c.rec.Cname == "" {
					fmt.Fprintf(cmd.OutOrStdout(), "%s has no custom domain.\n", c.rec.Subdomain)
					return nil
				}
				if err := c.update(cmd.Context(), map[string]any{"cname": ""}); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s no longer uses %s.\n", c.rec.Subdomain, c.rec.Cname)
				return nil
			}),
	)
	return group
}

func webhooksCommand() *cobra.Command {
	group := groupCommand("webhooks", "Lists, adds and removes a PocketHost instance's webhooks (scheduled calls to a path on it)")
	group.AddCommand(
		instanceCommand(&cobra.Command{Use: "list", Aliases: []string{"ls"}, Short: "Lists the instance's webhooks: schedule and path", Args: cobra.NoArgs},
			func(cmd *cobra.Command, _ []string, open openFunc) error {
				c, err := open()
				if err != nil {
					return err
				}
				if len(c.rec.Webhooks) == 0 {
					fmt.Fprintf(cmd.ErrOrStderr(), "%s has no webhooks.\n", c.rec.Subdomain)
				}
				for _, h := range c.rec.Webhooks {
					fmt.Fprintf(cmd.OutOrStdout(), "%v  %v\n", h["value"], h["endpoint"])
				}
				return nil
			}),
		instanceCommand(&cobra.Command{
			Use: "add <path> <schedule>", Short: "Adds a webhook, or changes the schedule of the one for that path",
			Long:    "Adds a webhook: PocketHost calls the path on the instance on a cron schedule, in UTC. A path that has one already gets the new schedule.",
			Example: "  pockethost webhooks add /api/cron/nightly \"0 3 * * *\"",
			Args:    cobra.ExactArgs(2),
		}, func(cmd *cobra.Command, args []string, open openFunc) error {
			path, schedule := args[0], strings.TrimSpace(args[1])
			if u, err := url.Parse(path); err != nil || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || u.Host != "" {
				return fmt.Errorf("%q isn't a path on the instance, such as /api/cron/nightly", path)
			}
			if err := edge.CheckSchedule(schedule); err != nil {
				return fmt.Errorf("%q isn't a cron schedule, such as \"0 3 * * *\" (put it in quotes): %w", schedule, err)
			}
			c, err := open()
			if err != nil {
				return err
			}
			hooks, found := append([]map[string]any{}, c.rec.Webhooks...), false
			for _, h := range hooks {
				if h["endpoint"] == path {
					h["value"], found = schedule, true // its last run stays
				}
			}
			if !found {
				hooks = append(hooks, map[string]any{"endpoint": path, "value": schedule})
			}
			if err := c.update(cmd.Context(), map[string]any{"webhooks": hooks}); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "PocketHost calls %s on %s at \"%s\" (UTC).\n", path, c.rec.Subdomain, schedule)
			return nil
		}),
		instanceCommand(&cobra.Command{Use: "rm <path>", Aliases: []string{"remove"}, Short: "Removes the webhook for a path", Args: cobra.ExactArgs(1)},
			func(cmd *cobra.Command, args []string, open openFunc) error {
				c, err := open()
				if err != nil {
					return err
				}
				hooks := []map[string]any{} // never nil: the mothership reads null as "no change"
				for _, h := range c.rec.Webhooks {
					if h["endpoint"] != args[0] {
						hooks = append(hooks, h)
					}
				}
				if len(hooks) == len(c.rec.Webhooks) {
					return fmt.Errorf("%s has no webhook for %s", c.rec.Subdomain, args[0])
				}
				if err := c.update(cmd.Context(), map[string]any{"webhooks": hooks}); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Removed the webhook for %s from %s.\n", args[0], c.rec.Subdomain)
				return nil
			}),
	)
	return group
}
