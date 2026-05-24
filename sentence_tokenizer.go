package sentences

import (
	"fmt"
	"unicode/utf8"
)

// SentenceTokenizer interface is used by the Tokenize function, can be extended to correct sentence
// boundaries that punkt misses.
type SentenceTokenizer interface {
	AnnotateTokens([]*Token, ...AnnotateTokens) []*Token
	Tokenize(string) []*Sentence
}

// DefaultSentenceTokenizer is a sentence tokenizer which uses an unsupervised algorithm to build a model
// for abbreviation words, collocations, and words that start sentences
// and then uses that model to find sentence boundaries.
type DefaultSentenceTokenizer struct {
	*Storage
	WordTokenizer
	PunctStrings
	Annotations       []AnnotateTokens
	RealignBoundaries bool
}

// NewSentenceTokenizer are the sane defaults for the sentence tokenizer
func NewSentenceTokenizer(s *Storage) *DefaultSentenceTokenizer {
	lang := NewPunctStrings()
	word := NewWordTokenizer(lang)

	annotations := NewAnnotations(s, lang, word)

	tokenizer := &DefaultSentenceTokenizer{
		Storage:           s,
		PunctStrings:      lang,
		WordTokenizer:     word,
		Annotations:       annotations,
		RealignBoundaries: true,
	}

	return tokenizer

}

// NewTokenizer wraps around DST doing the work for customizing the tokenizer
func NewTokenizer(s *Storage, word WordTokenizer, lang PunctStrings) *DefaultSentenceTokenizer {
	annotations := NewAnnotations(s, lang, word)

	tokenizer := &DefaultSentenceTokenizer{
		Storage:           s,
		PunctStrings:      lang,
		WordTokenizer:     word,
		Annotations:       annotations,
		RealignBoundaries: true,
	}

	return tokenizer
}

/*
AnnotateTokens given a set of tokens augmented with markers for line-start and
paragraph-start, returns an iterator through those tokens with full
annotation including predicted sentence breaks.
*/
func (s *DefaultSentenceTokenizer) AnnotateTokens(tokens []*Token, annotate ...AnnotateTokens) []*Token {
	for _, ann := range annotate {
		tokens = ann.Annotate(tokens)
	}

	return tokens
}

/*
AnnotatedTokens are the fully annotated word tokens.  This allows for adhoc adjustments to the tokens
*/
func (s *DefaultSentenceTokenizer) AnnotatedTokens(text string) []*Token {
	// Use the default word tokenizer but only grab the tokens that
	// relate to a sentence ending punctuation.  This means grab the word
	// before and after the punctuation.
	tokens := s.WordTokenizer.Tokenize(text, false)

	if len(tokens) == 0 {
		return nil
	}

	return s.AnnotateTokens(tokens, s.Annotations...)
}

/*
SentencePositions returns an array of positions instead of returning an array
of sentences.
*/
func (s *DefaultSentenceTokenizer) SentencePositions(text string) []int {
	annotatedTokens := s.AnnotatedTokens(text)

	positions := make([]int, 0, len(annotatedTokens))
	for _, token := range annotatedTokens {
		if !token.SentBreak {
			continue
		}

		positions = append(positions, token.Position)
	}

	lastChar := len(text)
	positions = append(positions, lastChar)

	return positions
}

/*
Sentence container to hold sentences, provides the character positions
as well as the text for that sentence.
*/
type Sentence struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Text  string `json:"text"`
}

func (s Sentence) String() string {
	return fmt.Sprintf("<Sentence [%d:%d] '%s'>", s.Start, s.End, s.Text)
}

// Tokenize splits text input into sentence tokens.
func (s *DefaultSentenceTokenizer) Tokenize(text string) []*Sentence {
	annotatedTokens := s.AnnotatedTokens(text)

	lastBreak := 0
	sentences := make([]*Sentence, 0, len(annotatedTokens))
	for _, token := range annotatedTokens {
		if !token.SentBreak {
			continue
		}

		sentence := &Sentence{lastBreak, token.Position, text[lastBreak:token.Position]}
		sentences = append(sentences, sentence)

		lastBreak = token.Position
	}

	if lastBreak != len(text) {
		lastChar := len(text)
		sentence := &Sentence{lastBreak, lastChar, text[lastBreak:lastChar]}
		sentences = append(sentences, sentence)
	}

	if s.RealignBoundaries {
		sentences = s.realignBoundaries(text, sentences)
	}

	return sentences
}

func (s *DefaultSentenceTokenizer) realignBoundaries(text string, sents []*Sentence) []*Sentence {
	if len(sents) < 2 {
		return sents
	}

	result := make([]*Sentence, 0, len(sents))
	for i := 0; i < len(sents); i++ {
		current := sents[i]
		if i+1 >= len(sents) {
			result = append(result, current)
			continue
		}

		next := sents[i+1]
		remaining := text[next.Start:next.End]

		// Count leading ASCII closing chars (existing behavior)
		closingCount := 0
		for _, r := range remaining {
			if r == '"' || r == '\'' || r == ')' || r == ']' || r == '}' {
				closingCount++
			} else {
				break
			}
		}

		// Count leading CJK sentence-ending punctuation
		// When we see "？！" or "！！", the extra punct belongs to the first sentence
		cjkPunctCount := 0
		cjkPunctBytes := 0
		remainingStr := remaining
		for _, r := range remainingStr {
			if isCJKSentEndPunct(r) {
				cjkPunctCount++
				_, sz := utf8.DecodeRuneInString(remainingStr[cjkPunctBytes:])
				cjkPunctBytes += sz
			} else {
				break
			}
		}

		// Total bytes to absorb from the immediate next sentence
		absorbBytes := closingCount + cjkPunctBytes

		if absorbBytes > 0 {
			// Check if the remainder is fully consumed (all CJK punctuation)
			// If so, keep absorbing consecutive CJK punctuation sentences
			j := i + 1
			for absorbBytes == len(text[sents[j].Start:sents[j].End]) && j+1 < len(sents) {
				jNext := sents[j+1]
				jRemaining := text[jNext.Start:jNext.End]
				// Check if jRemaining starts with CJK punctuation
				cjkPunct := 0
				cjkBytes := 0
				for _, r := range jRemaining {
					if isCJKSentEndPunct(r) {
						cjkPunct++
						_, sz := utf8.DecodeRuneInString(jRemaining[cjkBytes:])
						cjkBytes += sz
					} else {
						break
					}
				}
				if cjkPunct == 0 {
					break
				}
				absorbBytes += cjkBytes
				j++
			}

			i++
			newEnd := sents[i].Start + absorbBytes

			result = append(result, &Sentence{
				Start: current.Start,
				End:   newEnd,
				Text:  text[current.Start:newEnd],
			})

			// Skip absorbed chars + whitespace
			skip := absorbBytes
			remainingFull := text[sents[i].Start:sents[i].End]
			for skip < len(remainingFull) {
				r := remainingFull[skip]
				if r != ' ' && r != '\t' && r != '\n' && r != '\r' {
					break
				}
				skip++
			}

			if skip < len(remainingFull) {
				result = append(result, &Sentence{
					Start: sents[i].Start + skip,
					End:   sents[i].End,
					Text:  text[sents[i].Start+skip : sents[i].End],
				})
			}

			// Skip all absorbed punctuation sentences
			i = j
		} else {
			result = append(result, current)
		}
	}

	if len(result) < len(sents) && len(result) > 0 && result[len(result)-1].End < len(text) {
		result = append(result, sents[len(sents)-1])
	}

	return result
}

// isCJKSentEndPunct returns true if r is a sentence-ending punctuation
// used in CJK text (Chinese, Japanese, Korean).
func isCJKSentEndPunct(r rune) bool {
	switch r {
	case '。', '？', '！':
		return true
	}
	return false
}
