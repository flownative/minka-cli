package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/spf13/cobra"
)

// areaNotFoundHint names why an area is at no address: it is not there,
// or it is somebody else's, and a client is not told apart from somebody
// outside the area.
const areaNotFoundHint = "It does not exist, you are not a member, or you work with it as a client: only its team renames and describes an area. Your areas: minka areas list"

// areaEditUnknownHint is for a 404 that is no answer of Minka's API: the
// host's Minka has no address to rename an area at, whatever the area.
const areaEditUnknownHint = "Its Minka is older than this minka expects and cannot rename or describe an area yet."

func (a *app) newAreasEditCmd() *cobra.Command {
	var name, description string

	cmd := &cobra.Command{
		Use:   "edit <areaId>",
		Short: "Rename an area or change its description",
		Long: `Changes the name, the description or both; at least one of --name and
--description is required. What is not given stays as it is, even when
somebody else changed it meanwhile.

The description is plain text, a sentence or two on what the area is
about, and is stored as it is sent with the white space around it trimmed:
no Markdown is converted and nothing in it becomes a link or a mention.
--description "" empties it. --name "" does not empty the name: an area
needs one, so an empty name exits 9 (validation) with meta.apiCode
areaNameMissing. A name is one line of at most 200 characters, a
description at most 2000 characters; Minka refuses anything longer with
areaNameTooLong or areaDescriptionTooLong, and a name with a line
break or another control character with areaNameHasControlCharacters.

Only the area's team may change it. A client of the area gets exit 2
like somebody who is not in it at all. An archived area takes no change:
exit 9 with areaArchived. A host whose Minka is older than this address
answers with a 404 of its web instead of its API: exit 2, and the message and
the hint say that the host cannot rename an area, not that the area is
missing.

The answer is the area as "areas list" gives it.`,
		Example: `  minka areas edit 0199... --name "Summer party 2027"
  minka areas edit 0199... --description - < about.txt
  minka areas edit 0199... --description ""`,
		Args: requireArgs("areaId"),
		RunE: func(cmd *cobra.Command, args []string) error {
			var input api.UpdateAreaInput
			if cmd.Flags().Changed("name") {
				input.Name = &name
			}
			if cmd.Flags().Changed("description") {
				text, err := a.readValue("the description", description)
				if err != nil {
					return err
				}
				input.Description = &text
			}
			if input.Name == nil && input.Description == nil {
				return usageErrorf(cmd, "nothing to change, give --name, --description or both")
			}

			s, err := a.session()
			if err != nil {
				return err
			}
			area, err := s.client.UpdateArea(a.ctx, args[0], input)
			if err != nil {
				return areaEditRefusal(s, err)
			}

			summary := "Changed area " + area.Value.Name
			return a.ok(success{
				data:    area.Raw,
				summary: summary,
				breadcrumbs: []Breadcrumb{
					{Action: "boards", Cmd: "minka boards list " + area.Value.ID, Description: "List the boards of the area"},
					{Action: "areas", Cmd: "minka areas list", Description: "List your areas"},
				},
				text: func(w io.Writer) {
					fmt.Fprintf(w, "%s.\n%s\n", summary, area.Value.AppURL)
					if area.Value.Description != "" {
						fmt.Fprintf(w, "\n%s\n", area.Value.Description)
					}
				},
			})
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&name, "name", "", "New name; an empty one is refused, a name cannot be removed")
	flags.StringVar(&description, "description", "", "New description in plain text, - to read it from stdin, empty to remove it")

	return cmd
}

// areaEditRefusal tells Minka's own 404, which carries its JSON body, from
// the page of a host whose Minka does not know the address at all.
func areaEditRefusal(s *session, err error) *Error {
	e := s.fail(err)
	if e.Code != CodeNotFound {
		return e
	}
	var apiErr *api.Error
	if errors.As(err, &apiErr) && apiErr.Body == nil {
		e.Message = s.host + " cannot rename or describe an area"
		e.Hint = areaEditUnknownHint
		return e
	}
	e.Hint = areaNotFoundHint
	return e
}
