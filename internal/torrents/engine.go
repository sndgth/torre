// Package torrents runs the BitTorrent client and gives the app torrents
// to play and download.
package torrents

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"

	"github.com/torre/app/internal/media"
)

// Config configures the client.
type Config struct {
	// DownloadDir is where the media of every session is written. Streaming
	// and downloading share it: what streams is a file growing in it.
	DownloadDir string
	// ListenPort is the BitTorrent port, 0 for a random one.
	ListenPort int
	// MaxConnections is the most peers per torrent.
	MaxConnections int
	// Seed keeps completed downloads available to peers.
	Seed bool
	// MetadataTimeout is how long to wait for a torrent's info.
	MetadataTimeout time.Duration
	// StreamCacheBytes is how much decoded torrent data a streaming
	// session may keep in RAM. Downloads ignore it; they write to disk.
	StreamCacheBytes int64
	// Logger receives client logs; nil silences them.
	Logger *slog.Logger
}

// Engine is the BitTorrent client and its sessions.
type Engine struct {
	cfg    Config
	client *torrent.Client
	mu     sync.Mutex
	sess   map[string]*Session
	closed bool
}

// Session is one torrent the app uses.
type Session struct {
	engine        *Engine
	t             *torrent.Torrent
	store         storage.ClientImplCloser
	InfoHash      string
	Name          string
	Dir           string
	Mode          string // "stream" or "download"
	AddedAt       time.Time
	memory        bool // streaming uses the bounded RAM cache
	storageOpened bool

	mu        sync.Mutex
	file      int
	err       string
	lastBytes int64
	lastUp    int64
	lastTime  time.Time
	downRate  float64
	upRate    float64
	notify    string // a short message for the UI, such as "metadata"
}

// File is a file in a session.
type File struct {
	Index     int
	Path      string
	Size      int64
	Completed int64
	Selected  bool
	Video     bool
}

// Status is a snapshot of a session for the interface.
type Status struct {
	InfoHash        string
	Name            string
	Dir             string
	Mode            string
	Files           []File
	File            int
	Length          int64
	Completed       int64
	Progress        float64
	DownloadRate    float64
	UploadRate      float64
	Seeders         int // connected seeders
	Peers           int // connected peers
	KnownPeers      int
	TotalPeers      int
	Connected       int
	Pieces          int
	PiecesComplete  int
	ETA             time.Duration
	Error           string
	Done            bool
	Paused          bool
	Seeding         bool
	TorrentName     string
	SelectedPath    string
	MetadataPending bool
	CacheBytes      int64
	Memory          bool
}

// Peer is one connected peer.
type Peer struct {
	Address      string
	Client       string
	DownloadRate float64
	UploadRate   float64
	Progress     float64
	Pieces       int
	Encrypted    bool
	Source       string
}

// New starts the client.
func New(ctx context.Context, cfg Config) (*Engine, error) {
	if cfg.DownloadDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		cfg.DownloadDir = filepath.Join(home, "Downloads", "Torre")
	}
	if err := os.MkdirAll(cfg.DownloadDir, 0o755); err != nil {
		return nil, err
	}
	if cfg.MaxConnections <= 0 {
		cfg.MaxConnections = 60
	}
	if cfg.MetadataTimeout <= 0 {
		cfg.MetadataTimeout = 2 * time.Minute
	}
	if cfg.StreamCacheBytes <= 0 {
		cfg.StreamCacheBytes = 512 << 20
	}
	cc := torrent.NewDefaultClientConfig()
	cc.DataDir = cfg.DownloadDir
	cc.DefaultStorage = unusedStorage{}
	cc.ListenPort = cfg.ListenPort
	cc.EstablishedConnsPerTorrent = cfg.MaxConnections
	cc.HalfOpenConnsPerTorrent = max(4, cfg.MaxConnections/4)
	cc.Seed = cfg.Seed
	cc.NoDefaultPortForwarding = true
	cc.HTTPUserAgent = "Torre/0.1"
	cc.DisableWebtorrent = true
	if cfg.Logger != nil {
		cc.Slogger = cfg.Logger
	} else {
		cc.Slogger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	cl, err := torrent.NewClient(cc)
	if err != nil {
		return nil, err
	}
	return &Engine{cfg: cfg, client: cl, sess: map[string]*Session{}}, nil
}

// Close stops every torrent and the client.
func (e *Engine) Close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	sessions := make([]*Session, 0, len(e.sess))
	for _, s := range e.sess {
		sessions = append(sessions, s)
	}
	e.sess = map[string]*Session{}
	e.mu.Unlock()
	for _, s := range sessions {
		s.t.Drop()
		s.mu.Lock()
		store := s.store
		s.store = nil
		s.mu.Unlock()
		if store != nil {
			store.Close()
		}
	}
	e.client.Close()
}

// Config returns the engine's configuration.
func (e *Engine) Config() Config { return e.cfg }

// SetStreamCacheBytes changes the RAM window used by new streaming
// sessions. Existing streams keep the cap they started with.
func (e *Engine) SetStreamCacheBytes(n int64) {
	if n <= 0 {
		n = 512 << 20
	}
	e.cfg.StreamCacheBytes = n
}

// SetSeed turns seeding on or off for the client's torrents.
func (e *Engine) SetSeed(on bool) {
	e.cfg.Seed = on
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, s := range e.sess {
		if on {
			s.t.AllowDataUpload()
		} else {
			s.t.DisallowDataUpload()
		}
	}
}

// DirFor returns the directory a torrent's files are written to.
func (e *Engine) DirFor(name, infoHash string) string {
	return filepath.Join(e.cfg.DownloadDir, safeFolder(name, infoHash))
}

// Get returns a session by info hash, if it is running.
func (e *Engine) Get(infoHash string) *Session {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.sess[infoHash]
}

// Sessions returns the running sessions.
func (e *Engine) Sessions() []*Session {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]*Session, 0, len(e.sess))
	for _, s := range e.sess {
		out = append(out, s)
	}
	return out
}

// Add opens a torrent. infoHash may be empty, in which case it is read
// from the magnet. mode is "stream" or "download".
func (e *Engine) Add(ctx context.Context, magnet, infoHash, name, mode string) (*Session, error) {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil, errors.New("torrent client is closed")
	}
	if infoHash != "" {
		if s := e.sess[infoHash]; s != nil {
			s.mu.Lock()
			paused := s.Mode == "paused"
			if mode == "download" {
				s.Mode = "download"
			}
			s.mu.Unlock()
			if mode == "download" {
				s.t.AllowDataDownload()
			} else if paused {
				s.Resume()
			}
			e.mu.Unlock()
			return s, nil
		}
	}
	e.mu.Unlock()

	if magnet == "" {
		return nil, errors.New("no magnet link")
	}
	spec, err := torrent.TorrentSpecFromMagnetUri(magnet)
	if err != nil {
		return nil, fmt.Errorf("magnet: %w", err)
	}
	hash := spec.InfoHash.HexString()
	if infoHash == "" {
		infoHash = hash
	}
	if name == "" {
		name = spec.DisplayName
	}
	var (
		dir    string
		st     storage.ClientImplCloser
		memory bool
	)
	if mode == "download" {
		dir = e.DirFor(name, infoHash)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		st = storage.NewFileOpts(storage.NewFileClientOpts{
			ClientBaseDir: dir,
			TorrentDirMaker: func(baseDir string, info *metainfo.Info, ih metainfo.Hash) string {
				return baseDir
			},
		})
	} else {
		mem := newMemoryStorage(e.cfg.StreamCacheBytes)
		st = mem
		memory = true
	}
	spec.Storage = st
	// Open the storage only when the session is actually used. A stream can
	// later become a download and choose the file storage before anything
	// was written.
	spec.DeferStorageOpen = true
	t, isNew, err := e.client.AddTorrentSpec(spec)
	if err != nil {
		st.Close()
		return nil, err
	}
	_ = isNew
	if memory {
		st.(*memoryStorage).setTorrent(t)
	}
	s := &Session{
		engine:   e,
		t:        t,
		store:    st,
		InfoHash: infoHash,
		Name:     name,
		Dir:      dir,
		Mode:     mode,
		AddedAt:  time.Now(),
		memory:   memory,
		file:     -1,
	}
	if mode == "download" {
		t.AllowDataUpload()
	} else {
		t.DisallowDataUpload()
	}
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		t.Drop()
		st.Close()
		return nil, errors.New("torrent client is closed")
	}
	// Another goroutine may have added the same torrent meanwhile.
	if other := e.sess[infoHash]; other != nil {
		e.mu.Unlock()
		if isNew {
			t.Drop()
			st.Close()
		}
		return other, nil
	}
	e.sess[infoHash] = s
	e.mu.Unlock()
	return s, nil
}

// WaitInfo waits until the torrent has its metadata, or the context ends,
// or the metadata timeout passes.
func (s *Session) WaitInfo(ctx context.Context) error {
	if s.t.Info() != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, s.engine.cfg.MetadataTimeout)
	defer cancel()
	select {
	case <-s.t.GotInfo():
		return nil
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return errors.New("timed out waiting for torrent metadata: no peers answered")
		}
		return ctx.Err()
	}
}

// Files returns the torrent's files.
func (s *Session) Files() []File {
	if s.t.Info() == nil {
		return nil
	}
	s.mu.Lock()
	selectedFile := s.file
	opened := s.storageOpened
	s.mu.Unlock()
	files := s.t.Files()
	out := make([]File, 0, len(files))
	for i, f := range files {
		prio := f.Priority()
		var done int64
		if opened {
			done = f.BytesCompleted()
		}
		out = append(out, File{
			Index:     i,
			Path:      f.Path(),
			Size:      f.Length(),
			Completed: done,
			Selected:  i == selectedFile || prio != torrent.PiecePriorityNone,
			Video:     media.IsVideo(f.Path()),
		})
	}
	return out
}

// ChooseFile sets the file played and gives it priority.
func (s *Session) ChooseFile(index int) error {
	if s.t.Info() == nil {
		return errors.New("torrent metadata is not available yet")
	}
	files := s.t.Files()
	if index < 0 || index >= len(files) {
		return fmt.Errorf("file %d is not in the torrent", index)
	}
	for i, f := range files {
		if i != index && s.Mode == "stream" {
			f.SetPriority(torrent.PiecePriorityNone)
		}
	}
	s.mu.Lock()
	s.file = index
	s.mu.Unlock()
	return nil
}

// BestFile picks the file to play, from the file the user played last or
// the best video.
func (s *Session) BestFile(preferred int) int {
	if s.t.Info() == nil {
		return -1
	}
	files := s.t.Files()
	if preferred >= 0 && preferred < len(files) && media.IsVideo(files[preferred].Path()) {
		return preferred
	}
	names := make([]string, len(files))
	sizes := make([]int64, len(files))
	for i, f := range files {
		names[i], sizes[i] = f.Path(), f.Length()
	}
	return media.BestVideo(names, sizes)
}

// EnsureStorage opens the session's storage once its info is available.
func (s *Session) EnsureStorage(ctx context.Context) error {
	s.mu.Lock()
	opened := s.storageOpened
	s.mu.Unlock()
	if opened {
		return nil
	}
	if s.t.Info() == nil {
		return errors.New("torrent metadata is not available yet")
	}
	if err := s.t.OpenStorage(ctx, nil); err != nil {
		return err
	}
	s.mu.Lock()
	s.storageOpened = true
	s.mu.Unlock()
	return nil
}

// UsesMemory reports whether the session streams into the bounded RAM
// cache instead of writing media to disk.
func (s *Session) UsesMemory() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.memory
}

// CacheBytes is the piece data currently held in RAM.
func (s *Session) CacheBytes() int64 {
	s.mu.Lock()
	store := s.store
	s.mu.Unlock()
	if m, ok := store.(*memoryStorage); ok {
		return m.Bytes()
	}
	return 0
}

// ClearStreamCache frees streamed pieces that are no longer needed. Safe to
// call on a download; it does nothing there.
func (s *Session) ClearStreamCache() {
	s.mu.Lock()
	store := s.store
	s.mu.Unlock()
	if m, ok := store.(*memoryStorage); ok {
		m.Clear()
	}
}

// PromoteToDownload switches a streaming session from the RAM cache to the
// configured media folder, then downloads every file. The caller starts the
// download after this returns.
func (s *Session) PromoteToDownload(ctx context.Context) error {
	s.mu.Lock()
	if !s.memory {
		s.mu.Unlock()
		if err := s.EnsureStorage(ctx); err != nil {
			return err
		}
		s.mu.Lock()
		s.Mode = "download"
		s.mu.Unlock()
		s.t.AllowDataDownload()
		return nil
	}
	opened := s.storageOpened
	s.mu.Unlock()

	dir := s.engine.DirFor(s.Name, s.InfoHash)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	fileStore := storage.NewFileOpts(storage.NewFileClientOpts{
		ClientBaseDir: dir,
		TorrentDirMaker: func(baseDir string, info *metainfo.Info, ih metainfo.Hash) string {
			return baseDir
		},
	})
	if !opened {
		if err := s.t.OpenStorage(ctx, fileStore); err != nil {
			fileStore.Close()
			return fmt.Errorf("opening download storage: %w", err)
		}
		s.mu.Lock()
		old := s.store
		s.store = fileStore
		s.Dir = dir
		s.Mode = "download"
		s.memory = false
		s.storageOpened = true
		s.mu.Unlock()
		if old != nil {
			old.Close()
		}
		s.t.AllowDataDownload()
		s.t.AllowDataUpload()
		return nil
	}

	// The stream already opened its storage, and a torrent's storage cannot
	// be swapped. Re-add the same metainfo on the file storage instead.
	mi := s.t.Metainfo()
	spec, err := torrent.TorrentSpecFromMetaInfoErr(&mi)
	if err != nil {
		fileStore.Close()
		return fmt.Errorf("preparing download: %w", err)
	}
	spec.Storage = fileStore
	spec.DeferStorageOpen = true
	// The generated metainfo can carry a piece-layer map without the roots
	// the client expects. The v1 piece hashes are enough for reading and
	// downloading, so let the new torrent use those.
	spec.PieceLayers = nil
	s.mu.Lock()
	oldStore := s.store
	oldTorrent := s.t
	s.mu.Unlock()
	oldTorrent.Drop()
	if oldStore != nil {
		oldStore.Close()
	}
	nt, _, err := s.engine.client.AddTorrentSpec(spec)
	if err != nil {
		fileStore.Close()
		return fmt.Errorf("re-adding for download: %w", err)
	}
	select {
	case <-nt.GotInfo():
	case <-ctx.Done():
		fileStore.Close()
		return ctx.Err()
	}
	if err := nt.OpenStorage(ctx, nil); err != nil {
		fileStore.Close()
		return fmt.Errorf("opening download storage: %w", err)
	}
	s.mu.Lock()
	s.t = nt
	s.store = fileStore
	s.Dir = dir
	s.Mode = "download"
	s.memory = false
	s.storageOpened = true
	s.mu.Unlock()
	nt.AllowDataDownload()
	nt.AllowDataUpload()
	return nil
}

// DownloadAll marks every file for download.
func (s *Session) DownloadAll() {
	s.mu.Lock()
	s.Mode = "download"
	s.mu.Unlock()
	s.t.AllowDataUpload()
	if s.t.Info() != nil {
		s.t.DownloadAll()
	}
}

// FilePath returns the path on disk of a file.
func (s *Session) FilePath(index int) string {
	if s.t.Info() == nil {
		return ""
	}
	files := s.t.Files()
	if index < 0 || index >= len(files) {
		return ""
	}
	return filepath.Join(s.Dir, filepath.FromSlash(files[index].Path()))
}

// Length returns the length of a file.
func (s *Session) Length(index int) int64 {
	if s.t.Info() == nil {
		return 0
	}
	files := s.t.Files()
	if index < 0 || index >= len(files) {
		return 0
	}
	return files[index].Length()
}

// Reader returns a reader of a file for an HTTP range request. The caller
// closes it.
func (s *Session) Reader(ctx context.Context, index int) (io.ReadSeekCloser, int64, error) {
	if s.t.Info() == nil {
		return nil, 0, errors.New("torrent metadata is not available yet")
	}
	if err := s.EnsureStorage(ctx); err != nil {
		return nil, 0, err
	}
	files := s.t.Files()
	if index < 0 || index >= len(files) {
		return nil, 0, fmt.Errorf("file %d is not in the torrent", index)
	}
	f := files[index]
	r := f.NewReader()
	r.SetContext(ctx)
	// A few seconds of video ahead of the play position, so seeking feels
	// immediate without downloading the whole file at once.
	r.SetReadahead(24 << 20)
	return r, f.Length(), nil
}

// ReadFile reads a whole file, for small sidecars such as subtitles. It
// refuses files larger than max before reading them.
func (s *Session) ReadFile(ctx context.Context, index int, max int64) ([]byte, error) {
	if s.t.Info() == nil {
		return nil, errors.New("torrent metadata is not available yet")
	}
	if err := s.EnsureStorage(ctx); err != nil {
		return nil, err
	}
	files := s.t.Files()
	if index < 0 || index >= len(files) {
		return nil, fmt.Errorf("file %d is not in the torrent", index)
	}
	f := files[index]
	if f.Length() > max {
		return nil, fmt.Errorf("%s is too large to read as a subtitle (%s)", f.Path(), bytesText(f.Length()))
	}
	r := f.NewReader()
	r.SetContext(ctx)
	r.SetReadahead(1 << 20)
	defer r.Close()
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, io.LimitReader(r, max+1)); err != nil {
		return nil, err
	}
	if int64(buf.Len()) > max {
		return nil, fmt.Errorf("%s is too large to read as a subtitle", f.Path())
	}
	return buf.Bytes(), nil
}

// bytesText formats a size for an error message.
func bytesText(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// Status snapshots the session.
func (s *Session) Status() Status {
	s.mu.Lock()
	sample := time.Now()
	st := s.t.Stats()
	read := st.BytesReadUsefulData.Int64()
	written := st.BytesWrittenData.Int64()
	if !s.lastTime.IsZero() {
		dt := sample.Sub(s.lastTime).Seconds()
		if dt >= 0.4 {
			s.downRate = float64(read-s.lastBytes) / dt
			s.upRate = float64(written-s.lastUp) / dt
			s.lastBytes, s.lastUp, s.lastTime = read, written, sample
		}
	} else {
		s.lastBytes, s.lastUp, s.lastTime = read, written, sample
	}
	file := s.file
	mode := s.Mode
	errText := s.err
	downRate, upRate := s.downRate, s.upRate
	opened := s.storageOpened
	memory := s.memory
	s.mu.Unlock()
	cacheBytes := int64(0)
	if memory {
		cacheBytes = s.CacheBytes()
	}

	info := s.t.Info()
	length := s.t.Length()
	var completed int64
	if opened {
		completed = s.t.BytesCompleted()
	}
	stat := Status{
		InfoHash:        s.InfoHash,
		Name:            s.Name,
		Dir:             s.Dir,
		Mode:            mode,
		File:            file,
		Length:          length,
		Completed:       completed,
		DownloadRate:    downRate,
		UploadRate:      upRate,
		Seeders:         st.ConnectedSeeders,
		Peers:           st.ActivePeers,
		KnownPeers:      st.TotalPeers,
		TotalPeers:      st.TotalPeers,
		Connected:       st.ActivePeers,
		Error:           errText,
		Done:            length > 0 && completed >= length,
		MetadataPending: info == nil,
		Paused:          mode == "paused",
		CacheBytes:      cacheBytes,
		Memory:          memory,
	}
	if length > 0 {
		stat.Progress = float64(completed) / float64(length)
	}
	if downRate > 0 && length > completed {
		stat.ETA = time.Duration(float64(length-completed)/downRate) * time.Second
	}
	if info != nil {
		stat.Pieces = s.t.NumPieces()
		if opened {
			stat.PiecesComplete = st.PiecesComplete
			stat.Seeding = s.t.Seeding()
		}
		if files := s.Files(); len(files) > 0 {
			stat.Files = files
			if file >= 0 && file < len(files) {
				stat.SelectedPath = files[file].Path
			}
			stat.TorrentName = s.t.Name()
		}
	}
	return stat
}

// Peers lists the connected peers.
func (s *Session) Peers() []Peer {
	if s.t.Info() == nil {
		return nil
	}
	conns := s.t.PeerConns()
	out := make([]Peer, 0, len(conns))
	for _, pc := range conns {
		ps := pc.Stats()
		p := Peer{
			Address:      pc.RemoteAddr.String(),
			DownloadRate: ps.DownloadRate,
			UploadRate:   ps.LastWriteUploadRate,
			Pieces:       ps.RemotePieceCount,
			Source:       string(pc.Discovery),
			Encrypted:    pc.PeerPrefersEncryption,
		}
		if v := pc.PeerClientName.Load(); v != nil {
			p.Client, _ = v.(string)
		}
		if n := s.t.NumPieces(); n > 0 {
			p.Progress = float64(ps.RemotePieceCount) / float64(n)
		}
		out = append(out, p)
	}
	return out
}

// SetError records an error to show in the interface.
func (s *Session) SetError(err error) {
	s.mu.Lock()
	if err == nil {
		s.err = ""
	} else {
		s.err = err.Error()
	}
	s.mu.Unlock()
}

// Pause stops data transfer without removing the torrent.
func (s *Session) Pause() {
	s.t.DisallowDataDownload()
	s.mu.Lock()
	s.Mode = "paused"
	s.mu.Unlock()
}

// Resume starts data transfer again.
func (s *Session) Resume() {
	s.t.AllowDataDownload()
	s.mu.Lock()
	s.Mode = "download"
	s.mu.Unlock()
}

// Err is the session's error, if any.
func (s *Session) Err() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Remove stops the torrent and closes its storage. dir is the folder the
// download was written to, as recorded when it started: a download from an
// earlier run has no session left, so its folder has to come from the
// caller. When the session is still running, its own folder wins.
//
// Removing a download that is not running returns no error, but deleteData
// with no known folder does, so the UI can say the files were left alone.
func (e *Engine) Remove(infoHash, dir string, deleteData bool) error {
	e.mu.Lock()
	s := e.sess[infoHash]
	if s != nil {
		delete(e.sess, infoHash)
	}
	e.mu.Unlock()
	if s != nil {
		if s.Dir != "" {
			dir = s.Dir
		}
		s.t.Drop()
		s.mu.Lock()
		store := s.store
		s.store = nil
		s.mu.Unlock()
		if store != nil {
			_ = store.Close()
		}
	} else if ih := metainfo.NewHashFromHex(infoHash); !ih.IsZero() {
		// The client may still hold the torrent even when the app forgot
		// its session, for instance after a failed add.
		if t, ok := e.client.Torrent(ih); ok {
			t.Drop()
		}
	}
	if !deleteData {
		return nil
	}
	if dir == "" {
		return errors.New("Torre does not know which folder this download used")
	}
	return e.removeDir(dir)
}

// removeDir deletes one download's folder, refusing paths that are not a
// torrent's own folder: the filesystem root, the download folder itself, and
// its parents. The check matters because the path comes from the database.
func (e *Engine) removeDir(dir string) error {
	clean := filepath.Clean(dir)
	base := filepath.Base(clean)
	root := filepath.Clean(e.cfg.DownloadDir)
	refuse := fmt.Errorf("refusing to delete %q", dir)
	switch {
	case !filepath.IsAbs(clean), base == ".", base == "..", base == string(filepath.Separator):
		return refuse
	case clean == root:
		return refuse
	}
	if home, err := os.UserHomeDir(); err == nil && clean == filepath.Clean(home) {
		return refuse
	}
	// The folder must not be an ancestor of the download folder, so a
	// stale row can never wipe the folder's parent.
	if root != "" && root != "." && strings.HasPrefix(root+string(filepath.Separator), clean+string(filepath.Separator)) {
		return refuse
	}
	if err := os.RemoveAll(clean); err != nil {
		return fmt.Errorf("deleting %s: %w", clean, err)
	}
	return nil
}

// safeFolder makes a folder name from a torrent's name.
func safeFolder(name, infoHash string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = infoHash
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ', r == '.', r == '-', r == '_', r == '(', r == ')', r == '[', r == ']', r == '&':
			if b.Len() > 0 && !strings.HasSuffix(b.String(), " ") {
				b.WriteRune(r)
			}
		}
		if b.Len() >= 90 {
			break
		}
	}
	out := strings.Trim(b.String(), " .-_")
	if out == "" {
		out = infoHash
	}
	// Add a short hash so two releases of the same name never collide.
	short := infoHash
	if len(short) > 8 {
		short = short[:8]
	}
	if short != "" {
		out += " [" + short + "]"
	}
	return out
}

// LocalPort is the BitTorrent port the client listens on.
func (e *Engine) LocalPort() int {
	if e.client == nil {
		return 0
	}
	return e.client.LocalPort()
}

// SetDownloadDir changes where new sessions write their files.
func (e *Engine) SetDownloadDir(dir string) error {
	if dir == "" {
		return errors.New("the download folder cannot be empty")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	e.cfg.DownloadDir = dir
	return nil
}
