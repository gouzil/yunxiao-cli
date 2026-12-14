package yunxiao

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/gouzil/yunxiao-cli/internal/api"
)

type CommentImage struct {
	Extension string
	Data      []byte
}

// Return completed uploads even on failure so the caller can recover their links.
func (s ClientServices) uploadCommentImages(ctx context.Context, request CommentMergeRequestRequest) ([]string, error) {
	if strings.TrimSpace(request.ImageBranch) == "" {
		return nil, fmt.Errorf("image branch is required")
	}
	repo, err := s.GetRepository(ctx, GetRepositoryRequest{Organization: request.Organization, RepositoryID: request.RepositoryID})
	if err != nil {
		return nil, err
	}
	web, err := url.Parse(repo.Repository.WebURL)
	if err != nil || web.Host == "" || (web.Scheme != "https" && web.Scheme != "http") || web.User != nil {
		return nil, fmt.Errorf("missing or invalid repository webUrl for image links")
	}
	var links []string
	for i, image := range request.Images {
		path := ".yunxiao/mr-images/" + rand.Text() + "." + image.Extension
		body, err := api.EncodeJSONBody(map[string]string{
			"branch":        request.ImageBranch,
			"commitMessage": "Add review image for MR !" + request.MergeRequestID,
			"filePath":      path,
			"encoding":      "base64",
			"content":       base64.StdEncoding.EncodeToString(image.Data),
		})
		if err != nil {
			return links, err
		}
		_, err = s.client.Do(ctx, api.Request{
			Method: http.MethodPost,
			Path:   mergeRequestRepositoryPath(request.Organization, request.RepositoryID, "files"),
			Body:   body,
		}, nil)
		if err != nil {
			return links, fmt.Errorf("upload image %d: %w", i+1, err)
		}
		links = append(links, strings.TrimRight(web.String(), "/")+"/raw/"+url.PathEscape(request.ImageBranch)+"/"+path)
	}
	return links, nil
}
