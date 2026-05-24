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

		// Backward absorption: if current sentence starts with closing chars,
		// absorb them into the last sentence in result.
		if len(result) > 0 {
			currentText := text[current.Start:current.End]
			leadClosing := countLeadingClosingBytes(currentText)
			if leadClosing > 0 {
				prev := result[len(result)-1]
				prev.End = current.Start + leadClosing
				prev.Text = text[prev.Start:prev.End]
				current.Start = current.Start + leadClosing
			}
		}

		if i+1 >= len(sents) {
			result = append(result, current)
			continue
		}

		next := sents[i+1]
		remaining := text[next.Start:next.End]

		// Forward absorption: absorb leading closing chars + CJK punctuation
		// from the next sentence into the current sentence.
		absorbBytes := countForwardAbsorbBytes(remaining)

		if absorbBytes > 0 {
			// Check if the remainder is fully consumed (all CJK punctuation)
			// If so, keep absorbing consecutive CJK punctuation sentences
			j := i + 1
			for absorbBytes == len(text[sents[j].Start:sents[j].End]) && j+1 < len(sents) {
				jRemaining := text[sents[j+1].Start:sents[j+1].End]
				cjkBytes := countCJKSentEndBytes(jRemaining)
				cjkClosing := countCJKClosingBytes(jRemaining[cjkBytes:])
				if cjkBytes == 0 {
					break
				}
				absorbBytes += cjkBytes + cjkClosing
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

// countLeadingClosingBytes counts leading ASCII closing chars and CJK closing punctuation.
func countLeadingClosingBytes(s string) int {
	count := 0
	for _, r := range s {
		if r == '"' || r == '\'' || r == ')' || r == ']' || r == '}' || isCJKClosingPunct(r) {
			_, sz := utf8.DecodeRuneInString(s[count:])
			count += sz
		} else {
			break
		}
	}
	return count
}

// countForwardAbsorbBytes counts all bytes at the start of s that should be
// absorbed into the previous sentence: ASCII closing chars, CJK sentence-ending
// punctuation, and CJK closing punctuation after CJK punctuation.
func countForwardAbsorbBytes(s string) int {
	// Count leading ASCII closing chars
	count := 0
	for _, r := range s {
		if r == '"' || r == '\'' || r == ')' || r == ']' || r == '}' {
			count++
		} else {
			break
		}
	}

	// Count leading CJK sentence-ending punctuation
	cjkBytes := countCJKSentEndBytes(s)

	// Count CJK closing punctuation after CJK punctuation
	closingBytes := countCJKClosingBytes(s[cjkBytes:])

	return count + cjkBytes + closingBytes
}

// countCJKSentEndBytes counts leading CJK sentence-ending punctuation bytes.
func countCJKSentEndBytes(s string) int {
	count := 0
	for _, r := range s {
		if isCJKSentEndPunct(r) {
			_, sz := utf8.DecodeRuneInString(s[count:])
			count += sz
		} else {
			break
		}
	}
	return count
}

// countCJKClosingBytes counts leading CJK closing punctuation bytes.
func countCJKClosingBytes(s string) int {
	count := 0
	for _, r := range s {
		if isCJKClosingPunct(r) {
			_, sz := utf8.DecodeRuneInString(s[count:])
			count += sz
		} else {
			break
		}
	}
	return count
}

// isCJKSentEndPunct returns true if r is a sentence-ending punctuation
// commonly used in Chinese and Japanese text.
func isCJKSentEndPunct(r rune) bool {
	switch r {
	case '。', '？', '！':
		return true
	}
	return false
}

// isCJKClosingPunct returns true if r is a closing quote or parenthesis
// commonly used in CJK text that should be absorbed into the preceding sentence.
func isCJKClosingPunct(r rune) bool {
	switch r {
	case '“', '”', '‘', '’', '）', '】', '》', '〉', '»':
		return true
	}
	return false
}
