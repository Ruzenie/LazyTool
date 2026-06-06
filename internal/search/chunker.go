package search

import (
	"strings"
	"unicode/utf8"
)

const defaultChunkRuneLimit = 1200

func ChunkText(documentID, text string) []Chunk {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	blocks := strings.Split(text, "\n\n")
	chunks := []Chunk{}
	var current strings.Builder
	heading := ""
	ordinal := 0

	flush := func() {
		body := strings.TrimSpace(current.String())
		if body == "" {
			return
		}
		chunks = append(chunks, Chunk{
			ID:         stableID(documentID, string(rune(ordinal))),
			DocumentID: documentID,
			Ordinal:    ordinal,
			Heading:    heading,
			Text:       body,
		})
		ordinal++
		current.Reset()
	}

	for _, block := range blocks {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		if strings.HasPrefix(block, "#") {
			heading = strings.TrimSpace(strings.TrimLeft(block, "#"))
		}
		if utf8.RuneCountInString(current.String())+utf8.RuneCountInString(block) > defaultChunkRuneLimit {
			flush()
		}
		if current.Len() > 0 {
			current.WriteString("\n\n")
		}
		current.WriteString(block)
	}
	flush()
	return chunks
}
