package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"
	"pocketone.dev/ext/contracts/remote/v1/remoteclient"
)

// maxSecretInput is the most `secrets set` reads from stdin (the secrets field holds 2 MB in all).
const maxSecretInput = 1 << 20

func secretsCommand() *cobra.Command {
	group := groupCommand("secrets", "Lists, sets and removes a PocketHost instance's secrets (environment variables)")
	group.AddCommand(
		instanceCommand(&cobra.Command{
			Use: "list", Aliases: []string{"ls"}, Short: "Lists the names of the instance's secrets, never their values",
			Args: cobra.NoArgs,
		}, func(cmd *cobra.Command, _ []string, open openFunc) error {
			c, err := open()
			if err != nil {
				return err
			}
			if len(c.rec.Secrets) == 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "%s has no secrets.\n", c.rec.Subdomain)
			}
			for _, n := range c.rec.Secrets {
				fmt.Fprintln(cmd.OutOrStdout(), n)
			}
			return nil
		}),
		instanceCommand(&cobra.Command{
			Use: "set <NAME>...", Short: "Adds or changes secrets; the others stay as they are",
			Long: "Adds or changes secrets and leaves the others as they are. With just a name, it asks for the value without " +
				"showing it, or reads the value from stdin when that's a pipe or a file (one line break at the end is dropped). " +
				"NAME=value works too, but the value then ends up in your shell's history.\n\n" +
				"A running instance restarts with the change within a few seconds.",
			Example: "  pockethost secrets set STRIPE_KEY\n" +
				"  printf %s \"$STRIPE_KEY\" | pockethost secrets set STRIPE_KEY --remote=prod\n" +
				"  pockethost secrets set APPLE_KEY < AuthKey.p8",
			Args: cobra.MinimumNArgs(1),
		}, func(cmd *cobra.Command, args []string, open openFunc) error {
			patch, ask, err := parseSecretArgs(args)
			if err != nil {
				return err
			}
			in := cmd.InOrStdin()
			terminal := remoteclient.IsTerminal(in)
			if !terminal && len(ask) > 1 {
				return fmt.Errorf("stdin holds one value, and %s need one each: set them one at a time", strings.Join(ask, " and "))
			}
			if !terminal && len(ask) == 1 {
				v, err := readSecret(in, ask[0])
				if err != nil {
					return err
				}
				patch[ask[0]] = &v
			}
			c, err := open()
			if err != nil {
				return err
			}
			if terminal {
				for _, name := range ask {
					v, err := promptHidden(cmd, in, "Value for "+name+": ")
					if err != nil {
						return err
					}
					if v == "" {
						return fmt.Errorf("no value given for %s, so nothing changed", name)
					}
					patch[name] = &v
				}
			}
			if err := c.update(cmd.Context(), map[string]any{"secretsPatch": patch}); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Set %s on %s. %s\n", strings.Join(sortedKeys(patch), ", "), c.rec.Subdomain, c.whenSecretsApply())
			return nil
		}),
		instanceCommand(&cobra.Command{
			Use: "unset <NAME>...", Aliases: []string{"rm"}, Short: "Removes secrets; the others stay as they are",
			Long: "Removes secrets and leaves the others as they are. A running instance restarts with the change within a few seconds.",
			Args: cobra.MinimumNArgs(1),
		}, func(cmd *cobra.Command, args []string, open openFunc) error {
			c, err := open()
			if err != nil {
				return err
			}
			patch := map[string]*string{}
			for _, n := range args {
				if slices.Contains(c.rec.Secrets, n) {
					patch[n] = nil
				} else {
					fmt.Fprintf(cmd.ErrOrStderr(), "%s has no secret named %s.\n", c.rec.Subdomain, n)
				}
			}
			if len(patch) == 0 {
				return nil
			}
			if err := c.update(cmd.Context(), map[string]any{"secretsPatch": patch}); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Removed %s from %s. %s\n", strings.Join(sortedKeys(patch), ", "), c.rec.Subdomain, c.whenSecretsApply())
			return nil
		}),
	)
	return group
}

// parseSecretArgs reads `secrets set`'s arguments: NAME=value into patch, a bare NAME into ask. A refused argument isn't
// repeated in the error, since it may hold a value.
func parseSecretArgs(args []string) (patch map[string]*string, ask []string, err error) {
	patch = map[string]*string{}
	seen := map[string]bool{}
	for i, a := range args {
		name, value, given := strings.Cut(a, "=")
		if !secretKeyRe.MatchString(name) {
			return nil, nil, fmt.Errorf("argument %d isn't a secret's name: use A-Z, 0-9 and _, starting with a letter", i+1)
		}
		if seen[name] {
			return nil, nil, fmt.Errorf("%s is there twice", name)
		}
		seen[name] = true
		if given {
			patch[name] = &value
		} else {
			ask = append(ask, name)
		}
	}
	return patch, ask, nil
}

// readSecret reads a value from a pipe or a file. An empty one is an error: in CI it's usually a variable that isn't set.
func readSecret(in io.Reader, name string) (string, error) {
	b, err := io.ReadAll(io.LimitReader(in, maxSecretInput+1))
	if err != nil {
		return "", err
	}
	if len(b) > maxSecretInput {
		return "", errors.New("the value on stdin is over 1 MB")
	}
	v := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if v == "" {
		return "", fmt.Errorf("no value for %s on stdin, so nothing changed (%s= sets an empty one)", name, name)
	}
	return v, nil
}

// promptHidden asks on stderr for a value that isn't shown as it's typed. in is a terminal.
func promptHidden(cmd *cobra.Command, in io.Reader, prompt string) (string, error) {
	f, ok := in.(*os.File)
	if !ok {
		return "", errors.New("no terminal to ask in")
	}
	fd := int(f.Fd())
	if state, err := term.GetState(fd); err == nil { // Ctrl-C while it's hidden: the terminal shows typing again
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, os.Interrupt)
		done := make(chan struct{})
		defer func() { signal.Stop(stop); close(done) }()
		go func() {
			select {
			case <-stop:
				_ = term.Restore(fd, state)
				fmt.Fprintln(cmd.ErrOrStderr())
				os.Exit(130)
			case <-done:
			}
		}()
	}
	fmt.Fprint(cmd.ErrOrStderr(), prompt)
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(cmd.ErrOrStderr())
	return string(b), err
}

func (c *instanceClient) whenSecretsApply() string {
	if !c.rec.Power {
		return "It's powered off, so the change applies when you power it on."
	}
	return "It restarts with the change within a few seconds."
}
