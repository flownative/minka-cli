package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/spf13/cobra"
)

// maxUploadBytes is what Minka takes for one file. The server decides it and
// refuses a larger file with 413, but a file that is certainly too big is
// better refused before it travels.
const maxUploadBytes = 100 << 20

// maxUploadSize is how that limit is said. Every size this command prints is
// counted in thousands, which turns a round limit into 104.9 MB and leaves the
// reader to work out what would fit.
const maxUploadSize = "100 MiB"

// fileLimit says what Minka takes for a file; a refusal of a file that is
// certainly too big ends with the limit of what was being stored.
const fileLimit = "Minka takes at most " + maxUploadSize + " for one file"

func (a *app) newUploadsCmd() *cobra.Command {
	return group("uploads", "Put files into an area or a conversation and hang them in texts",
		a.newUploadsCreateCmd(),
		a.newUploadsDownloadCmd(),
	)
}

func (a *app) newUploadsDownloadCmd() *cobra.Command {
	var variant, out string
	var force bool

	cmd := &cobra.Command{
		Use:   "download <blobId>",
		Short: "Fetch the bytes of a file of Minka",
		Long: `Fetches a file of an area or a private conversation and writes it to disk.

The identifier is the id of an attachment: cards show, comments and messages
name the files hanging in their text under "attachments", each with the id
this command takes. The address names the file alone; which circle it is in
decides who may have it.

Without -o the file is written into the current directory under the name it
has in Minka, and a file of that name that is there already is not touched:
give --force to replace it, or -o to name another target. -o - writes the
bytes to standard output and nothing else, which --json and --quiet have no
room for.

--variant asks for one rendering. Every file has "original", the file as it
was uploaded. A picture wide enough to need one also has "display", the
smaller rendering; a small picture and everything that is no picture have the
original alone, and asking for a rendering a file has not got is refused
before any byte travels.`,
		Example: `  minka uploads download 0199...
  minka uploads download 0199... --variant display -o thumbnail.jpg
  minka uploads download 0199... -o - > plan.png`,
		Args: requireArgs("blobId"),
		RunE: func(cmd *cobra.Command, args []string) error {
			toStandardOutput, err := a.bytesToStandardOutput(cmd, out)
			if err != nil {
				return err
			}

			s, err := a.session()
			if err != nil {
				return err
			}
			file, err := s.client.File(a.ctx, args[0])
			if err != nil {
				e := s.fail(err)
				if e.Code == CodeNotFound {
					e.Hint = "There is no such file, or it hangs in an area or a conversation you are not in. The id comes from the attachments of a card, a comment or a message."
				}
				return e
			}

			wanted, found := renderingOf(file.Value.Variants, variant)
			if !found {
				return &Error{
					Code:    CodeUsage,
					Message: fmt.Sprintf("%s has no rendering %q", file.Value.Filename, variant),
					Hint:    "It has " + renderingNames(file.Value.Variants) + ". A small picture and everything that is no picture have the original alone.",
				}
			}

			target := out
			if target == "" {
				if !isAPlainName(file.Value.Filename) {
					return &Error{
						Code:    CodeUsage,
						Message: fmt.Sprintf("%s is called %q in Minka, which is no name for a file here", args[0], file.Value.Filename),
						Hint:    "Name the target yourself: -o <path>.",
					}
				}
				target = file.Value.Filename
			}

			fetched, err := s.client.FileBytes(a.ctx, args[0], wanted.Name)
			if err != nil {
				e := s.fail(err)
				switch e.APICode {
				case apiCodeVariantNotAvailable:
					e.Hint = "The rendering was gone by the time the bytes were asked for. Fetch the original instead: --variant original"
				case api.CodeRedirectRefused:
					e.Hint = "The file is served from another address, and only an https one is followed there. Whoever runs " + s.host + " can say where its files come from."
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
					kept = "What arrived is on standard output already and is not the whole file."
				}
				return &Error{
					Code: CodeAPI,
					Message: fmt.Sprintf("%s sent %s of %s where the file says %s",
						s.host, fileSize(written), file.Value.Filename, fileSize(wanted.ByteSize)),
					Hint: kept + " Try again; if it repeats, the file on the server is not what it says it is.",
				}
			}

			where := target
			if toStandardOutput {
				where = "standard output"
			}
			summary := fmt.Sprintf("Fetched %s (%s, %s, %s) to %s",
				file.Value.Filename, wanted.Name, wanted.ContentType, fileSize(written), where)

			data := map[string]any{
				"file":     file.Raw,
				"variant":  wanted.Name,
				"path":     pathOrNothing(target),
				"byteSize": written,
			}
			if toStandardOutput {
				data["path"] = nil
			}

			return a.ok(success{
				data:        data,
				summary:     summary,
				breadcrumbs: renderingBreadcrumbs(file.Value, wanted.Name),
				text: func(w io.Writer) {
					// Standard output carries the bytes, so the word about
					// them goes the other way.
					if toStandardOutput {
						w = a.stderr
					}
					fmt.Fprintf(w, "%s.\n", summary)
				},
			})
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&variant, "variant", "original", "Rendering to fetch: original, or display where a picture has one")
	flags.StringVarP(&out, "out", "o", "", "Where to write it, - for standard output (default: the name it has in Minka)")
	flags.BoolVar(&force, "force", false, "Replace a file of that name that is already there")

	return cmd
}

// bytesToStandardOutput says whether -o - asked for the bytes on standard
// output. They are the answer then and nothing else goes there: an envelope
// would be a second answer in one stream, so everything the command has to
// say from here on, a failure included, goes the other way.
func (a *app) bytesToStandardOutput(cmd *cobra.Command, out string) (bool, error) {
	if out != "-" {
		return false, nil
	}
	if a.jsonFlag || a.quietFlag {
		return false, usageErrorf(cmd, "-o - puts the bytes on standard output, where --json and --quiet put their own answer")
	}
	a.bytesAreTheOutput = true
	return true, nil
}

// writeTheBytes puts the file where it was asked for and says how much
// arrived. One byte more than the file says it weighs is read, so that an
// answer which does not stop is noticed instead of filling the disk.
//
// A file that is already there is never written through: a download must not
// destroy what somebody has. What was half written is taken away again, so
// that no stump is left behind under the name of a whole file.
func (a *app) writeTheBytes(target string, toStandardOutput, force bool, byteSize int64, content io.Reader) (int64, error) {
	content = io.LimitReader(content, byteSize+1)
	if toStandardOutput {
		written, err := io.Copy(a.stdout, content)
		if err != nil {
			return written, &Error{Code: CodeNetwork, Message: "the bytes of the file did not arrive whole: " + err.Error(), Retryable: true}
		}
		return written, nil
	}

	if entry, err := os.Lstat(target); err == nil && entry.IsDir() {
		return 0, &Error{Code: CodeUsage, Message: fmt.Sprintf("%s is a directory, not a file", target)}
	}
	// The name of the file comes out of an answer, so the server has a say in
	// which entry of this directory is meant. --force therefore takes that
	// entry away first — the link itself, never what it points at — and the
	// bytes then land in a file of this command's own making, as they do
	// without --force: created and nothing else, so that a link is never
	// written through and the mode below is the mode the file really has.
	if force {
		if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, &Error{Code: CodeUsage, Message: fmt.Sprintf("cannot replace %s: %v", target, err)}
		}
	}
	// The file comes out of an area only its members see, and it is written
	// so that it stays that way.
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		e := &Error{Code: CodeUsage, Message: fmt.Sprintf("cannot write %s: %v", target, err)}
		if errors.Is(err, fs.ErrExist) {
			e.Message = fmt.Sprintf("%s is already there", target)
			e.Hint = "Give --force to replace it, or -o <path> to write it somewhere else."
		}
		return 0, e
	}

	written, err := io.Copy(file, content)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil || written != byteSize {
		_ = os.Remove(target)
	}
	if err != nil {
		return written, &Error{Code: CodeNetwork, Message: fmt.Sprintf("writing %s: %v", target, err), Retryable: true}
	}
	return written, nil
}

// renderingOf finds the rendering that was asked for among the ones the file
// says it has. Nothing else is ever fetched: a name the file does not carry
// is refused here, where it can be said which ones it does carry.
func renderingOf(variants []api.FileVariant, name string) (api.FileVariant, bool) {
	for _, variant := range variants {
		if variant.Name == name {
			return variant, true
		}
	}
	return api.FileVariant{}, false
}

func renderingNames(variants []api.FileVariant) string {
	var names []string
	for _, variant := range variants {
		names = append(names, variant.Name)
	}
	if len(names) == 0 {
		return "no rendering at all"
	}
	return strings.Join(names, ", ")
}

func renderingBreadcrumbs(file api.File, fetched string) []Breadcrumb {
	var crumbs []Breadcrumb
	for _, variant := range file.Variants {
		if variant.Name == fetched {
			continue
		}
		crumbs = append(crumbs, Breadcrumb{
			Action:      "variant-" + variant.Name,
			Cmd:         fmt.Sprintf("minka uploads download %s --variant %s", file.ID, variant.Name),
			Description: fmt.Sprintf("Fetch the %s rendering instead (%s)", variant.Name, fileSize(variant.ByteSize)),
		})
	}
	return crumbs
}

// pathOrNothing names where the file was written, spelled out from the root
// so that a caller who ran the command elsewhere can still find it.
func pathOrNothing(target string) string {
	if absolute, err := filepath.Abs(target); err == nil {
		return absolute
	}
	return target
}

// isAPlainName says whether a name out of an answer can be the name of a file
// here. A name carrying a separator, or one that is a directory of its own,
// would write somewhere other than where the command was run.
func isAPlainName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	return !strings.ContainsAny(name, `/\`)
}

func (a *app) newUploadsCreateCmd() *cobra.Command {
	var name, contentType, areaID, conversationID string

	cmd := &cobra.Command{
		Use:   "create <file> (--area <areaId> | --conversation <conversationId>)",
		Short: "Upload a file into an area or a private conversation",
		Long: `Uploads a file and answers with attachmentSource, the element that hangs the
file in a text. Put it into the descriptionSource of a card or the bodySource
of a comment or a message, unchanged, and send that back as HTML:

  SOURCE=$(minka uploads create shot.png --area <areaId> --quiet | jq -r .attachmentSource)
  minka cards show <cardId> --quiet | jq -r .descriptionSource > text.html
  printf '%s' "$SOURCE" >> text.html
  minka cards edit <cardId> --description - --description-format html < text.html

A file of an area can also stand on its own in a Docs & Files tool: give its
id to "docs uploads create --blob". It goes into one place only, a text or an
upload.

A file belongs to the circle it was uploaded into: a file of an area hangs
in the texts of that area, a file of a conversation in the messages of that
conversation, and nowhere else. A foreign attachment is dropped while saving,
without an error, so read the text back after saving if you want to be sure.

` + unattachedFileHelp + `

` + mediaTypeHelp,
		Example: `  minka uploads create screenshot.png --area 0199...
  minka uploads create report.csv --area 0199... --content-type text/csv
  minka uploads create shot.png --conversation 0199...`,
		Args: requireArgs("file"),
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cmd.Flags()
			if flags.Changed("area") == flags.Changed("conversation") {
				return usageErrorf(cmd, "give --area or --conversation, not both and not neither")
			}
			if flags.Changed("area") {
				if err := requireID(cmd, "--area", &areaID); err != nil {
					return err
				}
			} else if err := requireID(cmd, "--conversation", &conversationID); err != nil {
				return err
			}

			file, err := openFileToStore(args[0], name, contentType, fileLimit)
			if err != nil {
				return err
			}
			defer file.close()

			s, err := a.session()
			if err != nil {
				return err
			}
			upload := s.client.UploadToArea
			target := areaID
			if conversationID != "" {
				upload, target = s.client.UploadToConversation, conversationID
			}
			uploaded, err := upload(a.ctx, target, file.filename, file.mediaType, file.content, file.size)
			if err != nil {
				return storeRefusal(s, err)
			}

			summary := fmt.Sprintf("Uploaded %s as %s, %s", uploaded.Value.Filename, uploaded.Value.Kind, fileSize(uploaded.Value.Size))
			return a.ok(success{
				data:        uploaded.Raw,
				summary:     summary,
				notices:     []string{unattachedFileNotice},
				breadcrumbs: attachmentBreadcrumbs(conversationID != "", uploaded.Value.ID),
				text: func(w io.Writer) {
					fmt.Fprintf(w, "%s.\n%s\n\n%s\n", summary, uploaded.Value.AppURL, uploaded.Value.AttachmentSource)
				},
			})
		},
	}
	flags := cmd.Flags()
	areaFlag(cmd, &areaID, "Area the file goes into")
	flags.StringVar(&conversationID, "conversation", "", "Private conversation the file goes into")
	addFileToStoreFlags(cmd, &name, &contentType)

	return cmd
}

// unattachedFileHelp says how long Minka keeps a file nothing points to. The
// span is a floor: the file is taken away on a later sweep, never before.
const unattachedFileHelp = `A file is kept for good once a text or an upload carries it. One that nothing
carries is kept for at least seven days and taken away some time after that.`

const unattachedFileNotice = "the file is kept for good only once a text or an upload carries it; until then it is kept for at least seven days and taken away some time after"

// mediaTypeHelp says where the media type of a file comes from and what Minka
// holds it against: the bytes decide what a file is, and only a picture Minka
// shows where it stands is refused when the two disagree.
const mediaTypeHelp = `The media type comes from the name of the file and, failing that, from its
first bytes. Give --content-type where that guess is wrong. Minka reads the
bytes itself and keeps the type they show; it refuses a file only where the
bytes and the type disagree and one of the two is a picture it shows (AVIF,
GIF, JPEG, PNG or WebP). An SVG counts as a document, not as a picture.`

func addFileToStoreFlags(cmd *cobra.Command, name, contentType *string) {
	cmd.Flags().StringVar(name, "name", "", "Name the file gets in Minka, by default the name it has here")
	cmd.Flags().StringVar(contentType, "content-type", "", "Media type of the file, by default guessed from its name and its bytes")
}

// fileToStore is a file of this machine on its way into Minka, held against
// what Minka takes before a byte of it travels.
type fileToStore struct {
	content   *os.File
	size      int64
	filename  string // the name it gets in Minka
	mediaType string
}

func (f *fileToStore) close() {
	_ = f.content.Close()
}

// openFileToStore opens a file for storing. A file that is certainly too big
// is refused here, where it costs nothing, rather than after it travelled,
// and limit says what Minka takes for this kind of file.
func openFileToStore(path, name, contentType, limit string) (*fileToStore, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, &Error{Code: CodeUsage, Message: fmt.Sprintf("cannot read %s: %v", path, err)}
	}
	info, err := file.Stat()
	var refusal *Error
	switch {
	case err != nil:
		refusal = &Error{Code: CodeUsage, Message: fmt.Sprintf("cannot read %s: %v", path, err)}
	case info.IsDir():
		refusal = &Error{Code: CodeUsage, Message: fmt.Sprintf("%s is a directory, not a file", path)}
	case info.Size() > maxUploadBytes:
		refusal = &Error{Code: CodeUsage, Message: fmt.Sprintf("%s is %s, and %s", path, fileSize(info.Size()), limit)}
	}
	if refusal != nil {
		_ = file.Close()
		return nil, refusal
	}

	filename := name
	if filename == "" {
		filename = filepath.Base(path)
	}
	mediaType := contentType
	if mediaType == "" {
		if mediaType, err = mediaTypeOf(filename, file); err != nil {
			_ = file.Close()
			return nil, &Error{Code: CodeUsage, Message: fmt.Sprintf("cannot read %s: %v", path, err)}
		}
	}
	return &fileToStore{content: file, size: info.Size(), filename: filename, mediaType: mediaType}, nil
}

// storeRefusal classifies a file Minka did not store.
func storeRefusal(s *session, err error) *Error {
	e := s.fail(err)
	if e.Code == CodeNotFound {
		e.Hint = "There is no such area or conversation, or you are not in it."
	}
	switch e.APICode {
	case "contentTypeMismatch":
		e.Hint = "The bytes and the media type disagree, and one of the two is a picture Minka shows. Give the right type with --content-type."
	case "tooLarge":
		e.Hint = fileLimit + "."
	}
	return e
}

// attachmentBreadcrumbs say where an uploaded file can hang, which for a
// conversation is nowhere but that conversation.
func attachmentBreadcrumbs(inAConversation bool, blobID string) []Breadcrumb {
	if inAConversation {
		return []Breadcrumb{
			{Action: "attach-to-message", Cmd: "minka messages create <conversationId> - --format html", Description: "Say something that carries attachmentSource"},
		}
	}
	return []Breadcrumb{
		{Action: "attach-to-card", Cmd: "minka cards edit <cardId> --description - --description-format html", Description: "Send a description that carries attachmentSource"},
		{Action: "attach-to-comment", Cmd: "minka comments create <cardId> - --format html", Description: "Write a comment that carries attachmentSource"},
		{Action: "put-into-files", Cmd: "minka docs uploads create --blob " + blobID + " --tool <toolId>", Description: "Let the file stand on its own in a Docs & Files tool"},
	}
}

// mediaTypeOf is what the file says it is: the type its name stands for, or
// the one its first bytes look like. Reading those bytes puts the file back
// where it was, so that it is sent whole.
func mediaTypeOf(filename string, file io.ReadSeeker) (string, error) {
	if byName := mime.TypeByExtension(strings.ToLower(filepath.Ext(filename))); byName != "" {
		return byName, nil
	}

	head := make([]byte, 512)
	read, err := file.Read(head)
	if err != nil && err != io.EOF {
		return "", err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return http.DetectContentType(head[:read]), nil
}

// fileSize says how big a file is the way a person reads it.
func fileSize(bytes int64) string {
	const unit = 1000
	if bytes < unit {
		return fmt.Sprintf("%d bytes", bytes)
	}
	size, units := float64(bytes)/unit, []string{"kB", "MB", "GB"}
	for _, name := range units {
		if size < unit || name == units[len(units)-1] {
			return fmt.Sprintf("%.1f %s", size, name)
		}
		size /= unit
	}
	return fmt.Sprintf("%d bytes", bytes)
}
