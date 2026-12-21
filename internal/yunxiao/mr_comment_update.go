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
	target := fmt.Sprintf("MR !%s comment %s (%s)", request.MergeRequestID, request.CommentID, action)
	content := request.Content
	if request.Resolved != nil {
		// The live API requires content even for a resolution-only update.
		current, err := s.mergeRequestCommentContent(ctx, request)
		if err != nil {
			return CommentUpdateResult{}, fmt.Errorf("%s update rejected before PUT: %w", target, err)
		}
		content = &current
	}
	body, err := api.EncodeJSONBody(struct {
		Content  *string `json:"content,omitempty"`
		Resolved *bool   `json:"resolved,omitempty"`
	}{Content: content, Resolved: request.Resolved})
	if err != nil {
		return CommentUpdateResult{}, err
	}
	response := api.RawBody{}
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

func (s ClientServices) mergeRequestCommentContent(ctx context.Context, request UpdateMergeRequestCommentRequest) (string, error) {
	body, err := api.EncodeJSONBody(map[string][]string{"comment_biz_id_list": {request.CommentID}})
	if err != nil {
		return "", err
	}
	response := api.RawBody{}
	_, err = s.client.Do(ctx, api.Request{
		Method: http.MethodPost,
		Path:   mergeRequestRepositoryPath(request.Organization, request.RepositoryID, pathf("changeRequests/%s/comments/list", request.MergeRequestID)),
		Body:   body,
	}, &response)
	if err != nil {
		return "", err
	}
	return findCommentContent(response.Body, request.CommentID)
}

func findCommentContent(body []byte, id string) (string, error) {
	var raw any
	if !utf8.Valid(body) || json.Unmarshal(body, &raw) != nil {
		return "", fmt.Errorf("invalid comment list response")
	}
	var content *string
	var visit func(any) error
	visit = func(value any) error {
		switch node := value.(type) {
		case []any:
			for _, child := range node {
				if err := visit(child); err != nil {
					return err
				}
			}
		case map[string]any:
			if node["success"] == false || node["result"] == false || node["complete"] == false ||
				node["truncated"] == true || node["hasMore"] == true || node["has_more"] == true {
				return fmt.Errorf("comment lookup failed or is incomplete")
			}
			for _, key := range []string{"comment_biz_id", "commentBizId", "id", "bizId"} {
				if identifier, ok := node[key].(string); !ok || identifier != id {
					continue
				}
				current, ok := node["content"].(string)
				if !ok || current == "" || node["is_deleted"] == true || node["isDeleted"] == true || node["deleted"] == true {
					return fmt.Errorf("current content for comment %s is unavailable", id)
				}
				if content != nil && *content != current {
					return fmt.Errorf("conflicting current content for comment %s", id)
				}
				content = &current
				break
			}
			for _, key := range []string{"data", "result", "body", "comments", "items", "list", "records", "child_comments_list", "childCommentsList", "children", "replies", "childComments", "finalChildComments"} {
				switch child := node[key].(type) {
				case []any, map[string]any:
					if err := visit(child); err != nil {
						return err
					}
				}
			}
		default:
			return fmt.Errorf("invalid comment list response")
		}
		return nil
	}
	if err := visit(raw); err != nil {
		return "", err
	}
	if content == nil {
		return "", fmt.Errorf("comment %s not found", id)
	}
	return *content, nil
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
