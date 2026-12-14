package yunxiao

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gouzil/yunxiao-cli/internal/api"
)

func TestCommentImageUploads(t *testing.T) {
	for _, failure := range []string{"none", "second upload", "comment"} {
		t.Run(failure, func(t *testing.T) {
			const base = "/oapi/v1/codeup/organizations/org/repositories/1"
			var links []string
			var commented bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET " + base:
					fmt.Fprint(w, `{"id":1,"webUrl":"https://example.org/org/repo"}`)
				case "POST " + base + "/files":
					var file map[string]string
					if err := json.NewDecoder(r.Body).Decode(&file); err != nil {
						t.Error(err)
					}
					path := file["filePath"]
					if file["branch"] != "assets" || file["encoding"] != "base64" || file["content"] != []string{"AAE=", "/w=="}[len(links)] || !strings.HasPrefix(path, ".yunxiao/mr-images/") || !strings.HasSuffix(path, ".png") || file["commitMessage"] == "" {
						t.Errorf("bad upload: %v", file)
					}
					if failure == "second upload" && len(links) == 1 {
						http.Error(w, "failed", 403)
						return
					}
					links = append(links, "https://example.org/org/repo/raw/assets/"+path)
					_ = json.NewEncoder(w).Encode(map[string]string{"branch": "assets", "filePath": path})
				case "POST " + base + "/changeRequests/3/comments":
					commented = true
					var payload commentPayload
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
						t.Error(err)
					}
					if len(links) != 2 || links[0] == links[1] || payload.Content != "review\n\n![image]("+links[0]+")\n\n![image]("+links[1]+")" || payload.CommentType != "INLINE_COMMENT" || !payload.Draft {
						t.Errorf("bad comment: %+v", payload)
					}
					if failure == "comment" {
						http.Error(w, "failed", 403)
						return
					}
					fmt.Fprint(w, `{"comment_biz_id":"ok"}`)
				default:
					t.Errorf("unexpected request: %s", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			service := NewClientServices(api.NewClient(api.ClientOptions{Endpoint: server.URL}))
			result, err := service.CommentMergeRequest(context.Background(), CommentMergeRequestRequest{
				Organization: "org", RepositoryID: "1", MergeRequestID: "3", Body: "review",
				Draft: true, FilePath: "a.go", LineNumber: 1, FromPatchSetID: "from", ToPatchSetID: "to",
				ImageBranch: "assets", Images: []CommentImage{{"png", []byte{0, 1}}, {"png", []byte{255}}},
			})
			if (err == nil) != (failure == "none") || (result.ID == "ok") != (failure == "none") || commented != (failure != "second upload") || len(links) == 0 || strings.Join(result.ImageURLs, ",") != strings.Join(links, ",") {
				t.Fatalf("result=%+v err=%v commented=%v links=%v", result, err, commented, links)
			}
		})
	}
}
