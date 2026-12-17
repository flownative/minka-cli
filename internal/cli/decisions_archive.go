package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/spf13/cobra"
)

// archivingDecisions is what a Minka without an archive of decisions in its
// API cannot do.
const archivingDecisions = "archive decisions, bring them back or list their archive"

const decisionArchiveNotFoundHint = decisionNotFoundHint + " A client archives only a decision of their own."

// decisionArchivedAlreadyHint names no way back: archiving again after an
// answer that got lost must not end in bringing the decision back.
const decisionArchivedAlreadyHint = "The decision is in the archive already, so nothing was written and nothing is left to do."

const decisionUnarchiveNotFoundHint = decisionNotFoundHint + " Only the team of the area brings a decision back from the archive."

func (a *app) newDecisionsArchiveCmd() *cobra.Command {
	return a.newDecisionArchiveWriteCmd(decisionArchiveWrite{
		name: "archive", short: "Put a decision away into the archive of its tool",
		long: `Takes a decision off the list of its tool into the archive, as putting it away
on the web does, and answers with the decision, which now says archived: true.
It keeps its status, is still read with decisions show together with its
comments, listed by "decisions list <toolId> --archived", and a change of it
is refused with 9 (validation) and meta.apiCode decisionArchived until
decisions unarchive brings it back. It tells nobody.

A decision in the archive already exits 9 with decisionArchived, and nothing is
written; one in the trash exits 9 with decisionInTrash, where it is named by
its ID: the trash is not the archive, and no short identifier is found there. A client of the area archives
only a decision of their own, and is told of none in the trash; another exits
2 (not_found).`,
		write: (*api.Client).ArchiveDecision, done: "Put decision %s into the archive", notFoundHint: decisionArchiveNotFoundHint,
	})
}

func (a *app) newDecisionsUnarchiveCmd() *cobra.Command {
	return a.newDecisionArchiveWriteCmd(decisionArchiveWrite{
		name: "unarchive", short: "Bring a decision back from the archive of its tool",
		long: `Brings a decision back among the decisions of its tool, in the status it had. A
decision that is not in the archive exits 9 with decisionNotArchived; one in
the trash exits 2 (not_found), and so does one a client of the area wants
back: only the team brings it back.`,
		write: (*api.Client).UnarchiveDecision, done: "Brought decision %s back from the archive", notFoundHint: decisionUnarchiveNotFoundHint,
	})
}

// decisionArchiveWrite is a way into or out of the archive.
type decisionArchiveWrite struct {
	name, short, long  string
	write              func(*api.Client, context.Context, string) (api.Result[api.Decision], error)
	done, notFoundHint string
}

func (a *app) newDecisionArchiveWriteCmd(w decisionArchiveWrite) *cobra.Command {
	return &cobra.Command{
		Use:     w.name + " <decisionId>",
		Short:   w.short,
		Long:    w.long + "\n\n" + decisionNameHelp,
		Example: "  minka decisions " + w.name + " ENT-14 --json",
		Args:    requireArgs("decisionId"),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			if err := s.resolveDecision(a.ctx, &args[0]); err != nil {
				return err
			}
			decision, err := w.write(s.client, a.ctx, args[0])
			if err != nil {
				return decisionArchiveRefusal(s, err, w.notFoundHint)
			}
			summary := fmt.Sprintf(w.done, decisionTitle(decision.Value.ShortID, decision.Value.Title))
			return a.ok(decisionSuccess(decision, summary, nil, func(out io.Writer) {
				fmt.Fprintf(out, "%s.\n%s\n", summary, decisionAddress(decision.Value))
			}))
		},
	}
}

// listArchivedDecisions answers with the archive of a tool.
func (a *app) listArchivedDecisions(s *session, toolID string) error {
	decisions, err := s.client.ArchivedDecisions(a.ctx, toolID)
	if err != nil {
		return decisionArchiveRefusal(s, err, decisionsToolNotFoundHint)
	}
	return a.ok(success{
		data:    decisions.Raw,
		summary: plural(len(decisions.Value), "decision", "decisions") + " in the archive",
		breadcrumbs: []Breadcrumb{
			{Action: "show", Cmd: "minka decisions show <decisionId>", Description: "Read a decision of the archive"},
			{Action: "unarchive", Cmd: "minka decisions unarchive <decisionId>", Description: "Bring a decision back among the decisions"},
		},
		text: func(w io.Writer) { renderArchivedDecisions(w, decisions.Value) },
	})
}

// decisionArchiveRefusal classifies a refused request about an archive. A 404
// that is not Minka's own JSON is the page of a Minka without the address, and
// says nothing about the decision or the tool.
func decisionArchiveRefusal(s *session, err error, notFoundHint string) *Error {
	e := decisionRefusal(s, err)
	if e.APICode == apiCodeDecisionArchived {
		e.Hint = decisionArchivedAlreadyHint
		return e
	}
	if e.Code != CodeNotFound {
		return e
	}
	e.Hint = notFoundHint
	var apiErr *api.Error
	if errors.As(err, &apiErr) && apiErr.Body == nil {
		e.Message = s.host + " cannot " + archivingDecisions + " yet"
		e.Hint = olderMinkaHint(archivingDecisions) + " Until it is updated, that is done in Minka on the web."
	}
	return e
}

func renderArchivedDecisions(w io.Writer, decisions []api.ArchivedDecision) {
	if len(decisions) == 0 {
		fmt.Fprintln(w, "The archive is empty.")
		return
	}
	for _, decision := range decisions {
		fmt.Fprintf(w, "- %s%s  %s\n", shortIDBefore(decision.ShortID), decision.ID, decision.Title)
		var when []string
		if decision.ArchivedAt != nil {
			when = append(when, formatTime(*decision.ArchivedAt))
		}
		if decision.ArchivedBy != nil {
			when = append(when, "by "+decision.ArchivedBy.Name)
		}
		if len(when) > 0 {
			fmt.Fprintf(w, "  archived %s\n", strings.Join(when, " "))
		}
	}
}
