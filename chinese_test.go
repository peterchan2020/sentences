package sentences

import (
	"os"
	"testing"
)

func TestLoadChineseTraining(t *testing.T) {
	data, err := os.ReadFile("data/chinese.json")
	if err != nil {
		t.Fatalf("failed to read chinese.json: %v", err)
	}

	s, err := LoadChineseTraining(data)
	if err != nil {
		t.Fatalf("LoadChineseTraining failed: %v", err)
	}

	if len(s.AbbrevTypes) == 0 {
		t.Error("AbbrevTypes should not be empty")
	}
	if len(s.Collocations) == 0 {
		t.Error("Collocations should not be empty")
	}
	if len(s.SentStarters) == 0 {
		t.Error("SentStarters should not be empty")
	}
	if !s.SentStarters.Has("我") {
		t.Error("SentStarters should contain '我'")
	}
	if !s.SentStarters.Has("在") {
		t.Error("SentStarters should contain '在'")
	}
}

func TestLoadTrainingFailsOnChineseJSON(t *testing.T) {
	data, err := os.ReadFile("data/chinese.json")
	if err != nil {
		t.Fatalf("failed to read chinese.json: %v", err)
	}

	_, err = LoadTraining(data)
	if err == nil {
		t.Fatal("LoadTraining should fail on chinese.json due to incompatible structure")
	}
	t.Logf("Expected error: %v", err)
}
