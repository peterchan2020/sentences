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

func TestConsecutiveCJKPunctuation(t *testing.T) {
	s := NewStorage()
	s.SentStarters.Add("他")
	s.SentStarters.Add("这")
	s.SentStarters.Add("我")

	tokenizer := NewSentenceTokenizer(s)

	tests := []struct {
		name     string
		input    string
		expected int
	}{
		{
			name:     "Chinese ？！ consecutive",
			input:    "你真的要这样吗？！太不可思议了。",
			expected: 2,
		},
		{
			name:     "Chinese ！！ consecutive",
			input:    "这太棒了！！我们都惊呆了。",
			expected: 2,
		},
		{
			name:     "Chinese ？？ consecutive",
			input:    "你说什么？？我没听清。",
			expected: 2,
		},
		{
			name:     "Chinese ！？ consecutive",
			input:    "你居然赢了！？这怎么可能。",
			expected: 2,
		},
		{
			name:     "Chinese ！！！ tripled",
			input:    "太棒了！！！我们都欢呼起来。",
			expected: 2,
		},
		{
			name:     "Chinese 。 normal",
			input:    "今天天气很好。我们去公园吧。",
			expected: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sents := tokenizer.Tokenize(tc.input)
			if len(sents) != tc.expected {
				t.Errorf("input: %q\n got %d sentences, want %d", tc.input, len(sents), tc.expected)
				for i, s := range sents {
					t.Logf("  sentence[%d]: %q", i, s.Text)
				}
			}
		})
	}
}
