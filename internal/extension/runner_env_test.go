package extension

import (
	"slices"
	"testing"
)

func TestExtensionProcessEnvFiltersHostToken(t *testing.T) {
	result := extensionProcessEnv([]string{
		"PATH=/usr/bin", "YUNXIAO_TOKEN=sentinel", "yunxiao_token=other", "YUNXIAO_ENDPOINT=https://example.test",
	})
	want := []string{"PATH=/usr/bin", "YUNXIAO_ENDPOINT=https://example.test"}
	if !slices.Equal(result, want) {
		t.Fatal("extension environment did not preserve the expected variables")
	}
}
