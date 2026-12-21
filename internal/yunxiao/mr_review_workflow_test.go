package yunxiao

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gouzil/yunxiao-cli/internal/api"
)

func TestMergeRequestChecksUsesExplicitPatchSetAndPreservesFields(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodGet || r.URL.Path != "/oapi/v1/codeup/organizations/org/repositories/42/changeRequests/128/ciCheckList" ||
			r.URL.Query().Get("patchSetBizId") != "PS &?" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		fmt.Fprint(w, `{"data":{"latest":false,"status":"FAIL","itemCount":0,"checkList":[{"taskName":"scan","required":false,"invalid":true,"pipelineId":9007199254740993}],"checkRuns":{"future":[{"foo":2}]},"commitStatuses":[]}}`)
	}))
	defer server.Close()
	service := NewClientServices(api.NewClient(api.ClientOptions{Endpoint: server.URL}))
	result, err := service.GetMergeRequestChecks(context.Background(), MergeRequestChecksRequest{
		Organization: "org", RepositoryID: "42", MergeRequestID: "128", PatchSetBizID: "PS &?",
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || result.PatchSetBizID != "PS &?" || result.Latest == nil || *result.Latest ||
		result.ItemCount == nil || *result.ItemCount != 0 || result.CheckList[0]["required"] != false ||
		result.CheckList[0]["pipelineId"] != json.Number("9007199254740993") ||
		result.CommitStatuses == nil || result.CheckStatInfo != nil {
		t.Fatalf("calls=%d result=%#v", calls, result)
	}
}

func TestMergeRequestChecksAcceptsLiveSnakeCaseFields(t *testing.T) {
	result, err := decodeMergeRequestChecks([]byte(`{
		"latest":true,"check_list":[{"build_id":42,"build_url":"https://flow.example.com/builds/42",
		"ci_test_check_type":"FLOW","invalid":false,"pipeline_id":9007199254740993,
		"required":false,"state":"FAIL","task_name":"test-pipeline","future_field":"preserved"}],
		"check_runs":null,"check_stat_info":{"error_count":0,"failure_count":1},"commit_statuses":[],
		"display_type":"DISPLAY_CHECK_RUN_RECORD","item_count":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Latest == nil || !*result.Latest || result.ItemCount == nil || *result.ItemCount != 1 ||
		result.DisplayType == nil || *result.DisplayType != "DISPLAY_CHECK_RUN_RECORD" ||
		len(result.CheckList) != 1 || result.CommitStatuses == nil || result.CheckRuns != nil ||
		result.CheckStatInfo["failureCount"] != json.Number("1") {
		t.Fatalf("result=%#v", result)
	}
	row := result.CheckList[0]
	if row["taskName"] != "test-pipeline" || row["pipelineId"] != json.Number("9007199254740993") ||
		row["buildUrl"] != "https://flow.example.com/builds/42" || row["required"] != false ||
		row["invalid"] != false || row["future_field"] != "preserved" {
		t.Fatalf("check=%#v", row)
	}
}

func TestMergeRequestChecksSelectsSourceVersionWithoutListOrder(t *testing.T) {
	for _, tc := range []struct {
		name, patches, want string
		fail                bool
	}{
		{"version", `[{"patchSetBizId":"new","relatedMergeItemType":"MERGE_SOURCE","versionNo":3},{"patchSetBizId":"old","relatedMergeItemType":"MERGE_SOURCE","versionNo":2},{"patchSetBizId":"target","relatedMergeItemType":"MERGE_TARGET","versionNo":9}]`, "new", false},
		{"nested envelope", `{"result":true,"body":{"items":[{"patchSetBizId":"new","relatedMergeItemType":"MERGE_SOURCE","versionNo":3}]}}`, "new", false},
		{"business failure", `{"success":false,"data":[{"patchSetBizId":"new","relatedMergeItemType":"MERGE_SOURCE","versionNo":3}]}`, "", true},
		{"time", `{"data":[{"patchSetBizId":"old","relatedMergeItemType":"MERGE_SOURCE","createdAt":"2026-01-01T09:00:00+08:00"},{"patchSetBizId":"new","relatedMergeItemType":"SOURCE","createdAt":"2026-01-01T02:00:00Z"}]}`, "new", false},
		{"ambiguous", `[{"patchSetBizId":"a","relatedMergeItemType":"MERGE_SOURCE"},{"patchSetBizId":"b","relatedMergeItemType":"MERGE_SOURCE"}]`, "", true},
		{"missing", `[{"patchSetBizId":"base","relatedMergeItemType":"MERGE_TARGET"}]`, "", true},
		{"unidentified latest", `[{"patchSetBizId":"old","relatedMergeItemType":"MERGE_SOURCE","versionNo":1},{"relatedMergeItemType":"MERGE_SOURCE","versionNo":2}]`, "", true},
		{"conflicting duplicate", `[{"patchSetBizId":"same","commitId":"old","relatedMergeItemType":"MERGE_SOURCE","versionNo":1},{"patchSetBizId":"same","commitId":"new","relatedMergeItemType":"MERGE_SOURCE","versionNo":2}]`, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/diffs/patches") {
					fmt.Fprint(w, tc.patches)
					return
				}
				checks++
				if !strings.HasSuffix(r.URL.Path, "/ciCheckList") || r.URL.Query().Get("patchSetBizId") != tc.want {
					t.Errorf("unexpected query: %s", r.URL.String())
				}
				fmt.Fprint(w, `{"checkList":[],"latest":true,"commitStatuses":[]}`)
			}))
			defer server.Close()
			service := NewClientServices(api.NewClient(api.ClientOptions{Endpoint: server.URL}))
			result, err := service.GetMergeRequestChecks(context.Background(), MergeRequestChecksRequest{Organization: "org", RepositoryID: "42", MergeRequestID: "128"})
			if tc.fail {
				if err == nil || checks != 0 {
					t.Fatalf("expected selection error; checks=%d err=%v", checks, err)
				}
				return
			}
			if err != nil || checks != 1 || result.PatchSetBizID != tc.want {
				t.Fatalf("checks=%d result=%#v err=%v", checks, result, err)
			}
		})
	}
}

func TestMergeRequestChecksRejectsInvalidPrimaryResponse(t *testing.T) {
	for _, body := range []string{
		`{"result":false}`, `{"data":{"unexpected":1}}`, `{"checkList":[false]}`,
		`{"checkList":[null]}`, `{"commitStatuses":[null]}`, `null`, `{}`,
		`{"patchSetBizId":"one","data":{"patchSetBizId":"two","checkList":[]}}`,
	} {
		if _, err := decodeMergeRequestChecks([]byte(body)); err == nil {
			t.Errorf("expected error for %s", body)
		}
	}
}

func TestMergeabilityUsesCurrentEvidence(t *testing.T) {
	for _, tc := range []struct {
		body string
		want *bool
	}{
		{`{"allRequirementsPass":true,"conflictCheckStatus":"HAS_CONFLICT","mergeable":true}`, BoolPtr(false)},
		{`{"hasConflicts":false,"hasConflict":true,"mergeable":true}`, BoolPtr(false)},
		{`{"allRequirementsPass":false,"mergeable":true}`, BoolPtr(false)},
		{`{"status":"CLOSED","mergeable":true}`, BoolPtr(false)},
		{`{"allRequirementsPass":true,"conflictCheckStatus":"CHECKING","mergeable":true}`, nil},
		{`{"allRequirementsPass":true,"conflictCheckStatus":"NO_CONFLICT"}`, nil},
		{`{"status":"TO_BE_MERGED","allRequirementsPass":true,"conflictCheckStatus":"NO_CONFLICT"}`, BoolPtr(true)},
		{`{"state":"open","mergeable":true}`, BoolPtr(true)},
	} {
		var mr MergeRequest
		if err := json.Unmarshal([]byte(tc.body), &mr); err != nil {
			t.Fatal(err)
		}
		if (mr.Mergeable == nil) != (tc.want == nil) || (mr.Mergeable != nil && *mr.Mergeable != *tc.want) ||
			len(mr.MergeabilityReasons) == 0 {
			t.Errorf("body=%s mergeable=%v reasons=%v", tc.body, mr.Mergeable, mr.MergeabilityReasons)
		}
	}
}

func TestCommentUpdatePayloadsAndReceipt(t *testing.T) {
	content := " first line\n\nsecond line\n"
	for _, tc := range []struct {
		action   string
		content  *string
		resolved *bool
		want     string
	}{
		{"edit", &content, nil, `{"content":" first line\n\nsecond line\n"}`},
		{"resolve", nil, BoolPtr(true), `{"content":" first line\n\nsecond line\n","resolved":true}`},
		{"unresolve", nil, BoolPtr(false), `{"content":" first line\n\nsecond line\n","resolved":false}`},
	} {
		t.Run(tc.action, func(t *testing.T) {
			calls, lookups := 0, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/changeRequests/128/comments/list") {
					lookups++
					data, _ := io.ReadAll(r.Body)
					if string(data) != `{"comment_biz_id_list":["comment"]}` {
						t.Errorf("lookup body=%s", data)
					}
					fmt.Fprint(w, `{"data":{"comments":[{"comment_biz_id":"comment","content":" first line\n\nsecond line\n"}]}}`)
					return
				}
				calls++
				if r.Method != http.MethodPut || !strings.HasSuffix(r.URL.Path, "/changeRequests/128/comments/comment") {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				data, err := io.ReadAll(r.Body)
				if err != nil || string(data) != tc.want {
					t.Errorf("body=%s want=%s err=%v", data, tc.want, err)
				}
				fmt.Fprint(w, `{"data":{"result":true}}`)
			}))
			defer server.Close()
			service := NewClientServices(api.NewClient(api.ClientOptions{Endpoint: server.URL, RetryMax: 2}))
			result, err := service.UpdateMergeRequestComment(context.Background(), UpdateMergeRequestCommentRequest{
				Organization: "org", RepositoryID: "42", MergeRequestID: "128", CommentID: "comment",
				Content: tc.content, Resolved: tc.resolved,
			})
			if err != nil || calls != 1 || !result.Result || result.Action != tc.action || result.ID != "comment" ||
				(result.Resolved == nil) != (tc.resolved == nil) ||
				(result.Resolved != nil && *result.Resolved != *tc.resolved) {
				t.Fatalf("calls=%d result=%#v err=%v", calls, result, err)
			}
			if (tc.resolved == nil && lookups != 0) || (tc.resolved != nil && lookups != 1) {
				t.Fatalf("unexpected lookup count %d", lookups)
			}
		})
	}
}

func TestCommentUpdateFailureDoesNotRetry(t *testing.T) {
	for _, tc := range []struct {
		code       int
		body, want string
	}{
		{200, `{"result":false}`, "rejected"},
		{200, `{"success":true}`, "outcome unknown"},
		{400, `{"message":"invalid comment"}`, "rejected"},
		{500, `{"message":"server error"}`, "outcome unknown"},
	} {
		t.Run(fmt.Sprint(tc.code, tc.body), func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					fmt.Fprint(w, `[{"comment_biz_id":"comment","content":"original"}]`)
					return
				}
				calls++
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			service := NewClientServices(api.NewClient(api.ClientOptions{Endpoint: server.URL, RetryMax: 2}))
			_, err := service.UpdateMergeRequestComment(context.Background(), UpdateMergeRequestCommentRequest{
				Organization: "org", RepositoryID: "42", MergeRequestID: "128", CommentID: "comment", Resolved: BoolPtr(false),
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) || calls != 1 {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestCommentUpdateDoesNotRepeatPUTOnRedirect(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path == "/redirected" {
			fmt.Fprint(w, `{"result":true}`)
			return
		}
		w.Header().Set("Location", "/redirected")
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	service := NewClientServices(api.NewClient(api.ClientOptions{Endpoint: server.URL}))
	content := "updated"
	_, err := service.UpdateMergeRequestComment(context.Background(), UpdateMergeRequestCommentRequest{
		Organization: "org", RepositoryID: "42", MergeRequestID: "128", CommentID: "comment", Content: &content,
	})
	if err == nil || !strings.Contains(err.Error(), "outcome unknown") || calls != 1 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestResolutionFailsBeforePUTWhenCurrentContentCannotBeVerified(t *testing.T) {
	for _, response := range []string{
		`[{"comment_biz_id":"other","content":"unrelated"}]`,
		`[{"comment_biz_id":"comment","content":"one"},{"comment_biz_id":"comment","content":"two"}]`,
		`{"complete":false,"data":[{"comment_biz_id":"comment","content":"partial"}]}`,
	} {
		writes := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPut {
				writes++
			}
			fmt.Fprint(w, response)
		}))
		service := NewClientServices(api.NewClient(api.ClientOptions{Endpoint: server.URL}))
		_, err := service.UpdateMergeRequestComment(context.Background(), UpdateMergeRequestCommentRequest{
			Organization: "org", RepositoryID: "42", MergeRequestID: "128", CommentID: "comment", Resolved: BoolPtr(true),
		})
		server.Close()
		if err == nil || writes != 0 {
			t.Fatalf("response=%s writes=%d err=%v", response, writes, err)
		}
	}
}
