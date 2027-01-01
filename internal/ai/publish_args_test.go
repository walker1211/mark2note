package ai

import (
	"reflect"
	"testing"
)

func TestPublishGenerationArgs(t *testing.T) {
	base := []string{"exec", "--sandbox", "read-only", "-c", "existing=true"}
	for _, flags := range [][]string{
		{"--model", "old", "-c", "model_reasoning_effort=\"high\""},
		{"-m", "old", "--config", "model_reasoning_effort = \"high\""},
		{"--model=old", "--config=model_reasoning_effort=\"high\""},
		{"-mold", "-cmodel_reasoning_effort=\"high\""},
		{"-c", "model=\"old\""},
	} {
		args := append(append([]string(nil), base...), flags...)
		original := append([]string(nil), args...)
		got := PublishGenerationArgs("codex", args, "new", "medium")
		want := append(append([]string(nil), base...), "--model", "new", "-c", "model_reasoning_effort=\"medium\"")
		if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(args, original) {
			t.Fatalf("overrides = %#v, base = %#v", got, args)
		}
		if !reflect.DeepEqual(PublishGenerationArgs("ccs", args, "new", "medium"), original) ||
			!reflect.DeepEqual(PublishGenerationArgs("codex", args, "", ""), original) {
			t.Fatal("overrode legacy or unconfigured invocation")
		}
	}
}
