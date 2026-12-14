package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/gouzil/yunxiao-cli/internal/yunxiao"
)

func TestMRCommentImages(t *testing.T) {
	dir := t.TempDir()
	svg := filepath.Join(dir, "a,b.svg")
	invalid := filepath.Join(dir, "bad.png")
	for path, content := range map[string]string{svg: "<svg/>", invalid: "not an image"} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name string
		args []string
		ok   bool
	}{
		{"images only", []string{"--image", svg, "--image", svg, "--image-branch", "assets"}, true},
		{"missing branch", []string{"--image", svg}, false},
		{"missing image", []string{"--image-branch", "assets", "--body", "text"}, false},
		{"invalid second image", []string{"--image", svg, "--image", invalid, "--image-branch", "assets"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &fakeCommandService{}
			root, _ := newCommandTestRoot(t, yunxiao.ServiceSet{Repo: service, MR: service})
			err := root.Execute(context.Background(), append([]string{"mr", "comment", "3"}, tc.args...))
			got := service.commentMergeRequestRequest
			if (err == nil) != tc.ok || (got.MergeRequestID != "") != tc.ok {
				t.Fatalf("err=%v, MR=%q", err, got.MergeRequestID)
			}
			if tc.ok && (got.ImageBranch != "assets" || len(got.Images) != 2 || got.Images[0].Extension != "svg" || string(got.Images[1].Data) != "<svg/>") {
				t.Fatalf("got %+v", got)
			}
		})
	}
}
