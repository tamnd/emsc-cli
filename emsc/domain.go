package emsc

import (
	"context"
	"fmt"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

func init() { kit.Register(Domain{}) }

// Domain is the EMSC driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "emsc",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "emsc",
			Short:  "Search 1.5M+ seismic events from the European Mediterranean Seismological Centre.",
			Long: `Search 1.5M+ earthquake and seismic events from EMSC.

emsc reads from the EMSC FDSN event web service over HTTPS. No API key required.`,
			Site: Host,
			Repo: "https://github.com/tamnd/emsc-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{Name: "search", Group: "read", List: true,
		Summary: "Search seismic events (--minmag, --maxmag, --start, --end, --limit)",
		Args:    []kit.Arg{}}, searchEvents)

	kit.Handle(app, kit.OpMeta{Name: "recent", Group: "read", List: true,
		Summary: "List recent seismic events (--minmag, --limit)"}, recentEvents)

	kit.Handle(app, kit.OpMeta{Name: "count", Group: "read", Single: true,
		Summary: "Count seismic events (--minmag)"}, countEvents)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.cfg.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.cfg.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.cfg.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.http.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type searchInput struct {
	MinMag float64 `kit:"flag"         help:"minimum magnitude"`
	MaxMag float64 `kit:"flag"         help:"maximum magnitude"`
	Start  string  `kit:"flag"         help:"start date (YYYY-MM-DD)"`
	End    string  `kit:"flag"         help:"end date (YYYY-MM-DD)"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Offset int     `kit:"flag"         help:"result offset"`
	Client *Client `kit:"inject"`
}

type recentInput struct {
	MinMag float64 `kit:"flag"         help:"minimum magnitude (default 1.0)"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

type countInput struct {
	MinMag float64 `kit:"flag"  help:"minimum magnitude"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func searchEvents(ctx context.Context, in searchInput, emit func(*Event) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	events, err := in.Client.SearchEvents(ctx, in.MinMag, in.MaxMag, in.Start, in.End, limit, in.Offset)
	if err != nil {
		return err
	}
	for _, e := range events {
		if err := emit(e); err != nil {
			return err
		}
	}
	return nil
}

func recentEvents(ctx context.Context, in recentInput, emit func(*Event) error) error {
	minMag := in.MinMag
	if minMag <= 0 {
		minMag = 1.0
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	events, err := in.Client.SearchEvents(ctx, minMag, 0, "", "", limit, 0)
	if err != nil {
		return err
	}
	for _, e := range events {
		if err := emit(e); err != nil {
			return err
		}
	}
	return nil
}

func countEvents(ctx context.Context, in countInput, emit func(*EventCount) error) error {
	n, err := in.Client.GetCount(ctx, in.MinMag)
	if err != nil {
		return err
	}
	return emit(&EventCount{Total: n})
}

// --- URI driver ---

// Classify turns a bare event id or EMSC URL into (type, id).
func (Domain) Classify(input string) (string, string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", errs.Usage("empty EMSC reference")
	}
	return "event", input, nil
}

// Locate returns the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "event":
		return fmt.Sprintf("https://www.seismicportal.eu/eventdetails.html?unid=%s", id), nil
	default:
		return "", errs.Usage("emsc has no resource type %q", uriType)
	}
}
