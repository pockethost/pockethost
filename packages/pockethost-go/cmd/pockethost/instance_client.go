package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/pockethost/pockethost/packages/pockethost-go/edge"
	"github.com/spf13/cobra"
	clicmdv1 "pocketone.dev/ext/contracts/cli/commands/v1"
	"pocketone.dev/ext/contracts/remote/v1/remoteclient"
)

// The instance commands (secrets, show, power, ...) change what PocketHost keeps about an instance, so they call the
// mothership and not the instance: the same routes the dashboard uses (mothership_instance_routes.go), with a PocketHost
// API token. Which instance is a remote of the project, as for deploy: --remote, else the default one.

const (
	defaultMothershipURL = "https://mothership.pockethost.io"
	// mothershipURLEnv points the instance commands at another mothership, for development and tests.
	mothershipURLEnv = "PH_MOTHERSHIP_URL"
	tokensPage       = "https://pockethost.io/account/tokens"
)

const cliTimeout = 2 * time.Minute

// instanceRecord is what the commands use of an instances record. Secrets' values are dropped as it's decoded.
type instanceRecord struct {
	ID         string         `json:"id"`
	Subdomain  string         `json:"subdomain"`
	Cname      string         `json:"cname"`
	Version    string         `json:"version"`
	Status     string         `json:"status"`
	Suspension string         `json:"suspension"`
	Power      bool           `json:"power"`
	Dev        bool           `json:"dev"`
	AutoVacuum bool           `json:"autoVacuum"`
	Secrets    secretNameList `json:"secrets"`
	Webhooks   webhookList    `json:"webhooks"`
}

// secretNameList is a secrets object's names, sorted.
type secretNameList []string

func (l *secretNameList) UnmarshalJSON(b []byte) error {
	*l = secretNameList{}
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil {
		return nil // null, or "" in a record that never had any
	}
	for k := range m {
		*l = append(*l, k)
	}
	sort.Strings(*l)
	return nil
}

// webhookList is the webhooks field with every key kept (lastFired), since a change sends the whole list back.
type webhookList []map[string]any

func (l *webhookList) UnmarshalJSON(b []byte) error {
	var hooks []map[string]any
	if json.Unmarshal(b, &hooks) != nil {
		hooks = nil // "" in a record that never had any
	}
	*l = hooks
	return nil
}

func (i *instanceRecord) off() bool { return instanceFullyOff(i.Power, i.Status) }

// instanceClient is the mothership, for one command.
type instanceClient struct {
	api    *remoteclient.Client
	remote *remoteclient.Remote // the project's remote; nil for create
	rec    *instanceRecord
}

func mothershipClient(token, source string) *remoteclient.Client {
	u := strings.TrimRight(strings.TrimSpace(os.Getenv(mothershipURLEnv)), "/")
	if u == "" {
		u = defaultMothershipURL
	}
	return &remoteclient.Client{Remote: &remoteclient.Remote{Name: "PocketHost", URL: u}, Token: token, TokenSource: source,
		HTTP: remoteclient.NewHTTPClient()}
}

func instanceURL(subdomain string) string { return "https://" + subdomain + instanceDomain }

// errNeedsToken says how to sign in to remote with a PocketHost API token.
func errNeedsToken(why, remote string) error {
	return fmt.Errorf("%s. Make an API token for the instance at %s, then run 'pockethost login %s --token-stdin' and paste it, or set %s",
		why, tokensPage, remote, tokenEnv)
}

// accountToken is the PocketHost API token for r: the one in the environment, else the saved login when it's one. The
// login of an instance's own superuser isn't a PocketHost account's, so it's never sent to the mothership.
func accountToken(r *remoteclient.Remote) (token, source string, err error) {
	if tok, src := remoteclient.EnvToken(); tok != "" {
		if strings.TrimSpace(os.Getenv(tokenEnv)) != "" {
			src = tokenEnv // applyTokenEnv copied it
		}
		return tok, src, nil
	}
	creds, err := remoteclient.LoadCredentials()
	if err != nil {
		return "", "", err
	}
	name := r.Name
	cr := creds.ByURL[r.Key()]
	switch {
	case cr == nil || cr.Token == "":
		return "", "", errNeedsToken("you're not signed in to "+name, name)
	case cr.Via == "oauth" || cr.Collection == core.CollectionNameSuperusers:
		who := ""
		if cr.Email != "" {
			who = " " + cr.Email
		}
		return "", "", errNeedsToken(fmt.Sprintf("this command needs your PocketHost account, and you're signed in to %s as the instance's own superuser%s", name, who), name)
	case !cr.Expires.IsZero() && time.Now().After(cr.Expires):
		return "", "", errNeedsToken("the saved login for "+name+" expired", name)
	}
	return cr.Token, "saved login", nil
}

// openInstance finds the instance name stands for (a remote's name or a URL; "" for the project's default remote), and
// prints it on stderr, like every command that works on a remote.
func openInstance(ctx context.Context, name string) (*instanceClient, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	p, err := remoteclient.LoadProject(wd)
	if err != nil {
		return nil, err
	}
	r, err := p.Resolve(name)
	if err != nil {
		return nil, err
	}
	token, source, err := accountToken(r)
	if err != nil {
		return nil, err
	}
	(&remoteclient.Client{Remote: r, Token: token, TokenSource: source}).PrintTarget()
	c := &instanceClient{api: mothershipClient(token, source), remote: r}
	field, value, err := c.lookupBy(ctx)
	if err != nil {
		return nil, err
	}
	c.rec, err = c.find(ctx, field, value)
	return c, err
}

// remoteOf is the remote a command's --remote names, "" for the default one.
func remoteOf(cmd *cobra.Command) (string, error) {
	name, given := clicmdv1.RemoteName(cmd.Flags())
	if cmd.Flags().Changed("remote") && !given {
		return "", fmt.Errorf("%s is the app in this folder; name a linked app", remoteclient.LocalName)
	}
	return name, nil
}

// lookupBy is the instances field that finds the remote's instance: its subdomain or id, or its custom domain.
func (c *instanceClient) lookupBy(ctx context.Context) (field, value string, err error) {
	u, err := url.Parse(c.remote.URL)
	if err != nil {
		return "", "", err
	}
	host := strings.ToLower(u.Hostname())
	if sub, ok := strings.CutSuffix(host, instanceDomain); ok && !strings.Contains(sub, ".") {
		return "subdomain", sub, nil
	}
	// A custom domain. An app on another host may have its own token saved or in P1_TOKEN, which isn't for PocketHost: ask
	// the app whether an edge serves it before the token goes to the mothership.
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := (&remoteclient.Client{Remote: c.remote}).NewRequest(ctx, http.MethodGet, "/api/health", nil)
	if err != nil {
		return "", "", err
	}
	res, err := c.api.HTTP.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("could not reach %s: %w", c.remote.URL, err)
	}
	res.Body.Close()
	if res.Header.Get(edge.HeaderEdgeName) == "" {
		return "", "", fmt.Errorf("%s isn't on PocketHost, and this command works on PocketHost instances", c.remote.URL)
	}
	return "cname", host, nil
}

func (c *instanceClient) find(ctx context.Context, field, value string) (*instanceRecord, error) {
	v, _ := json.Marshal(value) // a JSON string is a filter string
	filter := fmt.Sprintf("%s = %s", field, v)
	if field == "subdomain" && recordIDRe.MatchString(value) {
		filter += fmt.Sprintf(" || id = %s", v) // an instance is also at <id>.pockethost.io
	}
	var page struct {
		Items []*instanceRecord `json:"items"`
	}
	q := url.Values{"filter": {filter}, "perPage": {"2"}}
	if err := c.call(ctx, http.MethodGet, "/api/collections/instances/records?"+q.Encode(), nil, &page); err != nil {
		return nil, err
	}
	if len(page.Items) == 0 {
		return nil, fmt.Errorf("no instance at %s that your token can reach. Check the address, and the token's instances at %s", c.remote.URL, tokensPage)
	}
	return page.Items[0], nil
}

// all is every instance the token reaches, by name.
func (c *instanceClient) all(ctx context.Context) ([]*instanceRecord, error) {
	const perPage = 200
	var out []*instanceRecord
	for n := 1; ; n++ {
		var page struct {
			Items []*instanceRecord `json:"items"`
		}
		q := url.Values{"sort": {"subdomain,id"}, "perPage": {fmt.Sprint(perPage)}, "page": {fmt.Sprint(n)}, "skipTotal": {"1"}}
		if err := c.call(ctx, http.MethodGet, "/api/collections/instances/records?"+q.Encode(), nil, &page); err != nil {
			return nil, err
		}
		out = append(out, page.Items...)
		if len(page.Items) < perPage {
			return out, nil
		}
	}
}

// reload reads the instance again.
func (c *instanceClient) reload(ctx context.Context) error {
	var rec instanceRecord
	if err := c.call(ctx, http.MethodGet, "/api/collections/instances/records/"+url.PathEscape(c.rec.ID), nil, &rec); err != nil {
		return err
	}
	c.rec = &rec
	return nil
}

func (c *instanceClient) update(ctx context.Context, fields map[string]any) error {
	return c.call(ctx, http.MethodPut, "/api/instance/"+url.PathEscape(c.rec.ID), map[string]any{"fields": fields}, nil)
}

func (c *instanceClient) call(ctx context.Context, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, cliTimeout)
	defer cancel()
	return c.explain(method, c.api.JSON(ctx, method, path, in, out))
}

// explain turns the mothership's refusal into what to do about it.
func (c *instanceClient) explain(method string, err error) error {
	var ae *remoteclient.APIError
	if !errors.As(err, &ae) {
		return err
	}
	switch {
	case ae.Status == http.StatusUnauthorized:
		return fmt.Errorf("PocketHost refused the token in your %s: it was revoked, has expired, or isn't a PocketHost API token. Make one at %s", c.api.TokenSource, tokensPage)
	case ae.Status == http.StatusForbidden && method != http.MethodGet:
		return fmt.Errorf("your token can't change this: it's read-only, or limited to some instances. Make one with write access at %s (PocketHost said: %s)", tokensPage, ae.Message)
	}
	// a field's own message says more than "Failed to create record."
	if data, _ := ae.Body["data"].(map[string]any); len(data) > 0 {
		var msgs []string
		for _, v := range data {
			if m, _ := v.(map[string]any); m != nil {
				if s, _ := m["message"].(string); s != "" && !slices.Contains(msgs, s) {
					msgs = append(msgs, s)
				}
			}
		}
		if len(msgs) > 0 {
			sort.Strings(msgs)
			return errors.New(strings.Join(msgs, " "))
		}
	}
	return err
}
