package sentences

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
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

func mustRead(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return data
}

func TestFudanCorpusTokenization(t *testing.T) {
	fudanPath := os.Getenv("FUDAN_CORPUS")
	if fudanPath == "" {
		fudanPath = `G:\复旦中文文本分类语料库\train`
	}

	if _, err := os.Stat(fudanPath); os.IsNotExist(err) {
		t.Skipf("Fudan corpus not found at %s, set FUDAN_CORPUS env var", fudanPath)
	}

	s, err := LoadChineseTraining(mustRead("data/chinese.json"))
	if err != nil {
		t.Fatalf("failed to load Chinese training data: %v", err)
	}
	tokenizer := NewSentenceTokenizer(s)

	categories := []string{"C11-Space", "C3-Art", "C38-Politics", "C7-History"}
	filesPerCategory := 5

	for _, cat := range categories {
		catDir := filepath.Join(fudanPath, cat)
		entries, err := os.ReadDir(catDir)
		if err != nil {
			t.Logf("skipping category %s: %v", cat, err)
			continue
		}

		count := 0
		for _, entry := range entries {
			if count >= filesPerCategory {
				break
			}
			if entry.IsDir() {
				continue
			}

			fpath := filepath.Join(catDir, entry.Name())
			raw, err := os.ReadFile(fpath)
			if err != nil {
				continue
			}

			// Convert GBK to UTF-8
			var content string
			if utf8.Valid(raw) {
				content = string(raw)
			} else {
				decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(raw)
				if err != nil {
					t.Logf("GBK decode failed for %s: %v", entry.Name(), err)
					continue
				}
				content = string(decoded)
			}

			t.Run(cat+"/"+entry.Name(), func(t *testing.T) {
				sents := tokenizer.Tokenize(content)
				if len(sents) == 0 {
					t.Errorf("expected at least 1 sentence, got 0")
				}
				for i, sent := range sents {
					if sent.Text == "" {
						t.Errorf("sentence[%d] is empty", i)
					}
				}
				charCount := len(content)
				maxReasonable := charCount / 5
				if len(sents) > maxReasonable {
					t.Errorf("too many sentences (%d) for %d chars - likely over-tokenizing",
						len(sents), charCount)
				}
			})

			count++
		}
	}
}

func TestConsecutiveCJKPunctuationInCorpus(t *testing.T) {
	fudanPath := os.Getenv("FUDAN_CORPUS")
	if fudanPath == "" {
		fudanPath = `G:\复旦中文文本分类语料库\train`
	}

	if _, err := os.Stat(fudanPath); os.IsNotExist(err) {
		t.Skipf("Fudan corpus not found at %s", fudanPath)
	}

	s, err := LoadChineseTraining(mustRead("data/chinese.json"))
	if err != nil {
		t.Fatalf("failed to load Chinese training data: %v", err)
	}
	tokenizer := NewSentenceTokenizer(s)

	testFiles := []string{
		"C3-Art/C3-Art0010.txt",
		"C3-Art/C3-Art1034.txt",
		"C7-History/C7-History028.txt",
		"C38-Politics/C38-Politics0011.txt",
	}

	for _, tf := range testFiles {
		fpath := filepath.Join(fudanPath, tf)
		raw, err := os.ReadFile(fpath)
		if err != nil {
			t.Logf("skipping %s: %v", tf, err)
			continue
		}

		var content string
		if utf8.Valid(raw) {
			content = string(raw)
		} else {
			decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(raw)
			if err != nil {
				t.Logf("GBK decode failed for %s: %v", tf, err)
				continue
			}
			content = string(decoded)
		}

		t.Run(tf, func(t *testing.T) {
			sents := tokenizer.Tokenize(content)
			qCount := strings.Count(content, "？")
			eCount := strings.Count(content, "！")
			totalPunct := qCount + eCount
			periodCount := strings.Count(content, "。")
			maxSentences := totalPunct + periodCount + 1

			if len(sents) > maxSentences {
				t.Errorf("sentence count %d exceeds max expected %d (？=%d, ！=%d, 。=%d)",
					len(sents), maxSentences, qCount, eCount, periodCount)
			}
		})
	}
}

func TestChineseClosingPunctuation(t *testing.T) {
	s := NewStorage()
	s.SentStarters.Add("他")
	s.SentStarters.Add("这")
	s.SentStarters.Add("我")
	s.SentStarters.Add("然")

	tokenizer := NewSentenceTokenizer(s)

	tests := []struct {
		name     string
		input    string
		expected []string // expected sentence texts
	}{
		{
			name:  "closing quote after period",
			input: `他说："这是第一句。"然后继续说。`,
			expected: []string{
				`他说："这是第一句。"`,
				`然后继续说。`,
			},
		},
		{
			name:  "closing quote after question mark",
			input: `他问："你好吗？"然后走了。`,
			expected: []string{
				`他问："你好吗？"`,
				`然后走了。`,
			},
		},
		{
			name:  "closing parenthesis after exclamation",
			input: `他大喊（太棒了！）然后坐下。`,
			expected: []string{
				`他大喊（太棒了！）`,
				`然后坐下。`,
			},
		},
		{
			name:  "full example with all three",
			input: `他说："这是第一句。"然后继续说："这是第二句？"最后补充（这是第三句！）结束。`,
			expected: []string{
				`他说："这是第一句。"`,
				`然后继续说："这是第二句？"`,
				`最后补充（这是第三句！）`,
				`结束。`,
			},
		},
		{
			name:  "closing single quote",
			input: `他说：'这是真的。'我们都信了。`,
			expected: []string{
				`他说：'这是真的。'`,
				`我们都信了。`,
			},
		},
		{
			name:  "closing curly quote after period",
			input: `他说："结束了。"大家都松了口气。`,
			expected: []string{
				`他说："结束了。"`,
				`大家都松了口气。`,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sents := tokenizer.Tokenize(tc.input)
			if len(sents) != len(tc.expected) {
				t.Errorf("input: %q\n got %d sentences, want %d", tc.input, len(sents), len(tc.expected))
				for i, s := range sents {
					t.Logf("  sentence[%d]: %q", i, s.Text)
				}
				return
			}
			for i, want := range tc.expected {
				got := sents[i].Text
				if got != want {
					t.Errorf("sentence[%d]:\n  got:  %q\n  want: %q", i, got, want)
				}
			}
		})
	}
}
