package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/takeshy/kakeratta/internal/timeline"
)

type memoryBlobs struct {
	data map[string][]byte
	mime map[string]string
}

func (b *memoryBlobs) Put(name string, data []byte, mime string) error {
	if b.data == nil {
		b.data, b.mime = map[string][]byte{}, map[string]string{}
	}
	b.data[name] = append([]byte(nil), data...)
	b.mime[name] = mime
	return nil
}

func (b *memoryBlobs) Get(name string) ([]byte, string, error) {
	data, ok := b.data[name]
	if !ok {
		return nil, "", errors.New("not found")
	}
	return append([]byte(nil), data...), b.mime[name], nil
}

func (b *memoryBlobs) Delete(name string) error {
	delete(b.data, name)
	delete(b.mime, name)
	return nil
}

func (b *memoryBlobs) Purge() error {
	b.data, b.mime = nil, nil
	return nil
}

func (b *memoryBlobs) List() ([]string, error) {
	names := make([]string, 0, len(b.data))
	for name := range b.data {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// An update replaces the current entry within its daily snapshot.
func TestLaterUpdateReplacesCurrentEntry(t *testing.T) {
	s := open(t)
	entry := timeline.Entry{
		ID: "e1", Kind: timeline.KindPost, Speaker: timeline.User,
		Text: "撮った", At: time.Now(), Media: &timeline.Media{BlobID: "b1"},
	}
	if err := s.Append(entry); err != nil {
		t.Fatal(err)
	}
	read := time.Now()
	entry.Media = &timeline.Media{BlobID: "b1", Text: "読み取った文字", ReadAt: &read}
	if err := s.Append(entry); err != nil {
		t.Fatal(err)
	}
	entries, err := s.Timeline()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want one after the update", len(entries))
	}
	if entries[0].Media.Text != "読み取った文字" {
		t.Fatalf("the later version did not win: %+v", entries[0].Media)
	}
}

func TestEntriesComeBackOldestFirst(t *testing.T) {
	s := open(t)
	now := time.Now()
	// Written out of order, the way a late remark arrives after a newer post.
	_ = s.Append(timeline.Entry{ID: "b", Kind: timeline.KindPost, At: now.Add(time.Minute)})
	_ = s.Append(timeline.Entry{ID: "a", Kind: timeline.KindPost, At: now})
	entries, _ := s.Timeline()
	if len(entries) != 2 || entries[0].ID != "a" {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestBlobStoreCanBeReplacedByObjectStorage(t *testing.T) {
	s := open(t)
	objects := &memoryBlobs{}
	s.SetBlobStore(objects)
	id, err := s.PutBlob([]byte("image"), "image/webp")
	if err != nil {
		t.Fatal(err)
	}
	data, mime, err := s.Blob(id)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "image" || mime != "image/webp" {
		t.Fatalf("blob = %q, %q", data, mime)
	}
	if _, err := os.Stat(filepath.Join(s.Root(), "blobs", id)); !os.IsNotExist(err) {
		t.Fatalf("blob was unexpectedly written locally: %v", err)
	}
}

func TestDailySnapshotSurvivesReopen(t *testing.T) {
	s := open(t)
	at := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	if err := s.Append(timeline.Entry{ID: "post", Kind: timeline.KindPost, At: at, Text: "original"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Append(timeline.Entry{ID: "post", Kind: timeline.KindPost, At: at, Text: "edited"}); err != nil {
		t.Fatal(err)
	}
	var saved []timeline.Entry
	if err := readJSON(s.path("timeline", "2026", "09", "30.json"), &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0].Text != "edited" {
		t.Fatalf("snapshot = %+v", saved)
	}
	reopened, err := Open(s.Root())
	if err != nil {
		t.Fatal(err)
	}
	entry, exists := reopened.Entry("post")
	if !exists || entry.Text != "edited" {
		t.Fatalf("entry = %+v, exists = %v", entry, exists)
	}
}

func TestMediaUpdateCannotResurrectDeletedPost(t *testing.T) {
	s := open(t)
	entry := timeline.Entry{ID: "post", Kind: timeline.KindPost}
	if err := s.Append(entry); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteEntry(context.Background(), entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateMedia(entry.ID, &timeline.Media{Text: "late OCR"}); err == nil {
		t.Fatal("missing entry updated")
	}
	if err := s.UpdateEntry(entry); !errors.Is(err, ErrEntryMissing) {
		t.Fatalf("update = %v", err)
	}
	if _, ok := s.Entry(entry.ID); ok {
		t.Fatal("deleted post resurrected")
	}
}

func TestBlobsRoundTripAndRefuseAWayOut(t *testing.T) {
	s := open(t)
	id, err := s.PutBlob([]byte{0x89, 'P', 'N', 'G'}, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	data, mime, err := s.Blob(id)
	if err != nil || len(data) != 4 || mime != "image/png" {
		t.Fatalf("blob = %v %q (%v)", data, mime, err)
	}
	// The id comes off a URL, so it is user input.
	for _, bad := range []string{"../settings.json", "a/b", `a\b`, ""} {
		if _, _, err := s.Blob(bad); err == nil {
			t.Fatalf("read %q", bad)
		}
	}
}

// The notes are the persona's own text and the only past it has. The app stores
// them under the names it chose and has no opinion about what is in them.
func TestMemoryIsWhateverThePersonaWrote(t *testing.T) {
	s := open(t)
	if memory := s.Memory("gourmet"); len(memory.Notes) != 0 || memory.Wakes != 0 {
		t.Fatalf("a persona starts with nothing: %+v", memory)
	}
	if err := s.WriteNote("gourmet", "tastes/tonkotsu.md", "---\ntype: Preference\n---\n豚骨に寄る"); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteNote("gourmet", "shops/jiro.md", "三田"); err != nil {
		t.Fatal(err)
	}
	back := s.Memory("gourmet")
	if len(back.Notes) != 2 || back.Notes[0].Path != "shops/jiro.md" || back.Notes[1].Path != "tastes/tonkotsu.md" {
		t.Fatalf("notes = %+v", back.Notes)
	}

	// Separate domains mean separate memories, and that is the whole point:
	// what is kept stays concentrated because nothing else lands in it.
	if other := s.Memory("tech"); len(other.Notes) != 0 {
		t.Fatalf("another persona's notes leaked: %+v", other.Notes)
	}
	if err := s.ForgetMemory("gourmet"); err != nil {
		t.Fatal(err)
	}
	if len(s.Memory("gourmet").Notes) != 0 {
		t.Fatal("forgetting did not")
	}
}

// Writing one piece leaves every other piece exactly as it was. That is the
// whole reason the pieces have names.
func TestWritingOnePieceLeavesTheRestAlone(t *testing.T) {
	s := open(t)
	_ = s.WriteNote("gourmet", "index.md", "最初の目次")
	_ = s.WriteNote("gourmet", "tastes/tonkotsu.md", "豚骨")
	_ = s.WriteNote("gourmet", "tastes/tonkotsu.md", "豚骨（更新）")

	notes := s.Memory("gourmet").Notes
	if len(notes) != 2 {
		t.Fatalf("notes = %+v", notes)
	}
	byPath := map[string]string{}
	for _, note := range notes {
		byPath[note.Path] = note.Text
	}
	if byPath["index.md"] != "最初の目次" {
		t.Fatalf("an untouched piece changed: %q", byPath["index.md"])
	}
	if byPath["tastes/tonkotsu.md"] != "豚骨（更新）" {
		t.Fatalf("the rewritten piece = %q", byPath["tastes/tonkotsu.md"])
	}

	// Throwing one away is the persona's decision, and it takes nothing else.
	if err := s.DeleteNote("gourmet", "tastes/tonkotsu.md"); err != nil {
		t.Fatal(err)
	}
	if remaining := s.Memory("gourmet").Notes; len(remaining) != 1 || remaining[0].Path != "index.md" {
		t.Fatalf("remaining = %+v", remaining)
	}
}

// The names come from a model, so they are the one thing about the notes the
// app does check - not for what they mean, but so a persona stays in its own
// directory.
func TestNoteNamesCannotEscape(t *testing.T) {
	s := open(t)
	for _, bad := range []string{"../settings.json", "a/../../b", "", ".hidden", "a/b/c/d/e/f/g.md"} {
		if err := s.WriteNote("gourmet", bad, "x"); err == nil {
			t.Fatalf("wrote %q", bad)
		}
	}
	// A leading slash is the bundle-relative form the format uses for links, so
	// it means the root of this persona's own notes - not the root of anything
	// else. A name that looks alarming is still just a name inside the bundle.
	if err := s.WriteNote("gourmet", "/etc/passwd", "x"); err != nil {
		t.Fatal(err)
	}
	// A name with no extension is still a name; it just gets one.
	if err := s.WriteNote("gourmet", "tastes/tonkotsu", "x"); err != nil {
		t.Fatal(err)
	}
	paths := []string{}
	for _, note := range s.Memory("gourmet").Notes {
		paths = append(paths, note.Path)
	}
	if len(paths) != 2 || paths[0] != "etc/passwd.md" || paths[1] != "tastes/tonkotsu.md" {
		t.Fatalf("paths = %v", paths)
	}
	// And it really is inside the persona's directory, not beside the settings.
	if _, err := os.Stat(filepath.Join(s.Root(), "memory", "gourmet", "etc", "passwd.md")); err != nil {
		t.Fatalf("the note did not land in the persona's own directory: %v", err)
	}
}

func TestKeysAreNotInTheDefaults(t *testing.T) {
	s := open(t)
	settings := s.Settings()
	if settings.APIKey != "" || settings.Search.APIKey != "" {
		t.Fatal("a key appeared from nowhere")
	}
	// The contrast between the tiers is the experience, so the ones that ship
	// filled in must not be the same model.
	if settings.LowModel == settings.MiddleModel {
		t.Fatal("low and middle are the same model by default")
	}
	// The high tier starts with Ultra.
	if settings.HighModel != NemotronSuperVL {
		t.Fatalf("high tier should use Ultra, got %q", settings.HighModel)
	}
}

func TestCreateEntryConcurrentRetries(t *testing.T) {
	s := open(t)
	results := make(chan bool, 12)
	for i := 0; i < 12; i++ {
		go func() {
			_, created, err := s.CreateEntry(timeline.Entry{ID: "same", Kind: timeline.KindPost, Speaker: timeline.User, Text: "once", At: time.Now()})
			if err != nil {
				t.Error(err)
			}
			results <- created
		}()
	}
	count := 0
	for i := 0; i < 12; i++ {
		if <-results {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("created %d times", count)
	}
	entries, err := s.Timeline()
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries=%d err=%v", len(entries), err)
	}
}
