package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"pagehouse/scraper"
)

type Novel struct {
	ID           int64     `json:"id"`
	URL          string    `json:"url"`
	Source       string    `json:"source"`
	Title        string    `json:"title"`
	Author       *string   `json:"author"`
	CoverURL     *string   `json:"cover_url"`
	Synopsis     *string   `json:"synopsis"`
	Language     string    `json:"language"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	ChapterCount int       `json:"chapter_count"`
	FetchedCount int       `json:"fetched_count"`
	HasEpub      bool      `json:"has_epub"`
}

type ChapterSummary struct {
	Index     int    `json:"index"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	IsFetched bool   `json:"is_fetched"`
}

type NovelDetail struct {
	Novel
	Chapters []ChapterSummary `json:"chapters"`
}

type ChapterOut struct {
	NovelID     int64  `json:"novel_id"`
	NovelTitle  string `json:"novel_title"`
	Index       int    `json:"index"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	ContentHTML string `json:"content_html"`
	PrevIndex   *int   `json:"prev_index"`
	NextIndex   *int   `json:"next_index"`
}

// PendingChapter is a chapter whose content has not been downloaded yet.
type PendingChapter struct {
	ID  int64
	Ref scraper.ChapterRef
}

// ChapterContent is a downloaded chapter, for binding into a book.
type ChapterContent struct {
	Index int
	Title string
	HTML  string
}

const novelSelect = `
SELECT n.id, n.url, n.source, n.title, n.author, n.cover_url, n.synopsis, n.language,
       n.created_at, n.updated_at, count(c.id), count(c.content_html)
FROM novels n
LEFT JOIN chapters c ON c.novel_id = n.id`

func (s *Store) scanNovel(row pgx.Row) (Novel, error) {
	var n Novel
	err := row.Scan(&n.ID, &n.URL, &n.Source, &n.Title, &n.Author, &n.CoverURL, &n.Synopsis,
		&n.Language, &n.CreatedAt, &n.UpdatedAt, &n.ChapterCount, &n.FetchedCount)
	if err != nil {
		return n, notFound(err)
	}
	n.HasEpub = s.hasEpub(n.ID)
	return n, nil
}

func (s *Store) ListNovels(ctx context.Context) ([]Novel, error) {
	rows, err := s.pool.Query(ctx, novelSelect+` GROUP BY n.id ORDER BY n.updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	novels := []Novel{}
	for rows.Next() {
		n, err := s.scanNovel(rows)
		if err != nil {
			return nil, err
		}
		novels = append(novels, n)
	}
	return novels, rows.Err()
}

func (s *Store) GetNovel(ctx context.Context, id int64) (Novel, error) {
	return s.scanNovel(s.pool.QueryRow(ctx, novelSelect+` WHERE n.id = $1 GROUP BY n.id`, id))
}

func (s *Store) GetNovelDetail(ctx context.Context, id int64) (NovelDetail, error) {
	novel, err := s.GetNovel(ctx, id)
	if err != nil {
		return NovelDetail{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT idx, title, url, content_html IS NOT NULL
		FROM chapters WHERE novel_id = $1 ORDER BY idx`, id)
	if err != nil {
		return NovelDetail{}, err
	}
	defer rows.Close()
	detail := NovelDetail{Novel: novel, Chapters: []ChapterSummary{}}
	for rows.Next() {
		var c ChapterSummary
		if err := rows.Scan(&c.Index, &c.Title, &c.URL, &c.IsFetched); err != nil {
			return NovelDetail{}, err
		}
		detail.Chapters = append(detail.Chapters, c)
	}
	return detail, rows.Err()
}

func (s *Store) DeleteNovel(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM novels WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetChapter returns a downloaded chapter; ErrNotFound if missing or not downloaded yet.
func (s *Store) GetChapter(ctx context.Context, novelID int64, index int) (ChapterOut, error) {
	var (
		c       ChapterOut
		content *string
		last    int
	)
	err := s.pool.QueryRow(ctx, `
		SELECT c.novel_id, n.title, c.idx, c.title, c.url, c.content_html,
		       (SELECT max(idx) FROM chapters WHERE novel_id = c.novel_id)
		FROM chapters c JOIN novels n ON n.id = c.novel_id
		WHERE c.novel_id = $1 AND c.idx = $2`, novelID, index,
	).Scan(&c.NovelID, &c.NovelTitle, &c.Index, &c.Title, &c.URL, &content, &last)
	if err != nil {
		return c, notFound(err)
	}
	if content == nil {
		return c, ErrNotFound
	}
	c.ContentHTML = *content
	if index > 1 {
		prev := index - 1
		c.PrevIndex = &prev
	}
	if index < last {
		next := index + 1
		c.NextIndex = &next
	}
	return c, nil
}

// UpsertNovel inserts or updates a novel and its chapter list. Downloaded
// content is kept unless the chapter's URL changed.
func (s *Store) UpsertNovel(ctx context.Context, info *scraper.Novel) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO novels (url, source, title, author, cover_url, synopsis, language)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (url) DO UPDATE SET
			source = EXCLUDED.source, title = EXCLUDED.title, author = EXCLUDED.author,
			cover_url = EXCLUDED.cover_url, synopsis = EXCLUDED.synopsis,
			language = EXCLUDED.language, updated_at = now()
		RETURNING id`,
		info.URL, info.Source, info.Title, nullIfEmpty(info.Author), nullIfEmpty(info.CoverURL),
		nullIfEmpty(info.Synopsis), info.Language,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert novel: %w", err)
	}

	batch := &pgx.Batch{}
	for _, ref := range info.Chapters {
		batch.Queue(`
			INSERT INTO chapters (novel_id, idx, title, url) VALUES ($1, $2, $3, $4)
			ON CONFLICT (novel_id, idx) DO UPDATE SET
				title = EXCLUDED.title,
				url = EXCLUDED.url,
				content_html = CASE WHEN chapters.url = EXCLUDED.url THEN chapters.content_html END,
				fetched_at = CASE WHEN chapters.url = EXCLUDED.url THEN chapters.fetched_at END`,
			id, ref.Index, ref.Title, ref.URL)
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return 0, fmt.Errorf("upsert chapters: %w", err)
	}
	return id, tx.Commit(ctx)
}

// PendingChapters lists chapters without content, in order. limit <= 0 means all.
func (s *Store) PendingChapters(ctx context.Context, novelID int64, limit int) ([]PendingChapter, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, idx, title, url FROM chapters
		WHERE novel_id = $1 AND content_html IS NULL
		ORDER BY idx LIMIT NULLIF($2::int, 0)`, novelID, max(limit, 0))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PendingChapter
	for rows.Next() {
		var p PendingChapter
		if err := rows.Scan(&p.ID, &p.Ref.Index, &p.Ref.Title, &p.Ref.URL); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) SaveChapterContent(ctx context.Context, chapterID int64, html string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE chapters SET content_html = $2, fetched_at = now() WHERE id = $1`, chapterID, html)
	return err
}

// DownloadedChapters returns every chapter with content, in reading order.
func (s *Store) DownloadedChapters(ctx context.Context, novelID int64) ([]ChapterContent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT idx, title, content_html FROM chapters
		WHERE novel_id = $1 AND content_html IS NOT NULL ORDER BY idx`, novelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ChapterContent
	for rows.Next() {
		var c ChapterContent
		if err := rows.Scan(&c.Index, &c.Title, &c.HTML); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
