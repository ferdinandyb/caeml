package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/emersion/go-message"
	"github.com/emersion/go-message/mail"
)

type jsonPart struct {
	Type        string       `json:"type"`
	Disposition string       `json:"disposition"`
	Filename    string       `json:"filename,omitempty"`
	Content     *string      `json:"content,omitempty"`
	Message     *jsonMessage `json:"message,omitempty"`
}

type jsonMessage struct {
	Headers map[string]any `json:"headers"`
	Parts   []jsonPart     `json:"parts,omitempty"`
}

func collectJSON(errW io.Writer, r *mail.Reader, headers []string, printBody, digestMode bool) jsonMessage {
	result := jsonMessage{Headers: map[string]any{}}
	for _, name := range headers {
		values, err := headerValues(errW, &r.Header, name)
		if err != nil {
			printError(errW, fmt.Errorf("%s: %w", name, err))
			continue
		}
		if values == nil {
			continue
		}
		name = strings.ToLower(name)
		if singleValueHeader(name) {
			result.Headers[name] = strings.Join(values, "")
		} else {
			result.Headers[name] = values
		}
	}
	for printBody || digestMode {
		part, err := nextPart(r)
		if err == io.EOF {
			break
		}
		if err != nil {
			printError(errW, err)
			if !message.IsUnknownCharset(err) {
				break
			}
		}
		if !printBody && part.mediaType != "message/rfc822" {
			continue
		}
		disposition := "inline"
		if part.attachment {
			disposition = "attachment"
		}
		item := jsonPart{
			Type:        part.mediaType,
			Disposition: disposition,
			Filename:    part.filename,
		}
		if printBody && !part.attachment && part.mediaType == "text/plain" {
			text, err := readBody(part.body)
			if err != nil {
				printError(errW, err)
			}
			item.Content = &text
		} else if digestMode && part.mediaType == "message/rfc822" {
			reader, err := mail.CreateReader(part.body)
			if err != nil {
				printError(errW, err)
			}
			if reader != nil {
				attached := collectJSON(errW, reader, headers, printBody, false)
				item.Message = &attached
			}
		}
		result.Parts = append(result.Parts, item)
	}
	return result
}

func writeJSON(w, errW io.Writer, r *mail.Reader, headers []string, printBody, digestMode bool) error {
	result := collectJSON(errW, r, headers, printBody, digestMode)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(result)
}
