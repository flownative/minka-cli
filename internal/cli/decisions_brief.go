package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/flownative/minka-cli/internal/richtext"
	"github.com/spf13/cobra"
)

const decisionBriefHelp = `--brief keeps the text to what an agent looks a decision up for: a line with
the short identifier, the status and the sentence, then the reason, who
decided and the decisions that took its place, without addresses, IDs of
people or comments. --body adds the body as Markdown. The brief text is the
output also where standard output is no terminal, failures on standard
error; with --json or --quiet every field is handed over as without --brief.`

// decisionsSearchLimitMax bounds --limit of decisions search, as with --json
// or --quiet each decision kept is read with a request of its own.
const decisionsSearchLimitMax = 100

// decisionsLeft says what a decisions search left behind the decisions kept.
type decisionsLeft int

const (
	noDecisionsLeft decisionsLeft = iota
	moreDecisionsLeft
	// deepestPageReached: the search stopped at the deepest page Minka serves,
	// and what lies behind it is unknown.
	deepestPageReached
)

// textUnlessAsked makes the text the output of a brief form wherever it is
// written, unless --json or --quiet asks for the data.
func (a *app) textUnlessAsked() {
	if !a.jsonFlag && !a.quietFlag {
		a.bytesAreTheOutput = true
	}
}

// readDecisions reads every decision named before anything is shown, so that
// one that cannot be read leaves no half answer behind.
func (s *session) readDecisions(a *app, names []string) ([]api.Result[api.Decision], error) {
	decisions := make([]api.Result[api.Decision], 0, len(names))
	for _, name := range names {
		decision, err := s.readDecision(a.ctx, name)
		if err != nil {
			return nil, err
		}
		decisions = append(decisions, decision)
	}
	return decisions, nil
}

// showDecisions answers decisions show for several decisions: their data as
// a list, the text one after the other.
func (a *app) showDecisions(decisions []api.Result[api.Decision], brief, body bool) error {
	if len(decisions) == 1 && !brief {
		d := decisions[0]
		return a.ok(decisionSuccess(d, decisionSummary(d.Value), nil, func(w io.Writer) { renderDecision(w, d.Value) }))
	}
	var data any = decisions[0].Raw
	if len(decisions) > 1 {
		raws := make([]any, 0, len(decisions))
		for _, d := range decisions {
			raws = append(raws, d.Raw)
		}
		data = raws
	}
	return a.ok(success{
		data:    data,
		summary: plural(len(decisions), "decision", "decisions"),
		text: func(w io.Writer) {
			for i, d := range decisions {
				if i > 0 {
					fmt.Fprintln(w)
				}
				if brief {
					renderDecisionBrief(w, d.Value, body)
				} else {
					renderDecision(w, d.Value)
				}
			}
		},
	})
}

// renderDecisionBrief writes a decision in as few tokens as it can be
// understood in.
func renderDecisionBrief(w io.Writer, d api.Decision, body bool) {
	fmt.Fprintln(w, decisionBriefLine(d.ID, d.ShortID, d.Status.Name, d.Archived, d.Title))
	if d.Reason != nil && *d.Reason != "" {
		fmt.Fprintf(w, "Reason: %s\n", oneLine(*d.Reason))
	}
	var deciders []string
	for _, decider := range d.DecidedBy {
		switch {
		case decider.Person != nil:
			deciders = append(deciders, decider.Person.Name)
		case decider.Name != nil:
			deciders = append(deciders, *decider.Name)
		}
	}
	if len(deciders) > 0 {
		fmt.Fprintf(w, "Decided by: %s\n", strings.Join(deciders, ", "))
	}
	for _, later := range []struct {
		label string
		links []api.DecisionLink
	}{{"Superseded by", d.SupersededBy}, {"Revoked by", d.RevokedBy}} {
		for _, link := range later.links {
			fmt.Fprintf(w, "%s: %s\n", later.label, briefName(link.ID, link.ShortID))
		}
	}
	if !body {
		return
	}
	if text := richtext.ToMarkdown(firstNonEmpty(d.BodySource, d.Body)); text != "" {
		fmt.Fprintf(w, "\n%s\n", text)
	}
}

// decisionBriefLine is the one line a decision is named by in the brief
// forms: identifier, status in brackets, sentence.
func decisionBriefLine(id string, shortID *string, status string, archived bool, title string) string {
	if archived {
		status += ", archived"
	}
	return fmt.Sprintf("%s [%s] %s", briefName(id, shortID), status, title)
}

// briefName is the short identifier of a decision, or its ID where its tool
// has not numbered it.
func briefName(id string, shortID *string) string {
	if shortID == nil || *shortID == "" {
		return id
	}
	return *shortID
}

func (a *app) newDecisionsSearchCmd() *cobra.Command {
	var limit int

	cmd := &cobra.Command{
		Use:   "search <toolId> <term> [<term>...]",
		Short: "Search the decisions of a tool, one line per decision found",
		Long: `Searches the decisions of a tool with Minka's search: their sentences,
reasons, bodies and comments. Several words are one term, read as by
"minka search". Each decision found is one line: its short identifier, its
status in brackets and its sentence, archived marked as such; a decision
found by its sentence and by a comment is listed once. Drafts and the trash
are never found. The lines are the output also where standard output is no
terminal; --json and --quiet hand over the decisions found with every field.

Minka searches the decisions of the tool's area; the command keeps those of
the tool, reading page after page until it has --limit decisions, 25 unless
given and at most 100. A line takes what the search tells of a decision;
one found by its comments alone is read for its status, and with --json
or --quiet each one kept is read for every field. Where more are left, a
notice says so: raise --limit or sharpen the term. Where the search stops at
the deepest page Minka serves, a notice says that more may lie behind it:
sharpen the term.`,
		Example: `  minka decisions search 0199... tent
  minka decisions search 0199... '"site plan"' --limit 10`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) < 2 {
				return usageErrorf(cmd, "missing %s", strings.Join([]string{"toolId", "term"}[len(args):], " and "))
			}
			return requireID(cmd, "toolId", &args[0])
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			term := strings.TrimSpace(strings.Join(args[1:], " "))
			if term == "" {
				return usageErrorf(cmd, "the term is empty; name what to look for")
			}
			if limit < 1 || limit > decisionsSearchLimitMax {
				return usageErrorf(cmd, "--limit is a number of decisions between 1 and %d, not %d: with --json or --quiet each one is read with a request of its own; sharpen the term instead", decisionsSearchLimitMax, limit)
			}
			a.textUnlessAsked()
			s, err := a.session()
			if err != nil {
				return err
			}
			tool, err := s.client.DecisionsTool(a.ctx, args[0])
			if err != nil {
				return decisionsToolRefusal(s, err)
			}
			found, left, err := s.decisionsFound(a, tool.Value, term, limit, a.jsonFlag || a.quietFlag)
			if err != nil {
				return err
			}
			var notices []string
			switch left {
			case moreDecisionsLeft:
				notices = append(notices, fmt.Sprintf("there are more decisions than the %d shown: raise --limit or sharpen the term", limit))
			case deepestPageReached:
				notices = append(notices, "the search stopped at the deepest page Minka serves, and more decisions may lie behind it: sharpen the term")
			}
			raws := make([]any, 0, len(found))
			for _, d := range found {
				raws = append(raws, d.Raw)
			}
			return a.ok(success{
				data:    raws,
				summary: plural(len(found), "decision", "decisions") + " found in " + tool.Value.Title,
				notices: notices,
				breadcrumbs: []Breadcrumb{
					{Action: "show", Cmd: "minka decisions show <decisionId>... --brief", Description: "Read the decisions found"},
				},
				text: func(w io.Writer) {
					if len(found) == 0 {
						fmt.Fprintln(w, "No decisions found.")
						return
					}
					for _, d := range found {
						v := d.Value
						fmt.Fprintln(w, decisionBriefLine(v.ID, v.ShortID, v.Status.Name, v.Archived, v.Title))
					}
				},
			})
		},
	}
	cmd.Flags().IntVar(&limit, "limit", api.SearchPageSize, fmt.Sprintf("Number of decisions to show, at most %d", decisionsSearchLimitMax))
	return cmd
}

// decisionsFound searches the area of a tool for decisions and keeps up to
// limit of the tool's, each once, and says what the search left behind them.
// A decision is told from its hits, one request per page; it is read in full
// where full asks for every field or where its hits, comments alone, lack its
// status (C-235).
func (s *session) decisionsFound(a *app, tool api.Tool, term string, limit int, full bool) ([]api.Result[api.Decision], decisionsLeft, error) {
	query := api.SearchQuery{Term: term, Kinds: []string{"decisions"}, AreaID: tool.AreaID}
	kept := map[string]*api.SearchHit{}
	var order []string
	left := noDecisionsLeft
pages:
	for {
		run, err := s.client.SearchUpTo(a.ctx, query, api.SearchPageSize)
		if err != nil {
			return nil, noDecisionsLeft, s.fail(err)
		}
		for _, hit := range run.Hits {
			if hit.ToolID != tool.ID || hit.TargetKind != "decision" {
				continue
			}
			if known := kept[hit.TargetID]; known != nil {
				if known.Status == nil {
					kept[hit.TargetID] = &hit
				}
				continue
			}
			if len(order) == limit {
				left = moreDecisionsLeft
				break pages
			}
			kept[hit.TargetID] = &hit
			order = append(order, hit.TargetID)
		}
		if run.Next == nil {
			if run.Deepest {
				left = deepestPageReached
			}
			break
		}
		query.Offset = *run.Next
	}
	found := make([]api.Result[api.Decision], 0, len(order))
	for _, id := range order {
		hit := kept[id]
		if !full && hit.Status != nil {
			found = append(found, api.Result[api.Decision]{Value: api.Decision{ID: id, ShortID: hit.ShortID,
				Title: hit.Title, Status: *hit.Status, Archived: hit.Archived}})
			continue
		}
		decision, err := s.client.Decision(a.ctx, id)
		if err != nil {
			return nil, noDecisionsLeft, decisionRefusal(s, err)
		}
		found = append(found, decision)
	}
	return found, left, nil
}
