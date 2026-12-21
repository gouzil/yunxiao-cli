package yunxiao

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gouzil/yunxiao-cli/internal/api"
)

type UpdateMergeRequestCommentRequest struct {
	Organization   string
	RepositoryID   string
	MergeRequestID string
	CommentID      string
	Content        *string
	Resolved       *bool
}

type CommentUpdateResult struct {
	MergeRequestID string           `json:"mergeRequestId"`
	ID             string           `json:"commentId"`
	Action         string           `json:"action"`
	Result         bool             `json:"result"`
	Resolved       *bool            `json:"resolved"`
	Meta           api.ResponseMeta `json:"meta"`
}

func (s ClientServices) UpdateMergeRequestComment(ctx context.Context, request UpdateMergeRequestCommentRequest) (CommentUpdateResult, error) {
	if strings.TrimSpace(request.MergeRequestID) == "" || strings.TrimSpace(request.CommentID) == "" {
		return CommentUpdateResult{}, fmt.Errorf("MR and comment IDs are required")
	}
	if (request.Content == nil) == (request.Resolved == nil) {
		return CommentUpdateResult{}, fmt.Errorf("exactly one comment update is required")
	}
	action := "edit"
	if request.Content != nil && strings.TrimSpace(*request.Content) == "" {
		return CommentUpdateResult{}, fmt.Errorf("comment body is required")
	}
	if request.Content != nil && !utf8.ValidString(*request.Content) {
		return CommentUpdateResult{}, fmt.Errorf("comment body must be valid UTF-8")
	}
	if request.Resolved != nil {
		action = "unresolve"
		if *request.Resolved {
			action = "resolve"
		}
	}
	body, err := api.EncodeJSONBody(struct {
		Content  *string `json:"content,omitempty"`
		Resolved *bool   `json:"resolved,omitempty"`
	}{Content: request.Content, Resolved: request.Resolved})
	if err != nil {
		return CommentUpdateResult{}, err
	}
	response := api.RawBody{}
	target := fmt.Sprintf("MR !%s comment %s (%s)", request.MergeRequestID, request.CommentID, action)
	meta, err := s.client.Do(ctx, api.Request{
		Method: http.MethodPut,
		Path: mergeRequestRepositoryPath(request.Organization, request.RepositoryID,
			pathf("changeRequests/%s/comments/%s", request.MergeRequestID, request.CommentID)),
		Body:       body,
		NoRedirect: true,
	}, &response)
	if err != nil {
		if meta.StatusCode >= 400 && meta.StatusCode < 500 && meta.StatusCode != http.StatusRequestTimeout {
			return CommentUpdateResult{}, fmt.Errorf("%s update rejected: %w", target, err)
		}
		return CommentUpdateResult{}, fmt.Errorf("%s update outcome unknown; read the comment before retrying: %v", target, err)
	}
	confirmed := commentUpdateConfirmation(response.Body)
	if confirmed == nil {
		return CommentUpdateResult{}, fmt.Errorf("%s update outcome unknown; missing confirmation; read the comment before retrying", target)
	}
	if !*confirmed {
		return CommentUpdateResult{}, fmt.Errorf("%s update rejected (result=false)", target)
	}
	return CommentUpdateResult{
		MergeRequestID: request.MergeRequestID, ID: request.CommentID,
		Action: action, Result: true, Resolved: request.Resolved, Meta: meta,
	}, nil
}

func commentUpdateConfirmation(body []byte) *bool {
	var result *bool
	if err := json.Unmarshal(body, &result); err == nil {
		return result
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil
	}
	if string(fields["success"]) == "false" {
		return BoolPtr(false)
	}
	var confirmation *bool
	for _, key := range []string{"result", "data", "body"} {
		if value, exists := fields[key]; exists {
			if confirmed := commentUpdateConfirmation(value); confirmed != nil {
				if !*confirmed {
					return confirmed
				}
				confirmation = confirmed
			}
		}
	}
	return confirmation
}
