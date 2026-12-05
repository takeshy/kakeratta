package store

import (
	"context"
	"time"

	"github.com/takeshy/kakeratta/internal/timeline"
)

// Workspace is one user's complete persistent state. File-backed and
// Firestore-backed implementations share this contract so the HTTP and persona
// layers do not know where data lives.
type Workspace interface {
	SocialValue(context.Context, string) (SocialValue, error)
	SwapSocialValue(context.Context, string, string, SocialValue) (bool, error)
	Publication(string) (Publication, error)
	ClaimPublication(string, Publication) (bool, error)
	SavePublication(string, Publication) error
	// ID is stable across reopenings; Root may be disposable scratch space.
	ID() string
	Root() string
	Append(timeline.Entry) error
	UpdateEntry(timeline.Entry) error
	SaveGoogleSearchText(context.Context, string, string) error
	UpdatePlace(context.Context, string, timeline.Place, timeline.Place) (timeline.Entry, bool, error)
	DeleteEntry(context.Context, string) ([]timeline.Entry, error)
	// CreateEntry and UpdateText optionally persist one initial routing request
	// before the entry becomes visible. Duplicate creation never queues twice.
	CreateEntry(timeline.Entry, ...Reaction) (timeline.Entry, bool, error)
	Timeline() ([]timeline.Entry, error)
	// SpeakerEntries is what one speaker said, newest first.
	SpeakerEntries(ctx context.Context, speaker string) ([]timeline.Entry, error)
	TimelinePage(context.Context, int, string) (TimelinePage, error)
	UpdateMedia(string, *timeline.Media) (timeline.Entry, error)
	// MarkDone sets or clears a scheduled entry's done mark.
	MarkDone(id string, done bool, at time.Time) (timeline.Entry, error)
	UpdateText(string, string, ...Reaction) (timeline.Entry, error)
	Entry(string) (timeline.Entry, bool)
	PutBlob([]byte, string) (string, error)
	Blob(string) ([]byte, string, error)
	DeleteBlob(string) error
	Memory(string) Memory
	MemoryMeta(string) Memory
	NotePaths(string) ([]string, error)
	Notes(string, []string) ([]Note, error)
	MemoryPage(string, string, int, func(Note) bool) (MemoryPage, error)
	Note(string, string) (Note, bool)
	WriteNote(string, string, string, ...NoteSource) error
	DeleteNote(string, string) error
	NotesBySource(string, string) ([]string, error)
	SaveReaction(Reaction) error
	CreateReaction(Reaction) error
	Reactions(context.Context) ([]Reaction, error)
	ClaimReaction(ctx context.Context, worker string, ttl time.Duration) (Reaction, []Reaction, bool, error)
	// ClaimRoutingReaction lets the accepting request start routing immediately.
	ClaimRoutingReaction(ctx context.Context, id, worker string, ttl time.Duration) (Reaction, bool, error)
	// PrepareReaction atomically checks ownership and releases a routed reaction
	// for ordered delivery, keeping its original position in the lane.
	PrepareReaction(ctx context.Context, id, worker string, delivery EntryDelivery, routing *Routing) (bool, error)
	RenewReaction(ctx context.Context, id, worker string, ttl time.Duration) (bool, error)
	ReleaseReaction(ctx context.Context, id, worker string) error
	FinishReaction(ctx context.Context, id, worker string, also ...string) (bool, error)
	// DeferReaction gives worker's claim up and holds the reaction back until
	// notBefore, its attempts spent afresh: work that cannot be done now and
	// must not be dropped.
	DeferReaction(ctx context.Context, id, worker string, notBefore time.Time) (bool, error)
	Record(ctx context.Context, collection, id string) ([]byte, bool, error)
	Records(ctx context.Context, collection string) (map[string][]byte, error)
	UpdateRecord(ctx context.Context, collection, id string, expire time.Time, change RecordChange) error
	Lock(ctx context.Context, name string) (context.Context, func(), error)
	SetClosing(ctx context.Context, closing bool) error
	NoteJobs() ([]NoteJob, error)
	SaveNoteJob(NoteJob) error
	DeleteNoteJob(string) error
	DropNoteSource(string, string) ([]string, error)
	SaveMemory(Memory) error
	ForgetMemory(string) error
	ConfiguredSettings() Settings
	Settings() Settings
	SaveSettings(Settings) error
	ClaimDailyCheckInAt(id, day string, at time.Time) (bool, time.Time, error)
	RecordWake(string, string) error
	Woke(string) ([]string, error)
	ForgetWakes(string) error
	SaveRouting(string, Routing) error
	UpdateRouting(string, func(*Routing) (*Routing, error)) error
	Routing(string) (*Routing, error)
	ForgetRouting(string) error
	Schedules(string) ([]Schedule, error)
	SaveSchedule(Schedule) (Schedule, error)
	UpdateSchedule(string, string, SchedulePatch) (Schedule, error)
	DeleteSchedule(string, string) error
	DeleteSchedules(string) error
	ClaimSchedule(string, time.Time, time.Time) (Schedule, bool, error)
	Skills(context.Context) (map[string][]byte, error)
	PersistSkill(string, []byte) error
	DeleteSkill(string) error
	// Export hands the whole workspace to sink as plain files in the layout a
	// local kakeratta reads, so a development server can serve it as is.
	Export(context.Context, ExportSink) error
	// Destroy removes everything the workspace holds, wherever it is kept. The
	// workspace is unusable afterwards; whoever holds it closes first.
	Destroy(context.Context) error
}
