// Package store keeps Torre's torrents, downloads, files and settings in
// SQLite.
package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"

	"github.com/torre/app/internal/media"
	"github.com/torre/app/internal/scraper"
)

// Store is the app's database. Writes use db; reads use a second read-only
// connection when the database is a file, so a scrape transaction cannot
// stall a search (WAL lets readers run alongside a writer).
type Store struct {
	db   *sqlite.DB
	read *sqlite.DB
	path string
}

// Torrent is a torrent as the app knows it.
type Torrent struct {
	InfoHash    string
	Name        string
	Magnet      string
	TPBID       string
	TPBURL      string
	Category    string
	CategoryID  string
	Uploader    string
	UploadedAt  time.Time
	Size        int64
	Seeders     int
	Leechers    int
	Kind        media.Kind
	Title       string
	Year        int
	Season      int
	Episode     int
	Episode2    int
	Quality     string
	Source      string
	Codec       string
	Audio       string
	Group       string
	Container   string
	FirstSeen   time.Time
	LastSeen    time.Time
	LastScraped time.Time
	SourceID    string
	Watchlisted bool
	Hidden      bool

	LastPlayed   time.Time
	PlayPosition float64
	PlayDuration float64
	PlayedFile   int

	DownloadState string
	DownloadDir   string
	DownloadError string
	CompletedAt   time.Time
}

// EpisodeLabel is the season and episode.
func (t Torrent) EpisodeLabel() string {
	return media.Info{Season: t.Season, Episode: t.Episode, Episode2: t.Episode2}.EpisodeLabel()
}

// Info returns the parsed media information.
func (t Torrent) Info() media.Info {
	return media.Info{
		Kind: t.Kind, Title: t.Title, Year: t.Year, Season: t.Season,
		Episode: t.Episode, Episode2: t.Episode2, Quality: t.Quality,
		Source: t.Source, Codec: t.Codec, Audio: t.Audio, Group: t.Group,
		Container: t.Container, Category: t.Category,
	}
}

// File is a file in a torrent, as its metadata lists it.
type File struct {
	InfoHash string
	Index    int
	Path     string
	Size     int64
	Selected bool
}

// Download is a torrent being downloaded or downloaded.
type Download struct {
	InfoHash string
	Name     string
	Magnet   string
	Dir      string
	State    string
	AddedAt  time.Time
	DoneAt   time.Time
	Total    int64
	Error    string
}

// Stats are the dashboard's numbers.
type Stats struct {
	Total       int
	Shows       int
	Movies      int
	Watchlisted int
	Seeders     int
	Downloads   int
	Completed   int
	LastScrape  time.Time
	Scraped     int
}

// Filter selects torrents for a page.
type Filter struct {
	Query      string
	Kind       media.Kind
	Quality    string
	SourceID   string
	Watchlist  bool
	Downloaded bool
	MinSeeders int
	// NewSince keeps releases first seen after this time. Zero keeps all.
	NewSince time.Time
	// Sort is recent, new, uploaded, seeders, size, name, title, year or
	// relevance. Relevance orders search results by their match.
	Sort   string
	Limit  int
	Offset int
}

// Open opens or creates the database at path.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := ensureDir(filepath.Dir(path)); err != nil {
		return nil, err
	}
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, path: path}
	if err := configureWrite(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if path != ":memory:" {
		if read, err := sqlite.Open(ctx, path, sqlite.OpenOptions{ReadOnly: true}); err == nil {
			if err := configureRead(ctx, read); err == nil {
				s.read = read
			} else {
				_ = read.Close()
			}
		}
	}
	return s, nil
}

// configureWrite applies the performance settings that persist or only
// affect the writing connection. WAL keeps reads from waiting on a scrape
// and is the default for the library database.
func configureWrite(ctx context.Context, db *sqlite.DB) error {
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA cache_size=-65536",
		"PRAGMA temp_store=MEMORY",
		"PRAGMA mmap_size=268435456",
	} {
		if _, err := db.Query(ctx, pragma); err != nil {
			return fmt.Errorf("store: %s: %w", pragma, err)
		}
	}
	return nil
}

// configureRead applies the connection-local cache settings to the
// read-only connection. A failure is not fatal; Open falls back to the
// writing connection.
func configureRead(ctx context.Context, db *sqlite.DB) error {
	for _, pragma := range []string{
		"PRAGMA cache_size=-65536",
		"PRAGMA temp_store=MEMORY",
		"PRAGMA mmap_size=268435456",
	} {
		if _, err := db.Query(ctx, pragma); err != nil {
			return err
		}
	}
	return nil
}

// reader returns the connection reads should use.
func (s *Store) reader() *sqlite.DB {
	if s.read != nil {
		return s.read
	}
	return s.db
}

func ensureDir(dir string) error {
	if dir == "" || dir == "." {
		return nil
	}
	return mkdirAll(dir)
}

// Close closes the database.
func (s *Store) Close() error {
	var err error
	if s.read != nil {
		err = s.read.Close()
		s.read = nil
	}
	return errors.Join(err, s.db.Close())
}

// Path is the database file's path.
func (s *Store) Path() string { return s.path }

func (s *Store) migrate(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS torrents (
			info_hash TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			magnet TEXT NOT NULL DEFAULT '',
			tpb_id TEXT NOT NULL DEFAULT '',
			tpb_url TEXT NOT NULL DEFAULT '',
			category TEXT NOT NULL DEFAULT '',
			category_id TEXT NOT NULL DEFAULT '',
			uploader TEXT NOT NULL DEFAULT '',
			uploaded_at INTEGER NOT NULL DEFAULT 0,
			size INTEGER NOT NULL DEFAULT 0,
			seeders INTEGER NOT NULL DEFAULT 0,
			leechers INTEGER NOT NULL DEFAULT 0,
			kind TEXT NOT NULL DEFAULT 'other',
			title TEXT NOT NULL DEFAULT '',
			year INTEGER NOT NULL DEFAULT 0,
			season INTEGER NOT NULL DEFAULT 0,
			episode INTEGER NOT NULL DEFAULT 0,
			episode2 INTEGER NOT NULL DEFAULT 0,
			quality TEXT NOT NULL DEFAULT '',
			source TEXT NOT NULL DEFAULT '',
			codec TEXT NOT NULL DEFAULT '',
			audio TEXT NOT NULL DEFAULT '',
			release_group TEXT NOT NULL DEFAULT '',
			container TEXT NOT NULL DEFAULT '',
			first_seen INTEGER NOT NULL DEFAULT 0,
			last_seen INTEGER NOT NULL DEFAULT 0,
			last_scraped INTEGER NOT NULL DEFAULT 0,
			source_id TEXT NOT NULL DEFAULT '',
			search TEXT NOT NULL DEFAULT '',
			watchlisted INTEGER NOT NULL DEFAULT 0,
			hidden INTEGER NOT NULL DEFAULT 0,
			last_played INTEGER NOT NULL DEFAULT 0,
			play_position REAL NOT NULL DEFAULT 0,
			play_duration REAL NOT NULL DEFAULT 0,
			played_file INTEGER NOT NULL DEFAULT -1,
			download_state TEXT NOT NULL DEFAULT '',
			download_dir TEXT NOT NULL DEFAULT '',
			download_error TEXT NOT NULL DEFAULT '',
			completed_at INTEGER NOT NULL DEFAULT 0,
			meta_at INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS torrents_recent ON torrents(last_scraped DESC)`,
		`CREATE INDEX IF NOT EXISTS torrents_uploaded ON torrents(uploaded_at DESC)`,
		`CREATE INDEX IF NOT EXISTS torrents_seeders ON torrents(seeders DESC)`,
		`CREATE INDEX IF NOT EXISTS torrents_kind ON torrents(kind)`,
		`CREATE INDEX IF NOT EXISTS torrents_first_seen ON torrents(first_seen DESC)`,
		// Full-text search keeps typing instant on a large library. It is
		// an external-content table: the triggers keep it in step with the
		// torrents table, and the search text stays the source of truth.
		`CREATE VIRTUAL TABLE IF NOT EXISTS torrents_fts USING fts5(
			search,
			content='torrents',
			content_rowid='rowid',
			tokenize='unicode61 remove_diacritics 2',
			prefix='2 3 4'
		)`,
		`CREATE TRIGGER IF NOT EXISTS torrents_ai AFTER INSERT ON torrents BEGIN
			INSERT INTO torrents_fts(rowid, search) VALUES (new.rowid, new.search);
		END`,
		`CREATE TRIGGER IF NOT EXISTS torrents_ad AFTER DELETE ON torrents BEGIN
			INSERT INTO torrents_fts(torrents_fts, rowid, search) VALUES('delete', old.rowid, old.search);
		END`,
		`CREATE TRIGGER IF NOT EXISTS torrents_au AFTER UPDATE OF search ON torrents BEGIN
			INSERT INTO torrents_fts(torrents_fts, rowid, search) VALUES('delete', old.rowid, old.search);
			INSERT INTO torrents_fts(rowid, search) VALUES (new.rowid, new.search);
		END`,
		`CREATE TABLE IF NOT EXISTS files (
			info_hash TEXT NOT NULL,
			idx INTEGER NOT NULL,
			path TEXT NOT NULL,
			size INTEGER NOT NULL DEFAULT 0,
			selected INTEGER NOT NULL DEFAULT 1,
			PRIMARY KEY(info_hash, idx)
		)`,
		`CREATE TABLE IF NOT EXISTS downloads (
			info_hash TEXT PRIMARY KEY,
			name TEXT NOT NULL DEFAULT '',
			magnet TEXT NOT NULL DEFAULT '',
			dir TEXT NOT NULL DEFAULT '',
			state TEXT NOT NULL DEFAULT '',
			added_at INTEGER NOT NULL DEFAULT 0,
			done_at INTEGER NOT NULL DEFAULT 0,
			total INTEGER NOT NULL DEFAULT 0,
			error TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS sources (
			id TEXT PRIMARY KEY,
			user TEXT NOT NULL,
			label TEXT NOT NULL,
			enabled INTEGER NOT NULL DEFAULT 1,
			last_scrape INTEGER NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			last_found INTEGER NOT NULL DEFAULT 0,
			pages INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL DEFAULT ''
		)`,
	}
	for _, q := range statements {
		if _, err := s.db.Execute(ctx, q); err != nil {
			return fmt.Errorf("store: migrate: %w", err)
		}
	}
	// Columns added after the first release.
	torrentCols := []struct{ name, def string }{
		{"episode2", "INTEGER NOT NULL DEFAULT 0"},
		{"meta_at", "INTEGER NOT NULL DEFAULT 0"},
	}
	for _, c := range torrentCols {
		_, _ = s.db.Execute(ctx, "ALTER TABLE torrents ADD COLUMN "+c.name+" "+c.def)
	}
	sourceCols := []struct{ name, def string }{
		{"kind", "TEXT NOT NULL DEFAULT '" + scraper.KindPirateBay + "'"},
		{"base_url", "TEXT NOT NULL DEFAULT ''"},
		{"url", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, c := range sourceCols {
		_, _ = s.db.Execute(ctx, "ALTER TABLE sources ADD COLUMN "+c.name+" "+c.def)
	}
	// A library from before full-text search needs its index built once.
	if s.GetSetting(ctx, "fts_built_v1", "") == "" {
		if _, err := s.db.Execute(ctx, `INSERT INTO torrents_fts(torrents_fts) VALUES('rebuild')`); err != nil {
			return fmt.Errorf("store: build the search index: %w", err)
		}
		if err := s.SetSetting(ctx, "fts_built_v1", "1"); err != nil {
			return err
		}
	}
	// Seed the shipped sources once. A source the user later removes stays
	// removed instead of coming back on every launch.
	if s.GetSetting(ctx, "default_sources_seeded", "") == "" {
		for _, src := range scraper.DefaultSources {
			_, err := s.db.Execute(ctx, `INSERT OR IGNORE INTO sources(id,kind,user,label,base_url,url,enabled) VALUES(?,?,?,?,?,?,1)`,
				src.ID, src.KindName(), src.User, src.Label, src.BaseURL, src.URL)
			if err != nil {
				return err
			}
		}
		if err := s.SetSetting(ctx, "default_sources_seeded", "1"); err != nil {
			return err
		}
	}
	return nil
}

// Source is an uploader or feed the app follows, with its last scrape.
type Source struct {
	ID         string
	Kind       string
	User       string
	Label      string
	BaseURL    string
	URL        string
	Enabled    bool
	LastScrape time.Time
	LastError  string
	LastFound  int
	Pages      int
}

// Sources returns all sources.
func (s *Store) Sources(ctx context.Context) ([]Source, error) {
	rows, err := s.reader().Query(ctx, `SELECT id,kind,user,label,base_url,url,enabled,last_scrape,last_error,last_found,pages FROM sources ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	out := make([]Source, 0, len(rows.Values))
	for _, v := range rows.Values {
		kind := str(v[1])
		if kind == "" {
			kind = scraper.KindPirateBay
		}
		out = append(out, Source{
			ID: str(v[0]), Kind: kind, User: str(v[2]), Label: str(v[3]),
			BaseURL: str(v[4]), URL: str(v[5]), Enabled: i64(v[6]) != 0,
			LastScrape: unix(v[7]), LastError: str(v[8]), LastFound: int(i64(v[9])), Pages: int(i64(v[10])),
		})
	}
	return out, nil
}

// Aggregator is a scraper source in the store's terms.
func (s Source) Aggregator() scraper.Source {
	kind := s.Kind
	if kind == "" {
		kind = scraper.KindPirateBay
	}
	return scraper.Source{ID: s.ID, Kind: kind, User: s.User, Label: s.Label, BaseURL: s.BaseURL, URL: s.URL}
}

// SaveSource adds or updates one source.
func (s *Store) SaveSource(ctx context.Context, src scraper.Source) error {
	kind := src.KindName()
	_, err := s.db.Execute(ctx, `INSERT INTO sources(id,kind,user,label,base_url,url,enabled) VALUES(?,?,?,?,?,?,1)
		ON CONFLICT(id) DO UPDATE SET kind=excluded.kind,user=excluded.user,label=excluded.label,base_url=excluded.base_url,url=excluded.url`,
		src.ID, kind, src.User, src.Label, src.BaseURL, src.URL)
	return err
}

// SaveSources adds or updates several sources.
func (s *Store) SaveSources(ctx context.Context, sources []scraper.Source) error {
	for _, src := range sources {
		if err := s.SaveSource(ctx, src); err != nil {
			return err
		}
	}
	return nil
}

// DeleteSource removes a source from the list.
func (s *Store) DeleteSource(ctx context.Context, id string) error {
	_, err := s.db.Execute(ctx, `DELETE FROM sources WHERE id=?`, id)
	return err
}

// SetSourceEnabled enables or disables a source.
func (s *Store) SetSourceEnabled(ctx context.Context, id string, on bool) error {
	_, err := s.db.Execute(ctx, `UPDATE sources SET enabled=? WHERE id=?`, boolInt(on), id)
	return err
}

// RecordScrape notes what a scrape of a source did.
func (s *Store) RecordScrape(ctx context.Context, src scraper.Source, found, pages int, scrapeErr error) error {
	msg := ""
	if scrapeErr != nil {
		msg = scrapeErr.Error()
	}
	_, err := s.db.Execute(ctx, `UPDATE sources SET last_scrape=?,last_error=?,last_found=?,pages=? WHERE id=?`,
		time.Now().Unix(), msg, found, pages, src.ID)
	return err
}

// SavePage stores a page of scraped torrents and reports how many were new.
func (s *Store) SavePage(ctx context.Context, sourceID string, torrents []scraper.Torrent) (newCount int, err error) {
	if len(torrents) == 0 {
		return 0, nil
	}
	now := time.Now()
	stmts := make([]sqlite.Statement, 0, len(torrents)*2)
	for _, t := range torrents {
		info := media.Parse(t.Name, t.Category)
		search := searchText(t.Name, info, t.Uploader)
		uploaded := t.UploadedAt.Unix()
		if t.UploadedAt.IsZero() {
			uploaded = 0
		}
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT OR IGNORE INTO torrents
				(info_hash,name,magnet,tpb_id,tpb_url,category,category_id,uploader,uploaded_at,size,seeders,leechers,
				 kind,title,year,season,episode,episode2,quality,source,codec,audio,release_group,container,
				 first_seen,last_seen,last_scraped,source_id,search)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			Args: []any{
				t.InfoHash, t.Name, t.Magnet, t.TPBID, t.TPBURL, t.Category, t.CategoryID, t.Uploader, uploaded,
				t.Size, t.Seeders, t.Leechers, string(info.Kind), info.Title, info.Year, info.Season, info.Episode,
				info.Episode2, info.Quality, info.Source, info.Codec, info.Audio, info.Group, info.Container,
				now.Unix(), now.Unix(), t.ScrapedAt.Unix(), sourceID, search,
			},
		})
		stmts = append(stmts, sqlite.Statement{
			SQL: `UPDATE torrents SET name=?,magnet=?,tpb_id=?,tpb_url=?,category=?,category_id=?,uploader=?,
				uploaded_at=?,size=?,seeders=?,leechers=?,kind=?,title=?,year=?,season=?,episode=?,episode2=?,
				quality=?,source=?,codec=?,audio=?,release_group=?,container=?,last_seen=?,last_scraped=?,source_id=?,search=?
				WHERE info_hash=?`,
			Args: []any{
				t.Name, t.Magnet, t.TPBID, t.TPBURL, t.Category, t.CategoryID, t.Uploader, uploaded, t.Size,
				t.Seeders, t.Leechers, string(info.Kind), info.Title, info.Year, info.Season, info.Episode,
				info.Episode2, info.Quality, info.Source, info.Codec, info.Audio, info.Group, info.Container,
				now.Unix(), t.ScrapedAt.Unix(), sourceID, search, t.InfoHash,
			},
		})
	}
	results, err := s.db.Transaction(ctx, stmts)
	if err != nil {
		return 0, err
	}
	for i := 0; i < len(results); i += 2 {
		newCount += int(results[i].Changes)
	}
	return newCount, nil
}

func searchText(name string, info media.Info, uploader string) string {
	parts := []string{name, info.Title, info.Quality, info.Source, info.Codec, info.Audio, info.Group, uploader, string(info.Kind), info.Category}
	if info.Year > 0 {
		parts = append(parts, fmt.Sprint(info.Year))
	}
	if info.Season > 0 {
		parts = append(parts, fmt.Sprintf("s%02de%02d", info.Season, info.Episode))
	}
	return strings.ToLower(strings.Join(parts, " "))
}

// List returns torrents matching f.
func (s *Store) List(ctx context.Context, f Filter) ([]Torrent, error) {
	out, usedFTS, err := s.list(ctx, f, true)
	if err != nil {
		return nil, err
	}
	// FTS matches token prefixes, which is what typing wants. A query that
	// looks for a word in the middle of a title still works: only when the
	// index found nothing do we make one slower substring pass.
	if usedFTS && len(out) == 0 {
		out, _, err = s.list(ctx, f, false)
		return out, err
	}
	return out, nil
}

func (s *Store) list(ctx context.Context, f Filter, useFTS bool) ([]Torrent, bool, error) {
	var where []string
	var args []any
	join := ""
	usedFTS := false
	if query := strings.TrimSpace(f.Query); query != "" {
		match := ftsQuery(query)
		if useFTS && match != "" {
			// The join keeps the FTS index in the query so a match can also
			// order by its relevance.
			join = ` JOIN torrents_fts ON torrents_fts.rowid=torrents.rowid`
			where = append(where, `torrents_fts MATCH ?`)
			args = append(args, match)
			usedFTS = true
		} else {
			words := strings.Fields(strings.ToLower(query))
			for _, word := range words {
				where = append(where, `instr(search, ?) > 0`)
				args = append(args, word)
			}
			if len(words) == 0 {
				where = append(where, `0`)
			}
		}
	}
	if f.Kind != "" && f.Kind != media.Other {
		where = append(where, `kind=?`)
		args = append(args, string(f.Kind))
	}
	if f.Quality != "" {
		where = append(where, `quality=?`)
		args = append(args, f.Quality)
	}
	if f.SourceID != "" {
		where = append(where, `source_id=?`)
		args = append(args, f.SourceID)
	}
	if f.Watchlist {
		where = append(where, `watchlisted=1`)
	}
	if f.Downloaded {
		where = append(where, `download_state='done'`)
	}
	if f.MinSeeders > 0 {
		where = append(where, `seeders>=?`)
		args = append(args, f.MinSeeders)
	}
	if !f.NewSince.IsZero() {
		where = append(where, `first_seen>?`)
		args = append(args, f.NewSince.Unix())
	}
	where = append(where, `hidden=0`)
	// The library opens on the newest uploads. A release with no upload
	// date falls back to when Torre first saw it, so a freshly scraped row
	// is not buried at the bottom of the page.
	order := `CASE WHEN uploaded_at>0 THEN uploaded_at ELSE first_seen END DESC, uploaded_at DESC, last_scraped DESC`
	switch f.Sort {
	case "recent":
		order = `last_scraped DESC, seeders DESC`
	case "new":
		order = `first_seen DESC, uploaded_at DESC, seeders DESC`
	case "uploaded":
		order = `CASE WHEN uploaded_at>0 THEN uploaded_at ELSE first_seen END DESC, uploaded_at DESC, last_scraped DESC`
	case "seeders":
		order = `seeders DESC, last_scraped DESC`
	case "size":
		order = `size DESC`
	case "name", "title":
		order = `title COLLATE NOCASE ASC`
	case "year":
		order = `year DESC, title COLLATE NOCASE ASC`
	case "relevance":
		if join != "" {
			order = `bm25(torrents_fts), seeders DESC, uploaded_at DESC`
		} else {
			order = `seeders DESC, uploaded_at DESC`
		}
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 5000
	}
	q := `SELECT ` + torrentColumns + ` FROM torrents` + join
	if len(where) > 0 {
		q += ` WHERE ` + strings.Join(where, ` AND `)
	}
	// The info hash breaks ties, so paging by LIMIT/OFFSET cannot repeat or
	// skip a row when many releases share a date, score or seeder count.
	q += ` ORDER BY ` + order + `, info_hash LIMIT ? OFFSET ?`
	args = append(args, limit, f.Offset)
	rows, err := s.reader().Query(ctx, q, args...)
	if err != nil {
		return nil, false, err
	}
	out := make([]Torrent, 0, len(rows.Values))
	for _, v := range rows.Values {
		out = append(out, torrentOf(v))
	}
	return out, usedFTS, nil
}

const torrentColumns = `info_hash,name,magnet,tpb_id,tpb_url,category,category_id,uploader,uploaded_at,size,seeders,leechers,
	kind,title,year,season,episode,episode2,quality,source,codec,audio,release_group,container,first_seen,last_seen,
	last_scraped,source_id,watchlisted,hidden,last_played,play_position,play_duration,played_file,download_state,
	download_dir,download_error,completed_at`

func torrentOf(v []any) Torrent {
	return Torrent{
		InfoHash: str(v[0]), Name: str(v[1]), Magnet: str(v[2]), TPBID: str(v[3]), TPBURL: str(v[4]),
		Category: str(v[5]), CategoryID: str(v[6]), Uploader: str(v[7]), UploadedAt: unix(v[8]),
		Size: i64(v[9]), Seeders: int(i64(v[10])), Leechers: int(i64(v[11])),
		Kind: media.Kind(str(v[12])), Title: str(v[13]), Year: int(i64(v[14])), Season: int(i64(v[15])),
		Episode: int(i64(v[16])), Episode2: int(i64(v[17])), Quality: str(v[18]), Source: str(v[19]),
		Codec: str(v[20]), Audio: str(v[21]), Group: str(v[22]), Container: str(v[23]),
		FirstSeen: unix(v[24]), LastSeen: unix(v[25]), LastScraped: unix(v[26]), SourceID: str(v[27]),
		Watchlisted: i64(v[28]) != 0, Hidden: i64(v[29]) != 0, LastPlayed: unix(v[30]),
		PlayPosition: f64(v[31]), PlayDuration: f64(v[32]), PlayedFile: int(i64(v[33])),
		DownloadState: str(v[34]), DownloadDir: str(v[35]), DownloadError: str(v[36]), CompletedAt: unix(v[37]),
	}
}

// Get returns a torrent by its info hash.
func (s *Store) Get(ctx context.Context, infoHash string) (Torrent, error) {
	rows, err := s.reader().Query(ctx, `SELECT `+torrentColumns+` FROM torrents WHERE info_hash=?`, infoHash)
	if err != nil {
		return Torrent{}, err
	}
	if len(rows.Values) == 0 {
		return Torrent{}, ErrNotFound
	}
	return torrentOf(rows.Values[0]), nil
}

// ErrNotFound is returned for a torrent that is not in the database.
var ErrNotFound = errors.New("not found")

// SetWatchlist saves a torrent's watchlist flag.
func (s *Store) SetWatchlist(ctx context.Context, infoHash string, on bool) error {
	_, err := s.db.Execute(ctx, `UPDATE torrents SET watchlisted=? WHERE info_hash=?`, boolInt(on), infoHash)
	return err
}

// SetHidden hides a torrent from the library.
func (s *Store) SetHidden(ctx context.Context, infoHash string, on bool) error {
	_, err := s.db.Execute(ctx, `UPDATE torrents SET hidden=? WHERE info_hash=?`, boolInt(on), infoHash)
	return err
}

// SetPlayback records where the user stopped watching.
func (s *Store) SetPlayback(ctx context.Context, infoHash string, fileIndex int, position, duration float64) error {
	_, err := s.db.Execute(ctx, `UPDATE torrents SET last_played=?,played_file=?,play_position=?,play_duration=? WHERE info_hash=?`,
		time.Now().Unix(), fileIndex, position, duration, infoHash)
	return err
}

// SetDownload records a torrent's download state.
func (s *Store) SetDownload(ctx context.Context, infoHash, dir, state string, errText string) error {
	done := int64(0)
	if state == "done" {
		done = time.Now().Unix()
	}
	_, err := s.db.Execute(ctx, `UPDATE torrents SET download_state=?,download_dir=?,download_error=?,completed_at=CASE WHEN ?='done' THEN ? ELSE completed_at END WHERE info_hash=?`,
		state, dir, errText, state, done, infoHash)
	return err
}

// SetMeta records a torrent's total size and files after metadata arrived.
func (s *Store) SetMeta(ctx context.Context, infoHash string, total int64, files []File) error {
	stmts := []sqlite.Statement{{
		SQL:  `UPDATE torrents SET size=?,meta_at=? WHERE info_hash=? AND ? > 0`,
		Args: []any{total, time.Now().Unix(), infoHash, total},
	}}
	for _, f := range files {
		stmts = append(stmts, sqlite.Statement{
			SQL:  `INSERT INTO files(info_hash,idx,path,size,selected) VALUES(?,?,?,?,?) ON CONFLICT(info_hash,idx) DO UPDATE SET path=excluded.path,size=excluded.size`,
			Args: []any{infoHash, f.Index, f.Path, f.Size, boolInt(f.Selected)},
		})
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

// Files returns the files of a torrent.
func (s *Store) Files(ctx context.Context, infoHash string) ([]File, error) {
	rows, err := s.reader().Query(ctx, `SELECT info_hash,idx,path,size,selected FROM files WHERE info_hash=? ORDER BY size DESC`, infoHash)
	if err != nil {
		return nil, err
	}
	out := make([]File, 0, len(rows.Values))
	for _, v := range rows.Values {
		out = append(out, File{InfoHash: str(v[0]), Index: int(i64(v[1])), Path: str(v[2]), Size: i64(v[3]), Selected: i64(v[4]) != 0})
	}
	return out, nil
}

// Downloads returns the torrents that are or were downloaded.
func (s *Store) Downloads(ctx context.Context) ([]Download, error) {
	rows, err := s.reader().Query(ctx, `SELECT info_hash,name,magnet,download_dir,download_state,
		CASE WHEN first_seen>0 THEN first_seen ELSE 0 END,completed_at,size,download_error
		FROM torrents WHERE download_state!='' ORDER BY
		CASE download_state WHEN 'downloading' THEN 0 WHEN 'queued' THEN 1 WHEN 'paused' THEN 2 WHEN 'error' THEN 3 ELSE 4 END,
		last_seen DESC`)
	if err != nil {
		return nil, err
	}
	out := make([]Download, 0, len(rows.Values))
	for _, v := range rows.Values {
		out = append(out, Download{
			InfoHash: str(v[0]), Name: str(v[1]), Magnet: str(v[2]), Dir: str(v[3]), State: str(v[4]),
			AddedAt: unix(v[5]), DoneAt: unix(v[6]), Total: i64(v[7]), Error: str(v[8]),
		})
	}
	return out, nil
}

// Stats returns the dashboard's numbers.
func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	rows, err := s.reader().Query(ctx, `SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN kind='show' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='movie' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN watchlisted=1 THEN 1 ELSE 0 END),0),
		COALESCE(SUM(seeders),0),
		COALESCE(SUM(CASE WHEN download_state!='' AND download_state!='done' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN download_state='done' THEN 1 ELSE 0 END),0)
		FROM torrents WHERE hidden=0`)
	if err != nil {
		return st, err
	}
	if len(rows.Values) > 0 {
		v := rows.Values[0]
		st.Total = int(i64(v[0]))
		st.Shows = int(i64(v[1]))
		st.Movies = int(i64(v[2]))
		st.Watchlisted = int(i64(v[3]))
		st.Seeders = int(i64(v[4]))
		st.Downloads = int(i64(v[5]))
		st.Completed = int(i64(v[6]))
	}
	rows, err = s.reader().Query(ctx, `SELECT COALESCE(MAX(last_scrape),0),COALESCE(SUM(last_found),0) FROM sources`)
	if err != nil {
		return st, err
	}
	if len(rows.Values) > 0 {
		st.LastScrape = unix(rows.Values[0][0])
		st.Scraped = int(i64(rows.Values[0][1]))
	}
	return st, nil
}

// ContinueWatching returns recently played torrents with a resume point.
func (s *Store) ContinueWatching(ctx context.Context, limit int) ([]Torrent, error) {
	if limit <= 0 {
		limit = 12
	}
	rows, err := s.reader().Query(ctx, `SELECT `+torrentColumns+` FROM torrents
		WHERE last_played>0 AND hidden=0 ORDER BY last_played DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Torrent, 0, len(rows.Values))
	for _, v := range rows.Values {
		out = append(out, torrentOf(v))
	}
	return out, nil
}

// RecentlyAdded returns the releases Torre found most recently.
func (s *Store) RecentlyAdded(ctx context.Context, limit int) ([]Torrent, error) {
	return s.List(ctx, Filter{Sort: "new", Limit: limit})
}

// CountNew counts releases first seen after since. Zero since counts all.
func (s *Store) CountNew(ctx context.Context, since time.Time) (int, error) {
	q := `SELECT COUNT(*) FROM torrents WHERE hidden=0`
	args := []any{}
	if !since.IsZero() {
		q += ` AND first_seen>?`
		args = append(args, since.Unix())
	}
	rows, err := s.reader().Query(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	if len(rows.Values) == 0 {
		return 0, nil
	}
	return int(i64(rows.Values[0][0])), nil
}

// NewSince returns the releases first seen after since, newest first.
func (s *Store) NewSince(ctx context.Context, since time.Time, limit int) ([]Torrent, error) {
	if limit <= 0 {
		limit = 12
	}
	return s.List(ctx, Filter{Sort: "new", NewSince: since, Limit: limit})
}

// GetSetting reads a setting, or def when it is not set.
func (s *Store) GetSetting(ctx context.Context, key, def string) string {
	rows, err := s.reader().Query(ctx, `SELECT value FROM settings WHERE key=?`, key)
	if err != nil || len(rows.Values) == 0 {
		return def
	}
	return str(rows.Values[0][0])
}

// SetSetting writes a setting.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.Execute(ctx, `INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// GetInt reads an integer setting.
func (s *Store) GetInt(ctx context.Context, key string, def int) int {
	v := s.GetSetting(ctx, key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// GetBool reads a boolean setting.
func (s *Store) GetBool(ctx context.Context, key string, def bool) bool {
	v := s.GetSetting(ctx, key, "")
	if v == "" {
		return def
	}
	return v == "1" || strings.EqualFold(v, "true")
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

func i64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case float64:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	case []byte:
		n, _ := strconv.ParseInt(string(x), 10, 64)
		return n
	}
	return 0
}

func f64(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	}
	return 0
}

func unix(v any) time.Time {
	n := i64(v)
	if n <= 0 {
		return time.Time{}
	}
	return time.Unix(n, 0)
}

// UpsertDownload adds or updates a download row.
func (s *Store) UpsertDownload(ctx context.Context, d Download) error {
	_, err := s.db.Execute(ctx, `INSERT INTO downloads(info_hash,name,magnet,dir,state,added_at,done_at,total,error)
		VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(info_hash) DO UPDATE SET name=excluded.name,magnet=excluded.magnet,dir=excluded.dir,state=excluded.state,total=excluded.total,error=excluded.error`,
		d.InfoHash, d.Name, d.Magnet, d.Dir, d.State, d.AddedAt.Unix(), d.DoneAt.Unix(), d.Total, d.Error)
	return err
}

// DeleteDownload removes a download row.
func (s *Store) DeleteDownload(ctx context.Context, infoHash string) error {
	_, err := s.db.Execute(ctx, `DELETE FROM downloads WHERE info_hash=?`, infoHash)
	return err
}

// SourceCounts returns the number of library torrents from each source.
func (s *Store) SourceCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.reader().Query(ctx, `SELECT source_id, COUNT(*) FROM torrents WHERE hidden=0 GROUP BY source_id`)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, v := range rows.Values {
		out[str(v[0])] = int(i64(v[1]))
	}
	return out, nil
}
