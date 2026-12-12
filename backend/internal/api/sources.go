package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"pagehouse/scraper"
)

type SourceOut struct {
	Name           string   `json:"name"`
	Language       string   `json:"language"`
	BaseURLs       []string `json:"base_urls"`
	SupportsSearch bool     `json:"supports_search"`
}

type sourcesOutput struct{ Body []SourceOut }

func (s *Server) registerSources(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-sources",
		Method:      http.MethodGet,
		Path:        "/api/v1/sources",
		Summary:     "List supported sites",
		Tags:        []string{"sources"},
	}, func(ctx context.Context, _ *struct{}) (*sourcesOutput, error) {
		out := &sourcesOutput{Body: []SourceOut{}}
		for _, src := range scraper.All() {
			info := src.Info()
			out.Body = append(out.Body, SourceOut{
				Name:           info.Name,
				Language:       info.Language,
				BaseURLs:       info.BaseURLs,
				SupportsSearch: scraper.SupportsSearch(src),
			})
		}
		return out, nil
	})
}
