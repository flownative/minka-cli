package cli

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/flownative/minka-cli/internal/markdown"
	"github.com/flownative/minka-cli/internal/richtext"
)

// picturesHelp says how a Markdown text brings its pictures along.
const picturesHelp = `An image whose path names a picture of this machine, ![Caption](pictures/stage.png),
brings the file into the area and shows it there, its words as the caption.
The path is relative and starts from --pictures-dir, or from the working
directory without it; an absolute path, one that leads out of that directory,
and a file that is no JPEG, PNG, GIF, WebP or AVIF picture are refused, and
nothing is sent. A file the text holds already, as docs export writes it
beside the page, stays as it is and is not uploaded again; words that are only
its file name keep the caption it has. Any other image becomes a link.`

// textPictures is what the pictures of a Markdown text are placed against:
// the area they go into, where their paths start, and the text they replace,
// whose files are kept rather than sent again.
type textPictures struct {
	areaID      func() (string, error)
	dir         string
	source      string
	attachments []api.Attachment
}

// pictureTypes are the types Minka shows where a picture stands; a file of
// any other would arrive as a download no image of the text asked for.
var pictureTypes = []string{"image/avif", "image/gif", "image/jpeg", "image/png", "image/webp"}

// localPicture is a file an image of the text names, opened and weighed.
type localPicture struct {
	destination string
	file        *fileToStore
	digest      [sha256.Size]byte
}

// placePictures turns the images of a Markdown text that name files of this
// machine into the files they stand for, by their destination. Every file is
// read before any is sent, so a path that names nothing sends nothing.
func (a *app) placePictures(s *session, text textPictures, destinations []string) (map[string]markdown.Picture, error) {
	pictures := make([]localPicture, 0, len(destinations))
	defer func() {
		for _, picture := range pictures {
			picture.file.close()
		}
	}()
	for _, destination := range destinations {
		picture, err := openPicture(text.dir, destination)
		if err != nil {
			return nil, err
		}
		pictures = append(pictures, picture)
	}

	placed := richtext.PlacedFiles(text.source)
	result := make(map[string]markdown.Picture, len(pictures))
	byDigest := map[[sha256.Size]byte]markdown.Picture{}
	areaID := ""
	for _, picture := range pictures {
		if same, found := byDigest[picture.digest]; found {
			result[picture.destination] = same
			continue
		}
		existing, err := a.fileHeldAlready(s, picture, text.attachments, placed)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			result[picture.destination], byDigest[picture.digest] = *existing, *existing
			continue
		}
		if areaID == "" {
			if areaID, err = text.areaID(); err != nil {
				return nil, err
			}
		}
		uploaded, err := s.client.UploadToArea(a.ctx, areaID, picture.file.filename, picture.file.mediaType, picture.file.content, picture.file.size)
		if err != nil {
			e := storeRefusal(s, err)
			e.Message = "nothing was written, " + picture.destination + " was not stored: " + e.Message
			return nil, e
		}
		handle := attachmentHandle(uploaded.Value.AttachmentSource)
		if handle == "" {
			return nil, &Error{Code: CodeAPI, Message: "Minka stored " + picture.destination + " but named no handle to place it with, nothing was written"}
		}
		presentation := ""
		if uploaded.Value.Kind == "image" {
			presentation = "gallery"
		}
		result[picture.destination] = markdown.Picture{Handle: handle, Presentation: presentation, Filename: uploaded.Value.Filename}
		byDigest[picture.digest] = result[picture.destination]
	}
	return result, nil
}

// openPicture opens the picture an image names. A path as a link writes it,
// with %20 for a blank, is read as such where the path as written names
// nothing.
func openPicture(dir, destination string) (localPicture, error) {
	path, err := pathOfPicture(dir, destination)
	if err != nil {
		return localPicture{}, err
	}
	if _, err := os.Stat(path); err != nil {
		if unescaped, unescapeErr := url.PathUnescape(destination); unescapeErr == nil && unescaped != destination {
			if path, err = pathOfPicture(dir, unescaped); err != nil {
				return localPicture{}, err
			}
		}
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return localPicture{}, &Error{
			Code:    CodeUsage,
			Message: "nothing was sent: the image " + destination + " names no file, there is no " + path,
			Hint:    "A relative path starts from --pictures-dir, or from the working directory without it.",
		}
	}
	file, err := openFileToStore(path, "", "", fileLimit)
	if err != nil {
		return localPicture{}, err
	}
	picture := localPicture{destination: destination, file: file}
	if err := picture.weigh(path); err != nil {
		file.close()
		return localPicture{}, err
	}
	return picture, nil
}

// pathOfPicture is the file an image names, below dir. Only a relative path
// that stays below it is taken, so a text from elsewhere sends no file of
// this machine it was not given.
func pathOfPicture(dir, destination string) (string, error) {
	path := filepath.FromSlash(destination)
	if !filepath.IsLocal(path) {
		base := "the working directory"
		if dir != "" {
			base = dir
		}
		return "", &Error{
			Code:    CodeUsage,
			Message: "nothing was sent: the image " + destination + " names a file outside " + base,
			Hint:    "Only a relative path below --pictures-dir, or below the working directory without it, is sent. Copy the picture there, or give --pictures-dir a directory that holds it.",
		}
	}
	if dir == "" {
		return path, nil
	}
	return filepath.Join(dir, path), nil
}

// weigh reads what the picture is and its digest. Its type comes from its
// bytes, not from its name: Minka decides by them how it shows the file.
func (p *localPicture) weigh(path string) error {
	head := make([]byte, 512)
	read, err := io.ReadFull(p.file.content, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return &Error{Code: CodeUsage, Message: fmt.Sprintf("cannot read %s: %v", path, err)}
	}
	mediaType := pictureType(head[:read])
	if !slices.Contains(pictureTypes, mediaType) {
		return &Error{
			Code:    CodeUsage,
			Message: "nothing was sent: the image " + p.destination + " names " + path + ", which is no picture Minka shows (" + mediaType + ")",
			Hint:    "Only JPEG, PNG, GIF, WebP and AVIF pictures come along from Markdown. Store another file with minka docs uploads create.",
		}
	}
	p.file.mediaType = mediaType
	hash := sha256.New()
	if _, err = p.file.content.Seek(0, io.SeekStart); err == nil {
		if _, err = io.Copy(hash, p.file.content); err == nil {
			_, err = p.file.content.Seek(0, io.SeekStart)
		}
	}
	if err != nil {
		return &Error{Code: CodeUsage, Message: fmt.Sprintf("cannot read %s: %v", path, err)}
	}
	hash.Sum(p.digest[:0])
	return nil
}

// pictureType is the type the first bytes of a file say. The standard
// sniffing knows no AVIF, whose ftyp box names it.
func pictureType(head []byte) string {
	if len(head) >= 12 && string(head[4:8]) == "ftyp" && (string(head[8:12]) == "avif" || string(head[8:12]) == "avis") {
		return "image/avif"
	}
	mediaType, _, _ := strings.Cut(http.DetectContentType(head), ";")
	return mediaType
}

// fileHeldAlready finds the file of the text a picture is a copy of. Minka
// writes a picture anew on the way in, so only a download of it, as an export
// holds, has its bytes; the size picks the files worth fetching.
func (a *app) fileHeldAlready(s *session, picture localPicture, attachments []api.Attachment, placed map[string]richtext.PlacedFile) (*markdown.Picture, error) {
	for _, attachment := range attachments {
		standing, found := placed[strings.ToLower(attachment.ID)]
		if !found || attachment.ByteSize != picture.file.size {
			continue
		}
		same, err := a.hasDigest(s, attachment.ID, picture.digest)
		if err != nil {
			return nil, err
		}
		if same {
			return &markdown.Picture{Handle: standing.Handle, Presentation: standing.Presentation, Filename: attachment.Filename, Caption: standing.Caption}, nil
		}
	}
	return nil, nil
}

func (a *app) hasDigest(s *session, blobID string, digest [sha256.Size]byte) (bool, error) {
	content, err := s.client.FileBytes(a.ctx, blobID, "original")
	if err != nil {
		return false, s.fail(err)
	}
	defer func() { _ = content.Body.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, content.Body); err != nil {
		return false, &Error{Code: CodeNetwork, Message: "reading a file of the text: " + err.Error()}
	}
	return bytes.Equal(hash.Sum(nil), digest[:]), nil
}

// attachmentHandle is the handle in the attachmentSource of an upload.
func attachmentHandle(source string) string {
	for _, file := range richtext.PlacedFiles(source) {
		return file.Handle
	}
	return ""
}
