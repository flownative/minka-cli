package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/spf13/cobra"
)

// pictureKinds are the kinds of picture an area shows, as the address names
// them.
var pictureKinds = []string{"logo", "banner"}

// picturePlaceHelp says how a command names one place of an area's look.
const picturePlaceHelp = `<kind> is logo or banner; --dark names the variant for dark mode. A page
shows a lone dark picture in both themes and a lone light one in dark mode,
so the dark variant is only needed where it differs.`

// areaPictureLimit says what Minka takes for a picture of an area, which is
// less than for a file.
const areaPictureLimit = "Minka takes a picture of at most 10 MB by default; its installation may set another limit"

func (a *app) newAreasPicturesCmd() *cobra.Command {
	return group("pictures", "Read, put in and take out the logo and the banner of an area",
		a.newAreasPicturesShowCmd(),
		a.newAreasPicturesSetCmd(),
		a.newAreasPicturesRemoveCmd(),
		a.newAreasPicturesDownloadCmd(),
	)
}

func (a *app) newAreasPicturesShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <areaId>",
		Short: "Show the logo and the banner of an area, light and dark",
		Long: `Shows the four places of an area's look: the logo, the dark logo, the
banner and the dark banner, each with the ID of its picture and the names of
its renderings, or "none".

The ID changes with every picture put in. The renderings differ: a logo has
original, logo and logo2x, and logoRound and logoRound2x where it reads as
round; a banner has original, display and thumbnail where its size gave them.
Every member of the area reads them, a client too.`,
		Example: `  minka areas pictures show 0199...
  minka areas pictures show 0199... --json`,
		Args: requireArgs("areaId"),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			pictures, err := s.client.AreaPictures(a.ctx, args[0])
			if err != nil {
				return areaPicturesRefusal(s, err)
			}
			return a.ok(success{
				data:        pictures.Raw,
				summary:     "Pictures of area " + args[0],
				breadcrumbs: pictureBreadcrumbs(args[0]),
				text: func(w io.Writer) {
					printAreaPictures(w, pictures.Value)
				},
			})
		},
	}
}

func (a *app) newAreasPicturesSetCmd() *cobra.Command {
	var dark bool

	cmd := &cobra.Command{
		Use:   "set <areaId> <kind> <file> [--dark]",
		Short: "Put a picture in as the logo or the banner of an area",
		Long: `Puts a picture in as the logo or the banner of an area and applies it at
once; whatever else somebody changed about the area's look meanwhile stays.
The picture it replaces goes.

` + picturePlaceHelp + `

Minka reads the type from the bytes: JPEG, PNG, GIF, WebP and HEIC are
taken, SVG is not (exit 9, notAnImage), and a file larger than the limit of
the installation, 10 MB by default, is refused with tooLarge. A logo takes
the place of the area's emoji or icon; a banner leaves its color.

Only the area's team may change it: a client of the area gets exit 2 like
somebody who is not in it. An archived area takes no change: exit 9 with
areaArchived. The answer is the four places as "areas pictures show" gives
them.`,
		Example: `  minka areas pictures set 0199... logo logo.png
  minka areas pictures set 0199... banner --dark night.jpg`,
		Args: requireArgs("areaId", "kind", "file"),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind, err := pictureKind(cmd, args[1])
			if err != nil {
				return err
			}
			file, err := openFileToStore(args[2], "", "", areaPictureLimit)
			if err != nil {
				return err
			}
			defer file.close()

			s, err := a.session()
			if err != nil {
				return err
			}
			pictures, err := s.client.PutAreaPicture(a.ctx, args[0], kind, pictureTheme(dark), file.mediaType, file.content, file.size)
			if err != nil {
				return areaPicturesRefusal(s, err)
			}

			summary := fmt.Sprintf("Put %s in as the %s of area %s", file.filename, pictureName(kind, dark), args[0])
			return a.ok(success{
				data:        pictures.Raw,
				summary:     summary,
				breadcrumbs: pictureBreadcrumbs(args[0]),
				text: func(w io.Writer) {
					fmt.Fprintf(w, "%s.\n\n", summary)
					printAreaPictures(w, pictures.Value)
				},
			})
		},
	}

	cmd.Flags().BoolVar(&dark, "dark", false, "Put it in as the variant for dark mode")
	return cmd
}

func (a *app) newAreasPicturesRemoveCmd() *cobra.Command {
	var dark bool

	cmd := &cobra.Command{
		Use:   "remove <areaId> <kind> [--dark]",
		Short: "Take the logo or the banner out of an area",
		Long: `Takes the picture out of one place of an area's look. A place that holds
no picture stays as it is, and the command succeeds all the same.

` + picturePlaceHelp + `

Who may, and the refusals, are those of "areas pictures set".`,
		Example: `  minka areas pictures remove 0199... logo
  minka areas pictures remove 0199... banner --dark`,
		Args: requireArgs("areaId", "kind"),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind, err := pictureKind(cmd, args[1])
			if err != nil {
				return err
			}
			s, err := a.session()
			if err != nil {
				return err
			}
			if err := s.client.RemoveAreaPicture(a.ctx, args[0], kind, pictureTheme(dark)); err != nil {
				return areaPicturesRefusal(s, err)
			}

			summary := fmt.Sprintf("Removed the %s of area %s", pictureName(kind, dark), args[0])
			return a.ok(success{
				data:        map[string]any{"areaId": args[0], "kind": kind, "theme": pictureTheme(dark)},
				summary:     summary,
				breadcrumbs: pictureBreadcrumbs(args[0]),
			})
		},
	}

	cmd.Flags().BoolVar(&dark, "dark", false, "Take out the variant for dark mode")
	return cmd
}

func (a *app) newAreasPicturesDownloadCmd() *cobra.Command {
	var variant, out string
	var dark, force bool

	cmd := &cobra.Command{
		Use:   "download <areaId> <kind> [--dark]",
		Short: "Fetch the bytes of the logo or the banner of an area",
		Long: `Fetches one rendering of the picture in one place of an area's look and
writes it to disk.

` + picturePlaceHelp + `

Without -o the picture is written into the current directory as
<kind>[-dark][-<variant>] with the extension of its type, such as
logo-dark.png or banner-display.jpg, and a file of that name that is there
already is not touched: give --force to replace it, or -o to name another
target. -o - writes the bytes to standard output and nothing else, which
--json and --quiet have no room for.

--variant asks for one rendering, "original" by default; "areas pictures
show" names the ones the picture has. An empty place is exit 2.`,
		Example: `  minka areas pictures download 0199... logo
  minka areas pictures download 0199... logo --dark --variant logo2x -o logo@2x.png
  minka areas pictures download 0199... banner -o - > banner.jpg`,
		Args: requireArgs("areaId", "kind"),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind, err := pictureKind(cmd, args[1])
			if err != nil {
				return err
			}
			toStandardOutput, err := a.bytesToStandardOutput(cmd, out)
			if err != nil {
				return err
			}

			s, err := a.session()
			if err != nil {
				return err
			}
			pictures, err := s.client.AreaPictures(a.ctx, args[0])
			if err != nil {
				return areaPicturesRefusal(s, err)
			}
			picture := pictures.Value.In(kind, dark)
			if picture == nil {
				return &Error{
					Code:    CodeNotFound,
					Message: fmt.Sprintf("area %s has no %s", args[0], pictureName(kind, dark)),
					Hint:    "Which places hold a picture: minka areas pictures show " + args[0],
				}
			}
			wanted, found := renderingOf(picture.Variants, variant)
			if !found {
				return &Error{
					Code:    CodeUsage,
					Message: fmt.Sprintf("the %s has no rendering %q", pictureName(kind, dark), variant),
					Hint:    "It has " + renderingNames(picture.Variants) + ".",
				}
			}

			target := out
			if target == "" {
				target = pictureFileName(kind, dark, wanted)
			}
			if !toStandardOutput {
				if err := targetToWrite(target, force); err != nil {
					return err
				}
			}

			fetched, err := s.client.AreaPictureBytes(a.ctx, args[0], picture.ID, wanted.Name)
			if err != nil {
				e := areaPicturesRefusal(s, err)
				if e.Code == CodeNotFound {
					e.Hint = "The picture was replaced or taken out by the time its bytes were asked for. Read the places again: minka areas pictures show " + args[0]
				}
				return e
			}
			defer fetched.Body.Close()

			written, err := a.writeTheBytes(target, toStandardOutput, force, wanted.ByteSize, fetched.Body)
			if err != nil {
				return err
			}
			if written != wanted.ByteSize {
				kept := "Nothing was kept."
				if toStandardOutput {
					kept = "What arrived is on standard output already and is not the whole picture."
				}
				return &Error{
					Code:    CodeAPI,
					Message: fmt.Sprintf("%s sent %s of the %s where the picture says %s", s.host, fileSize(written), pictureName(kind, dark), fileSize(wanted.ByteSize)),
					Hint:    kept + " Try again; if it repeats, the picture on the server is not what it says it is.",
				}
			}

			where := target
			data := map[string]any{"picture": rawPicture(pictures.Raw, kind, dark), "variant": wanted.Name, "path": pathOrNothing(target), "byteSize": written}
			if toStandardOutput {
				where = "standard output"
				data["path"] = nil
			}
			summary := fmt.Sprintf("Fetched the %s (%s, %s, %s) to %s", pictureName(kind, dark), wanted.Name, wanted.ContentType, fileSize(written), where)
			return a.ok(success{
				data:        data,
				summary:     summary,
				breadcrumbs: pictureBreadcrumbs(args[0]),
				text: func(w io.Writer) {
					if toStandardOutput {
						w = a.stderr
					}
					fmt.Fprintf(w, "%s.\n", summary)
				},
			})
		},
	}

	flags := cmd.Flags()
	flags.BoolVar(&dark, "dark", false, "Fetch the variant for dark mode")
	flags.StringVar(&variant, "variant", "original", "Rendering to fetch, as \"areas pictures show\" names them")
	flags.StringVarP(&out, "out", "o", "", "Where to write it, - for standard output (default: <kind>[-dark][-<variant>] and the extension of its type)")
	flags.BoolVar(&force, "force", false, "Replace a file of that name that is already there")

	return cmd
}

// pictureKind refuses a kind the address does not have before any request,
// where Minka would answer a 404 that reads like a missing area.
func pictureKind(cmd *cobra.Command, kind string) (string, error) {
	for _, known := range pictureKinds {
		if kind == known {
			return kind, nil
		}
	}
	return "", usageErrorf(cmd, "%q is no kind of picture, give logo or banner", kind)
}

// rawPicture is the place as the API sent it, so that a field it gains
// reaches a caller without a change here.
func rawPicture(raw json.RawMessage, kind string, dark bool) json.RawMessage {
	var places map[string]json.RawMessage
	_ = json.Unmarshal(raw, &places)
	if dark {
		return places["dark"+strings.ToUpper(kind[:1])+kind[1:]]
	}
	return places[kind]
}

func pictureTheme(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

func pictureName(kind string, dark bool) string {
	if dark {
		return "dark " + kind
	}
	return kind
}

// pictureExtensions are the extensions of the types Minka renders a picture
// in; another type is written without one.
var pictureExtensions = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/gif":  ".gif",
	"image/webp": ".webp",
	"image/heic": ".heic",
}

func pictureFileName(kind string, dark bool, variant api.FileVariant) string {
	name := kind
	if dark {
		name += "-dark"
	}
	if variant.Name != "original" {
		name += "-" + variant.Name
	}
	mediaType, _, _ := strings.Cut(variant.ContentType, ";")
	return name + pictureExtensions[strings.TrimSpace(mediaType)]
}

func printAreaPictures(w io.Writer, pictures api.AreaPictures) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, kind := range pictureKinds {
		for _, dark := range []bool{false, true} {
			picture := pictures.In(kind, dark)
			if picture == nil {
				fmt.Fprintf(tw, "%s\tnone\n", pictureName(kind, dark))
				continue
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\n", pictureName(kind, dark), picture.ID, renderingNames(picture.Variants))
		}
	}
	_ = tw.Flush()
}

func pictureBreadcrumbs(areaID string) []Breadcrumb {
	return []Breadcrumb{
		{Action: "show", Cmd: "minka areas pictures show " + areaID, Description: "Show the logo and the banner of the area"},
		{Action: "download", Cmd: "minka areas pictures download " + areaID + " logo", Description: "Fetch the bytes of the logo"},
	}
}

// areaPicturesRefusal names what a 404 and the refusals of a picture leave
// open.
func areaPicturesRefusal(s *session, err error) *Error {
	e := s.fail(err)
	if e.Code == CodeNotFound {
		e.Hint = "The area does not exist, you are not a member, or you work with it as a client: only its team changes its pictures. Your areas: minka areas list"
	}
	switch e.APICode {
	case "tooLarge":
		e.Hint = areaPictureLimit + "."
	case "notAnImage":
		e.Hint = "Minka takes JPEG, PNG, GIF, WebP and HEIC, and no SVG."
	}
	return e
}
