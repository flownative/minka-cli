package cli

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"text/tabwriter"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/spf13/cobra"
)

// What Minka answers about the pictures of a document.
const (
	apiCodeBeingEdited         = "beingEdited"
	apiCodeNotAPicture         = "notAPicture"
	apiCodePictureKeyUnknown   = "pictureKeyUnknown"
	apiCodePictureKeyMalformed = "pictureKeyMalformed"
)

// pictureKeyPattern is the shape Minka accepts for a picture key.
var pictureKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._:/-]{1,200}$`)

const pictureKeyMalformedHint = "A key is 1 to 200 letters, digits and the characters . _ : / -"

func (a *app) newDocsPicturesCmd() *cobra.Command {
	return group("pictures", "List the pictures of a document, give one a key and replace its file by that key",
		a.newDocsPicturesListCmd(),
		a.newDocsPicturesKeyCmd(),
		a.newDocsPicturesReplaceCmd(),
	)
}

func (a *app) newDocsPicturesListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list <documentId>",
		Short: "List the pictures the text of a document shows, with their keys",
		Long: `Lists the pictures the current text of a document shows, in the order of
their first place: the key (null until one is given), the blob ID, the file
name, the caption of the first place, the size in pixels and the density,
the checksum (MD5 of the file as it was sent, in Base64) and how often the
text shows it.

A key names a picture for "docs pictures replace", which gives it a new file
without touching the text around it.`,
		Example: `  minka docs pictures list 0199...
  minka docs pictures list 0199... --json`,
		Args: requireArgs("documentId"),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			pictures, err := s.client.DocumentPictures(a.ctx, args[0])
			if err != nil {
				return documentPictureRefusal(s, err, args[0], "")
			}
			return a.ok(success{
				data:        pictures.Raw,
				summary:     plural(len(pictures.Value), "picture", "pictures") + " in the document",
				breadcrumbs: documentPicturesBreadcrumbs(args[0], pictures.Value),
				text:        func(w io.Writer) { renderDocumentPictures(w, pictures.Value) },
			})
		},
	}
}

func (a *app) newDocsPicturesKeyCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "key <documentId> <blobId|filename> <key>",
		Short: "Give a picture of a document a key",
		Long: `Gives a picture of the document's current text a key, so that a script
replaces its file later by that key. The picture is named by its blob ID, or
by its file name where no other picture of the text has the same; both come
from "docs pictures list". A key is 1 to 200 letters, digits and the
characters . _ : / -, and names one picture of the document.

The key stays on the file, so a version restored later finds its picture by
it. Giving a key keeps no version and tells nobody; a lock leaves it open.

Refusals exit 9: pictureNotInText where the text shows no such picture,
pictureAmbiguous where two pictures share the file name (name it by blob ID),
pictureKeyTaken where another picture of the document carries the key,
pictureKeyMalformed for a key of other characters.`,
		Example: `  minka docs pictures key 0199... stage.png guide/stage
  minka docs pictures key 0199... 0199b... guide/stage --json`,
		Args: requireArgs("documentId", "blobId|filename", "key"),
		RunE: func(_ *cobra.Command, args []string) error {
			documentID, named, key := args[0], args[1], args[2]
			blobID, filename := "", named
			if uuidPattern.MatchString(named) {
				blobID, filename = named, ""
			}
			s, err := a.session()
			if err != nil {
				return err
			}
			picture, err := s.client.KeyDocumentPicture(a.ctx, documentID, key, blobID, filename)
			if err != nil {
				return documentPictureRefusal(s, err, documentID, key)
			}
			summary := "Gave " + picture.Value.Filename + " the key " + key
			return a.ok(success{
				data:    picture.Raw,
				summary: summary,
				breadcrumbs: []Breadcrumb{
					{Action: "replace", Cmd: "minka docs pictures replace " + documentID + " " + key + " <file>", Description: "Give the picture a new file by its key"},
					{Action: "pictures", Cmd: "minka docs pictures list " + documentID, Description: "List the pictures of the document"},
				},
				text: func(w io.Writer) {
					fmt.Fprintf(w, "%s.\n\n", summary)
					renderDocumentPictures(w, []api.DocumentPicture{picture.Value})
				},
			})
		},
	}
}

func (a *app) newDocsPicturesReplaceCmd() *cobra.Command {
	var density int

	cmd := &cobra.Command{
		Use:   "replace <documentId> <key> <file> [--density 2]",
		Short: "Give the picture carrying a key a new file, the text around it untouched",
		Long: `Gives the picture of the document that carries the key a new file. Every
place of the picture shows it, caption and place unchanged and the rest of
the text untouched, as one edit that keeps a version and tells nobody.

The file is compared first with the checksum Minka lists for the picture:
where they are the same, nothing is sent and changed is false. The answer is
{changed, picture, version}, version the number of the newest version, null
where nothing was sent. Without asking Minka, changed false says nothing about
whether the document is locked or archived or whether you may edit it.

--density 2 says the file has twice the pixels of its size on screen, such as
a screenshot at device scale 2; 1 says it has not. Without it Minka goes by
the file: 144 pixels per inch or a name ending in @2x count as 2.

Refusals: a key no picture of the text carries exits 2 (pictureKeyUnknown),
a key of other characters than a key takes exits 9 (pictureKeyMalformed).
Exit 9 also for a file Minka cannot read as a picture (notAPicture), a locked
document (documentLocked), and while somebody writes in the document on its
page without having saved (beingEdited); nothing is written then.`,
		Example: `  minka docs pictures replace 0199... guide/stage stage.png
  minka docs pictures replace 0199... guide/stage stage@2x.png --density 2 --json`,
		Args: requireArgs("documentId", "key", "file"),
		RunE: func(cmd *cobra.Command, args []string) error {
			documentID, key, path := args[0], args[1], args[2]
			if !pictureKeyPattern.MatchString(key) {
				return &Error{Code: CodeValidation, APICode: apiCodePictureKeyMalformed, Message: "the key " + key + " is no picture key", Hint: pictureKeyMalformedHint}
			}
			if cmd.Flags().Changed("density") && density != 1 && density != 2 {
				return usageErrorf(cmd, "--density is 1 or 2, not %d", density)
			}
			file, err := openFileToStore(path, "", "", fileLimit)
			if err != nil {
				return err
			}
			defer file.close()
			checksum, err := fileChecksum(file)
			if err != nil {
				return &Error{Code: CodeUsage, Message: fmt.Sprintf("cannot read %s: %v", path, err)}
			}

			s, err := a.session()
			if err != nil {
				return err
			}
			listed, err := s.client.DocumentPictures(a.ctx, documentID)
			if err != nil {
				return documentPictureRefusal(s, err, documentID, key)
			}
			carrying, same := carryingKey(listed, key, checksum)
			if carrying == nil {
				e := &Error{Code: CodeNotFound, APICode: apiCodePictureKeyUnknown, Message: "no picture in the text of document " + documentID + " carries the key " + key}
				e.Hint = pictureKeyUnknownHint(documentID)
				return e
			}
			if same {
				return a.ok(success{
					data:        map[string]any{"changed": false, "picture": carrying, "version": nil},
					summary:     "The picture " + key + " shows " + file.filename + " already, nothing was sent",
					breadcrumbs: replacedPictureBreadcrumbs(documentID),
				})
			}

			replaced, err := s.client.ReplaceDocumentPicture(a.ctx, documentID, key, file.filename, file.mediaType, density, file.content, file.size)
			if err != nil {
				return documentPictureRefusal(s, err, documentID, key)
			}
			summary := "Replaced the file of picture " + key + " by " + file.filename + fmt.Sprintf(", version %d", replaced.Value.Version)
			if !replaced.Value.Changed {
				summary = "The picture " + key + " shows " + file.filename + " already, nothing was written"
			}
			return a.ok(success{data: replaced.Raw, summary: summary, breadcrumbs: replacedPictureBreadcrumbs(documentID)})
		},
	}

	cmd.Flags().IntVar(&density, "density", 0, "Pixels per point of the picture on screen: 1, or 2 for a screenshot at device scale 2")
	return cmd
}

// fileChecksum is the checksum Minka lists for a file, read without moving
// the file on.
func fileChecksum(file *fileToStore) (string, error) {
	hash := md5.New()
	if _, err := io.Copy(hash, file.content); err != nil {
		return "", err
	}
	if _, err := file.content.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(hash.Sum(nil)), nil
}

// carryingKey is the listed picture carrying the key, as Minka gave it, and
// whether every picture carrying it shows the file of that checksum already.
func carryingKey(listed api.Result[[]api.DocumentPicture], key, checksum string) (json.RawMessage, bool) {
	var raw []json.RawMessage
	if err := json.Unmarshal(listed.Raw, &raw); err != nil || len(raw) != len(listed.Value) {
		return nil, false
	}
	var found json.RawMessage
	same := true
	for i, picture := range listed.Value {
		if picture.Key == nil || *picture.Key != key {
			continue
		}
		if found == nil {
			found = raw[i]
		}
		same = same && picture.Checksum == checksum
	}
	return found, same
}

// documentPictureRefusal classifies a refused request on the pictures of a
// document; nothing was written in any of them. A 404 that is not Minka's own
// JSON is the page of a Minka without the address.
func documentPictureRefusal(s *session, err error, documentID, key string) *Error {
	e := documentRefusal(s, err)
	if apiErr := (*api.Error)(nil); e.Code == CodeNotFound && errors.As(err, &apiErr) && apiErr.Body == nil {
		e.Message = s.host + " knows no pictures of a document by key"
		e.Hint = "Its Minka is older than this minka expects; a picture is replaced on the document's page in Minka on the web there."
		return e
	}
	switch e.APICode {
	case apiCodeBeingEdited:
		e.Hint = "Somebody writes in this document on its page and has not saved yet, so nothing was written. Run the same command again once it is saved there; work a closed browser left unsaved holds it until somebody saves or resets the co-editing on the page."
	case apiCodeNotAPicture:
		e.Hint = "Minka cannot read the file as a picture, so nothing was stored and the picture keeps its file. Send a JPEG, PNG, GIF or WebP picture, converted first where it is in another format."
	case apiCodePictureKeyUnknown:
		e.Hint = pictureKeyUnknownHint(documentID)
	case "pictureKeyTaken":
		e.Hint = "Another picture of this document carries the key " + key + " already. Choose another key, or see which picture has it with minka docs pictures list " + documentID + "."
	case "pictureNotInText":
		e.Hint = "The current text of the document shows no picture by this blob ID or file name. Both are listed by minka docs pictures list " + documentID + "."
	case "pictureAmbiguous":
		e.Hint = "More than one picture of the text has this file name. Name it by its blob ID, which minka docs pictures list " + documentID + " gives."
	case apiCodePictureKeyMalformed:
		e.Hint = pictureKeyMalformedHint
	case "documentChanged":
		e.Hint = "The document was written while the picture was being replaced, so nothing was written. Run the same command again."
	}
	return e
}

func pictureKeyUnknownHint(documentID string) string {
	return "Give the picture a key first with minka docs pictures key " + documentID + " <blobId|filename> <key>; minka docs pictures list " + documentID + " shows the keys there are."
}

func renderDocumentPictures(w io.Writer, pictures []api.DocumentPicture) {
	if len(pictures) == 0 {
		fmt.Fprintln(w, "No pictures.")
		return
	}
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "KEY\tBLOB\tFILENAME\tPIXELS\tPLACES\tCAPTION")
	for _, picture := range pictures {
		key := "-"
		if picture.Key != nil {
			key = *picture.Key
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%dx%d@%dx\t%d\t%s\n", key, picture.BlobID, picture.Filename, picture.Width, picture.Height, picture.PixelDensity, picture.Places, picture.Caption)
	}
	_ = table.Flush()
}

func documentPicturesBreadcrumbs(documentID string, pictures []api.DocumentPicture) []Breadcrumb {
	for _, picture := range pictures {
		if picture.Key != nil {
			return []Breadcrumb{
				{Action: "replace", Cmd: "minka docs pictures replace " + documentID + " " + *picture.Key + " <file>", Description: "Give a picture a new file by its key"},
				{Action: "key", Cmd: "minka docs pictures key " + documentID + " <blobId|filename> <key>", Description: "Give a picture a key"},
			}
		}
	}
	return []Breadcrumb{
		{Action: "key", Cmd: "minka docs pictures key " + documentID + " <blobId|filename> <key>", Description: "Give a picture a key"},
	}
}

func replacedPictureBreadcrumbs(documentID string) []Breadcrumb {
	return []Breadcrumb{
		{Action: "show", Cmd: "minka docs show " + documentID, Description: "Read the document with its pictures"},
		{Action: "pictures", Cmd: "minka docs pictures list " + documentID, Description: "List the pictures of the document"},
	}
}
