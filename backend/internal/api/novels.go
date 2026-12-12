package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/danielgtaylor/huma/v2"

	"pagehouse/backend/internal/store"
)

type novelIDInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type chapterInput struct {
	ID    int64 `path:"id" minimum:"1"`
	Index int   `path:"index" minimum:"1"`
}

type novelsOutput struct{ Body []store.Novel }
type novelDetailOutput struct{ Body store.NovelDetail }
type chapterOutput struct{ Body store.ChapterOut }
type jobOutput struct{ Body *store.Job }

func (s *Server) registerNovels(api huma.API) {
	tags := []string{"novels"}

	huma.Register(api, huma.Operation{
		OperationID: "list-novels", Method: http.MethodGet, Path: "/api/v1/novels",
		Summary: "Library with chapter counts", Tags: tags,
	}, func(ctx context.Context, _ *struct{}) (*novelsOutput, error) {
		novels, err := s.store.ListNovels(ctx)
		if err != nil {
			return nil, internalError(err, "")
		}
		return &novelsOutput{Body: novels}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-novel", Method: http.MethodGet, Path: "/api/v1/novels/{id}",
		Summary: "Novel detail and chapter list", Tags: tags,
	}, func(ctx context.Context, in *novelIDInput) (*novelDetailOutput, error) {
		detail, err := s.store.GetNovelDetail(ctx, in.ID)
		if err != nil {
			return nil, internalError(err, "Novel not found")
		}
		return &novelDetailOutput{Body: detail}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "delete-novel", Method: http.MethodDelete, Path: "/api/v1/novels/{id}",
		Summary: "Delete a novel, its chapters and its EPUB", Tags: tags,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *novelIDInput) (*struct{}, error) {
		if err := s.store.DeleteNovel(ctx, in.ID); err != nil {
			return nil, internalError(err, "Novel not found")
		}
		_ = os.Remove(s.cfg.EpubPath(in.ID))
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-chapter", Method: http.MethodGet, Path: "/api/v1/novels/{id}/chapters/{index}",
		Summary: "Chapter content with previous/next", Tags: tags,
	}, func(ctx context.Context, in *chapterInput) (*chapterOutput, error) {
		ch, err := s.store.GetChapter(ctx, in.ID, in.Index)
		if err != nil {
			return nil, internalError(err, "Chapter not downloaded yet")
		}
		return &chapterOutput{Body: ch}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-novel", Method: http.MethodPost, Path: "/api/v1/novels/{id}/update",
		Summary: "Re-crawl: refresh metadata, download new or missing chapters", Tags: tags,
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, in *novelIDInput) (*jobOutput, error) {
		novel, err := s.store.GetNovel(ctx, in.ID)
		if err != nil {
			return nil, internalError(err, "Novel not found")
		}
		job, err := s.startJob(ctx, store.KindCrawl, &novel.URL, &novel.ID, nil)
		if err != nil {
			return nil, err
		}
		return &jobOutput{Body: job}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "build-epub", Method: http.MethodPost, Path: "/api/v1/novels/{id}/epub",
		Summary: "Queue an EPUB build", Tags: tags,
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, in *novelIDInput) (*jobOutput, error) {
		novel, err := s.store.GetNovel(ctx, in.ID)
		if err != nil {
			return nil, internalError(err, "Novel not found")
		}
		job, err := s.startJob(ctx, store.KindEpub, nil, &novel.ID, nil)
		if err != nil {
			return nil, err
		}
		return &jobOutput{Body: job}, nil
	})
}

// downloadEpub streams the built EPUB file (plain handler: binary response).
func (s *Server) downloadEpub(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeProblem(w, http.StatusNotFound, "Novel not found")
		return
	}
	novel, err := s.store.GetNovel(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeProblem(w, http.StatusNotFound, "Novel not found")
		return
	} else if err != nil {
		writeProblem(w, http.StatusInternalServerError, "internal error")
		return
	}
	f, err := os.Open(s.cfg.EpubPath(id))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "EPUB not built yet")
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "internal error")
		return
	}
	w.Header().Set("Content-Type", "application/epub+zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.epub"`, safeFilename(novel.Title)))
	http.ServeContent(w, r, "", stat.ModTime(), f)
}

func safeFilename(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" -_", r) {
			return r
		}
		return -1
	}, s)
	if s = strings.TrimSpace(s); s == "" {
		return "novel"
	}
	return s
}
